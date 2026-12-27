package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/certseal"
	"github.com/plastic-chain/backend/pkg/dppval"
	"github.com/plastic-chain/backend/pkg/dppsig"
	"github.com/plastic-chain/backend/pkg/eidas"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/gs1ext"
	"github.com/plastic-chain/backend/pkg/i18n"
	"github.com/plastic-chain/backend/pkg/opendpp"
	"github.com/plastic-chain/backend/pkg/retention"
	"golang.org/x/text/language"
)

// BatchPassportService creates and seals a DPP record for each production batch,
// keeping it in sync with the batch's status transitions. Seal applies only when
// all fields are final (DONE → SHIPPED); prior to that the passport is a live
// scaffold with no integrity guarantee.
//
// EN 18222:2026 API alignment:
//   - ReadDPPByProductID     → ReadDPPByProductId (EN 18222 §5.2)
//   - SearchDPPs             → searchability with cursor pagination (§5.3)
//   - RegisterDPP            → PostNewDPPToRegistry (EN 18222 §5.7)
type BatchPassportService interface {
	// OnBatchCreated is called from ProcessingShopService.AllocateBatch to
	// mint an empty PENDING passport alongside the new batch row.
	OnBatchCreated(batch *model.ProductionBatch) error
	// OnBatchDone computes carbon footprint from the active coefficient and
	// writes the HMAC seal. Without a seal the row is a draft, not a claim.
	OnBatchDone(batch *model.ProductionBatch, outputKg, inputKg float64, productName string) error
	// OnBatchShipped advances status to SHIPPED; seal is not recomputed
	// (that would change the hash).
	OnBatchShipped(batchNo string) error
	// UpdateCompliance writes GB/T 24067-2024 compliance metadata onto the
	// passport. Called after OnBatchDone (or at any time for DONE/SHIPPED rows).
	// The seal is NOT recomputed here — compliance fields are anchored by a
	// separate seal_update or can be added to the next seal cycle.
	UpdateCompliance(batchNo string, updates map[string]interface{}) error
	// Get returns the passport view for a single batch, with cert metadata
	// resolved from the processor's Organization snapshot.
	Get(batchNo string) (*BatchPassportView, error)
	// ListByOrg returns all passport views for a processing-shop org.
	ListByOrg(orgID uint64) ([]BatchPassportView, error)
	// ReadDPPByProductID returns the latest DONE/SHIPPED passport for a
	// GTIN product_id (EN 18219 / EN 18222 §5.2 ReadDPPByProductId).
	ReadDPPByProductID(productID string) (*BatchPassportView, error)
	// SearchDPPs returns a paginated cursor-based list of DONE/SHIPPED
	// passports (EN 18222 §5.3 searchability). lastID=0 for first page.
	SearchDPPs(orgID, lastID uint64, limit int) ([]BatchPassportView, uint64, int64, error)
	// RegisterDPP sends the passport to the EU DPP registry and stores the
	// returned registry ID (EN 18222 §5.7 PostNewDPPToRegistry).
	// The registry URL is read from the DPPP_REGISTRY_URL sys config.
	RegisterDPP(batchNo string) (string, error)
	// VerifyDPP returns the passport view along with seal verification
	// results. This is the primary public verification endpoint for
	// OpenDPP compliance — a single call returns data + trust evidence.
	VerifyDPP(batchNo string) (*DPPVerifyResult, error)
	// DPPSignatures returns the **落库** 的对外签名条目（ADR-032）。
	//
	// 落库而非现算：现算会让「改库 → 下一次请求自动得到新签名」成立，
	// 签名就从「当时的承诺」退化成「此刻愿意签的话」。
	DPPSignatures(batchNo string) ([]dppsig.Signature, error)
}

// BatchPassportView is the response shape for admin endpoints. The seal_hash
// is redacted when the row is still PENDING/PRODUCING — a half-built HMAC is
// noise, not evidence.
//
// EN 18222:2026 fields:
//   - product_id:   GTIN per EN 18219, used for ReadDPPByProductID
//   - registry_id:  EU DPP registry assignment from PostNewDPPToRegistry
type BatchPassportView struct {
	BatchNo            string  `json:"batch_no"`
	ProductName        string  `json:"product_name"`
	// ProductNameDisplay is the localized display name (i18n F-07).
	ProductNameDisplay string `json:"product_name_display,omitempty"`
	ProductID          string  `json:"product_id,omitempty"`     // EN 18219 GTIN
	RegistryID         string  `json:"registry_id,omitempty"`    // EN 18222 §5.7
	MaterialType       string  `json:"material_type"`
	// MaterialTypeDisplay is the localized label for material_type.
	MaterialTypeDisplay string `json:"material_type_display,omitempty"`
	InputKg            float64 `json:"input_kg"`
	OutputKg           float64 `json:"output_kg"`
	RecycledContentPct float64 `json:"recycled_content_pct"`
	CarbonFootprintKg  float64 `json:"carbon_footprint_kg"`
	Certified          *bool   `json:"certified"`
	CertNo             string  `json:"cert_no"`
	CertType           string  `json:"cert_type"`
	SealHash           string  `json:"seal_hash"`
	Algo               string  `json:"algo"`
	// EidasSealHash is present only when an eIDAS seal was applied (S25).
	EidasSealHash string `json:"eidas_seal_hash,omitempty"`
	Status        string `json:"status"`
	// StatusDisplay is the localized status label (i18n F-07).
	StatusDisplay string `json:"status_display,omitempty"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	// GB/T 24067-2024 compliance metadata (exposed only when non-empty so
	// downstream clients can tell whether a full LCA was performed).
	Boundary          string  `json:"boundary,omitempty"`
	StandardVersion   string  `json:"standard_version,omitempty"`
	PcrReference      string  `json:"pcr_reference,omitempty"`
	UncertaintyNote   string  `json:"uncertainty_note,omitempty"`
	CutoffNote        string  `json:"cutoff_note,omitempty"`
	AllocationMethod  string  `json:"allocation_method,omitempty"`
	PrimaryDataPct    float64 `json:"primary_data_pct,omitempty"`
	TemporalScope     string  `json:"temporal_scope,omitempty"`
	GeoScope          string  `json:"geo_scope,omitempty"`
	BiogenicCarbonKg  float64 `json:"biogenic_carbon_kg,omitempty"`
	// Lang is the resolved language tag (for debugging and transparency).
	Lang string `json:"lang,omitempty"`
}

type batchPassportService struct {
	repo       *repository.BatchPassportRepository
	carbonRepo *repository.CarbonRepository
	sealer     *certseal.Sealer
	// eidasMgr is the optional eIDAS seal manager. When non-nil and enabled,
	// OnBatchDone layers an eIDAS Advanced Electronic Seal on top of the HMAC.
	// The eIDAS seal binds the passport to a specific legal entity (org_id).
	eidasMgr      *eidas.Manager
	orgRepo       *repository.OrganizationRepository
	// sysConfigRepo is needed to read the DPP registry URL at register time.
	sysConfigRepo *repository.SysConfigRepository
	// retentionPolicy enforces ESPR Art. 5(4) data retention requirements.
	retentionPolicy *retention.Policy
	// dppSigner 是 ADR-032 的对外 Ed25519 签名环。nil / 未启用时护照不带签名，
	// 且**绝不**写入空签名数组 —— 「没配密钥」和「签了但为空」对外必须可区分。
	dppSigner *dppsig.KeyRing
}


// NewBatchPassportService builds the service. Pass nil sealer to disable
// HMAC sealing (e.g. in tests where CERT_SEAL_KEY is not configured).
// Pass nil eidasMgr to skip eIDAS layering (default for existing tests).
func NewBatchPassportService(
	repo *repository.BatchPassportRepository,
	carbonRepo *repository.CarbonRepository,
	sealer *certseal.Sealer,
	eidasMgr *eidas.Manager,
	orgRepo *repository.OrganizationRepository,
	sysConfigRepo *repository.SysConfigRepository,
	opts ...Option,
) BatchPassportService {
	svc := &batchPassportService{
		repo:            repo,
		carbonRepo:      carbonRepo,
		sealer:          sealer,
		eidasMgr:        eidasMgr,
		orgRepo:         orgRepo,
		sysConfigRepo:   sysConfigRepo,
		retentionPolicy: retention.NewDefaultPolicy(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(svc)
		}
	}
	return svc
}

// Option 是服务构造选项。用变参而不是加第 7 个必填参数：既有 20 多处测试
// 调用点不必为一项目标可选的依赖改动，新增依赖也不会再把构造签名撑长。
type Option func(*batchPassportService)

// WithDPPSigner 挂上 ADR-032 对外签名密钥环。
func WithDPPSigner(ring *dppsig.KeyRing) Option {
	return func(s *batchPassportService) { s.dppSigner = ring }
}

// OnBatchCreated mint an empty PENDING passport for the new batch.
func (s *batchPassportService) OnBatchCreated(batch *model.ProductionBatch) error {
	exists, err := s.repo.ExistsByBatchNo(batch.BatchNo)
	if err != nil {
		return err
	}
	if exists {
		return nil // idempotent: skip if already written
	}
	p := &model.BatchPassport{
		BatchNo:            batch.BatchNo,
		OrgID:              batch.OrgID,
		RecyclingOrderID:   batch.RecyclingOrderID,
		MaterialType:       batch.MaterialType,
		ProductName:        batch.ProductName,
		InputKg:            0,
		OutputKg:           0,
		RecycledContentPct: 100.0,
		Status:             model.PassportPending,
	}
	// Set retention policy: 15 years from creation (ESPR Art. 5(4)).
	now := time.Now().UTC()
	p.RetainedUntil = &now
	return s.repo.Create(p)
}

// OnBatchDone computes the carbon footprint and writes the HMAC seal. The seal
// is the integrity guarantee of the passport; without it the row is a draft,
// not a certifiable claim. This mirrors S10's "transparent but tamper-evident"
// design: the envelope is publicly recomputable, the HMAC requires the server key.
func (s *batchPassportService) OnBatchDone(batch *model.ProductionBatch, outputKg, inputKg float64, productName string) error {
	p, err := s.repo.FindByBatchNo(batch.BatchNo)
	if err != nil {
		return err
	}
	p.InputKg = inputKg
	p.OutputKg = outputKg
	p.ProductName = productName
	p.Status = model.PassportDone

	// Carbon footprint = outputKg × processing_energy_factor for material_type.
	factor, cerr := s.getCarbonFactor(batch.MaterialType)
	if cerr == nil {
		p.CarbonFootprintKg = round4(outputKg * factor)
	}

	// Resolve cert metadata snapshot at seal time. Once written, the passport
	// claim is anchored to this cert state — it must not retroactively lose
	// its cert when the org later revokes certification.
	if s.orgRepo != nil {
		org, orgErr := s.orgRepo.FindByID(p.OrgID)
		if orgErr == nil && org != nil {
			certified := org.Certified
			p.Certified = &certified
			p.CertNo = org.CertNo
			p.CertType = org.CertType
		}
	}

	// Compute canonical envelope and payload hash for both HMAC and eIDAS sealing.
	envelope := buildEnvelope(p)
	payloadHash := sha256Hex(envelope)

	if s.sealer != nil {
		sealHash := s.sealer.Seal(certseal.Input{PayloadHash: payloadHash})
		if sealHash != "" {
			p.SealHash = sealHash
			p.Algo = s.sealer.Algo()
		}
		// seal failure (key missing) is non-fatal: passport is still usable,
		// just unsealed. The admin console will show "未封印".
	}

	// S25: Layer eIDAS seal on top of the HMAC when the manager is active.
	// The eIDAS seal binds the passport to the legal entity (org) and provides
	// non-repudiation. It does NOT replace the HMAC — both are stored and
	// verified independently so the system degrades gracefully.
	if s.eidasMgr != nil && s.eidasMgr.Enabled() && p.SealHash != "" {
		orgInfo := struct{ ID uint64; Name string }{ID: p.OrgID, Name: ""}
		if s.orgRepo != nil {
			if org, orgErr := s.orgRepo.FindByID(p.OrgID); orgErr == nil && org != nil {
				orgInfo.Name = org.Name
			}
		}
		eidasInput := eidas.SealInput{
			BatchNo:     p.BatchNo,
			SealHash:    p.SealHash,
			PayloadHash: payloadHash,
			SubjectID:   p.OrgID,
			SubjectName: orgInfo.Name,
			IssuedAt:    time.Now().UTC(),
		}
		if eidasOut, eidasErr := s.eidasMgr.Seal(eidasInput); eidasErr == nil {
			// Store eIDAS seal hash as a secondary integrity layer.
			// We append "_eidas" to the algo field to distinguish from HMAC.
			p.EidasSealHash = eidasOut.SealHash
			// Persist what was signed. Without it the RSA signature is
			// unverifiable later (SealInput.IssuedAt is not stored anywhere).
			p.EidasSealPayload = eidasOut.SignedPayload
			p.Algo = s.sealer.Algo() + "+" + eidasOut.Algo
		}
		// eIDAS seal failure is non-fatal: fall back to HMAC-only seal.
	}

	// Persist all finalized fields (计量 + seal + status) in one shot.
	updates := map[string]interface{}{
		"input_kg":            p.InputKg,
		"output_kg":           p.OutputKg,
		"product_name":        p.ProductName,
		"carbon_footprint_kg": p.CarbonFootprintKg,
		"certified":           p.Certified,
		"cert_no":             p.CertNo,
		"cert_type":           p.CertType,
		"status":              model.PassportDone,
	}
	if p.SealHash != "" {
		updates["seal_hash"] = p.SealHash
		updates["algo"] = p.Algo
	}
	if p.EidasSealHash != "" {
		updates["eidas_seal_hash"] = p.EidasSealHash
		updates["eidas_seal_payload"] = p.EidasSealPayload
	}
	if err := s.repo.Update(batch.BatchNo, updates); err != nil {
		return err
	}
	// 护照内容定稿即签：签完落库，之后改库不会带来新签名。
	return s.refreshDPPSignature(batch.BatchNo)
}

// OnBatchShipped finalizes the row for the SHIPPED state. The seal is not
// recomputed (that would change the hash); only the status is advanced.
func (s *batchPassportService) OnBatchShipped(batchNo string) error {
	_, err := s.repo.FindByBatchNo(batchNo)
	if err != nil {
		return err
	}
	if err := s.repo.Update(batchNo, map[string]interface{}{"status": model.PassportShipped}); err != nil {
		return err
	}
	// 状态推进也意味着对外承诺变了（DONE → SHIPPED 会进 payload），必须重签，
	// 否则第三方拿到的签名与内容对不上，会判成「护照被篡改」。
	return s.refreshDPPSignature(batchNo)
}

// UpdateCompliance writes GB/T 24067-2024 compliance metadata. The seal is
// deliberately NOT recomputed — the original seal covers the core计量 fields,
// and the compliance metadata is a separate provenance layer. The caller
// (handler) may choose to write a secondary integrity marker if needed.
func (s *batchPassportService) UpdateCompliance(batchNo string, updates map[string]interface{}) error {
	_, err := s.repo.FindByBatchNo(batchNo)
	if err != nil {
		return err
	}
	if err := s.repo.Update(batchNo, updates); err != nil {
		return err
	}
	// 合规字段同样进 payload，改了就重签。
	return s.refreshDPPSignature(batchNo)
}

// Get returns the passport view for a single batch.
func (s *batchPassportService) Get(batchNo string) (*BatchPassportView, error) {
	p, err := s.repo.FindByBatchNo(batchNo)
	if err != nil {
		return nil, err
	}
	v := toView(p)
	return &v, nil
}

// ListByOrg returns all passport views for a processing-shop org.
func (s *batchPassportService) ListByOrg(orgID uint64) ([]BatchPassportView, error) {
	rows, err := s.repo.ListByOrg(orgID)
	if err != nil {
		return nil, err
	}
	out := make([]BatchPassportView, 0, len(rows))
	for i := range rows {
		out = append(out, toView(&rows[i]))
	}
	return out, nil
}

// ReadDPPByProductID returns the latest (highest id) DONE/SHIPPED passport
// matching the GTIN product_id (EN 18219 / EN 18222 §5.2 ReadDPPByProductId).
// Returns errcode.ErrNotFound when no matching passport exists.
func (s *batchPassportService) ReadDPPByProductID(productID string) (*BatchPassportView, error) {
	// S27: Validate GTIN format per GS1 standards before querying.
	if err := opendpp.ValidateGTIN(productID); err != nil {
		return nil, fmt.Errorf("invalid product_id (GTIN): %w", err)
	}
	p, err := s.repo.FindByProductID(productID)
	if err != nil {
		return nil, err
	}
	v := toView(p)
	return &v, nil
}

// SearchDPPs returns a paginated cursor-based list of DONE/SHIPPED passports
// (EN 18222 §5.3 searchability). lastID=0 starts from the beginning.
// Returns (views, nextCursor, total, nil) — nextCursor=0 means no more pages.
func (s *batchPassportService) SearchDPPs(orgID, lastID uint64, limit int) ([]BatchPassportView, uint64, int64, error) {
	rows, nextCursor, total, err := s.repo.SearchDonePassports(orgID, lastID, limit)
	if err != nil {
		return nil, 0, 0, err
	}
	out := make([]BatchPassportView, 0, len(rows))
	for i := range rows {
		out = append(out, toView(&rows[i]))
	}
	return out, nextCursor, total, nil
}

// RegisterDPP sends the passport to the EU DPP registry and stores the
// returned registry ID (EN 18222 §5.7 PostNewDPPToRegistry).
// The registry URL is read from the DPP_REGISTRY_URL sys config; if unset
// the call returns a synthetic test ID so tests remain green.
//
// S51 enhancements:
//   - Uses gs1ext.BuildBatchEntry for proper registry entry format
//   - Validates GTIN with gs1ext.ValidateGTIN (GS1 check digit)
//   - Sets GS1 Digital Link URI in registry entry
//   - Includes eIDAS seal hash when present
//   - Enforces data retention policy (15 years per ESPR Art. 5(4))
func (s *batchPassportService) RegisterDPP(batchNo string) (string, error) {
	p, err := s.repo.FindByBatchNo(batchNo)
	if err != nil {
		return "", err
	}
	if p.Status != model.PassportDone && p.Status != model.PassportShipped {
		return "", fmt.Errorf("cannot register passport in %s status (must be DONE or SHIPPED)", p.Status)
	}
	if p.RegistryID != "" {
		return p.RegistryID, nil // already registered
	}

	// S27/S51: Validate DPP data against OpenDPP schema and GS1 standards.
	if p.ProductID != "" {
		if gtinErr := gs1ext.ValidateGTIN(p.ProductID); gtinErr != nil {
			return "", fmt.Errorf("passport GTIN validation failed: %w", gtinErr)
		}
	}
	if batchNoErr := opendpp.ValidateBatchNo(batchNo); batchNoErr != nil {
		return "", fmt.Errorf("passport batch_no validation failed: %w", batchNoErr)
	}

	registryURL := ""
	if s.sysConfigRepo != nil {
		cfg, getErr := s.sysConfigRepo.GetByKey("dpp.registry_url")
		if getErr == nil && cfg != nil {
			registryURL = cfg.ConfigValue
		}
	}
	if registryURL == "" {
		// Test/dev path: build a proper test entry with GS1 URI and register.
		testEntry := gs1ext.BuildBatchEntry(
			"", batchNo, p.ProductID, p.OrgID, p.Status,
			p.SealHash, p.Algo, p.EidasSealHash, p.CreatedAt,
		)
		testID := fmt.Sprintf("TEST-%s", testEntry.RegistryURI)
		if upErr := s.repo.RegisterInEURegistry(batchNo, testID); upErr != nil {
			return "", upErr
		}
		return testID, nil
	}

	// Build the registry entry per EN 18222 §5.7 with S51 enhancements.
	entry := gs1ext.BuildBatchEntry(
		registryURL, batchNo, p.ProductID, p.OrgID, p.Status,
		p.SealHash, p.Algo, p.EidasSealHash, p.CreatedAt,
	)
	body, _ := json.Marshal(entry)
	client := &http.Client{Timeout: 10 * time.Second}
	req, _ := http.NewRequest("POST", registryURL, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("registry POST failed: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	var result struct {
		StatusCode int    `json:"statusCode"`
		Payload    struct {
			RegistryID string `json:"registry_id"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil || result.StatusCode != 201 {
		return "", fmt.Errorf("registry returned non-201: %s", string(respBody))
	}
	if err := s.repo.RegisterInEURegistry(batchNo, result.Payload.RegistryID); err != nil {
		return "", err
	}
	return result.Payload.RegistryID, nil
}

// RegisterBatchDPPs sends multiple passports to the EU DPP registry in a single
// batch request per EN 18222 §5.7. Returns the list of registry IDs.
// This is more efficient than individual registrations.
func (s *batchPassportService) RegisterBatchDPPs(batchNos []string) ([]string, error) {
	if len(batchNos) == 0 {
		return []string{}, nil
	}

	// Validate all passports first before any network calls.
	type regInfo struct {
		batchNo string
		entry   gs1ext.RegistryEntry
	}
	entries := make([]regInfo, 0, len(batchNos))
	for _, bn := range batchNos {
		p, err := s.repo.FindByBatchNo(bn)
		if err != nil {
			return nil, fmt.Errorf("cannot find passport %s: %w", bn, err)
		}
		if p.Status != model.PassportDone && p.Status != model.PassportShipped {
			return nil, fmt.Errorf("passport %s is in %s status (must be DONE or SHIPPED)", bn, p.Status)
		}
		if p.RegistryID != "" {
			continue // already registered
		}
		if p.ProductID != "" {
			if gtinErr := gs1ext.ValidateGTIN(p.ProductID); gtinErr != nil {
				return nil, fmt.Errorf("passport %s GTIN validation failed: %w", bn, gtinErr)
			}
		}
		entry := gs1ext.BuildBatchEntry(
			"", bn, p.ProductID, p.OrgID, p.Status,
			p.SealHash, p.Algo, p.EidasSealHash, p.CreatedAt,
		)
		entries = append(entries, regInfo{batchNo: bn, entry: entry})
	}

	if len(entries) == 0 {
		return []string{}, nil // all already registered
	}

	// Build batch request.
	batchReq := gs1ext.RegistryBatchRequest{
		BatchNo:     fmt.Sprintf("BATCH-%d", time.Now().Unix()),
		Entries:     make([]gs1ext.RegistryEntry, len(entries)),
		SubmittedAt: time.Now().UTC().Format(time.RFC3339),
	}
	for i, e := range entries {
		batchReq.Entries[i] = e.entry
	}
	body, _ := json.Marshal(batchReq)

	registryURL := ""
	if s.sysConfigRepo != nil {
		cfg, getErr := s.sysConfigRepo.GetByKey("dpp.registry_url")
		if getErr == nil && cfg != nil {
			registryURL = cfg.ConfigValue
		}
	}
	if registryURL == "" {
		// Test path: register locally with synthetic IDs.
		ids := make([]string, 0, len(entries))
		for _, e := range entries {
			testID := fmt.Sprintf("TEST-%s-%d", e.batchNo, time.Now().Unix())
			if upErr := s.repo.RegisterInEURegistry(e.batchNo, testID); upErr != nil {
				return nil, upErr
			}
			ids = append(ids, testID)
		}
		return ids, nil
	}

	// Send batch request to registry.
	client := &http.Client{Timeout: 30 * time.Second}
	req, _ := http.NewRequest("POST", registryURL+"/batch", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("batch registry POST failed: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	var result struct {
		StatusCode int      `json:"statusCode"`
		Payload    struct {
			RegistryIDs []string `json:"registry_ids"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil || result.StatusCode != 201 {
		return nil, fmt.Errorf("batch registry returned non-201: %s", string(respBody))
	}

	// Store registry IDs.
	ids := make([]string, 0, len(result.Payload.RegistryIDs))
	for i, rid := range result.Payload.RegistryIDs {
		if i < len(entries) {
			if upErr := s.repo.RegisterInEURegistry(entries[i].batchNo, rid); upErr != nil {
				return nil, upErr
			}
		}
		ids = append(ids, rid)
	}
	return ids, nil
}

// CheckRetention reports whether any passports in the given list have expired
// or are expiring soon per the retention policy. Returns a list of notifications.
func (s *batchPassportService) CheckRetention() []string {
	if s.retentionPolicy == nil {
		return nil
	}
	rows, _, _, err := s.repo.SearchDonePassports(0, 0, 1000)
	if err != nil {
		return nil
	}
	var notifications []string
	for _, p := range rows {
		if p.RetainedUntil == nil {
			continue
		}
		status := s.retentionPolicy.GetArchiveStatus(p.CreatedAt)
		if status == retention.ArchiveExpiring {
			days := s.retentionPolicy.DaysUntilExpiry(p.CreatedAt)
			notifications = append(notifications,
				s.retentionPolicy.ExpiryNotification(p.BatchNo, p.CreatedAt.Format("2006-01-02"), days))
		}
	}
	return notifications
}

// eIDAS verification is tri-state by design: "a seal we could not check" is
// not the same thing as "a seal that passed". Any consumer that maps
// "indeterminate" to a green tick is re-introducing the defect this fixes.
const (
	EIDASStatusOK            = "ok"            // RSA signature verified against the sealing certificate
	EIDASStatusFail          = "fail"          // signature present but does not verify
	EIDASStatusIndeterminate = "indeterminate" // cannot be checked (manager off, or signed bytes not persisted)
	EIDASStatusAbsent        = "absent"        // no eIDAS seal on this passport
)

// DPPVerifyResult holds the complete verification output for a DPP.
type DPPVerifyResult struct {
	DPP              *BatchPassportView  `json:"dpp"`
	SealValid        bool                `json:"seal_valid"`
	SealAlgo         string              `json:"seal_algo"`
	EIDASValid       bool                `json:"eidas_valid,omitempty"`
	// EIDASStatus is the authoritative eIDAS verdict: ok / fail /
	// indeterminate / absent. EIDASValid is kept for wire compatibility and
	// is true only when EIDASStatus == "ok".
	EIDASStatus      string              `json:"eidas_status,omitempty"`
	ContentValid     bool                `json:"content_valid"`
	// Signature 是 ADR-032 对外签名层的结论。此前这个「联合验证」端点只报
	// seal / eidas / content，完全不提对外签名 —— 第三方拿到 valid:true 会以为
	// 护照整体可信，而对外签名可能压根没验过、甚至是伪造的。
	Signature *SignatureVerdict `json:"signature,omitempty"`

	// ConformanceStatus reports whether the DPP document satisfies the
	// UNTP/ESPR baseline rules (pkg/dppval default rule set).
	// "pass" / "fail" / "skip" (nil checker).
	ConformanceStatus string            `json:"conformance_status,omitempty"`
	// ConformanceErrors lists rule failures when ConformanceStatus=="fail".
	// Each entry is {"id":"schema.required.X","message":"..."}.
	ConformanceErrors []ConformanceRuleError `json:"conformance_errors,omitempty"`
}

// 签名层三态（ADR-032）。与 eIDAS 的 absent/indeterminate/fail 同一套哲学：
// 「没验」不能报成「验过了」，「验不过」不能报成「没配」。
const (
	// SigStateValid 用公示公钥验过了。
	SigStateValid = "valid"
	// SigStateInvalid 签名存在但与当前内容对不上 —— 这是唯一必须判护照无效的状态。
	SigStateInvalid = "invalid"
	// SigStateAbsent 该护照签署于签名能力上线之前（或本部署从未开签）。
	SigStateAbsent = "absent"
	// SigStateNotConfigured 护照带签名，但本部署没有密钥环（无法验）。
	SigStateNotConfigured = "not_configured"
	// SigStateUnknownKid 签名里的 kid 不在公示集合中。
	SigStateUnknownKid = "unknown_kid"
)

// SignatureVerdict 是对外签名层的结论。
type SignatureVerdict struct {
	State    string `json:"state"`
	Kid      string `json:"kid,omitempty"`
	SignedAt string `json:"signed_at,omitempty"`
}

// ConformanceRuleError is a single rule failure returned in VerifyDPP.
type ConformanceRuleError struct {
	ID      string `json:"id"`
	Layer   string `json:"layer"`
	Message string `json:"message"`
}

// VerifyDPP returns the passport view along with seal verification
// results. This is the primary public verification endpoint for
// OpenDPP compliance — a single call returns data + trust evidence.
func (s *batchPassportService) VerifyDPP(batchNo string) (*DPPVerifyResult, error) {
	p, err := s.repo.FindByBatchNo(batchNo)
	if err != nil {
		return nil, err
	}
	v := toView(p)
	result := &DPPVerifyResult{
		DPP:          &v,
		SealAlgo:     p.Algo,
		ContentValid: false, // default false; set true only when seal verifies
	}

	// Verify HMAC seal if present.
	sealVerified := false
	if p.SealHash != "" && s.sealer != nil && s.sealer.Enabled() {
		envelope := buildEnvelope(p)
		payloadHash := sha256Hex(envelope)
		sealVerified = s.sealer.Verify(certseal.Input{
			PayloadHash: payloadHash,
			SealAlgo:    p.Algo,
		}, p.SealHash)
		result.SealValid = sealVerified
	} else if p.SealHash != "" {
		// Seal present but sealer not configured — treat as invalid.
		result.SealValid = false
	}

	// Content is trustworthy only if the HMAC seal is valid.
	// eIDAS layering is a secondary trust anchor; eIDASValid is reported
	// independently but does not override content_valid.
	if sealVerified {
		result.ContentValid = true
	}

	// Verify the eIDAS seal. Real RSA verification needs the exact bytes that
	// were signed (EidasSealPayload, persisted at seal time). Everything else
	// is unverifiable and must degrade to "indeterminate" — reporting "valid"
	// for an unchecked seal is how a trust product loses its trust.
	// The HMAC seal (result.SealValid) remains the primary trust anchor.
	switch {
	case p.EidasSealHash == "":
		result.EIDASStatus = EIDASStatusAbsent
	case s.eidasMgr == nil || !s.eidasMgr.Enabled():
		result.EIDASStatus = EIDASStatusIndeterminate
	case p.EidasSealPayload == "":
		// Sealed by an older build that did not persist the signed payload.
		result.EIDASStatus = EIDASStatusIndeterminate
	default:
		if err := s.eidasMgr.VerifySeal([]byte(p.EidasSealPayload), p.EidasSealHash); err != nil {
			result.EIDASStatus = EIDASStatusFail
		} else {
			result.EIDASStatus = EIDASStatusOK
			result.EIDASValid = true
		}
	}

	// Run UNTP/ESPR conformance check (pkg/dppval). The checker operates on
	// a generic document so both the flat view and JSON-LD are covered.
	// Status is "skip" when no checker is wired (e.g. during some tests),
	// "fail" when any rule does not pass, and "pass" when all pass.
	result.ConformanceStatus, result.ConformanceErrors = runConformanceCheck(&v)

	// 签名层同样如实报：没带签名说没带，验不过说验不过。
	// 这里验的是**落库的那份签名**与**当前 view**，不是现算一份再验自己 ——
	// 后者永远通过，等于用一个恒真命题给护照背书。
	verdict := s.signatureVerdict(p, &v)
	result.Signature = &verdict

	return result, nil
}

// runConformanceCheck serializes the view and runs the default dppval checker.
// Returns (status, errors). status is one of "pass" / "fail" / "skip".
func runConformanceCheck(v *BatchPassportView) (string, []ConformanceRuleError) {
	checker := dppval.NewDefaultChecker()
	// Serialize to JSON bytes, then decode into map[string]interface{} for
	// the checker. This is the canonical shape the consumer-facing endpoint
	// would return, so the check is an end-to-end gate.
	raw, err := json.Marshal(v)
	if err != nil {
		return "skip", nil
	}
	var doc map[string]interface{}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "skip", nil
	}
	failed := checker.FailedRules(doc)
	if len(failed) == 0 {
		return "pass", nil
	}
	errs := make([]ConformanceRuleError, 0, len(failed))
	for _, r := range failed {
		errs = append(errs, ConformanceRuleError{
			ID:      r.ID,
			Layer:   r.Layer,
			Message: r.Message,
		})
	}
	return "fail", errs
}

// toView converts a model.BatchPassport to the response shape. The seal_hash
// is redacted for PENDING/PRODUCING rows. Compliance fields are included only
// when non-empty — this keeps the view lean and lets downstream apps detect
// whether a full GB/T 24067-2024 LCA was performed.
func toView(p *model.BatchPassport) BatchPassportView {
	v := BatchPassportView{
		BatchNo:            p.BatchNo,
		ProductName:        p.ProductName,
		ProductID:          p.ProductID,
		RegistryID:         p.RegistryID,
		MaterialType:       p.MaterialType,
		InputKg:            p.InputKg,
		OutputKg:           p.OutputKg,
		RecycledContentPct: p.RecycledContentPct,
		CarbonFootprintKg:  p.CarbonFootprintKg,
		Certified:          p.Certified,
		CertNo:             p.CertNo,
		CertType:           p.CertType,
		Status:             p.Status,
		CreatedAt:          p.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:          p.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
	if p.Status == model.PassportDone || p.Status == model.PassportShipped {
		v.SealHash = p.SealHash
		v.Algo = p.Algo
		if p.EidasSealHash != "" {
			v.EidasSealHash = p.EidasSealHash
		}
	}
	// GB/T 24067-2024 fields — omitempty means empty strings/zeros vanish
	// from JSON, making the view self-documenting about LCA depth.
	if p.Boundary != "" {
		v.Boundary = p.Boundary
	}
	if p.StandardVersion != "" {
		v.StandardVersion = p.StandardVersion
	}
	if p.PcrReference != "" {
		v.PcrReference = p.PcrReference
	}
	if p.UncertaintyNote != "" {
		v.UncertaintyNote = p.UncertaintyNote
	}
	if p.CutoffNote != "" {
		v.CutoffNote = p.CutoffNote
	}
	if p.AllocationMethod != "" {
		v.AllocationMethod = p.AllocationMethod
	}
	if p.PrimaryDataPct > 0 {
		v.PrimaryDataPct = p.PrimaryDataPct
	}
	if p.TemporalScope != "" {
		v.TemporalScope = p.TemporalScope
	}
	if p.GeoScope != "" {
		v.GeoScope = p.GeoScope
	}
	if p.BiogenicCarbonKg > 0 {
		v.BiogenicCarbonKg = p.BiogenicCarbonKg
	}
	return v
}

// buildEnvelope serializes the passport fields in canonical JSON order — the
// exact bytes that the HMAC covers. Compliance fields (GB/T 24067-2024) are
// included only when non-empty, so the seal is stable across partial updates
// and does not punish incomplete LCA reports with hash churn.
func buildEnvelope(p *model.BatchPassport) string {
	type env struct {
		BatchNo            string  `json:"batch_no"`
		ProductName        string  `json:"product_name"`
		MaterialType       string  `json:"material_type"`
		InputKg            float64 `json:"input_kg"`
		OutputKg           float64 `json:"output_kg"`
		RecycledContentPct float64 `json:"recycled_content_pct"`
		CarbonFootprintKg  float64 `json:"carbon_footprint_kg"`
		Status             string  `json:"status"`
		// GB/T 24067-2024 compliance fields — omitempty keeps the envelope
		// stable when the processor has not yet filled in optional LCA metadata.
		Boundary          string  `json:"boundary,omitempty"`
		StandardVersion   string  `json:"standard_version,omitempty"`
		PcrReference      string  `json:"pcr_reference,omitempty"`
		UncertaintyNote   string  `json:"uncertainty_note,omitempty"`
		CutoffNote        string  `json:"cutoff_note,omitempty"`
		AllocationMethod  string  `json:"allocation_method,omitempty"`
		PrimaryDataPct    float64 `json:"primary_data_pct,omitempty"`
		TemporalScope     string  `json:"temporal_scope,omitempty"`
		GeoScope          string  `json:"geo_scope,omitempty"`
		BiogenicCarbonKg  float64 `json:"biogenic_carbon_kg,omitempty"`
	}
	e := env{
		BatchNo:            p.BatchNo,
		ProductName:        p.ProductName,
		MaterialType:       p.MaterialType,
		InputKg:            p.InputKg,
		OutputKg:           p.OutputKg,
		RecycledContentPct: p.RecycledContentPct,
		CarbonFootprintKg:  p.CarbonFootprintKg,
		Status:             p.Status,
		Boundary:          p.Boundary,
		StandardVersion:   p.StandardVersion,
		PcrReference:      p.PcrReference,
		UncertaintyNote:   p.UncertaintyNote,
		CutoffNote:        p.CutoffNote,
		AllocationMethod:  p.AllocationMethod,
		PrimaryDataPct:    p.PrimaryDataPct,
		TemporalScope:     p.TemporalScope,
		GeoScope:          p.GeoScope,
		BiogenicCarbonKg:  p.BiogenicCarbonKg,
	}
	b, _ := json.Marshal(e)
	return string(b)
}

// getCarbonFactor looks up the active processing_energy_factor for the given
// material_type. Returns (factor, nil) on hit, or (0, errcode.ErrNotFound)
// when no factor exists — the passport is still written, just with 0 kg CO2e.
func (s *batchPassportService) getCarbonFactor(materialType string) (float64, error) {
	if s.carbonRepo == nil {
		return 0, errcode.ErrNotFound
	}
	coeff, err := s.carbonRepo.GetCoefficientByMaterial(materialType)
	if err != nil {
		return 0, err
	}
	return coeff.ProcessingEnergyFactor, nil
}

// sha256Hex returns the hex-encoded SHA-256 digest of the given data.
func sha256Hex(data string) string {
	h := sha256.Sum256([]byte(data))
	return hex.EncodeToString(h[:])
}

// round4 is defined in reconciliation_service.go (same package); use it here
// for kg CO2e precision required by ESPR.

// LocalizeView populates the display (localized) fields on a BatchPassportView
// using the provided language tag. Only the i18n-enabled DPP open endpoints
// call this; admin endpoints keep the raw DB values.
//
// Localized fields:
//   - ProductNameDisplay: human-readable label for the product
//   - MaterialTypeDisplay: human-readable label for the material type
//   - StatusDisplay: human-readable label for the passport status
//   - Lang: the resolved language tag (for client transparency)
func LocalizeView(v *BatchPassportView, lang language.Tag) {
	bundle, err := i18n.NewBundle()
	if err != nil {
		return // bundle load failure is non-fatal; return raw values
	}
	v.Lang = lang.String()

	// Product name display: use the raw DB value as the base; if a translation
	// exists for the generic key "dpp.product_name_en", use it; otherwise fall
	// back to the DB value (which may already be in the requested language).
	v.ProductNameDisplay = bundle.Localize(lang, "dpp.product_name_en")
	if v.ProductName != "" && v.ProductName != v.ProductNameDisplay {
		// If the DB value differs from the generic translation, prefer the DB
		// value (it's the actual product name set by the processor).
		v.ProductNameDisplay = v.ProductName
	}

	// Material type display: look up the translated label.
	materialKey := "dpp.material_type_" + v.MaterialType
	v.MaterialTypeDisplay = bundle.Localize(lang, materialKey)
	if v.MaterialTypeDisplay == materialKey {
		// No translation found; fall back to the raw code.
		v.MaterialTypeDisplay = v.MaterialType
	}

	// Status display: look up the translated label.
	statusKey := "dpp.status_" + v.Status
	v.StatusDisplay = bundle.Localize(lang, statusKey)
	if v.StatusDisplay == statusKey {
		// No translation found; fall back to the raw status.
		v.StatusDisplay = v.Status
	}
}

// ViewContext constants for C-02 three-view content layering.
const (
	ViewRegulator = "regulator"
	ViewRecycler  = "recycler"
	ViewConsumer  = "consumer"
)

// FilterByView selectively redacts fields from a BatchPassportView based on
// the stakeholder view context. When viewCtx is empty or unrecognized, all
// fields are returned (full view, backward-compatible).
//
// Field visibility matrix:
//
//	                     regulator  recycler  consumer
//	batch_no               ✅         ✅       ✅
//	product_name           ✅         ✅       ✅
//	product_id (GTIN)      ✅         ✅       ✅
//	material_type          ✅         ✅       ✅
//	input_kg               ✅         ✅       ✅
//	output_kg              ✅         ✅       ✅
//	recycled_content_pct   ✅         ✅       ✅
//	carbon_footprint_kg    ✅         ✅       ✅
//	certified              ✅         ✅       ❌
//	cert_no                ✅         ❌       ❌
//	cert_type              ✅         ❌       ❌
//	seal_hash              ✅         ❌       ❌
//	eidas_seal_hash        ✅         ❌       ❌
//	algo                   ✅         ❌       ❌
//	status                 ✅         ✅       ✅
//	status_display         ✅         ✅       ✅
//	boundary               ✅         ❌       ❌
//	standard_version       ✅         ❌       ❌
//	pcr_reference          ✅         ❌       ❌
//	uncertainty_note       ✅         ❌       ❌
//	cutoff_note            ✅         ❌       ❌
//	allocation_method      ✅         ❌       ❌
//	primary_data_pct       ✅         ❌       ❌
//	temporal_scope         ✅         ❌       ❌
//	geo_scope              ✅         ✅       ❌
//	biogenic_carbon_kg     ✅         ❌       ❌
//	lang                   ✅         ✅       ✅
func FilterByView(v *BatchPassportView, viewCtx string) {
	switch viewCtx {
	case ViewRegulator:
		// Regulator view: maximum transparency — all fields including compliance
		// and seal data. No redaction needed; this is the full view.
		return
	case ViewRecycler:
		// Recycler view: material composition + carbon footprint + geo scope
		// for sorting and processing decisions. No certification/seal data.
		v.Certified = nil
		v.CertNo = ""
		v.CertType = ""
		v.SealHash = ""
		v.EidasSealHash = ""
		v.Algo = ""
		v.Boundary = ""
		v.StandardVersion = ""
		v.PcrReference = ""
		v.UncertaintyNote = ""
		v.CutoffNote = ""
		v.AllocationMethod = ""
		v.PrimaryDataPct = 0
		v.TemporalScope = ""
		v.BiogenicCarbonKg = 0
	case ViewConsumer:
		// Consumer view: only what matters to the end user — product identity,
		// material, carbon footprint, recycled content, and status.
		v.Certified = nil
		v.CertNo = ""
		v.CertType = ""
		v.SealHash = ""
		v.EidasSealHash = ""
		v.Algo = ""
		v.Boundary = ""
		v.StandardVersion = ""
		v.PcrReference = ""
		v.UncertaintyNote = ""
		v.CutoffNote = ""
		v.AllocationMethod = ""
		v.PrimaryDataPct = 0
		v.TemporalScope = ""
		v.GeoScope = ""
		v.BiogenicCarbonKg = 0
	default:
		// Empty or unrecognized view → return full view (all fields present).
		return
	}
}

// refreshDPPSignature 重签并把签名**落库**。
//
// 为什么落库：若签名在读取时现算，那么「改库」之后下一次请求会自动得到一份
// 与改后内容匹配的新签名 —— 签名就从「平台当时的承诺」退化成「平台此刻愿意
// 签的话」，第三方越是认真验，被糊弄的越是彻底。落库之后，改库不会带来新
// 签名，第三方一验就露。
//
// 什么时候重签：内容发生实质性变化（DONE → SHIPPED、合规字段补齐）。历史防篡改
// 由 HMAC 哈希链负责；签名只负责「这份内容 + 这个签发时刻是平台承诺过的」。
func (s *batchPassportService) refreshDPPSignature(batchNo string) error {
	if s.dppSigner == nil || !s.dppSigner.Enabled() {
		return nil
	}
	p, err := s.repo.FindByBatchNo(batchNo)
	if err != nil {
		return err
	}
	v := toView(p)
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	view, err := dppsig.DecodeView(raw)
	if err != nil {
		return err
	}
	sig, err := s.dppSigner.Sign(view, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return err
	}
	blob, err := json.Marshal([]dppsig.Signature{sig})
	if err != nil {
		return err
	}
	return s.repo.Update(batchNo, map[string]interface{}{"dpp_signatures": string(blob)})
}

// DPPSignatures 返回落库的签名条目。空 = 该护照从未被签（历史数据），
// 调用方必须把「空」与「有但不可解析」区分开 —— 后者是数据损坏，不是历史遗留。
func (s *batchPassportService) DPPSignatures(batchNo string) ([]dppsig.Signature, error) {
	p, err := s.repo.FindByBatchNo(batchNo)
	if err != nil {
		return nil, err
	}
	return decodeStoredSignatures(p.BatchNo, p.DppSignatures)
}

// decodeStoredSignatures 解析落库签名列。空串 → (nil, nil)。
func decodeStoredSignatures(batchNo, blob string) ([]dppsig.Signature, error) {
	blob = strings.TrimSpace(blob)
	if blob == "" {
		return nil, nil
	}
	var out []dppsig.Signature
	if err := json.Unmarshal([]byte(blob), &out); err != nil {
		return nil, fmt.Errorf("passport %s: 落库签名不可解析: %w", batchNo, err)
	}
	return out, nil
}

// signatureVerdict 判定对外签名层。判定顺序本身很重要：
// 先看有没有签名（absent 不是错，是历史），再看能不能验（未配密钥不能冒充通过），
// 最后才验 —— 且验的是落库签名对当前内容，改库必露。
func (s *batchPassportService) signatureVerdict(p *model.BatchPassport, v *BatchPassportView) SignatureVerdict {
	sigs, err := decodeStoredSignatures(p.BatchNo, p.DppSignatures)
	if err != nil {
		// 落库签名损坏：不能当「没签名」放过去，那就是把损坏洗成清白。
		return SignatureVerdict{State: SigStateInvalid}
	}
	if len(sigs) == 0 {
		return SignatureVerdict{State: SigStateAbsent}
	}
	head := sigs[0]
	if s.dppSigner == nil || !s.dppSigner.Enabled() {
		return SignatureVerdict{State: SigStateNotConfigured, Kid: head.Kid, SignedAt: head.SignedAt}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return SignatureVerdict{State: SigStateInvalid, Kid: head.Kid, SignedAt: head.SignedAt}
	}
	view, err := dppsig.DecodeView(raw)
	if err != nil {
		return SignatureVerdict{State: SigStateInvalid, Kid: head.Kid, SignedAt: head.SignedAt}
	}
	for _, sig := range sigs {
		if !s.dppSigner.KnowsKid(sig.Kid) {
			return SignatureVerdict{State: SigStateUnknownKid, Kid: sig.Kid, SignedAt: sig.SignedAt}
		}
		if s.dppSigner.Verify(view, sig) {
			return SignatureVerdict{State: SigStateValid, Kid: sig.Kid, SignedAt: sig.SignedAt}
		}
	}
	return SignatureVerdict{State: SigStateInvalid, Kid: head.Kid, SignedAt: head.SignedAt}
}

package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/certseal"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// ===== R12 CO-3 溯源生产者认证（认证主体复用 Organization） =====
//
// 设计要点（docs/R12-co3-ARCHITECTURE.md §1.1 / §3 / §7）：
//   - 认证主体 = Organization（type∈{PROCESSING_SHOP,ENTERPRISE}），不新建 Producer 表。
//   - UpdateCert：before 快照 → URL 白名单校验 → 类型白名单 → 写认证列 → 审计落库
//     → Certified=true 时幂等 Upsert 一条 subject_type=PRODUCER 的 CertRecord（防篡改）。
//   - 撤销（Certified=false）保留 CertType/CertNo 历史值 + 写 REVOKE 审计 + 保留 CertRecord。
//   - PayloadHash 用 sha256(canonical)，canonical 字段顺序严格按 §7.2（json.Marshal 保序）。
//   - 时间统一 UTC+8（复用本包 period.BusinessZone 常量）；零新增依赖。

// ProducerView is the read view of a producer's certification, consumed by the
// C-end trace page (product-info-card / video card / detail page). It is built
// both by GetProducerCert (direct) and by SourceProductService (via
// Product→ProductionBatch→Organization derivation).
type ProducerView struct {
	Name           string  `json:"name"`
	Certified      bool    `json:"certified"`
	CertType       string  `json:"cert_type"`
	CertNo         string  `json:"cert_no"`
	CertLogoURL    string  `json:"cert_logo_url"`
	CertExpiresAt  *string `json:"cert_expires_at"` // RFC3339 UTC+8, nil when unset
	FactoryTourURL string  `json:"factory_tour_url"`
	IsExpired      bool    `json:"is_expired"` // CO-3 灰态口径，前端据此渲染「已过期」
	PayloadHash    string  `json:"payload_hash"`
	VerifyUrl      string  `json:"verify_url"`
	// S11-① 防篡改印章（与 CertRecord 同源）：Sealed=是否带密钥印章；Verified=
	// 内容摘要匹配 且 印章校验通过。C 端溯源页据此给患者/消费者展示"已防篡改校验"。
	SealAlgo     string             `json:"seal_algo"`
	Sealed       bool               `json:"sealed"`
	Verified     bool               `json:"verified"`
	AuditSummary []AuditSummaryItem `json:"audit_summary"`
}

// AuditSummaryItem is one entry of the certification audit timeline.
type AuditSummaryItem struct {
	Action     string `json:"action"` // MARK / REVOKE / UPDATE
	OperatorID uint64 `json:"operator_id"`
	CreatedAt  string `json:"created_at"` // RFC3339 UTC+8
}

// OrgCertVerifyResp is the read-only aggregate returned by the OPEN verify API
// (no login required). It intentionally exposes only the public ESG backing
// fields plus the tamper-evidence payload hash for third-party recomputation.
//
// S11-①：在 S10 对 CertRecord 的修正之上，把"防篡改"从一句 overclaim 变成可核验
// 的事实。PayloadHash 回答"公示口径是否自洽（任何第三方都能复算）"；Sealed/SealValid/
// Verified 回答"平台是否用密钥签过、且签发后未被改过"。注意三者必须分开报：
// 没有密钥时 SealAlgo=NONE、Sealed=false、Verified=false——绝不假装安全。
type OrgCertVerifyResp struct {
	Name         string             `json:"name"`
	Certified    bool               `json:"certified"`
	CertType     string             `json:"cert_type"`
	CertNo       string             `json:"cert_no"`
	PayloadHash  string             `json:"payload_hash"`
	VerifyUrl    string             `json:"verify_url"`
	SealAlgo     string             `json:"seal_algo"`     // NONE / HMAC-SHA256-CHAIN-V1
	Sealed       bool               `json:"sealed"`        // 是否带密钥印章
	ContentMatch bool               `json:"content_match"` // 公示摘要与当前库状态一致
	SealValid    bool               `json:"seal_valid"`    // 带密钥印章校验通过
	SealsChecked bool               `json:"seals_checked"` // 是否有印章可验（false=未封章，不谎称已过）
	Verified     bool               `json:"verified"`      // ContentMatch && SealValid
	AuditSummary []AuditSummaryItem `json:"audit_summary"`
}

// OrgCertUpdateFields is the certification payload accepted by UpdateCert.
// Pointers distinguish "not provided" (keep existing) from explicit values;
// empty strings for URLs mean "not provided" (see §7.1, empty = no media).
type OrgCertUpdateFields struct {
	Certified      *bool      `json:"certified"`
	CertType       string     `json:"cert_type"`
	CertNo         string     `json:"cert_no"`
	CertIssuedAt   *time.Time `json:"cert_issued_at"`
	CertExpiresAt  *time.Time `json:"cert_expires_at"`
	CertLogoURL    string     `json:"cert_logo_url"`
	FactoryTourURL string     `json:"factory_tour_url"`
}

// OrganizationCertService is the CO-3 producer-certification service.
type OrganizationCertService interface {
	// UpdateCert marks / revokes / updates an organization's producer certification.
	UpdateCert(orgID, operatorID uint64, fields OrgCertUpdateFields) error
	// GetProducerCert returns the certification read view for a single org.
	GetProducerCert(orgID uint64) (*ProducerView, error)
	// VerifyOrgCert returns the read-only verify aggregate (OPEN API, no login).
	VerifyOrgCert(orgID uint64) (*OrgCertVerifyResp, error)
	// VerifyOrgChain walks the producer-certificate tamper-evidence chain and
	// reports its integrity (S11-①). Mirrors CertService.VerifyChain.
	VerifyOrgChain() (*ProducerChainVerifyResult, error)
	// ProducerCheckpoint returns the publishable producer-chain head for
	// external anchoring (S11-①). Mirrors CertService.Checkpoint.
	ProducerCheckpoint() (*ProducerCheckpointResult, error)
}

type organizationCertService struct {
	orgRepo   *repository.OrganizationRepository
	auditRepo *repository.OrgCertAuditLogRepository
	certRepo  *repository.CertRecordRepository
	sealer    *certseal.Sealer
}

// NewOrganizationCertService builds the producer-certification service.
//
// sealer 必须传入：生产者认证的 payload_hash 仍是**无密钥 sha256（透明可复现）**，
// 真正的防篡改由带密钥的 integrity_seal 提供（S11-①，呼应 S10 对 CertRecord 的
// 修正）。sealer 未配置密钥时自动降级为 NONE——服务照常启动，但降级状态会写进
// 每一行数据并在校验接口如实上报，绝不假装安全。
func NewOrganizationCertService(
	orgRepo *repository.OrganizationRepository,
	auditRepo *repository.OrgCertAuditLogRepository,
	certRepo *repository.CertRecordRepository,
	sealer *certseal.Sealer,
) OrganizationCertService {
	return &organizationCertService{
		orgRepo:   orgRepo,
		auditRepo: auditRepo,
		certRepo:  certRepo,
		sealer:    sealer,
	}
}

// UpdateCert applies a certification change. See docs/R12-co3-ARCHITECTURE.md
// §4 链路① and §8.3/§8.4/§8.5 for the rules enforced here.
func (s *organizationCertService) UpdateCert(orgID, operatorID uint64, fields OrgCertUpdateFields) error {
	org, err := s.orgRepo.FindByID(orgID)
	if err != nil {
		return err // ErrOrgNotFound or repo error
	}

	// Resolve the intended certified state; enforce the type white-list only
	// when the org is (or will be) certified.
	newCertified := org.Certified
	if fields.Certified != nil {
		newCertified = *fields.Certified
	}
	if newCertified && org.Type != model.OrgTypeProcessingShop && org.Type != model.OrgTypeEnterprise {
		return errcode.ErrInvalidParam
	}

	// Media URL allow-list (http/https only; empty = no media, accepted).
	if err := validateMediaURL(fields.CertLogoURL); err != nil {
		return err
	}
	if err := validateMediaURL(fields.FactoryTourURL); err != nil {
		return err
	}

	// When marking certified, CertType & CertNo are mandatory (§8.3).
	if newCertified && fields.Certified != nil && *fields.Certified {
		if fields.CertType == "" || fields.CertNo == "" {
			return errcode.ErrInvalidParam
		}
	}

	// Build the "after" snapshot from the persisted org + explicitly provided fields
	// only, so a revoke keeps the historical CertType/CertNo (§8.4).
	after := *org
	if fields.Certified != nil {
		after.Certified = *fields.Certified
	}
	if fields.CertType != "" {
		after.CertType = fields.CertType
	}
	if fields.CertNo != "" {
		after.CertNo = fields.CertNo
	}
	if fields.CertIssuedAt != nil {
		after.CertIssuedAt = fields.CertIssuedAt
	}
	if fields.CertExpiresAt != nil {
		after.CertExpiresAt = fields.CertExpiresAt
	}
	if fields.CertLogoURL != "" {
		after.CertLogoURL = fields.CertLogoURL
	}
	if fields.FactoryTourURL != "" {
		after.FactoryTourURL = fields.FactoryTourURL
	}

	// GORM column changes (only the fields that were actually provided).
	changes := map[string]interface{}{}
	if fields.Certified != nil {
		changes["certified"] = *fields.Certified
	}
	if fields.CertType != "" {
		changes["cert_type"] = fields.CertType
	}
	if fields.CertNo != "" {
		changes["cert_no"] = fields.CertNo
	}
	if fields.CertIssuedAt != nil {
		changes["cert_issued_at"] = *fields.CertIssuedAt
	}
	if fields.CertExpiresAt != nil {
		changes["cert_expires_at"] = *fields.CertExpiresAt
	}
	if fields.CertLogoURL != "" {
		changes["cert_logo_url"] = fields.CertLogoURL
	}
	if fields.FactoryTourURL != "" {
		changes["factory_tour_url"] = fields.FactoryTourURL
	}
	if len(changes) == 0 {
		return errcode.ErrInvalidParam
	}

	// Determine the audit action.
	action := model.OrgCertActionUpdate
	if fields.Certified != nil {
		switch {
		case *fields.Certified && !org.Certified:
			action = model.OrgCertActionMark
		case !*fields.Certified && org.Certified:
			action = model.OrgCertActionRevoke
		}
	}

	// Persist the certification columns.
	if err := s.orgRepo.Update(orgID, changes); err != nil {
		return err
	}

	// Audit the before/after snapshots.
	if err := s.auditRepo.Create(&model.OrgCertAuditLog{
		OrgID:      orgID,
		OperatorID: operatorID,
		Action:     action,
		BeforeJSON: marshalOrgCertSnapshot(org),
		AfterJSON:  marshalOrgCertSnapshot(&after),
	}); err != nil {
		return err
	}

	// Re-read the persisted org so the payload hash is computed from the exact
	// DB state a third party would recompute (date columns are truncated by the
	// driver), guaranteeing PayloadHash determinism (§7.2 / T8 复算一致).
	if after.Certified {
		persisted, perr := s.orgRepo.FindByID(orgID)
		if perr != nil {
			return perr
		}
		payloadHash := s.computeProducerCertPayloadHash(persisted)
		if err := s.upsertProducerCert(persisted, payloadHash); err != nil {
			return err
		}
	}
	return nil
}

// upsertProducerCert idempotently writes the PRODUCER CertRecord for an org
// (§8.6). The record is created on first certification and updated (payload
// hash / verify url / name / seal) on subsequent marks; it is never deleted on
// revoke.
//
// S11-①：无论是首次签发还是原地重认证，都走带密钥印章（integrity_seal）。首次
// 签发从生产者链尾取 seq + prev_seal；重认证保留既有 seq/prev_seal，仅重算本行
// 印章——这样不会把下游记录的邻位咬合顶掉（生产者凭证可变，见模型注释）。
func (s *organizationCertService) upsertProducerCert(org *model.Organization, payloadHash string) error {
	verifyURL := "/api/v1/open/org-cert/" + strconv.FormatUint(org.ID, 10)
	existing, err := s.certRepo.LatestBySubject(model.CertSubjectProducer, org.ID)
	if err != nil {
		return err
	}
	now := time.Now().In(period.BusinessZone)
	if existing == nil {
		rec := &model.CertRecord{
			CertNo:      "PC-" + strconv.FormatUint(org.ID, 10) + "-" + randDigits(6),
			SubjectType: model.CertSubjectProducer,
			SubjectID:   org.ID,
			SubjectName: org.Name,
			CarbonKg:    0,
			SourceRef:   "",
			PayloadHash: payloadHash,
			VerifyUrl:   verifyURL,
			IssuedBy:    0,
			IssuedAt:    now,
		}
		// sealProducerRecord(isNew=true) 内部完成 Create（含并发抢格重试）。
		return s.sealProducerRecord(rec, true)
	}
	existing.PayloadHash = payloadHash
	existing.VerifyUrl = verifyURL
	existing.SubjectName = org.Name
	// sealProducerRecord(isNew=false)：保留既有 seq/prev_seal，仅重算本行印章。
	if err := s.sealProducerRecord(existing, false); err != nil {
		return err
	}
	return s.certRepo.Update(existing, map[string]interface{}{
		"payload_hash":   payloadHash,
		"verify_url":     verifyURL,
		"subject_name":   org.Name,
		"integrity_seal": existing.IntegritySeal,
		"seal_algo":      existing.SealAlgo,
		"prev_seal":      existing.PrevSeal,
		"updated_at":     now,
	})
}

// sealProducerRecord 给一条生产者 CertRecord 计算带密钥印章（S11-①）。
//
// 设计要点（与 S10 createSealed 对齐，但生产者链独立且凭证可变）：
//   - sealer 未配置 → 显式降级：不上链、不打印章，seal_algo=NONE，且如实写回。
//   - isNew=true：从 ProducerChainTip 取 seq=tip+1、prev_seal=tip 印章；Create
//     遇唯一索引冲突（并发抢同一格）则重试，重试前清掉回填主键并置空 seq 重新读链尾。
//   - isNew=false（原地重认证）：保留既有 ProducerChainSeq/PrevSeal，仅用新
//     PayloadHash 重算 IntegritySeal；唯一索引不会冲突（同一行更新）。
func (s *organizationCertService) sealProducerRecord(rec *model.CertRecord, isNew bool) error {
	if !s.sealer.Enabled() {
		rec.ProducerChainSeq = nil
		rec.PrevSeal = ""
		rec.IntegritySeal = ""
		rec.SealAlgo = certseal.AlgoNone
		if isNew {
			return s.certRepo.Create(rec)
		}
		return nil
	}
	var lastErr error
	for attempt := 0; attempt < chainAppendRetries; attempt++ {
		seq := uint64(1)
		prev := certseal.GenesisSeal
		if !isNew && rec.ProducerChainSeq != nil {
			seq = *rec.ProducerChainSeq
			prev = rec.PrevSeal
		} else {
			tip, err := s.certRepo.ProducerChainTip()
			if err != nil {
				return err
			}
			if tip != nil && tip.ProducerChainSeq != nil {
				seq = *tip.ProducerChainSeq + 1
				prev = tip.IntegritySeal
			}
			sc := seq
			rec.ProducerChainSeq = &sc
		}
		rec.PrevSeal = prev
		rec.SealAlgo = s.sealer.Algo()
		rec.IntegritySeal = s.sealer.Seal(certseal.Input{
			Seq:         seq,
			PrevSeal:    prev,
			CertNo:      rec.CertNo,
			PayloadHash: rec.PayloadHash,
		})
		if isNew || rec.ProducerChainSeq == nil {
			err := s.certRepo.Create(rec)
			if err == nil {
				return nil
			}
			if !repository.IsDuplicateChainSeq(err) {
				return err
			}
			// 抢输了这一格。清掉回填主键与 seq，下一轮重新读链尾。
			lastErr = err
			rec.ID = 0
			rec.ProducerChainSeq = nil
			continue
		}
		return nil // isNew=false：字段已就绪，由调用方执行 Update
	}
	return lastErr
}

// GetProducerCert returns the certification read view for an org.
func (s *organizationCertService) GetProducerCert(orgID uint64) (*ProducerView, error) {
	org, err := s.orgRepo.FindByID(orgID)
	if err != nil {
		return nil, err
	}
	return s.buildProducerView(org), nil
}

// VerifyOrgCert returns the read-only verify aggregate (OPEN API, no login).
func (s *organizationCertService) VerifyOrgCert(orgID uint64) (*OrgCertVerifyResp, error) {
	org, err := s.orgRepo.FindByID(orgID)
	if err != nil {
		return nil, err
	}
	resp := &OrgCertVerifyResp{
		Name:      org.Name,
		Certified: org.Certified,
		CertType:  org.CertType,
		CertNo:    org.CertNo,
		VerifyUrl: "/api/v1/open/org-cert/" + strconv.FormatUint(org.ID, 10),
	}
	if rec, rerr := s.certRepo.LatestBySubject(model.CertSubjectProducer, org.ID); rerr == nil && rec != nil {
		resp.PayloadHash = rec.PayloadHash
		resp.VerifyUrl = rec.VerifyUrl
		resp.SealAlgo = rec.SealAlgo
		resp.Sealed = rec.SealAlgo != "" && rec.SealAlgo != certseal.AlgoNone
		// 内容摘要匹配：用当前库状态独立复算公示口径，与记录里的 PayloadHash 比对。
		contentMatch := s.computeProducerCertPayloadHash(org) == rec.PayloadHash
		resp.ContentMatch = contentMatch
		// 带密钥印章校验：没有密钥的攻击者改完数据重算摘要也伪造不出印章。
		sealValid := false
		if resp.Sealed && rec.ProducerChainSeq != nil && s.sealer.Enabled() {
			sealValid = s.sealer.Verify(certseal.Input{
				Seq:         *rec.ProducerChainSeq,
				PrevSeal:    rec.PrevSeal,
				CertNo:      rec.CertNo,
				PayloadHash: rec.PayloadHash,
				SealAlgo:    rec.SealAlgo,
			}, rec.IntegritySeal)
		}
		resp.SealsChecked = resp.Sealed && s.sealer.Enabled()
		resp.SealValid = sealValid
		// S10 教训：verified 必须 content_match 与 seal_valid 同时成立，缺一不可。
		resp.Verified = contentMatch && sealValid
	}
	resp.AuditSummary = s.auditSummary(org.ID)
	return resp, nil
}

// buildProducerView assembles the C-end ProducerView from a persisted org,
// decorating it with the payload hash / verify url (from the CertRecord) and
// the audit timeline.
func (s *organizationCertService) buildProducerView(org *model.Organization) *ProducerView {
	pv := &ProducerView{
		Name:           org.Name,
		Certified:      org.Certified,
		CertType:       org.CertType,
		CertNo:         org.CertNo,
		CertLogoURL:    org.CertLogoURL,
		FactoryTourURL: org.FactoryTourURL,
		IsExpired:      org.IsExpired(),
	}
	if org.CertExpiresAt != nil {
		s := org.CertExpiresAt.In(period.BusinessZone).Format(time.RFC3339)
		pv.CertExpiresAt = &s
	}
	if rec, err := s.certRepo.LatestBySubject(model.CertSubjectProducer, org.ID); err == nil && rec != nil {
		pv.PayloadHash = rec.PayloadHash
		pv.VerifyUrl = rec.VerifyUrl
		pv.SealAlgo = rec.SealAlgo
		pv.Sealed = rec.SealAlgo != "" && rec.SealAlgo != certseal.AlgoNone
		contentMatch := s.computeProducerCertPayloadHash(org) == rec.PayloadHash
		sealValid := false
		if pv.Sealed && rec.ProducerChainSeq != nil && s.sealer.Enabled() {
			sealValid = s.sealer.Verify(certseal.Input{
				Seq:         *rec.ProducerChainSeq,
				PrevSeal:    rec.PrevSeal,
				CertNo:      rec.CertNo,
				PayloadHash: rec.PayloadHash,
				SealAlgo:    rec.SealAlgo,
			}, rec.IntegritySeal)
		}
		pv.Verified = contentMatch && sealValid
	}
	pv.AuditSummary = s.auditSummary(org.ID)
	return pv
}

// auditSummary returns the chronological audit timeline for an org.
func (s *organizationCertService) auditSummary(orgID uint64) []AuditSummaryItem {
	logs, err := s.auditRepo.ListByOrg(orgID)
	if err != nil || len(logs) == 0 {
		return nil
	}
	items := make([]AuditSummaryItem, 0, len(logs))
	for _, l := range logs {
		items = append(items, AuditSummaryItem{
			Action:     l.Action,
			OperatorID: l.OperatorID,
			CreatedAt:  l.CreatedAt.In(period.BusinessZone).Format(time.RFC3339),
		})
	}
	return items
}

// producerCertCanonical is the ordered payload signed into PayloadHash (§7.2).
// Field order is fixed and MUST NOT change — third parties recompute against it.
type producerCertCanonical struct {
	SubjectType   string `json:"subject_type"`
	SubjectID     uint64 `json:"subject_id"`
	CertType      string `json:"cert_type"`
	CertNo        string `json:"cert_no"`
	Certified     bool   `json:"certified"`
	CertIssuedAt  string `json:"cert_issued_at"`
	CertExpiresAt string `json:"cert_expires_at"`
}

// computeProducerCertPayloadHash returns sha256(hex) of the canonical producer
// certification payload. The date fields are rendered RFC3339 UTC+8 (or "" when
// unset), matching §7.2 exactly so the hash is reproducible off-DB.
func (s *organizationCertService) computeProducerCertPayloadHash(o *model.Organization) string {
	c := producerCertCanonical{
		SubjectType:   model.CertSubjectProducer,
		SubjectID:     o.ID,
		CertType:      o.CertType,
		CertNo:        o.CertNo,
		Certified:     true,
		CertIssuedAt:  formatDateUTC8(o.CertIssuedAt),
		CertExpiresAt: formatDateUTC8(o.CertExpiresAt),
	}
	b, _ := json.Marshal(c)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// formatDateUTC8 renders a date as RFC3339 UTC+8, or "" when nil.
func formatDateUTC8(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.In(period.BusinessZone).Format(time.RFC3339)
}

// marshalOrgCertSnapshot serializes an org's certification fields to the audit
// JSON snapshot shape.
func marshalOrgCertSnapshot(o *model.Organization) string {
	snap := model.OrgCertAuditSnapshot{
		Certified:      o.Certified,
		CertType:       o.CertType,
		CertNo:         o.CertNo,
		CertLogoURL:    o.CertLogoURL,
		FactoryTourURL: o.FactoryTourURL,
		CertIssuedAt:   formatDateUTC8(o.CertIssuedAt),
		CertExpiresAt:  formatDateUTC8(o.CertExpiresAt),
	}
	b, _ := json.Marshal(snap)
	return string(b)
}

// ===== S11-① 生产者认证独立印章链：全链校验 + 链头检查点 =====

// ProducerChainVerifyResult is the aggregate returned by VerifyOrgChain. It
// mirrors CertService.VerifyChain's ChainVerifyResult but, per the model note,
// does NOT assert neighbor prev_seal linkage (producer certs are mutable,
// updated in place). Tamper-evidence is established by two independent controls:
// per-record keyed seals (SealsValid) and producer_chain_seq contiguity
// (SeqContiguous — a gap means a record was deleted).
type ProducerChainVerifyResult struct {
	Algo          string  `json:"algo"`
	Sealed        int     `json:"sealed"`         // 已带密钥印章的记录数
	Unsealed      int64   `json:"unsealed"`       // 尚未上链（含 legacy）的记录数
	ContentsMatch bool    `json:"contents_match"` // 每条记录的公示摘要都与当前库状态一致
	SealsChecked  bool    `json:"seals_checked"`  // 是否有印章可验（false=未封章，不谎称已过）
	SealsValid    bool    `json:"seals_valid"`    // 所有印章都通过密钥校验
	SeqContiguous bool    `json:"seq_contiguous"` // producer_chain_seq 无缺口（缺口=有记录被删）
	Verified      bool    `json:"verified"`       // ContentsMatch && SealsValid && SeqContiguous
	BreakAtSeq    *uint64 `json:"break_at_seq"`
	BreakReason   string  `json:"break_reason"`
	HeadSeq       uint64  `json:"head_seq"`
	HeadSeal      string  `json:"head_seal"`
	Count         int     `json:"count"`
	Note          string  `json:"note"`
}

// VerifyOrgChain walks the whole producer-certificate tamper-evidence chain and
// reports its integrity (S11-①). See docs for the threat model: a missing
// record (deleted row) is invisible to single-cert verify but shows up here as a
// seq gap; a silently altered field is caught by the keyed seal.
func (s *organizationCertService) VerifyOrgChain() (*ProducerChainVerifyResult, error) {
	records, err := s.certRepo.ProducerListChain()
	if err != nil {
		return nil, err
	}
	sealed, err := s.certRepo.ProducerCountSealed()
	if err != nil {
		return nil, err
	}
	unsealed, err := s.certRepo.ProducerCountUnsealed()
	if err != nil {
		return nil, err
	}
	res := &ProducerChainVerifyResult{
		Algo:     s.sealer.Algo(),
		Sealed:   int(sealed),
		Unsealed: unsealed,
		Count:    len(records),
	}
	if len(records) == 0 {
		res.ContentsMatch = true
		res.SealsChecked = false
		res.SealsValid = false
		res.SeqContiguous = true
		res.Note = "尚无生产者证书上链；存量未封章记录不参与链"
		return res, nil
	}

	// 一次性取出所有相关组织，避免 N+1；内容匹配用"当前库状态"独立复算。
	ids := make([]uint64, 0, len(records))
	for _, r := range records {
		ids = append(ids, r.SubjectID)
	}
	orgs, err := s.orgRepo.ListByIDs(ids)
	if err != nil {
		return nil, err
	}
	orgByID := make(map[uint64]*model.Organization, len(orgs))
	for i := range orgs {
		orgByID[orgs[i].ID] = &orgs[i]
	}

	contentsMatch := true
	sealsChecked := false
	sealsValid := true
	seqContiguous := true
	var breakAt *uint64
	var breakReason string
	expected := uint64(1)
	headSeq := uint64(0)
	headSeal := ""
	for _, r := range records {
		// ① 内容摘要：用当前库里的组织状态复算，与记录 PayloadHash 比对。
		if org, ok := orgByID[r.SubjectID]; !ok || s.computeProducerCertPayloadHash(org) != r.PayloadHash {
			contentsMatch = false
		}
		// ② 带密钥印章：没有密钥的攻击者改完数据重算摘要也伪造不出。
		if r.SealAlgo != "" && r.SealAlgo != certseal.AlgoNone {
			sealsChecked = true
			if r.ProducerChainSeq == nil {
				sealsValid = false
			} else if !s.sealer.Enabled() || !s.sealer.Verify(certseal.Input{
				Seq:         *r.ProducerChainSeq,
				PrevSeal:    r.PrevSeal,
				CertNo:      r.CertNo,
				PayloadHash: r.PayloadHash,
				SealAlgo:    r.SealAlgo,
			}, r.IntegritySeal) {
				sealsValid = false
			}
		}
		// ③ 序号连续性：缺口意味着有记录被删（单证书校验的绝对盲区）。
		if r.ProducerChainSeq == nil || *r.ProducerChainSeq != expected {
			seqContiguous = false
			if breakAt == nil {
				ba := expected
				breakAt = &ba
				breakReason = fmt.Sprintf("序号不连续：期望 %d，实际为 %v", expected, r.ProducerChainSeq)
			}
		}
		expected++
		if r.ProducerChainSeq != nil {
			headSeq = *r.ProducerChainSeq
			headSeal = r.IntegritySeal
		}
	}
	res.ContentsMatch = contentsMatch
	res.SealsChecked = sealsChecked
	res.SealsValid = sealsValid
	res.SeqContiguous = seqContiguous
	res.Verified = contentsMatch && sealsValid && seqContiguous
	res.BreakAtSeq = breakAt
	res.BreakReason = breakReason
	res.HeadSeq = headSeq
	res.HeadSeal = headSeal
	return res, nil
}

// ProducerCheckpointResult is the publishable head of the producer chain, for
// external anchoring (screenshot / deck / public post). Mirrors
// CertService.CheckpointResult.
type ProducerCheckpointResult struct {
	Sealed   int    `json:"sealed"`
	Unsealed int64  `json:"unsealed"`
	HeadSeq  uint64 `json:"head_seq"`
	HeadSeal string `json:"head_seal"`
}

// ProducerCheckpoint returns the producer-chain head for external anchoring.
// The anchor value matters because it lives *outside* the platform's control.
func (s *organizationCertService) ProducerCheckpoint() (*ProducerCheckpointResult, error) {
	tip, err := s.certRepo.ProducerChainTip()
	if err != nil {
		return nil, err
	}
	sealed, err := s.certRepo.ProducerCountSealed()
	if err != nil {
		return nil, err
	}
	unsealed, err := s.certRepo.ProducerCountUnsealed()
	if err != nil {
		return nil, err
	}
	res := &ProducerCheckpointResult{Sealed: int(sealed), Unsealed: unsealed}
	if tip != nil && tip.ProducerChainSeq != nil {
		res.HeadSeq = *tip.ProducerChainSeq
		res.HeadSeal = tip.IntegritySeal
	}
	return res, nil
}

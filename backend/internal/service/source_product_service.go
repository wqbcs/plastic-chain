package service

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
)

// ===== R12 CO-3 溯源聚合（SourceProductService） =====
//
// 设计要点（docs/R12-co3-ARCHITECTURE.md §3 / §7.3 / §8.1）：
//   - GetSourceProduct 聚合 product + timeline + producer。
//   - timeline 由 SourceRecord 在 Go 侧按 created_at 升序构建（无 SQL 聚合）。
//   - producer 经 Product.ProductionBatchID → ProductionBatch.OrgID → Organization
//     两次 Go 侧查询推导（无 SQL join），与只读 API 共用 OrganizationCertService。

// SourceProductView is the aggregated traceability payload returned by
// GET /api/v1/source/:code. It satisfies the PRD contract {product, timeline,
// producer} consumed by the C-end Trace.vue, plus a verifiable impact Summary
// (plan P1-1 / §2.6).
type SourceProductView struct {
	Product  *model.Product       `json:"product"`
	Timeline []SourceTimelineItem `json:"timeline"`
	Producer *ProducerView        `json:"producer"`
	// Summary is the flywheel impact block rendered on the 履历 page: the cycle
	// count (badge), the verifiable carbon reduction, and relatable equivalences
	// that make the abstract kgCO2e concrete and auditable.
	Summary *SourceSummary `json:"summary"`
}

// SourceSummary is the verifiable impact block for a single product's 履历. It
// exists to fight the greenwashing trust deficit: every number here is derived
// from real data (product.CarbonReductionKg + the global equivalence table),
// never invented for morale.
type SourceSummary struct {
	CyclesCompleted   int                     `json:"cycles_completed"`
	CarbonReductionKg float64                 `json:"carbon_reduction_kg"`
	Equivalences      []SourceEquivalenceView `json:"equivalences"`
}

// SourceEquivalenceView is one relatable equivalence for the product's reduction
// (e.g. "equivalent to N trees planted"). Amount = CarbonReductionKg / Factor.
// SourceName/SourceURL/Version are forwarded so the C-end can cite the source —
// transparency is the whole point of the anti-greenwashing lever.
type SourceEquivalenceView struct {
	Name       string  `json:"name"`
	Unit       string  `json:"unit"`
	Amount     float64 `json:"amount"`
	SourceName string  `json:"source_name"`
	SourceURL  string  `json:"source_url"`
	Version    string  `json:"version"`
}

// SourceTimelineItem is one node of the product lifecycle timeline. It carries
// the structured fields Trace.vue renders (getStageDescription) plus the raw
// stage + timestamp, and transparently forwards any StageData keys.
type SourceTimelineItem struct {
	Stage         string `json:"stage"`
	Kind          string `json:"kind"` // EPCIS-aligned lifecycle phase: RAW_MATERIAL/MANUFACTURED/RECYCLED/OTHER
	Timestamp     string `json:"timestamp"` // RFC3339 UTC+8
	SourceStation string `json:"source_station"`
	MaterialType  string `json:"material_type"`
	MerchantName  string `json:"merchant_name"`
	BatchCode     string `json:"batch_code"`
	PickupPoint   string `json:"pickup_point"`
}

// SourceProductService aggregates a product's provenance + producer certification.
type SourceProductService struct {
	productRepo *repository.ProductRepository
	batchRepo   *repository.ProductionBatchRepository
	orgRepo     *repository.OrganizationRepository
	sourceRepo  *repository.SourceRecordRepository
	orgCertSvc  OrganizationCertService
	carbonRepo  *repository.CarbonRepository
}

// NewSourceProductService builds the source-product aggregation service.
// carbonRepo supplies the global carbon-equivalence reference data used to turn
// a product's abstract kgCO2e into relatable, auditable equivalences (the
// anti-greenwashing lever, plan §2.6).
func NewSourceProductService(
	productRepo *repository.ProductRepository,
	batchRepo *repository.ProductionBatchRepository,
	orgRepo *repository.OrganizationRepository,
	sourceRepo *repository.SourceRecordRepository,
	orgCertSvc OrganizationCertService,
	carbonRepo *repository.CarbonRepository,
) *SourceProductService {
	return &SourceProductService{
		productRepo: productRepo,
		batchRepo:   batchRepo,
		orgRepo:     orgRepo,
		sourceRepo:  sourceRepo,
		orgCertSvc:  orgCertSvc,
		carbonRepo:  carbonRepo,
	}
}

// GetSourceProduct aggregates the full traceability view for a product code.
func (s *SourceProductService) GetSourceProduct(code string) (*SourceProductView, error) {
	product, err := s.productRepo.FindByUniqueCode(code)
	if err != nil {
		return nil, err
	}

	// Timeline: SourceRecord ordered by created_at ASC (Go-side, no SQL aggregate).
	records, err := s.sourceRepo.ListByProductID(product.ID)
	if err != nil {
		return nil, err
	}
	timeline := buildTimeline(records)

	// Producer derivation: Product → ProductionBatch → Organization (Go-side, no join).
	producer := &ProducerView{} // default empty (nothing certified) — never nil so C-end JSON is stable
	if product.ProductionBatchID != 0 {
		batch, berr := s.batchRepo.FindByID(product.ProductionBatchID)
		if berr == nil && batch.OrgID != 0 {
			if org, oerr := s.orgRepo.FindByID(batch.OrgID); oerr == nil {
				if pv, perr := s.orgCertSvc.GetProducerCert(org.ID); perr == nil && pv != nil {
					producer = pv
				}
			}
		}
	}

	return &SourceProductView{
		Product:  product,
		Timeline: timeline,
		Producer: producer,
		Summary:  s.buildSummary(product),
	}, nil
}

// buildSummary derives the flywheel impact block from the product's own fields
// plus the global carbon-equivalence reference table. It never invents impact:
// if carbonRepo is nil or the equivalences query fails, Equivalences is simply
// empty (the C-end still shows the raw reduction kg).
func (s *SourceProductService) buildSummary(product *model.Product) *SourceSummary {
	summary := &SourceSummary{
		CyclesCompleted:   product.CyclesCompleted,
		CarbonReductionKg: product.CarbonReductionKg,
	}
	if s.carbonRepo == nil {
		return summary
	}
	eqs, err := s.carbonRepo.ListEquivalences()
	if err != nil {
		return summary
	}
	for _, eq := range eqs {
		if eq.Factor <= 0 {
			continue
		}
		summary.Equivalences = append(summary.Equivalences, SourceEquivalenceView{
			Name:       eq.Name,
			Unit:       eq.Unit,
			Amount:     product.CarbonReductionKg / eq.Factor,
			SourceName: eq.SourceName,
			SourceURL:  eq.SourceURL,
			Version:    eq.Version,
		})
	}
	return summary
}

// lifecycleKind classifies a free-form SourceRecord.Stage into an EPCIS-aligned
// lifecycle phase (plan §2.5). Unknown stages fall back to "OTHER" rather than
// guessing — the C-end renders "OTHER" as a neutral node.
func lifecycleKind(stage string) string {
	switch strings.ToUpper(strings.TrimSpace(stage)) {
	case "RAW":
		return "RAW_MATERIAL"
	case "PRODUCTION", "PRODUCED":
		return "MANUFACTURED"
	case "RECYCLING", "RECYCLED", "REPROCESS":
		return "RECYCLED"
	default:
		return "OTHER"
	}
}

// buildTimeline converts SourceRecords into the C-end timeline items, copying
// the structured StageData fields Trace.vue expects and formatting the
// timestamp in UTC+8.
func buildTimeline(records []model.SourceRecord) []SourceTimelineItem {
	items := make([]SourceTimelineItem, 0, len(records))
	for _, r := range records {
		item := SourceTimelineItem{
			Stage:     r.Stage,
			Kind:      lifecycleKind(r.Stage),
			Timestamp: r.CreatedAt.In(utc8).Format(time.RFC3339),
		}
		var data map[string]interface{}
		if err := json.Unmarshal([]byte(r.StageData), &data); err == nil {
			if v, ok := data["source_station"].(string); ok {
				item.SourceStation = v
			}
			if v, ok := data["material_type"].(string); ok {
				item.MaterialType = v
			}
			if v, ok := data["merchant_name"].(string); ok {
				item.MerchantName = v
			}
			if v, ok := data["batch_code"].(string); ok {
				item.BatchCode = v
			}
			if v, ok := data["pickup_point"].(string); ok {
				item.PickupPoint = v
			}
			// Lenient fallbacks for alternate StageData key spellings.
			if item.BatchCode == "" {
				if v, ok := data["batch_no"].(string); ok {
					item.BatchCode = v
				}
			}
			if item.MerchantName == "" {
				if v, ok := data["operator"].(string); ok {
					item.MerchantName = v
				}
			}
		}
		items = append(items, item)
	}
	return items
}

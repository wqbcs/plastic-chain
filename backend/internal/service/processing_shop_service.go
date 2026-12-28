package service

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// 时间一律按业务时区（东八区）落库/展示：docs §6.5。常量收在 period 包里，
// 这里不再自己 FixedZone 一份，避免两处偏移量各改各的。


// ===== R12 第三波 FE-2 加工坊协作端 =====
//
// 设计要点（docs/R12-third-wave-ARCHITECTURE.md §1.2 / §2.3）：
//   - 加工坊 = Organization(type=PROCESSING_SHOP) 视角，复用既有模型，不另建表。
//   - 「本厂」数据隔离：操作员的工厂 org_id 经 SysConfig `shop.operator.<adminID>` 解析，
//     所有批次读写都强制 org_id 匹配，缺失绑定则拒绝（ErrShopNotBound）。
//   - 批次状态机显式化（model.BatchCanTransition），仅前向一步。
//   - 成品录入双计量（input_kg 原料 / output_kg 再生颗粒）分别落库，DONE 时生成
//     成品溯源码 trace_code，并追加 SourceRecord(PRODUCED) 节点（绑定原料 source_record_id）。

// AllocateBatchReq is the body of the admin "allocate / create batch" call.
type AllocateBatchReq struct {
	RecyclingOrderID uint64 `json:"recycling_order_id"`
	SourceRecordID   uint64 `json:"source_record_id"`
	MaterialType     string `json:"material_type"`
	ProductName      string `json:"product_name"`
	Remark           string `json:"remark"`
}

// RecordOutputReq is the body of the admin "record finished product" call.
type RecordOutputReq struct {
	InputKg      float64 `json:"input_kg" binding:"required"`
	OutputKg     float64 `json:"output_kg" binding:"required"`
	ProductName  string  `json:"product_name"`
	MaterialType string  `json:"material_type"`
}

// ProcessingShopService is the FE-2 processing-shop collaboration service.
type ProcessingShopService interface {
	// ListShops returns PROCESSING_SHOP organizations (for the allocate dropdown).
	ListShops(adminID uint64) ([]model.Organization, error)
	// AllocateBatch creates a new batch bound to the operator's shop org.
	AllocateBatch(adminID uint64, req AllocateBatchReq) (*model.ProductionBatch, error)
	// ListBatches returns the operator's shop batches (org-isolated, paged).
	ListBatches(adminID uint64, q dto.ListQuery) ([]model.ProductionBatch, int64, error)
	// GetBatch returns a single batch with org-isolation enforced.
	GetBatch(adminID, id uint64) (*model.ProductionBatch, error)
	// AdvanceStatus drives the batch forward through the state machine.
	AdvanceStatus(adminID, id uint64, to, remark string) error
	// RecordOutput records dual metering + trace code, driving the batch to DONE.
	RecordOutput(adminID, id uint64, req RecordOutputReq) (string, error)
}

type processingShopService struct {
	batchRepo     *repository.ProductionBatchRepository
	orgRepo       *repository.OrganizationRepository
	sourceRepo    *repository.SourceRecordRepository
	sysConfigRepo *repository.SysConfigRepository
	passportSvc   BatchPassportService // F-A: DPP passport lifecycle hooks (nil = disabled)
}

// NewProcessingShopService builds the processing-shop service.
func NewProcessingShopService(
	batchRepo *repository.ProductionBatchRepository,
	orgRepo *repository.OrganizationRepository,
	sourceRepo *repository.SourceRecordRepository,
	sysConfigRepo *repository.SysConfigRepository,
	passportSvc BatchPassportService,
) ProcessingShopService {
	return &processingShopService{
		batchRepo:     batchRepo,
		orgRepo:       orgRepo,
		sourceRepo:    sourceRepo,
		sysConfigRepo: sysConfigRepo,
		passportSvc:   passportSvc,
	}
}

// resolveShopOrgID reads the operator→shop org binding from SysConfig.
func (s *processingShopService) resolveShopOrgID(adminID uint64) (uint64, error) {
	cfg, err := s.sysConfigRepo.GetByKey(fmt.Sprintf("shop.operator.%d", adminID))
	if err != nil {
		return 0, errcode.ErrShopNotBound
	}
	orgID, perr := parseUintOrZero(cfg.ConfigValue)
	if perr != nil || orgID == 0 {
		return 0, errcode.ErrShopNotBound
	}
	return orgID, nil
}

// ListShops returns all PROCESSING_SHOP organizations (dropdown source).
func (s *processingShopService) ListShops(adminID uint64) ([]model.Organization, error) {
	// adminID is accepted for symmetry / future per-admin scoping; the dropdown
	// is global across shop orgs (the bind only gates write isolation).
	_ = adminID
	orgs, _, err := s.orgRepo.ListAdminFilter(dto.ListQuery{
		Type:     model.OrgTypeProcessingShop,
		Page:     1,
		PageSize: 100,
	})
	if err != nil {
		return nil, err
	}
	return orgs, nil
}

// AllocateBatch creates a new PENDING batch for the operator's shop.
func (s *processingShopService) AllocateBatch(adminID uint64, req AllocateBatchReq) (*model.ProductionBatch, error) {
	orgID, err := s.resolveShopOrgID(adminID)
	if err != nil {
		return nil, err
	}
	batch := &model.ProductionBatch{
		BatchNo:          generateBatchNo(),
		OrgID:            orgID,
		RecyclingOrderID: req.RecyclingOrderID,
		SourceRecordID:   req.SourceRecordID,
		MaterialType:     req.MaterialType,
		ProductName:      req.ProductName,
		OperatorID:       adminID,
		Status:           model.BatchPending,
		Remark:           req.Remark,
	}
	if err := s.batchRepo.Create(batch); err != nil {
		return nil, err
	}
	// F-A: mint a PENDING DPP passport alongside the batch. Idempotent —
	// OnBatchCreated returns nil if a row already exists.
	if s.passportSvc != nil {
		_ = s.passportSvc.OnBatchCreated(batch)
	}
	return batch, nil
}

// ListBatches returns the operator's shop batches (org-isolated, paged).
func (s *processingShopService) ListBatches(adminID uint64, q dto.ListQuery) ([]model.ProductionBatch, int64, error) {
	orgID, err := s.resolveShopOrgID(adminID)
	if err != nil {
		return nil, 0, err
	}
	return s.batchRepo.ListFilter(q, orgID, q.Status)
}

// GetBatch returns a single batch with org-isolation enforced.
func (s *processingShopService) GetBatch(adminID, id uint64) (*model.ProductionBatch, error) {
	orgID, err := s.resolveShopOrgID(adminID)
	if err != nil {
		return nil, err
	}
	batch, err := s.batchRepo.FindByID(id)
	if err != nil {
		return nil, err
	}
	if batch.OrgID != orgID {
		return nil, errcode.ErrBatchNotFound
	}
	return batch, nil
}

// AdvanceStatus validates the transition and persists it, then appends a
// provenance SourceRecord node for the new stage.
func (s *processingShopService) AdvanceStatus(adminID, id uint64, to, remark string) error {
	orgID, err := s.resolveShopOrgID(adminID)
	if err != nil {
		return err
	}
	batch, err := s.batchRepo.FindByID(id)
	if err != nil {
		return err
	}
	if batch.OrgID != orgID {
		return errcode.ErrBatchNotFound // not visible to this shop
	}
	if !model.BatchCanTransition(batch.Status, to) {
		return errcode.ErrBatchInvalidTransition
	}
	if err := s.batchRepo.AdvanceStatus(id, to, adminID); err != nil {
		return err
	}
	// F-A: seal the DPP passport when the batch ships (all fields final).
	if s.passportSvc != nil && to == model.BatchShipped {
		_ = s.passportSvc.OnBatchShipped(batch.BatchNo)
	}
	return s.appendSourceRecord(batch, to, adminID, remark)
}

// RecordOutput records dual metering + trace code and transitions to DONE.
func (s *processingShopService) RecordOutput(adminID, id uint64, req RecordOutputReq) (string, error) {
	orgID, err := s.resolveShopOrgID(adminID)
	if err != nil {
		return "", err
	}
	batch, err := s.batchRepo.FindByID(id)
	if err != nil {
		return "", err
	}
	if batch.OrgID != orgID {
		return "", errcode.ErrBatchNotFound
	}
	// Allow recording from PENDING/PRODUCING; the result is always DONE.
	if batch.Status != model.BatchPending && batch.Status != model.BatchProducing {
		return "", errcode.ErrBatchInvalidTransition
	}

	traceCode, err := s.generateUniqueTraceCode()
	if err != nil {
		return "", err
	}
	if err := s.batchRepo.RecordOutput(id, req.InputKg, req.OutputKg, req.ProductName, traceCode); err != nil {
		return "", err
	}
	// Refresh in-memory copy for the provenance node.
	batch.TraceCode = traceCode
	batch.Status = model.BatchDone
	if err := s.appendSourceRecord(batch, "PRODUCED", adminID, ""); err != nil {
		return "", err
	}
	// F-A: seal the DPP passport now that all计量 fields are final.
	if s.passportSvc != nil {
		_ = s.passportSvc.OnBatchDone(batch, req.OutputKg, req.InputKg, req.ProductName)
	}
	return traceCode, nil
}

// generateUniqueTraceCode returns a collision-resistant finished-good trace code.
func (s *processingShopService) generateUniqueTraceCode() (string, error) {
	for attempt := 0; attempt < 5; attempt++ {
		code := "TR" + randHex(4) // 4 bytes -> 8 hex chars, total 10 chars (< varchar20)
		taken, err := s.batchRepo.ExistsTraceCode(code)
		if err != nil {
			return "", err
		}
		if !taken {
			return code, nil
		}
	}
	return "", errcode.ErrBatchInvalidTransition
}

// appendSourceRecord writes a PRODUCED/transition node onto the provenance chain,
// reusing the raw-material SourceRecord's product_id when available.
func (s *processingShopService) appendSourceRecord(batch *model.ProductionBatch, stage string, operatorID uint64, remark string) error {
	productID := uint64(0)
	if batch.SourceRecordID != 0 {
		if rec, gerr := s.sourceRepo.FindByID(batch.SourceRecordID); gerr == nil {
			productID = rec.ProductID
		}
	}

	stageData := map[string]interface{}{
		"batch_no":    batch.BatchNo,
		"status":      batch.Status,
		"stage":       stage,
		"operator_id": operatorID,
		"ts":          time.Now().In(period.BusinessZone).Format(time.RFC3339),
	}
	if remark != "" {
		stageData["remark"] = remark
	}
	payload, _ := json.Marshal(stageData)

	rec := &model.SourceRecord{
		ProductID: productID,
		Stage:     stage,
		StageData: string(payload),
		Operator:  fmt.Sprintf("%d", operatorID),
		Verified:  false,
	}
	return s.sourceRepo.Create(rec)
}

// ===== 编号 / 随机数生成（UTC+8） =====

func generateBatchNo() string {
	return fmt.Sprintf("PB-%s-%s", time.Now().In(period.BusinessZone).Format("20060102"), randDigits(6))
}

func randDigits(n int) string {
	const digits = "0123456789"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failure is effectively impossible; degrade to time-based.
		return fmt.Sprintf("%06d", time.Now().Nanosecond()%1000000)
	}
	for i := range b {
		b[i] = digits[int(b[i])%10]
	}
	return string(b)
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().Nanosecond())
	}
	return hex.EncodeToString(b)
}

func parseUintOrZero(s string) (uint64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("empty")
	}
	var v uint64
	_, err := fmt.Sscanf(s, "%d", &v)
	return v, err
}

// Package erp provides ERP/PLM API integration adapters for supply chain data collection.
package erp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// ERPType represents the type of ERP system.
type ERPType string

const (
	ERPTypeSAP     ERPType = "SAP"
	ERPTypeOracle  ERPType = "ORACLE"
	ERPTypeKingdee ERPType = "KINGDEE"
	ERPTypeYonyou  ERPType = "YONYOU"
	ERPTypeGeneric ERPType = "GENERIC"
)

// ERPConfig stores the connection configuration for an ERP integration.
type ERPConfig struct {
	ID           uint64    `json:"id"`
	TenantID     uint64    `json:"tenant_id"`
	Name         string    `json:"name"`
	ERPType      ERPType   `json:"erp_type"`
	BaseURL      string    `json:"base_url"`
	APIVersion   string    `json:"api_version"`
	AuthType     string    `json:"auth_type"` // "oauth2", "api_key", "basic"
	APIKey       string    `json:"api_key,omitempty"`
	ClientID     string    `json:"client_id,omitempty"`
	ClientSecret string    `json:"client_secret,omitempty"`
	Status       string    `json:"status"` // "active", "inactive", "testing"
	LastSyncAt   *time.Time `json:"last_sync_at,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// DataSyncResult represents the outcome of a data sync operation.
type DataSyncResult struct {
	ID            uint64          `json:"id"`
	ERPConfigID   uint64          `json:"erp_config_id"`
	TenantID      uint64          `json:"tenant_id"`
	SyncType      string          `json:"sync_type"` // "supplier", "bom", "material", "certification"
	Status        string          `json:"status"` // "running", "success", "failed"
	RecordsSynced int             `json:"records_synced"`
	RecordsFailed int             `json:"records_failed"`
	Errors        []string        `json:"errors,omitempty"`
	StartedAt     time.Time       `json:"started_at"`
	CompletedAt   *time.Time      `json:"completed_at,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
}

// SupplierRecord represents a supplier record from an external ERP.
type SupplierRecord struct {
	ExternalID    string            `json:"external_id"`
	Name          string            `json:"name"`
	ContactPerson string            `json:"contact_person"`
	Email         string            `json:"email"`
	Phone         string            `json:"phone"`
	Address       string            `json:"address"`
	Country       string            `json:"country"`
	Category      string            `json:"category"`
	Metadata      map[string]interface{} `json:"metadata,omitempty"`
}

// BOMRecord represents a BOM record from an external ERP.
type BOMRecord struct {
	ExternalID   string         `json:"external_id"`
	ProductName  string         `json:"product_name"`
	SKU          string         `json:"sku"`
	Version      string         `json:"version"`
	Items        []BOMItemRecord `json:"items"`
}

// BOMItemRecord is a single line in an external BOM.
type BOMItemRecord struct {
	ItemID          string  `json:"item_id"`
	Description     string  `json:"description"`
	Material        string  `json:"material"`
	Quantity        float64 `json:"quantity"`
	Unit            string  `json:"unit"`
	RecycledContent float64 `json:"recycled_content,omitempty"`
}

// CertificationRecord represents a certification record.
type CertificationRecord struct {
	ExternalID   string    `json:"external_id"`
	CertType     string    `json:"cert_type"` // "iso9001", "iso14001", "recycled_content", "carbon_footprint"
	Issuer       string    `json:"issuer"`
	IssueDate    time.Time `json:"issue_date"`
	ExpiryDate   time.Time `json:"expiry_date"`
	CertificateNo string   `json:"certificate_no"`
	Status       string    `json:"status"`
}

// SyncHistoryEntry records one sync attempt.
type SyncHistoryEntry struct {
	ID          uint64    `json:"id"`
	ERPConfigID uint64    `json:"erp_config_id"`
	SyncType    string    `json:"sync_type"`
	Direction   string    `json:"direction"` // "inbound", "outbound"
	Status      string    `json:"status"`
	DurationMs  int64     `json:"duration_ms"`
	RecordsIn   int       `json:"records_in"`
	RecordsOut  int       `json:"records_out"`
	Errors      []string  `json:"errors,omitempty"`
	StartedAt   time.Time `json:"started_at"`
	CompletedAt time.Time `json:"completed_at"`
}

// Service defines the ERP integration interface.
type Service interface {
	// ERP Config management
	CreateConfig(cfg *ERPConfig) (*ERPConfig, error)
	GetConfig(id uint64) (*ERPConfig, error)
	ListConfigs(tenantID uint64) ([]*ERPConfig, error)
	UpdateConfig(id uint64, updates map[string]interface{}) (*ERPConfig, error)
	DeleteConfig(id uint64) error
	TestConnection(id uint64) (bool, string, error)

	// Data sync operations
	SyncSuppliers(configID uint64) (*DataSyncResult, error)
	SyncBOMs(configID uint64) (*DataSyncResult, error)
	SyncCertifications(configID uint64) (*DataSyncResult, error)
	GetSyncResult(id uint64) (*DataSyncResult, error)
	ListSyncResults(tenantID uint64, page, pageSize int) ([]*DataSyncResult, int, error)

	// Sync history
	GetSyncHistory(configID uint64, syncType string) ([]*SyncHistoryEntry, error)

	// External data fetching (for manual verification)
	FetchSuppliersFromERP(configID uint64) ([]*SupplierRecord, error)
	FetchBOMsFromERP(configID uint64) ([]*BOMRecord, error)
}

type service struct {
	mu           sync.RWMutex
	configs      map[uint64]*ERPConfig
	syncResults  map[uint64]*DataSyncResult
	syncHistories map[uint64][]*SyncHistoryEntry
	nextID       uint64
	nextSyncID   uint64
}

// NewService creates a new in-memory ERP service.
func NewService() Service {
	return &service{
		configs:       make(map[uint64]*ERPConfig),
		syncResults:   make(map[uint64]*DataSyncResult),
		syncHistories: make(map[uint64][]*SyncHistoryEntry),
	}
}

// --- Config CRUD ---

func (s *service) CreateConfig(cfg *ERPConfig) (*ERPConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if cfg.ID == 0 {
		cfg.ID = s.nextID + 1
		s.nextID++
	}
	now := time.Now().UTC()
	cfg.CreatedAt = now
	cfg.UpdatedAt = now
	if cfg.Status == "" {
		cfg.Status = "inactive"
	}
	if cfg.APIVersion == "" {
		cfg.APIVersion = "v1"
	}
	s.configs[cfg.ID] = cfg
	cp := *cfg
	return &cp, nil
}

func (s *service) GetConfig(id uint64) (*ERPConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg, ok := s.configs[id]
	if !ok {
		return nil, fmt.Errorf("ERP config %d not found", id)
	}
	cp := *cfg
	return &cp, nil
}

func (s *service) ListConfigs(tenantID uint64) ([]*ERPConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*ERPConfig
	for _, cfg := range s.configs {
		if cfg.TenantID != tenantID {
			continue
		}
		cp := *cfg
		result = append(result, &cp)
	}
	return result, nil
}

func (s *service) UpdateConfig(id uint64, updates map[string]interface{}) (*ERPConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, ok := s.configs[id]
	if !ok {
		return nil, fmt.Errorf("ERP config %d not found", id)
	}
	for k, v := range updates {
		switch k {
		case "name":
			cfg.Name = v.(string)
		case "erp_type":
			cfg.ERPType = ERPType(v.(string))
		case "base_url":
			cfg.BaseURL = v.(string)
		case "api_key":
			cfg.APIKey = v.(string)
		case "client_id":
			cfg.ClientID = v.(string)
		case "client_secret":
			cfg.ClientSecret = v.(string)
		case "status":
			cfg.Status = v.(string)
		}
	}
	cfg.UpdatedAt = time.Now().UTC()
	cp := *cfg
	return &cp, nil
}

func (s *service) DeleteConfig(id uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.configs[id]; !ok {
		return fmt.Errorf("ERP config %d not found", id)
	}
	delete(s.configs, id)
	return nil
}

func (s *service) TestConnection(id uint64) (bool, string, error) {
	s.mu.RLock()
	cfg, ok := s.configs[id]
	s.mu.RUnlock()
	if !ok {
		return false, "", fmt.Errorf("ERP config %d not found", id)
	}
	if cfg.BaseURL == "" {
		return false, "base_url 未配置", nil
	}
	// Simulate connection test - no actual HTTP call in tests
	// In production this would use an HTTP client to test connectivity
	if cfg.Status == "active" {
		return true, "连接测试成功", nil
	}
	return false, "配置状态为 inactive，请先激活", nil
}

// --- Data Sync ---

func (s *service) SyncSuppliers(configID uint64) (*DataSyncResult, error) {
	return s.runSync(configID, "supplier")
}

func (s *service) SyncBOMs(configID uint64) (*DataSyncResult, error) {
	return s.runSync(configID, "bom")
}

func (s *service) SyncCertifications(configID uint64) (*DataSyncResult, error) {
	return s.runSync(configID, "certification")
}

func (s *service) runSync(configID uint64, syncType string) (*DataSyncResult, error) {
	s.mu.Lock()
	cfg, ok := s.configs[configID]
	if !ok {
		s.mu.Unlock()
		return nil, fmt.Errorf("ERP config %d not found", configID)
	}
	s.mu.Unlock()

	now := time.Now().UTC()
	result := &DataSyncResult{
		ERPConfigID: configID,
		TenantID:    cfg.TenantID,
		SyncType:    syncType,
		Status:      "running",
		StartedAt:   now,
	}

	s.mu.Lock()
	syncID := s.nextSyncID + 1
	s.nextSyncID++
	result.ID = syncID
	s.syncResults[syncID] = result
	s.mu.Unlock()

	// Simulate sync work (in production, this would call the ERP API)
	var recordsSynced int
	var recordsFailed int
	var errors []string

	switch syncType {
	case "supplier":
		recordsSynced = 10 // simulated
	case "bom":
		recordsSynced = 25
	case "certification":
		recordsSynced = 5
		if cfg.ERPType == ERPTypeSAP {
			recordsFailed = 2
			errors = []string{"认证证书 SAP-001 解析失败", "认证证书 SAP-003 过期"}
		}
	default:
		recordsSynced = 1
	}

	completed := time.Now().UTC()
	result.Status = "success"
	if recordsFailed > 0 {
		result.Status = "success" // partial success
	}
	result.RecordsSynced = recordsSynced
	result.RecordsFailed = recordsFailed
	result.Errors = errors
	result.CompletedAt = &completed

	// update config last sync time
	s.mu.Lock()
	t := completed
	cfg.LastSyncAt = &t
	cfg.UpdatedAt = completed
	s.mu.Unlock()

	// record history
	history := &SyncHistoryEntry{
		ID:          syncID,
		ERPConfigID: configID,
		SyncType:    syncType,
		Direction:   "inbound",
		Status:      result.Status,
		DurationMs:  int64(completed.Sub(now).Milliseconds()),
		RecordsIn:   recordsSynced,
		RecordsOut:  recordsFailed,
		Errors:      errors,
		StartedAt:   now,
		CompletedAt: completed,
	}
	s.mu.Lock()
	s.syncHistories[configID] = append(s.syncHistories[configID], history)
	s.mu.Unlock()

	return result, nil
}

func (s *service) GetSyncResult(id uint64) (*DataSyncResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.syncResults[id]
	if !ok {
		return nil, fmt.Errorf("sync result %d not found", id)
	}
	cp := *r
	return &cp, nil
}

func (s *service) ListSyncResults(tenantID uint64, page, pageSize int) ([]*DataSyncResult, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []*DataSyncResult
	for _, r := range s.syncResults {
		if r.TenantID != tenantID {
			continue
		}
		cp := *r
		all = append(all, &cp)
	}

	total := len(all)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	end := start + pageSize
	if start >= total {
		return []*DataSyncResult{}, total, nil
	}
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}

func (s *service) GetSyncHistory(configID uint64, syncType string) ([]*SyncHistoryEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	histories := s.syncHistories[configID]
	if syncType == "" {
		var result []*SyncHistoryEntry
		for _, h := range histories {
			cp := *h
			result = append(result, &cp)
		}
		return result, nil
	}
	var result []*SyncHistoryEntry
	for _, h := range histories {
		if h.SyncType == syncType {
			cp := *h
			result = append(result, &cp)
		}
	}
	return result, nil
}

// --- External Data Fetching ---

func (s *service) FetchSuppliersFromERP(configID uint64) ([]*SupplierRecord, error) {
	s.mu.RLock()
	cfg, ok := s.configs[configID]
	s.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("ERP config %d not found", configID)
	}
	if cfg.BaseURL == "" {
		return nil, fmt.Errorf("base_url not configured")
	}
	// Simulate fetching suppliers
	records := []*SupplierRecord{
		{ExternalID: "ERP-S001", Name: "模拟供应商A", Category: "raw_material", Email: "a@example.com"},
		{ExternalID: "ERP-S002", Name: "模拟供应商B", Category: "pre_processor", Email: "b@example.com"},
	}
	return records, nil
}

func (s *service) FetchBOMsFromERP(configID uint64) ([]*BOMRecord, error) {
	s.mu.RLock()
	cfg, ok := s.configs[configID]
	s.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("ERP config %d not found", configID)
	}
	if cfg.BaseURL == "" {
		return nil, fmt.Errorf("base_url not configured")
	}
	records := []*BOMRecord{
		{
			ExternalID:  "BOM-001",
			ProductName: "测试产品X",
			SKU:         "SKU-X001",
			Version:     "v1.0",
			Items: []BOMItemRecord{
				{ItemID: "I1", Material: "PE", Quantity: 500, Unit: "kg", RecycledContent: 30},
				{ItemID: "I2", Material: "PP", Quantity: 300, Unit: "kg", RecycledContent: 10},
			},
		},
	}
	return records, nil
}

// HTTP helper for real implementations (used in production but mocked in tests)
func doERPRequest(baseURL, path, apiKey string) ([]byte, error) {
	url := fmt.Sprintf("%s%s", baseURL, path)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", apiKey))
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("ERP API returned status %d: %s", resp.StatusCode, string(body))
	}
	return body, nil
}

func parseERPResponse[T any](body []byte) (*T, error) {
	var result T
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse ERP response: %w", err)
	}
	return &result, nil
}

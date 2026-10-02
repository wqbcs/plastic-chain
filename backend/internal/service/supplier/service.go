// Package supplier provides Tier-1 supplier data request management,
// automatic data validation, and self-service submission workflows.
package supplier

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// Status constants for DataRequest and DataSubmission.
const (
	StatusPending    = "PENDING"
	StatusSubmitted  = "SUBMITTED"
	StatusValidated  = "VALIDATED"
	StatusRejected   = "REJECTED"
	StatusExpired    = "EXPIRED"
	StatusCompleted  = "COMPLETED"
)

// Priority constants for DataRequest.
const (
	PriorityLow    = "LOW"
	PriorityMedium = "MEDIUM"
	PriorityHigh   = "HIGH"
)

// DataRequestTemplate defines a reusable template for requesting supplier data.
type DataRequestTemplate struct {
	ID          uint64    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Category    string    `json:"category"` // "material", "carbon", "recycled_content", "certification"
	Fields      []FieldSpec `json:"fields"`
	IsDefault   bool      `json:"is_default"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// FieldSpec defines a single required field in a template.
type FieldSpec struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Type        string `json:"type"` // "text", "number", "date", "enum", "file", "boolean"
	Required    bool   `json:"required"`
	EnumValues  []string `json:"enum_values,omitempty"`
	MinValue    *float64 `json:"min_value,omitempty"`
	MaxValue    *float64 `json:"max_value,omitempty"`
	Validation  string `json:"validation,omitempty"` // regex pattern
	Description string `json:"description,omitempty"`
}

// DataRequest represents a request sent to a supplier for data submission.
type DataRequest struct {
	ID              uint64            `json:"id"`
	TenantID        uint64            `json:"tenant_id"`
	TemplateID      uint64            `json:"template_id"`
	SupplierID      uint64            `json:"supplier_id"`
	Subject         string            `json:"subject"`
	Status          string            `json:"status"`
	Priority        string            `json:"priority"`
	RequestToken    string            `json:"request_token"`
	ExpiresAt       time.Time         `json:"expires_at"`
	SubmittedAt     *time.Time        `json:"submitted_at,omitempty"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

// DataSubmission represents supplier's response to a data request.
type DataSubmission struct {
	ID            uint64            `json:"id"`
	RequestID     uint64            `json:"request_id"`
	SupplierID    uint64            `json:"supplier_id"`
	TenantID      uint64            `json:"tenant_id"`
	Token         string            `json:"-"` // not exposed in JSON
	Responses     map[string]interface{} `json:"responses"`
	Status        string            `json:"status"`
	ValidationErrors []ValidationIssue  `json:"validation_errors,omitempty"`
	ValidatedBy   string            `json:"validated_by,omitempty"` // org ID
	ValidatedAt   *time.Time        `json:"validated_at,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// ValidationIssue represents a single validation error.
type ValidationIssue struct {
	Field      string `json:"field"`
	Issue      string `json:"issue"`
	Suggestion string `json:"suggestion,omitempty"`
}

// Supplier represents a Tier-1 supplier in the system.
type Supplier struct {
	ID            uint64    `json:"id"`
	TenantID      uint64    `json:"tenant_id"`
	Name          string    `json:"name"`
	CompanyName   string    `json:"company_name"`
	ContactPerson string    `json:"contact_person"`
	Email         string    `json:"email"`
	Phone         string    `json:"phone"`
	Address       string    `json:"address"`
	Country       string    `json:"country"`
	City          string    `json:"city"`
	Category      string    `json:"category"` // "raw_material", "pre_processor", "recycler", "logistics"
	Rating        float64   `json:"rating"`   // 0.0-5.0
	ComplianceStatus string `json:"compliance_status"` // "compliant", "non_compliant", "pending"
	DataQualityScore float64 `json:"data_quality_score"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ValidationRule defines an automatic validation rule.
type ValidationRule struct {
	ID          uint64    `json:"id"`
	Name        string    `json:"name"`
	Field       string    `json:"field"`
	RuleType    string    `json:"rule_type"` // "range", "regex", "required", "enum", "cross_field"
	Pattern     string    `json:"pattern,omitempty"`
	MinValue    *float64  `json:"min_value,omitempty"`
	MaxValue    *float64  `json:"max_value,omitempty"`
	EnumValues  []string  `json:"enum_values,omitempty"`
	CrossField  string    `json:"cross_field,omitempty"`
	CrossOp     string    `json:"cross_op,omitempty"` // "gte", "lte", "eq"
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
}

// Service defines the supplier data management interface.
type Service interface {
	// Supplier CRUD
	CreateSupplier(req *Supplier) (*Supplier, error)
	GetSupplier(id uint64) (*Supplier, error)
	ListSuppliers(tenantID uint64, category string, page, pageSize int) ([]*Supplier, int, error)
	UpdateSupplier(id uint64, updates map[string]interface{}) (*Supplier, error)
	DeleteSupplier(id uint64) error

	// Template management
	CreateTemplate(req *DataRequestTemplate) (*DataRequestTemplate, error)
	GetTemplate(id uint64) (*DataRequestTemplate, error)
	ListTemplates(tenantID uint64) ([]*DataRequestTemplate, error)
	SetDefaultTemplate(id uint64, tenantID uint64) error

	// Data request lifecycle
	CreateDataRequest(req *DataRequest) (*DataRequest, error)
	GetDataRequest(id uint64) (*DataRequest, error)
	ListDataRequests(tenantID, supplierID uint64, status string, page, pageSize int) ([]*DataRequest, int, error)
	UpdateDataRequestStatus(id uint64, status string) error
	ExpireOldDataRequests(tenantID uint64) int

	// Submission handling
	SubmitData(sub *DataSubmission) (*DataSubmission, error)
	GetSubmission(requestID uint64) (*DataSubmission, error)
	ListSubmissions(tenantID, requestID uint64, page, pageSize int) ([]*DataSubmission, int, error)
	ValidateSubmission(id uint64, validatorOrgID uint64) error
	RejectSubmission(id uint64, reason string) error

	// Validation rules
	CreateValidationRule(rule *ValidationRule) (*ValidationRule, error)
	GetValidationRule(id uint64) (*ValidationRule, error)
	ListValidationRules(tenantID uint64) ([]*ValidationRule, error)
	UpdateValidationRule(id uint64, updates map[string]interface{}) (*ValidationRule, error)
	DeleteValidationRule(id uint64) error

	// Validation execution
	ValidateSubmissionData(sub *DataSubmission, rules []*ValidationRule) []ValidationIssue
	RunCrossFieldValidation(sub *DataSubmission, rules []*ValidationRule) []ValidationIssue

	// Statistics
	GetSubmissionStats(tenantID uint64) map[string]int
	GetSupplierDataQualityScore(supplierID uint64) (float64, error)
}

type service struct {
	mu        sync.RWMutex
	suppliers map[uint64]*Supplier
	nextID    uint64

	templates map[uint64]*DataRequestTemplate
	nextTID   uint64

	requests map[uint64]*DataRequest
	nextRID uint64

	submissions map[uint64]*DataSubmission
	nextSID   uint64

	rules map[uint64]*ValidationRule
	nextRID_ uint64

	defaultTemplates map[uint64]uint64 // tenantID -> templateID
}

// NewService creates a new in-memory supplier service.
func NewService() Service {
	return &service{
		suppliers:      make(map[uint64]*Supplier),
		templates:      make(map[uint64]*DataRequestTemplate),
		requests:       make(map[uint64]*DataRequest),
		submissions:    make(map[uint64]*DataSubmission),
		rules:          make(map[uint64]*ValidationRule),
		defaultTemplates: make(map[uint64]uint64),
	}
}

func newID(s *uint64) uint64 {
	*s++
	return *s
}

func generateToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to generate token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// --- Supplier CRUD ---

func (s *service) CreateSupplier(req *Supplier) (*Supplier, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if req.ID == 0 {
		req.ID = newID(&s.nextID)
	}
	now := time.Now().UTC()
	req.CreatedAt = now
	req.UpdatedAt = now
	if req.Rating == 0 {
		req.Rating = 0.0
	}
	if req.DataQualityScore == 0 {
		req.DataQualityScore = 0.0
	}
	s.suppliers[req.ID] = req
	return req, nil
}

func (s *service) GetSupplier(id uint64) (*Supplier, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sub, ok := s.suppliers[id]
	if !ok {
		return nil, fmt.Errorf("supplier %d not found", id)
	}
	cp := *sub
	return &cp, nil
}

func (s *service) ListSuppliers(tenantID uint64, category string, page, pageSize int) ([]*Supplier, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []*Supplier
	for _, sup := range s.suppliers {
		if sup.TenantID != tenantID {
			continue
		}
		if category != "" && sup.Category != category {
			continue
		}
		cp := *sup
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
		return []*Supplier{}, total, nil
	}
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}

func (s *service) UpdateSupplier(id uint64, updates map[string]interface{}) (*Supplier, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sub, ok := s.suppliers[id]
	if !ok {
		return nil, fmt.Errorf("supplier %d not found", id)
	}
	for k, v := range updates {
		switch k {
		case "name":
			sub.Name = v.(string)
		case "company_name":
			sub.CompanyName = v.(string)
		case "contact_person":
			sub.ContactPerson = v.(string)
		case "email":
			sub.Email = v.(string)
		case "phone":
			sub.Phone = v.(string)
		case "address":
			sub.Address = v.(string)
		case "country":
			sub.Country = v.(string)
		case "city":
			sub.City = v.(string)
		case "category":
			sub.Category = v.(string)
		case "rating":
			sub.Rating = v.(float64)
		case "compliance_status":
			sub.ComplianceStatus = v.(string)
		}
	}
	sub.UpdatedAt = time.Now().UTC()
	cp := *sub
	return &cp, nil
}

func (s *service) DeleteSupplier(id uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.suppliers[id]; !ok {
		return fmt.Errorf("supplier %d not found", id)
	}
	delete(s.suppliers, id)
	return nil
}

// --- Template Management ---

func (s *service) CreateTemplate(req *DataRequestTemplate) (*DataRequestTemplate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if req.ID == 0 {
		req.ID = newID(&s.nextTID)
	}
	now := time.Now().UTC()
	req.CreatedAt = now
	req.UpdatedAt = now
	if req.Fields == nil {
		req.Fields = []FieldSpec{}
	}
	s.templates[req.ID] = req
	return req, nil
}

func (s *service) GetTemplate(id uint64) (*DataRequestTemplate, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tpl, ok := s.templates[id]
	if !ok {
		return nil, fmt.Errorf("template %d not found", id)
	}
	cp := *tpl
	return &cp, nil
}

func (s *service) ListTemplates(tenantID uint64) ([]*DataRequestTemplate, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*DataRequestTemplate
	for _, tpl := range s.templates {
		// templates are tenant-scoped in production; here we return all for simplicity
		cp := *tpl
		result = append(result, &cp)
	}
	return result, nil
}

func (s *service) SetDefaultTemplate(id uint64, tenantID uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.templates[id]; !ok {
		return fmt.Errorf("template %d not found", id)
	}
	s.defaultTemplates[tenantID] = id
	return nil
}

// --- Data Request Lifecycle ---

func (s *service) CreateDataRequest(req *DataRequest) (*DataRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if req.ID == 0 {
		req.ID = newID(&s.nextRID)
	}
	now := time.Now().UTC()
	req.CreatedAt = now
	req.UpdatedAt = now
	if req.Status == "" {
		req.Status = StatusPending
	}
	if req.Priority == "" {
		req.Priority = PriorityMedium
	}
	if !req.ExpiresAt.IsZero() && req.ExpiresAt.Before(now) {
		return nil, fmt.Errorf("expires_at must be in the future")
	}
	token, err := generateToken()
	if err != nil {
		return nil, err
	}
	req.RequestToken = token
	s.requests[req.ID] = req
	return req, nil
}

func (s *service) GetDataRequest(id uint64) (*DataRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	req, ok := s.requests[id]
	if !ok {
		return nil, fmt.Errorf("data request %d not found", id)
	}
	cp := *req
	return &cp, nil
}

func (s *service) ListDataRequests(tenantID, supplierID uint64, status string, page, pageSize int) ([]*DataRequest, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []*DataRequest
	for _, req := range s.requests {
		if req.TenantID != tenantID {
			continue
		}
		if supplierID != 0 && req.SupplierID != supplierID {
			continue
		}
		if status != "" && req.Status != status {
			continue
		}
		cp := *req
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
		return []*DataRequest{}, total, nil
	}
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}

func (s *service) UpdateDataRequestStatus(id uint64, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	req, ok := s.requests[id]
	if !ok {
		return fmt.Errorf("data request %d not found", id)
	}
	req.Status = status
	req.UpdatedAt = time.Now().UTC()
	if status == StatusSubmitted && req.SubmittedAt == nil {
		t := time.Now().UTC()
		req.SubmittedAt = &t
	}
	return nil
}

func (s *service) ExpireOldDataRequests(tenantID uint64) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	count := 0
	for _, req := range s.requests {
		if req.TenantID != tenantID {
			continue
		}
		if req.Status == StatusPending && (!req.ExpiresAt.IsZero() && req.ExpiresAt.Before(now)) {
			req.Status = StatusExpired
			req.UpdatedAt = now
			count++
		}
	}
	return count
}

// --- Submission Handling ---

func (s *service) SubmitData(sub *DataSubmission) (*DataSubmission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if sub.ID == 0 {
		sub.ID = newID(&s.nextSID)
	}
	now := time.Now().UTC()
	sub.CreatedAt = now
	sub.UpdatedAt = now
	if sub.Status == "" {
		sub.Status = StatusSubmitted
	}
	if sub.Responses == nil {
		sub.Responses = make(map[string]interface{})
	}
	token, err := generateToken()
	if err != nil {
		return nil, err
	}
	sub.Token = token
	s.submissions[sub.ID] = sub

	// update request status
	if req, ok := s.requests[sub.RequestID]; ok {
		if req.Status == StatusPending {
			req.Status = StatusSubmitted
			req.UpdatedAt = now
			t := now
			req.SubmittedAt = &t
		}
	}
	return sub, nil
}

func (s *service) GetSubmission(requestID uint64) (*DataSubmission, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sub := range s.submissions {
		if sub.RequestID == requestID {
			cp := *sub
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("submission for request %d not found", requestID)
}

func (s *service) ListSubmissions(tenantID, requestID uint64, page, pageSize int) ([]*DataSubmission, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []*DataSubmission
	for _, sub := range s.submissions {
		if sub.TenantID != tenantID {
			continue
		}
		if requestID != 0 && sub.RequestID != requestID {
			continue
		}
		cp := *sub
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
		return []*DataSubmission{}, total, nil
	}
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}

func (s *service) ValidateSubmission(id uint64, validatorOrgID uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, ok := s.submissions[id]
	if !ok {
		return fmt.Errorf("submission %d not found", id)
	}
	sub.Status = StatusValidated
	sub.ValidatedBy = fmt.Sprintf("%d", validatorOrgID)
	now := time.Now().UTC()
	sub.ValidatedAt = &now
	sub.UpdatedAt = now

	// update request status
	if req, exists := s.requests[sub.RequestID]; exists {
		if req.Status == StatusSubmitted {
			req.Status = StatusValidated
			req.UpdatedAt = now
		}
	}
	return nil
}

func (s *service) RejectSubmission(id uint64, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, ok := s.submissions[id]
	if !ok {
		return fmt.Errorf("submission %d not found", id)
	}
	sub.Status = StatusRejected
	if sub.ValidationErrors == nil {
		sub.ValidationErrors = []ValidationIssue{}
	}
	sub.ValidationErrors = append(sub.ValidationErrors, ValidationIssue{
		Field:   "global",
		Issue:   reason,
		Suggestion: "请修改后重新提交",
	})
	sub.UpdatedAt = time.Now().UTC()

	if req, exists := s.requests[sub.RequestID]; exists {
		if req.Status == StatusSubmitted {
			req.Status = StatusRejected
			req.UpdatedAt = sub.UpdatedAt
		}
	}
	return nil
}

// --- Validation Rules ---

func (s *service) CreateValidationRule(rule *ValidationRule) (*ValidationRule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if rule.ID == 0 {
		rule.ID = newID(&s.nextRID_)
	}
	now := time.Now().UTC()
	rule.CreatedAt = now
	if rule.IsActive {
		rule.IsActive = true
	}
	s.rules[rule.ID] = rule
	return rule, nil
}

func (s *service) GetValidationRule(id uint64) (*ValidationRule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rule, ok := s.rules[id]
	if !ok {
		return nil, fmt.Errorf("validation rule %d not found", id)
	}
	cp := *rule
	return &cp, nil
}

func (s *service) ListValidationRules(tenantID uint64) ([]*ValidationRule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	// In production, rules would be tenant-scoped; here return all active rules.
	var result []*ValidationRule
	for _, rule := range s.rules {
		if !rule.IsActive {
			continue
		}
		cp := *rule
		result = append(result, &cp)
	}
	return result, nil
}

func (s *service) UpdateValidationRule(id uint64, updates map[string]interface{}) (*ValidationRule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rule, ok := s.rules[id]
	if !ok {
		return nil, fmt.Errorf("validation rule %d not found", id)
	}
	for k, v := range updates {
		switch k {
		case "name":
			rule.Name = v.(string)
		case "field":
			rule.Field = v.(string)
		case "rule_type":
			rule.RuleType = v.(string)
		case "pattern":
			rule.Pattern = v.(string)
		case "is_active":
			rule.IsActive = v.(bool)
		}
	}
	return rule, nil
}

func (s *service) DeleteValidationRule(id uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rules[id]; !ok {
		return fmt.Errorf("validation rule %d not found", id)
	}
	delete(s.rules, id)
	return nil
}

// --- Validation Execution ---

func (s *service) ValidateSubmissionData(sub *DataSubmission, rules []*ValidationRule) []ValidationIssue {
	var issues []ValidationIssue
	for _, rule := range rules {
		if !rule.IsActive {
			continue
		}
		val, ok := sub.Responses[rule.Field]
		if !ok && rule.RuleType == "required" {
			issues = append(issues, ValidationIssue{
				Field:      rule.Field,
				Issue:      fmt.Sprintf("字段 %s 为空", rule.Field),
				Suggestion: "请填写必填字段",
			})
			continue
		}
		if !ok {
			continue
		}
		switch rule.RuleType {
		case "range":
			if num, ok := val.(float64); ok {
				if rule.MinValue != nil && num < *rule.MinValue {
					issues = append(issues, ValidationIssue{
						Field:      rule.Field,
						Issue:      fmt.Sprintf("%s 值 %.4f 小于最小值 %.4f", rule.Field, num, *rule.MinValue),
						Suggestion: fmt.Sprintf("请确保 %s >= %.4f", rule.Field, *rule.MinValue),
					})
				}
				if rule.MaxValue != nil && num > *rule.MaxValue {
					issues = append(issues, ValidationIssue{
						Field:      rule.Field,
						Issue:      fmt.Sprintf("%s 值 %.4f 超过最大值 %.4f", rule.Field, num, *rule.MaxValue),
						Suggestion: fmt.Sprintf("请确保 %s <= %.4f", rule.Field, *rule.MaxValue),
					})
				}
			}
		case "enum":
			found := false
			for _, ev := range rule.EnumValues {
				if fmt.Sprintf("%v", val) == ev {
					found = true
					break
				}
			}
			if !found {
				issues = append(issues, ValidationIssue{
					Field:      rule.Field,
					Issue:      fmt.Sprintf("%s 值 %v 不在允许枚举中", rule.Field, val),
					Suggestion: fmt.Sprintf("允许值: %v", rule.EnumValues),
				})
			}
		}
	}
	return issues
}

func (s *service) RunCrossFieldValidation(sub *DataSubmission, rules []*ValidationRule) []ValidationIssue {
	var issues []ValidationIssue
	for _, rule := range rules {
		if rule.RuleType != "cross_field" || rule.CrossField == "" {
			continue
		}
		val, ok1 := sub.Responses[rule.Field]
		cval, ok2 := sub.Responses[rule.CrossField]
		if !ok1 || !ok2 {
			continue
		}
		n1, e1 := toFloat(val)
		n2, e2 := toFloat(cval)
		if e1 != nil || e2 != nil {
			continue
		}
		switch rule.CrossOp {
		case "gte":
			if n1 < n2 {
				issues = append(issues, ValidationIssue{
					Field:      rule.Field,
					Issue:      fmt.Sprintf("%s (%.4f) 应 >= %s (%.4f)", rule.Field, n1, rule.CrossField, n2),
					Suggestion: "请检查两个字段的数据关系",
				})
			}
		case "lte":
			if n1 > n2 {
				issues = append(issues, ValidationIssue{
					Field:      rule.Field,
					Issue:      fmt.Sprintf("%s (%.4f) 应 <= %s (%.4f)", rule.Field, n1, rule.CrossField, n2),
					Suggestion: "请检查两个字段的数据关系",
				})
			}
		case "eq":
			if n1 != n2 {
				issues = append(issues, ValidationIssue{
					Field:      rule.Field,
					Issue:      fmt.Sprintf("%s (%.4f) 应等于 %s (%.4f)", rule.Field, n1, rule.CrossField, n2),
				})
			}
		}
	}
	return issues
}

func toFloat(v interface{}) (float64, error) {
	switch n := v.(type) {
	case float64:
		return n, nil
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	case string:
		var f float64
		// simple parse
		fmt.Sscanf(n, "%f", &f)
		return f, nil
	default:
		return 0, fmt.Errorf("not a number")
	}
}

// --- Statistics ---

func (s *service) GetSubmissionStats(tenantID uint64) map[string]int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	stats := map[string]int{
		"total":     0,
		"pending":   0,
		"submitted": 0,
		"validated": 0,
		"rejected":  0,
		"expired":   0,
	}
	for _, sub := range s.submissions {
		if sub.TenantID != tenantID {
			continue
		}
		stats["total"]++
		switch sub.Status {
		case StatusPending:
			stats["pending"]++
		case StatusSubmitted:
			stats["submitted"]++
		case StatusValidated:
			stats["validated"]++
		case StatusRejected:
			stats["rejected"]++
		case StatusExpired:
			stats["expired"]++
		}
	}
	return stats
}

func (s *service) GetSupplierDataQualityScore(supplierID uint64) (float64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sup, ok := s.suppliers[supplierID]
	if !ok {
		return 0, fmt.Errorf("supplier %d not found", supplierID)
	}
	return sup.DataQualityScore, nil
}

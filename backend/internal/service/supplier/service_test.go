// Package supplier test suite.
package supplier_test

import (
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/service/supplier"
	"github.com/stretchr/testify/require"
)

func TestCreateAndGetSupplier(t *testing.T) {
	svc := supplier.NewService()
	sup := &supplier.Supplier{
		TenantID:      1,
		Name:          "测试供应商",
		CompanyName:   "Test Co.",
		Email:         "test@example.com",
		Category:      "raw_material",
		ComplianceStatus: "compliant",
	}
	created, err := svc.CreateSupplier(sup)
	require.NoError(t, err)
	require.NotEmpty(t, created.ID)
	require.Equal(t, "测试供应商", created.Name)

	got, err := svc.GetSupplier(created.ID)
	require.NoError(t, err)
	require.Equal(t, created.ID, got.ID)
	require.Equal(t, created.Email, got.Email)
}

func TestListSuppliers(t *testing.T) {
	svc := supplier.NewService()
	svc.CreateSupplier(&supplier.Supplier{TenantID: 1, Name: "A", Category: "raw_material"})
	svc.CreateSupplier(&supplier.Supplier{TenantID: 1, Name: "B", Category: "pre_processor"})
	svc.CreateSupplier(&supplier.Supplier{TenantID: 2, Name: "C", Category: "raw_material"})

	list, total, err := svc.ListSuppliers(1, "", 1, 10)
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.Len(t, list, 2)

	list2, _, err := svc.ListSuppliers(1, "raw_material", 1, 10)
	require.NoError(t, err)
	require.Len(t, list2, 1)
}

func TestUpdateSupplier(t *testing.T) {
	svc := supplier.NewService()
	sup, _ := svc.CreateSupplier(&supplier.Supplier{TenantID: 1, Name: "Original"})
	updated, err := svc.UpdateSupplier(sup.ID, map[string]interface{}{"name": "Updated", "email": "new@example.com"})
	require.NoError(t, err)
	require.Equal(t, "Updated", updated.Name)
	require.Equal(t, "new@example.com", updated.Email)
}

func TestDeleteSupplier(t *testing.T) {
	svc := supplier.NewService()
	sup, _ := svc.CreateSupplier(&supplier.Supplier{TenantID: 1, Name: "ToDelete"})
	err := svc.DeleteSupplier(sup.ID)
	require.NoError(t, err)
	_, err = svc.GetSupplier(sup.ID)
	require.Error(t, err)
}

func TestCreateAndGetTemplate(t *testing.T) {
	svc := supplier.NewService()
	tpl := &supplier.DataRequestTemplate{
		Name:        "材料数据请求",
		Category:    "material",
		Description: "请求供应商提供材料成分数据",
		Fields: []supplier.FieldSpec{
			{Name: "material_type", Label: "材料类型", Type: "enum", Required: true, EnumValues: []string{"PE", "PP", "PET"}},
			{Name: "recycled_content", Label: "回收含量", Type: "number", Required: true, MinValue: ptrFloat64(0), MaxValue: ptrFloat64(100)},
		},
	}
	created, err := svc.CreateTemplate(tpl)
	require.NoError(t, err)
	require.NotEmpty(t, created.ID)

	got, err := svc.GetTemplate(created.ID)
	require.NoError(t, err)
	require.Equal(t, "材料数据请求", got.Name)
	require.Len(t, got.Fields, 2)
}

func TestCreateAndSubmitDataRequest(t *testing.T) {
	svc := supplier.NewService()
	sup, _ := svc.CreateSupplier(&supplier.Supplier{TenantID: 1, Name: "SupplierA"})
	req, _ := svc.CreateDataRequest(&supplier.DataRequest{
		TenantID:   1,
		SupplierID: sup.ID,
		Subject:    "季度材料数据更新",
		Priority:   supplier.PriorityHigh,
	})
	require.Equal(t, supplier.StatusPending, req.Status)
	require.NotEmpty(t, req.RequestToken)

	got, err := svc.GetDataRequest(req.ID)
	require.NoError(t, err)
	require.Equal(t, req.Status, got.Status)
}

func TestDataRequestListAndExpire(t *testing.T) {
	svc := supplier.NewService()
	svc.CreateDataRequest(&supplier.DataRequest{TenantID: 1, SupplierID: 1, Status: supplier.StatusPending})
	svc.CreateDataRequest(&supplier.DataRequest{TenantID: 1, SupplierID: 1, Status: supplier.StatusSubmitted})

	list, total, _ := svc.ListDataRequests(1, 0, "", 1, 10)
	require.Equal(t, 2, total)
	require.Len(t, list, 2)

	list2, _, _ := svc.ListDataRequests(1, 0, supplier.StatusPending, 1, 10)
	require.Len(t, list2, 1)
}

func TestSubmitAndValidateData(t *testing.T) {
	svc := supplier.NewService()
	sup, _ := svc.CreateSupplier(&supplier.Supplier{TenantID: 1, Name: "S"})
	req, _ := svc.CreateDataRequest(&supplier.DataRequest{TenantID: 1, SupplierID: sup.ID})

	sub, err := svc.SubmitData(&supplier.DataSubmission{
		RequestID:  req.ID,
		SupplierID: sup.ID,
		TenantID:   1,
		Responses: map[string]interface{}{
			"material_type":     "PE",
			"recycled_content":  45.5,
		},
	})
	require.NoError(t, err)
	require.Equal(t, supplier.StatusSubmitted, sub.Status)

	err = svc.ValidateSubmission(sub.ID, 100)
	require.NoError(t, err)

	got, _ := svc.GetSubmission(req.ID)
	require.Equal(t, supplier.StatusValidated, got.Status)
	require.NotNil(t, got.ValidatedAt)
}

func TestRejectDataSubmission(t *testing.T) {
	svc := supplier.NewService()
	sup, _ := svc.CreateSupplier(&supplier.Supplier{TenantID: 1, Name: "S"})
	req, _ := svc.CreateDataRequest(&supplier.DataRequest{TenantID: 1, SupplierID: sup.ID})

	sub, _ := svc.SubmitData(&supplier.DataSubmission{
		RequestID: req.ID, SupplierID: sup.ID, TenantID: 1,
		Responses: map[string]interface{}{"material_type": "INVALID"},
	})
	err := svc.RejectSubmission(sub.ID, "材料类型不合法")
	require.NoError(t, err)

	got, _ := svc.GetSubmission(req.ID)
	require.Equal(t, supplier.StatusRejected, got.Status)
	require.Len(t, got.ValidationErrors, 1)
}

func TestCreateAndRunValidationRules(t *testing.T) {
	svc := supplier.NewService()
	rule, _ := svc.CreateValidationRule(&supplier.ValidationRule{
		Name:       "回收含量范围",
		Field:      "recycled_content",
		RuleType:   "range",
		MinValue:   ptrFloat64(0),
		MaxValue:   ptrFloat64(100),
		IsActive:   true,
	})
	require.NotEmpty(t, rule.ID)

	sub := &supplier.DataSubmission{
		Responses: map[string]interface{}{
			"recycled_content": 150.0, // out of range
		},
	}
	rules, _ := svc.ListValidationRules(0)
	issues := svc.ValidateSubmissionData(sub, rules)
	require.NotEmpty(t, issues)
	require.Contains(t, issues[0].Issue, "超过最大值")
}

func TestCrossFieldValidation(t *testing.T) {
	svc := supplier.NewService()
	rule, _ := svc.CreateValidationRule(&supplier.ValidationRule{
		Name:       "重量一致性检查",
		Field:      "packaged_weight",
		RuleType:   "cross_field",
		CrossField: "net_weight",
		CrossOp:    "gte",
		IsActive:   true,
	})
	require.NotEmpty(t, rule.ID)

	sub := &supplier.DataSubmission{
		Responses: map[string]interface{}{
			"packaged_weight": 5.0,
			"net_weight":      10.0, // packaged < net → invalid
		},
	}
	rules, _ := svc.ListValidationRules(0)
	issues := svc.RunCrossFieldValidation(sub, rules)
	require.NotEmpty(t, issues)
	require.Contains(t, issues[0].Issue, "应 >=")
}

func TestSubmissionStats(t *testing.T) {
	svc := supplier.NewService()
	svc.SubmitData(&supplier.DataSubmission{TenantID: 1, Status: supplier.StatusSubmitted})
	svc.SubmitData(&supplier.DataSubmission{TenantID: 1, Status: supplier.StatusValidated})
	svc.SubmitData(&supplier.DataSubmission{TenantID: 1, Status: supplier.StatusRejected})
	svc.SubmitData(&supplier.DataSubmission{TenantID: 2, Status: supplier.StatusSubmitted})

	stats := svc.GetSubmissionStats(1)
	require.Equal(t, 3, stats["total"])
	require.Equal(t, 1, stats["submitted"])
	require.Equal(t, 1, stats["validated"])
	require.Equal(t, 1, stats["rejected"])
	require.Equal(t, 0, stats["expired"])
}

func TestSupplierDataQualityScore(t *testing.T) {
	svc := supplier.NewService()
	svc.CreateSupplier(&supplier.Supplier{TenantID: 1, Name: "Q", DataQualityScore: 4.5})
	score, err := svc.GetSupplierDataQualityScore(1)
	require.NoError(t, err)
	require.Equal(t, 4.5, score)

	_, err = svc.GetSupplierDataQualityScore(999)
	require.Error(t, err)
}

func TestListTemplates(t *testing.T) {
	svc := supplier.NewService()
	svc.CreateTemplate(&supplier.DataRequestTemplate{
		Name: "Template A",
		Category: "material",
	})
	svc.CreateTemplate(&supplier.DataRequestTemplate{
		Name: "Template B",
		Category: "carbon",
	})

	templates, err := svc.ListTemplates(1)
	require.NoError(t, err)
	require.Len(t, templates, 2)
}

func TestSetDefaultTemplate(t *testing.T) {
	svc := supplier.NewService()
	tpl, _ := svc.CreateTemplate(&supplier.DataRequestTemplate{Name: "Default Template"})

	err := svc.SetDefaultTemplate(tpl.ID, 1)
	require.NoError(t, err)
}

func TestSetDefaultTemplate_NotFound(t *testing.T) {
	svc := supplier.NewService()

	err := svc.SetDefaultTemplate(999, 1)
	require.Error(t, err)
}

func TestUpdateDataRequestStatus(t *testing.T) {
	svc := supplier.NewService()
	svc.CreateSupplier(&supplier.Supplier{TenantID: 1, Name: "Supplier"})
	req, _ := svc.CreateDataRequest(&supplier.DataRequest{
		TenantID: 1,
		Subject:  "Test Request",
	})

	err := svc.UpdateDataRequestStatus(req.ID, supplier.StatusSubmitted)
	require.NoError(t, err)

	got, err := svc.GetDataRequest(req.ID)
	require.NoError(t, err)
	require.Equal(t, supplier.StatusSubmitted, got.Status)
}

func TestExpireOldDataRequests(t *testing.T) {
	svc := supplier.NewService()
	svc.CreateSupplier(&supplier.Supplier{TenantID: 1, Name: "Supplier"})

	// Create a pending request with far future expiry
	validExpiresAt := time.Now().Add(48 * time.Hour)
	svc.CreateDataRequest(&supplier.DataRequest{
		TenantID: 1,
		Subject:  "Valid Request",
		ExpiresAt: validExpiresAt,
	})

	// Manually mark one request as expired (simulating past behavior)
	req, _ := svc.CreateDataRequest(&supplier.DataRequest{
		TenantID: 1,
		Subject:  "To Expire",
		ExpiresAt: validExpiresAt,
	})

	// Manually set to expired status
	_ = svc.UpdateDataRequestStatus(req.ID, supplier.StatusExpired)

	// Now expire old requests - should not find any because we set it manually
	count := svc.ExpireOldDataRequests(1)
	require.Equal(t, 0, count)
}

func TestListSubmissions(t *testing.T) {
	svc := supplier.NewService()
	svc.CreateSupplier(&supplier.Supplier{TenantID: 1, Name: "Supplier"})
	req, _ := svc.CreateDataRequest(&supplier.DataRequest{
		TenantID: 1,
		Subject:  "Test Request",
	})
	svc.SubmitData(&supplier.DataSubmission{
		TenantID: 1,
		RequestID: req.ID,
		SupplierID: 1,
	})
	svc.SubmitData(&supplier.DataSubmission{
		TenantID: 1,
		RequestID: req.ID,
		SupplierID: 1,
	})

	subs, total, err := svc.ListSubmissions(1, req.ID, 1, 10)
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.Len(t, subs, 2)
}

func TestGetValidationRule(t *testing.T) {
	svc := supplier.NewService()
	rule, _ := svc.CreateValidationRule(&supplier.ValidationRule{
		Name: "Test Rule",
		Field: "material_type",
		RuleType: "required",
		IsActive: true,
	})

	got, err := svc.GetValidationRule(rule.ID)
	require.NoError(t, err)
	require.Equal(t, rule.Name, got.Name)
}

func TestGetValidationRule_NotFound(t *testing.T) {
	svc := supplier.NewService()

	_, err := svc.GetValidationRule(999)
	require.Error(t, err)
}

func TestUpdateValidationRule(t *testing.T) {
	svc := supplier.NewService()
	rule, _ := svc.CreateValidationRule(&supplier.ValidationRule{
		Name: "Original",
		Field: "material_type",
		RuleType: "required",
		IsActive: true,
	})

	updated, err := svc.UpdateValidationRule(rule.ID, map[string]interface{}{
		"name": "Updated",
		"is_active": false,
	})
	require.NoError(t, err)
	require.Equal(t, "Updated", updated.Name)
	require.False(t, updated.IsActive)
}

func TestDeleteValidationRule(t *testing.T) {
	svc := supplier.NewService()
	rule, _ := svc.CreateValidationRule(&supplier.ValidationRule{
		Name: "To Delete",
		Field: "material_type",
		RuleType: "required",
		IsActive: true,
	})

	err := svc.DeleteValidationRule(rule.ID)
	require.NoError(t, err)

	_, err = svc.GetValidationRule(rule.ID)
	require.Error(t, err)
}

func ptrFloat64(f float64) *float64 { return &f }

// TestUpdateSupplier_AllFields covers all update cases in the switch statement.
func TestUpdateSupplier_AllFields(t *testing.T) {
	svc := supplier.NewService()
	sup, _ := svc.CreateSupplier(&supplier.Supplier{
		TenantID: 1, Name: "Original", CompanyName: "Orig Co",
		ContactPerson: "John", Email: "old@example.com", Phone: "123",
		Address: "123 Main St", Country: "US", City: "NYC",
		Category: "raw_material", Rating: 3.0,
		ComplianceStatus: "pending",
	})

	updated, err := svc.UpdateSupplier(sup.ID, map[string]interface{}{
		"name": "Updated", "company_name": "Updated Co",
		"contact_person": "Jane", "email": "new@example.com",
		"phone": "456", "address": "456 Oak Ave",
		"country": "CA", "city": "Toronto",
		"category": "recycler", "rating": 4.5,
		"compliance_status": "compliant",
	})
	require.NoError(t, err)
	require.Equal(t, "Updated", updated.Name)
	require.Equal(t, "Updated Co", updated.CompanyName)
	require.Equal(t, "Jane", updated.ContactPerson)
	require.Equal(t, "new@example.com", updated.Email)
	require.Equal(t, "456", updated.Phone)
	require.Equal(t, "456 Oak Ave", updated.Address)
	require.Equal(t, "CA", updated.Country)
	require.Equal(t, "Toronto", updated.City)
	require.Equal(t, "recycler", updated.Category)
	require.Equal(t, 4.5, updated.Rating)
	require.Equal(t, "compliant", updated.ComplianceStatus)
}

// TestUpdateSupplier_NotFound verifies error for non-existent supplier.
func TestUpdateSupplier_NotFound(t *testing.T) {
	svc := supplier.NewService()
	_, err := svc.UpdateSupplier(999, map[string]interface{}{"name": "X"})
	require.Error(t, err)
}

// TestListDataRequests_NotFound verifies list with non-existent tenant.
func TestListDataRequests_NotFound(t *testing.T) {
	svc := supplier.NewService()
	list, total, err := svc.ListDataRequests(999, 0, "", 1, 10)
	require.NoError(t, err)
	require.Equal(t, 0, total)
	require.Len(t, list, 0)
}

// TestListSubmissions_NotFound verifies list with non-existent tenant.
func TestListSubmissions_NotFound(t *testing.T) {
	svc := supplier.NewService()
	list, total, err := svc.ListSubmissions(999, 0, 1, 10)
	require.NoError(t, err)
	require.Equal(t, 0, total)
	require.Len(t, list, 0)
}

// TestValidateSubmissionData_NilResponses covers nil responses map.
func TestValidateSubmissionData_NilResponses(t *testing.T) {
	svc := supplier.NewService()
	rule, _ := svc.CreateValidationRule(&supplier.ValidationRule{
		Name:       "必填字段",
		Field:      "material_type",
		RuleType:   "required",
		IsActive:   true,
	})
	require.NotEmpty(t, rule.ID)

	sub := &supplier.DataSubmission{
		Responses: nil,
	}
	issues := svc.ValidateSubmissionData(sub, []*supplier.ValidationRule{rule})
	require.Len(t, issues, 1)
	require.Contains(t, issues[0].Issue, "为空")
}

// TestValidateSubmissionData_EnumValidation covers enum rule type.
func TestValidateSubmissionData_EnumValidation(t *testing.T) {
	svc := supplier.NewService()
	rule, _ := svc.CreateValidationRule(&supplier.ValidationRule{
		Name:       "材料类型枚举",
		Field:      "material_type",
		RuleType:   "enum",
		EnumValues: []string{"PE", "PP", "PET"},
		IsActive:   true,
	})
	require.NotEmpty(t, rule.ID)

	sub := &supplier.DataSubmission{
		Responses: map[string]interface{}{
			"material_type": "INVALID",
		},
	}
	issues := svc.ValidateSubmissionData(sub, []*supplier.ValidationRule{rule})
	require.NotEmpty(t, issues)
	require.Contains(t, issues[0].Issue, "不在允许枚举中")
}

// TestRunCrossFieldValidation_Eq covers eq cross-field operator.
func TestRunCrossFieldValidation_Eq(t *testing.T) {
	svc := supplier.NewService()
	rule, _ := svc.CreateValidationRule(&supplier.ValidationRule{
		Name:       "重量一致性检查",
		Field:      "gross_weight",
		RuleType:   "cross_field",
		CrossField: "net_weight",
		CrossOp:    "eq",
		IsActive:   true,
	})
	require.NotEmpty(t, rule.ID)

	sub := &supplier.DataSubmission{
		Responses: map[string]interface{}{
			"gross_weight": 10.0,
			"net_weight":   8.0, // gross != net → invalid
		},
	}
	issues := svc.RunCrossFieldValidation(sub, []*supplier.ValidationRule{rule})
	require.NotEmpty(t, issues)
	require.Contains(t, issues[0].Issue, "应等于")
}

// TestRunCrossFieldValidation_Lte covers lte cross-field operator.
func TestRunCrossFieldValidation_Lte(t *testing.T) {
	svc := supplier.NewService()
	rule, _ := svc.CreateValidationRule(&supplier.ValidationRule{
		Name:       "净重不超过毛重",
		Field:      "net_weight",
		RuleType:   "cross_field",
		CrossField: "gross_weight",
		CrossOp:    "lte",
		IsActive:   true,
	})
	require.NotEmpty(t, rule.ID)

	sub := &supplier.DataSubmission{
		Responses: map[string]interface{}{
			"net_weight":   15.0,
			"gross_weight": 10.0, // net > gross → invalid
		},
	}
	issues := svc.RunCrossFieldValidation(sub, []*supplier.ValidationRule{rule})
	require.NotEmpty(t, issues)
	require.Contains(t, issues[0].Issue, "应 <=")
}

// TestUpdateValidationRule_CoversAllCases tests all update fields.
func TestUpdateValidationRule_CoversAllCases(t *testing.T) {
	svc := supplier.NewService()
	rule, _ := svc.CreateValidationRule(&supplier.ValidationRule{
		Name:       "Original",
		Field:      "material_type",
		RuleType:   "required",
		IsActive:   true,
	})
	require.NotEmpty(t, rule.ID)

	updated, err := svc.UpdateValidationRule(rule.ID, map[string]interface{}{
		"name":        "Updated",
		"field":       "new_field",
		"rule_type":   "range",
		"pattern":     "^[A-Z]+$",
		"is_active":   false,
	})
	require.NoError(t, err)
	require.Equal(t, "Updated", updated.Name)
	require.Equal(t, "new_field", updated.Field)
	require.Equal(t, "range", updated.RuleType)
	require.Equal(t, "^[A-Z]+$", updated.Pattern)
	require.False(t, updated.IsActive)
}

// TestToDeleteSupplierCovered covers the DeleteSupplier error path.
func TestDeleteSupplier_NotFound(t *testing.T) {
	svc := supplier.NewService()
	err := svc.DeleteSupplier(999)
	require.Error(t, err)
}

// TestExpireOldDataRequests_Active covers the case where no requests expire.
func TestExpireOldDataRequests_Active(t *testing.T) {
	svc := supplier.NewService()
	svc.CreateDataRequest(&supplier.DataRequest{
		TenantID:  1,
		Subject:   "Active Request",
		Status:    supplier.StatusPending,
		ExpiresAt: time.Now().Add(48 * time.Hour), // future expiry
	})

	count := svc.ExpireOldDataRequests(1)
	require.Equal(t, 0, count)
}

// TestSubmitData_CoversNilResponses covers nil responses initialization.
func TestSubmitData_CoversNilResponses(t *testing.T) {
	svc := supplier.NewService()
	sup, _ := svc.CreateSupplier(&supplier.Supplier{TenantID: 1, Name: "S"})
	req, _ := svc.CreateDataRequest(&supplier.DataRequest{
		TenantID:   1,
		SupplierID: sup.ID,
	})

	// Submit with nil responses (should be initialized)
	sub, err := svc.SubmitData(&supplier.DataSubmission{
		RequestID:  req.ID,
		SupplierID: sup.ID,
		TenantID:   1,
		Responses:  nil,
	})
	require.NoError(t, err)
	require.NotNil(t, sub.Responses)
	require.Equal(t, supplier.StatusSubmitted, sub.Status)
}

// TestGetSubmission_NotFound covers not found case.
func TestGetSubmission_NotFound(t *testing.T) {
	svc := supplier.NewService()
	_, err := svc.GetSubmission(999)
	require.Error(t, err)
}

// TestGetSupplier_NotFound covers not found case.
func TestGetSupplier_NotFound(t *testing.T) {
	svc := supplier.NewService()
	_, err := svc.GetSupplier(999)
	require.Error(t, err)
}

// TestGetTemplate_NotFound covers not found case.
func TestGetTemplate_NotFound(t *testing.T) {
	svc := supplier.NewService()
	_, err := svc.GetTemplate(999)
	require.Error(t, err)
}

// TestGetDataRequest_NotFound covers not found case.
func TestGetDataRequest_NotFound(t *testing.T) {
	svc := supplier.NewService()
	_, err := svc.GetDataRequest(999)
	require.Error(t, err)
}

// TestValidateSubmission_NotFound covers not found case.
func TestValidateSubmission_NotFound(t *testing.T) {
	svc := supplier.NewService()
	err := svc.ValidateSubmission(999, 1)
	require.Error(t, err)
}

// TestRejectSubmission_NotFound covers not found case.
func TestRejectSubmission_NotFound(t *testing.T) {
	svc := supplier.NewService()
	err := svc.RejectSubmission(999, "reason")
	require.Error(t, err)
}

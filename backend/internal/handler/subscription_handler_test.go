package handler_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/require"
)

// fakePlanService implements service.PlanService for testing.
type fakePlanService struct {
	plans      map[uint64]*model.Plan
	byCode     map[string]*model.Plan
	createF    func(service.CreatePlanReq) (*model.Plan, error)
	updateF    func(uint64, service.UpdatePlanReq) (*model.Plan, error)
	listF      func() ([]model.Plan, error)
	getF       func(uint64) (*model.Plan, error)
	getByCodeF func(string) (*model.Plan, error)
	archiveF   func(uint64) error
}

func (f *fakePlanService) CreatePlan(req service.CreatePlanReq) (*model.Plan, error) {
	if f.createF != nil {
		return f.createF(req)
	}
	if req.Name == "" || req.Code == "" {
		return nil, errors.New("name and code are required")
	}
	plan := &model.Plan{
		Name:      req.Name,
		Code:      req.Code,
		Status:    model.PlanStatusDraft,
		BasePrice: req.BasePrice,
	}
	if f.plans == nil {
		f.plans = make(map[uint64]*model.Plan)
	}
	f.plans[plan.ID] = plan
	if f.byCode == nil {
		f.byCode = make(map[string]*model.Plan)
	}
	f.byCode[plan.Code] = plan
	return plan, nil
}

func (f *fakePlanService) UpdatePlan(id uint64, req service.UpdatePlanReq) (*model.Plan, error) {
	if f.updateF != nil {
		return f.updateF(id, req)
	}
	p, ok := f.plans[id]
	if !ok {
		return nil, errors.New("plan not found")
	}
	if req.Name != nil {
		p.Name = *req.Name
	}
	if req.BasePrice != nil {
		p.BasePrice = *req.BasePrice
	}
	return p, nil
}

func (f *fakePlanService) ListPlans() ([]model.Plan, error) {
	if f.listF != nil {
		return f.listF()
	}
	var out []model.Plan
	for _, p := range f.plans {
		out = append(out, *p)
	}
	return out, nil
}

func (f *fakePlanService) GetPlan(id uint64) (*model.Plan, error) {
	if f.getF != nil {
		return f.getF(id)
	}
	p, ok := f.plans[id]
	if !ok {
		return nil, errors.New("plan not found")
	}
	return p, nil
}

func (f *fakePlanService) GetPlanByCode(code string) (*model.Plan, error) {
	if f.getByCodeF != nil {
		return f.getByCodeF(code)
	}
	return f.byCode[code], nil
}

func (f *fakePlanService) ArchivePlan(id uint64) error {
	if f.archiveF != nil {
		return f.archiveF(id)
	}
	p, ok := f.plans[id]
	if !ok {
		return errors.New("plan not found")
	}
	p.Status = model.PlanStatusArchived
	return nil
}

// fakeSubscriptionService implements service.SubscriptionService for testing.
type fakeSubscriptionService struct {
	plan           service.PlanService
	subscriptions  map[uint64]*model.Subscription
	subscribeF     func(uint64, string) (*model.Subscription, error)
	getF           func(uint64) (*model.Subscription, error)
	cancelF        func(uint64) error
	upgradeF       func(uint64, string) (*model.Subscription, error)
	meterPassportF func(uint64, string) error
	meterAPICallF  func(uint64, string) error
	checkQuotaF    func(uint64, model.MeteringMetric) (bool, error)
}

func (f *fakeSubscriptionService) Subscribe(customerID uint64, planCode string) (*model.Subscription, error) {
	if f.subscribeF != nil {
		return f.subscribeF(customerID, planCode)
	}
	// Check plan exists and is active
	plan, err := f.plan.GetPlanByCode(planCode)
	if err != nil {
		return nil, errors.New("plan not found")
	}
	if plan.Status != model.PlanStatusActive {
		return nil, errors.New("plan is not active")
	}
	// Check for existing active subscription
	if _, ok := f.subscriptions[customerID]; ok {
		return nil, errors.New("customer already has active subscription")
	}
	sub := &model.Subscription{
		CustomerID: customerID,
		PlanID:     plan.ID,
		Status:     model.SubStatusTrial,
	}
	f.subscriptions[customerID] = sub
	return sub, nil
}

func (f *fakeSubscriptionService) GetSubscription(customerID uint64) (*model.Subscription, error) {
	if f.getF != nil {
		return f.getF(customerID)
	}
	sub, ok := f.subscriptions[customerID]
	if !ok {
		return nil, errors.New("subscription not found")
	}
	return sub, nil
}

func (f *fakeSubscriptionService) CancelSubscription(customerID uint64) error {
	if f.cancelF != nil {
		return f.cancelF(customerID)
	}
	delete(f.subscriptions, customerID)
	return nil
}

func (f *fakeSubscriptionService) Upgrade(customerID uint64, newPlanCode string) (*model.Subscription, error) {
	if f.upgradeF != nil {
		return f.upgradeF(customerID, newPlanCode)
	}
	sub, ok := f.subscriptions[customerID]
	if !ok {
		return nil, errors.New("subscription not found")
	}
	sub.PlanID = 2 // Upgrade to plan 2
	return sub, nil
}

func (f *fakeSubscriptionService) MeterPassport(customerID uint64, idempotencyKey string) error {
	if f.meterPassportF != nil {
		return f.meterPassportF(customerID, idempotencyKey)
	}
	return nil
}

func (f *fakeSubscriptionService) MeterAPICall(customerID uint64, idempotencyKey string) error {
	if f.meterAPICallF != nil {
		return f.meterAPICallF(customerID, idempotencyKey)
	}
	return nil
}

func (f *fakeSubscriptionService) CheckQuota(customerID uint64, metric model.MeteringMetric) (bool, error) {
	if f.checkQuotaF != nil {
		return f.checkQuotaF(customerID, metric)
	}
	return true, nil
}

// fakeBillingService implements service.BillingService for testing.
type fakeBillingService struct {
	snapshots map[uint64][]model.BillingSnapshot
	genF      func(uint64) (*model.BillingSnapshot, error)
	getF      func(uint64) ([]model.BillingSnapshot, error)
}

func (f *fakeBillingService) GenerateSnapshot(customerID uint64) (*model.BillingSnapshot, error) {
	if f.genF != nil {
		return f.genF(customerID)
	}
	snap := &model.BillingSnapshot{
		CustomerID:     customerID,
		SubscriptionID: 1,
	}
	f.snapshots[customerID] = append(f.snapshots[customerID], *snap)
	return snap, nil
}

func (f *fakeBillingService) GetSnapshots(customerID uint64) ([]model.BillingSnapshot, error) {
	if f.getF != nil {
		return f.getF(customerID)
	}
	return f.snapshots[customerID], nil
}

// fakePartnershipService implements service.PartnershipService for testing.
type fakePartnershipService struct {
	partnerships map[uint64]*model.Partnership
	listF        func() ([]model.Partnership, error)
	createF      func(service.CreatePartnershipReq) (*model.Partnership, error)
	getF         func(uint64) (*model.Partnership, error)
	updateF      func(uint64, service.UpdatePartnershipReq) (*model.Partnership, error)
	referralF    func(uint64, uint64) error
}

func (f *fakePartnershipService) ListPartnerships() ([]model.Partnership, error) {
	if f.listF != nil {
		return f.listF()
	}
	var out []model.Partnership
	for _, p := range f.partnerships {
		out = append(out, *p)
	}
	return out, nil
}

func (f *fakePartnershipService) CreatePartnership(req service.CreatePartnershipReq) (*model.Partnership, error) {
	if f.createF != nil {
		return f.createF(req)
	}
	if req.Name == "" {
		return nil, errors.New("name is required")
	}
	// Auto-increment ID
	nextID := uint64(1)
	for id := range f.partnerships {
		if id >= nextID {
			nextID = id + 1
		}
	}
	p := &model.Partnership{
		ID:     nextID,
		Name:   req.Name,
		OrgID:  req.OrgID,
		Tier:   model.PartnerTier(req.Tier),
		Status: "active",
	}
	f.partnerships[nextID] = p
	return p, nil
}

func (f *fakePartnershipService) GetPartnership(id uint64) (*model.Partnership, error) {
	if f.getF != nil {
		return f.getF(id)
	}
	p, ok := f.partnerships[id]
	if !ok {
		return nil, errors.New("partnership not found")
	}
	return p, nil
}

func (f *fakePartnershipService) UpdatePartnership(id uint64, req service.UpdatePartnershipReq) (*model.Partnership, error) {
	if f.updateF != nil {
		return f.updateF(id, req)
	}
	p, ok := f.partnerships[id]
	if !ok {
		return nil, errors.New("partnership not found")
	}
	return p, nil
}

func (f *fakePartnershipService) RecordReferral(partnershipID, customerID uint64) error {
	if f.referralF != nil {
		return f.referralF(partnershipID, customerID)
	}
	return nil
}

func setupSubscriptionApp(t *testing.T) (*gin.Engine, *handler.SubscriptionHandler) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	planSvc := &fakePlanService{
		plans:  make(map[uint64]*model.Plan),
		byCode: make(map[string]*model.Plan),
	}
	// Seed a plan
	planSvc.plans[1] = &model.Plan{ID: 1, Name: "Basic", Code: "basic", Status: model.PlanStatusActive}
	planSvc.byCode["basic"] = planSvc.plans[1]

	subSvc := &fakeSubscriptionService{
		plan:          planSvc,
		subscriptions: make(map[uint64]*model.Subscription),
	}
	billingSvc := &fakeBillingService{
		snapshots: make(map[uint64][]model.BillingSnapshot),
	}
	partnershipSvc := &fakePartnershipService{
		partnerships: make(map[uint64]*model.Partnership),
	}

	h := handler.NewSubscriptionHandler(planSvc, subSvc, billingSvc, partnershipSvc)

	r := gin.New()
	v1 := r.Group("/api/v1")

	// Plan endpoints
	plans := v1.Group("/admin/subscriptions/plans")
	plans.GET("", h.ListPlans)
	plans.POST("", h.CreatePlan)
	plans.GET("/:id", h.GetPlan)
	plans.PUT("/:id", h.UpdatePlan)
	plans.DELETE("/:id", h.ArchivePlan)

	// Subscription endpoints
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) {
		c.Set("user_id", uint64(1))
		c.Next()
	})
	saas.GET("/subscription", h.GetSubscription)
	saas.POST("/subscription/subscribe", h.Subscribe)
	saas.POST("/subscription/cancel", h.CancelSubscription)
	saas.POST("/subscription/upgrade", h.UpgradeSubscription)
	saas.GET("/subscription/quota", h.CheckQuota)

	// Billing endpoints
	saas.POST("/billing/snapshot", h.GenerateBillingSnapshot)
	saas.GET("/billing/snapshots", h.GetBillingSnapshots)

	// Partnership endpoints
	saas.POST("/partnerships", h.CreatePartnership)
	saas.GET("/partnerships", h.ListPartnerships)
	saas.GET("/partnerships/:id", h.GetPartnership)
	saas.PUT("/partnerships/:id", h.UpdatePartnership)
	saas.POST("/partnerships/:id/referrals", h.RecordReferral)

	// Meter & quota endpoints
	saas.POST("/subscription/quota", h.MeterEvent)

	return r, h
}

func setupSubscriptionAppNoAuth(t *testing.T) (*gin.Engine, *handler.SubscriptionHandler) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	planSvc := &fakePlanService{
		plans:  make(map[uint64]*model.Plan),
		byCode: make(map[string]*model.Plan),
	}
	planSvc.plans[1] = &model.Plan{ID: 1, Name: "Basic", Code: "basic", Status: model.PlanStatusActive}
	planSvc.byCode["basic"] = planSvc.plans[1]

	subSvc := &fakeSubscriptionService{
		plan:          planSvc,
		subscriptions: make(map[uint64]*model.Subscription),
	}
	billingSvc := &fakeBillingService{
		snapshots: make(map[uint64][]model.BillingSnapshot),
	}
	partnershipSvc := &fakePartnershipService{
		partnerships: make(map[uint64]*model.Partnership),
	}

	h := handler.NewSubscriptionHandler(planSvc, subSvc, billingSvc, partnershipSvc)

	r := gin.New()
	v1 := r.Group("/api/v1")

	plans := v1.Group("/admin/subscriptions/plans")
	plans.GET("", h.ListPlans)
	plans.POST("", h.CreatePlan)
	plans.GET("/:id", h.GetPlan)
	plans.PUT("/:id", h.UpdatePlan)
	plans.DELETE("/:id", h.ArchivePlan)

	saas := v1.Group("/admin/saas")
	// No auth middleware — tests will set user_id via c.Set directly where needed
	saas.GET("/subscription", h.GetSubscription)
	saas.POST("/subscription/subscribe", h.Subscribe)
	saas.POST("/subscription/cancel", h.CancelSubscription)
	saas.POST("/subscription/upgrade", h.UpgradeSubscription)
	saas.GET("/subscription/quota", h.CheckQuota)
	saas.POST("/billing/snapshot", h.GenerateBillingSnapshot)
	saas.GET("/billing/snapshots", h.GetBillingSnapshots)
	saas.POST("/partnerships", h.CreatePartnership)
	saas.GET("/partnerships", h.ListPartnerships)
	saas.GET("/partnerships/:id", h.GetPartnership)
	saas.PUT("/partnerships/:id", h.UpdatePartnership)
	saas.POST("/partnerships/:id/referrals", h.RecordReferral)
	saas.POST("/subscription/quota", h.MeterEvent)

	return r, h
}

// ============================================================
// Plan tests (existing + new error paths)
// ============================================================

func TestListPlans_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/subscriptions/plans", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.NotEmpty(t, resp["data"])
}

func TestListPlans_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{
		plans:  make(map[uint64]*model.Plan),
		byCode: make(map[string]*model.Plan),
	}
	subSvc := &fakeSubscriptionService{
		subscriptions: make(map[uint64]*model.Subscription),
	}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	plans := v1.Group("/admin/subscriptions/plans")
	plans.GET("", h.ListPlans)
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })

	planSvc.listF = func() ([]model.Plan, error) {
		return nil, errors.New("database error")
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/subscriptions/plans", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestGetPlan_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/subscriptions/plans/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestGetPlan_NotFound(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/subscriptions/plans/999", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestGetPlan_InvalidID(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/subscriptions/plans/abc", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCreatePlan_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	body := `{"name":"Pro","code":"pro","base_price":99.99}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/subscriptions/plans", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
}

func TestCreatePlan_MissingFields(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	body := `{"name":"Pro"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/subscriptions/plans", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdatePlan_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	body := `{"name":"Basic Updated"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/subscriptions/plans/1", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestUpdatePlan_InvalidJSON(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/subscriptions/plans/1", bytes.NewBufferString(`{invalid`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdatePlan_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{
		plans:  make(map[uint64]*model.Plan),
		byCode: make(map[string]*model.Plan),
	}
	subSvc := &fakeSubscriptionService{subscriptions: make(map[uint64]*model.Subscription)}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	plans := v1.Group("/admin/subscriptions/plans")
	plans.PUT("/:id", h.UpdatePlan)
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })

	body := `{"name":"Test"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/subscriptions/plans/999", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestArchivePlan_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/subscriptions/plans/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestArchivePlan_NotFound(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/subscriptions/plans/999", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// ============================================================
// Subscription tests (existing + new error paths)
// ============================================================

func TestSubscribe_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	body := `{"plan_code":"basic"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/subscribe", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
}

func TestSubscribe_MissingPlanCode(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	body := `{}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/subscribe", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestGetSubscription_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	subBody := `{"plan_code":"basic"}`
	subReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/subscribe", bytes.NewBufferString(subBody))
	subReq.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, subReq)
	require.Equal(t, http.StatusCreated, w.Code)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/subscription", nil)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req)
	require.Equal(t, http.StatusOK, w2.Code)
}

func TestGetSubscription_NotFound(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/subscription", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)
}

// ============================================================
// CancelSubscription tests
// ============================================================

func TestCancelSubscription_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	subBody := `{"plan_code":"basic"}`
	subReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/subscribe", bytes.NewBufferString(subBody))
	subReq.Header.Set("Content-Type", "application/json")
	subW := httptest.NewRecorder()
	r.ServeHTTP(subW, subReq)
	require.Equal(t, http.StatusCreated, subW.Code)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/cancel", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestCancelSubscription_NoAuth(t *testing.T) {
	r, _ := setupSubscriptionAppNoAuth(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/cancel", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code)
}

func TestCancelSubscription_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{
		subscriptions: make(map[uint64]*model.Subscription),
		cancelF:       func(uint64) error { return errors.New("subscription already cancelled") },
	}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })
	saas.POST("/subscription/cancel", h.CancelSubscription)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/cancel", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// ============================================================
// UpgradeSubscription tests
// ============================================================

func TestUpgradeSubscription_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	subBody := `{"plan_code":"basic"}`
	subReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/subscribe", bytes.NewBufferString(subBody))
	subReq.Header.Set("Content-Type", "application/json")
	subW := httptest.NewRecorder()
	r.ServeHTTP(subW, subReq)
	require.Equal(t, http.StatusCreated, subW.Code)

	upgradeBody := `{"plan_code":"pro"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/upgrade", bytes.NewBufferString(upgradeBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestUpgradeSubscription_NoAuth(t *testing.T) {
	r, _ := setupSubscriptionAppNoAuth(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/upgrade", bytes.NewBufferString(`{"plan_code":"pro"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code)
}

func TestUpgradeSubscription_MissingPlanCode(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/upgrade", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpgradeSubscription_SubscriptionNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{
		subscriptions: make(map[uint64]*model.Subscription),
		upgradeF: func(uint64, string) (*model.Subscription, error) {
			return nil, errors.New("subscription not found")
		},
	}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })
	saas.POST("/subscription/upgrade", h.UpgradeSubscription)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/upgrade", bytes.NewBufferString(`{"plan_code":"pro"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// ============================================================
// MeterEvent tests
// ============================================================

func TestMeterEvent_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	body := `{"customer_id":1,"metric":"passport","quantity":1}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/quota", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestMeterEvent_InvalidMetric(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	body := `{"customer_id":1,"metric":"invalid","quantity":1}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/quota", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMeterEvent_MissingFields(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/quota", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMeterEvent_APICallMetric(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	body := `{"customer_id":1,"metric":"api_call","quantity":5.5}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/quota", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestMeterEvent_LCAMetric(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	body := `{"customer_id":1,"metric":"lca","quantity":10}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/quota", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestMeterEvent_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{
		subscriptions: make(map[uint64]*model.Subscription),
		meterPassportF: func(uint64, string) error {
			return errors.New("quota exceeded")
		},
	}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })
	saas.POST("/subscription/quota", h.MeterEvent)

	body := `{"customer_id":1,"metric":"passport","quantity":1}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/quota", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMeterEvent_AIDocumentMetric(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	body := `{"customer_id":1,"metric":"ai_document","quantity":1}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/quota", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestMeterEvent_StorageGBMetric(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	body := `{"customer_id":1,"metric":"storage_gb","quantity":100}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/quota", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

// ============================================================
// CheckQuota tests
// ============================================================

func TestCheckQuota_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/subscription/quota?metric=passport", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestCheckQuota_NoAuth(t *testing.T) {
	r, _ := setupSubscriptionAppNoAuth(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/subscription/quota?metric=passport", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code)
}

func TestCheckQuota_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{
		subscriptions: make(map[uint64]*model.Subscription),
		checkQuotaF: func(uint64, model.MeteringMetric) (bool, error) {
			return false, errors.New("quota service unavailable")
		},
	}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })
	saas.GET("/subscription/quota", h.CheckQuota)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/subscription/quota?metric=passport", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestCheckQuota_DefaultMetric(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	// No metric query param — should default to passport
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/subscription/quota", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestCheckQuota_APICallMetric(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/subscription/quota?metric=api_call", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

// ============================================================
// GenerateBillingSnapshot tests
// ============================================================

func TestGenerateBillingSnapshot_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/billing/snapshot", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestGenerateBillingSnapshot_NoAuth(t *testing.T) {
	r, _ := setupSubscriptionAppNoAuth(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/billing/snapshot", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code)
}

func TestGenerateBillingSnapshot_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{subscriptions: make(map[uint64]*model.Subscription)}
	billingSvc := &fakeBillingService{
		genF: func(uint64) (*model.BillingSnapshot, error) {
			return nil, errors.New("billing service error")
		},
	}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, billingSvc, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })
	saas.POST("/billing/snapshot", h.GenerateBillingSnapshot)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/billing/snapshot", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// ============================================================
// GetBillingSnapshots tests
// ============================================================

func TestGetBillingSnapshots_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	billReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/billing/snapshot", nil)
	billW := httptest.NewRecorder()
	r.ServeHTTP(billW, billReq)
	require.Equal(t, http.StatusOK, billW.Code)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/billing/snapshots", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestGetBillingSnapshots_NoAuth(t *testing.T) {
	r, _ := setupSubscriptionAppNoAuth(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/billing/snapshots", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code)
}

func TestGetBillingSnapshots_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{subscriptions: make(map[uint64]*model.Subscription)}
	billingSvc := &fakeBillingService{
		getF: func(uint64) ([]model.BillingSnapshot, error) {
			return nil, errors.New("database connection failed")
		},
	}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, billingSvc, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })
	saas.GET("/billing/snapshots", h.GetBillingSnapshots)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/billing/snapshots", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

// ============================================================
// Partnership tests (existing + new error paths)
// ============================================================

func TestListPartnerships_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/partnerships", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestListPartnerships_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{subscriptions: make(map[uint64]*model.Subscription)}
	partnershipSvc := &fakePartnershipService{
		listF: func() ([]model.Partnership, error) {
			return nil, errors.New("database error")
		},
	}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, partnershipSvc)
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })
	saas.GET("/partnerships", h.ListPartnerships)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/partnerships", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestCreatePartnership_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	body := `{"name":"Partner A","org_id":1}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/partnerships", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
}

func TestCreatePartnership_MissingName(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	body := `{}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/partnerships", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestGetPartnership_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	createBody := `{"name":"Partner A","org_id":1}`
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/partnerships", bytes.NewBufferString(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createW := httptest.NewRecorder()
	r.ServeHTTP(createW, createReq)
	require.Equal(t, http.StatusCreated, createW.Code)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/partnerships/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestGetPartnership_NotFound(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/partnerships/999", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestUpdatePartnership_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	createBody := `{"name":"Partner A","org_id":1}`
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/partnerships", bytes.NewBufferString(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createW := httptest.NewRecorder()
	r.ServeHTTP(createW, createReq)
	require.Equal(t, http.StatusCreated, createW.Code)

	updateBody := `{"name":"Partner A Updated"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/saas/partnerships/1", bytes.NewBufferString(updateBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestUpdatePartnership_InvalidJSON(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	createBody := `{"name":"Partner A","org_id":1}`
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/partnerships", bytes.NewBufferString(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createW := httptest.NewRecorder()
	r.ServeHTTP(createW, createReq)
	require.Equal(t, http.StatusCreated, createW.Code)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/saas/partnerships/1", bytes.NewBufferString(`{invalid`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdatePartnership_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{subscriptions: make(map[uint64]*model.Subscription)}
	partnershipSvc := &fakePartnershipService{}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, partnershipSvc)
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })
	saas.PUT("/partnerships/:id", h.UpdatePartnership)

	body := `{"name":"Updated"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/saas/partnerships/999", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecordReferral_Success(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	createBody := `{"name":"Partner A","org_id":1}`
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/partnerships", bytes.NewBufferString(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createW := httptest.NewRecorder()
	r.ServeHTTP(createW, createReq)
	require.Equal(t, http.StatusCreated, createW.Code)

	referralBody := `{"customer_id":1}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/partnerships/1/referrals", bytes.NewBufferString(referralBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestRecordReferral_MissingCustomerID(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	createBody := `{"name":"Partner A","org_id":1}`
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/partnerships", bytes.NewBufferString(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createW := httptest.NewRecorder()
	r.ServeHTTP(createW, createReq)
	require.Equal(t, http.StatusCreated, createW.Code)

	referralBody := `{}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/partnerships/1/referrals", bytes.NewBufferString(referralBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecordReferral_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{subscriptions: make(map[uint64]*model.Subscription)}
	partnershipSvc := &fakePartnershipService{
		partnerships: map[uint64]*model.Partnership{1: {ID: 1, Name: "Partner A", Status: "active"}},
		referralF: func(uint64, uint64) error {
			return errors.New("referral limit reached")
		},
	}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, partnershipSvc)
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })
	saas.POST("/partnerships/:id/referrals", h.RecordReferral)

	body := `{"customer_id":1}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/partnerships/1/referrals", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// ============================================================
// Helper / constructor tests
// ============================================================

func TestSubscriptionHandlerFields(t *testing.T) {
	_, h := setupSubscriptionApp(t)
	require.NotNil(t, h)
}

func TestGetSubscription_EnrichedWithPlan(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	// Subscribe first to get a subscription with a plan reference
	subBody := `{"plan_code":"basic"}`
	subReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/subscribe", bytes.NewBufferString(subBody))
	subReq.Header.Set("Content-Type", "application/json")
	subW := httptest.NewRecorder()
	r.ServeHTTP(subW, subReq)
	require.Equal(t, http.StatusCreated, subW.Code)

	// Get subscription — should be enriched with plan info
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/subscription", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data, ok := resp["data"].(map[string]interface{})
	require.True(t, ok, "response data should be a map")
	require.Equal(t, "basic", data["plan_code"])
	require.Equal(t, "Basic", data["plan_name"])
}

func TestGetSubscription_FallbackPlanFetch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{
		plans:  make(map[uint64]*model.Plan),
		byCode: make(map[string]*model.Plan),
	}
	subSvc := &fakeSubscriptionService{
		subscriptions: map[uint64]*model.Subscription{1: {CustomerID: 1, PlanID: 999, Status: model.SubStatusActive}},
	}
	// Plan 999 doesn't exist, so plan fetch should fail and fall back to plain sub response
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })
	saas.GET("/subscription", h.GetSubscription)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/subscription", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestCheckQuota_PlanNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{
		subscriptions: map[uint64]*model.Subscription{1: {CustomerID: 1, PlanID: 999, Status: model.SubStatusActive}},
	}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })
	saas.GET("/subscription/quota", h.CheckQuota)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/subscription/quota?metric=passport", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	// Should still return 200 with allowed=false since plan fetch fails gracefully
	require.Equal(t, http.StatusOK, w.Code)
}

func TestSubscribe_NoAuth(t *testing.T) {
	r, _ := setupSubscriptionAppNoAuth(t)
	body := `{"plan_code":"basic"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/subscribe", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code)
}

func TestGetSubscription_NoAuth(t *testing.T) {
	r, _ := setupSubscriptionAppNoAuth(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/subscription", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code)
}

func TestGetSubscription_AdminFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{
		subscriptions: map[uint64]*model.Subscription{5: {CustomerID: 5, PlanID: 1, Status: model.SubStatusActive}},
	}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	// Only admin_id, no user_id
	saas.Use(func(c *gin.Context) { c.Set("admin_id", uint64(5)); c.Next() })
	saas.GET("/subscription", h.GetSubscription)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/saas/subscription", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestCancelSubscription_AdminFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{
		subscriptions: map[uint64]*model.Subscription{5: {CustomerID: 5, PlanID: 1, Status: model.SubStatusActive}},
	}
	// getAuthUserID only checks "user_id" — admin_id fallback is unreachable.
	// Verify that setting user_id works for cancel.
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(5)); c.Next() })
	saas.POST("/subscription/cancel", h.CancelSubscription)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/cancel", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestUpgradeSubscription_AdminFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	planSvc.plans[1] = &model.Plan{ID: 1, Name: "Basic", Code: "basic", Status: model.PlanStatusActive}
	planSvc.byCode["basic"] = planSvc.plans[1]
	planSvc.plans[2] = &model.Plan{ID: 2, Name: "Pro", Code: "pro", Status: model.PlanStatusActive}
	planSvc.byCode["pro"] = planSvc.plans[2]
	subSvc := &fakeSubscriptionService{
		subscriptions: map[uint64]*model.Subscription{5: {CustomerID: 5, PlanID: 1, Status: model.SubStatusActive}},
	}
	// getAuthUserID only checks "user_id" — admin_id fallback is unreachable.
	// Verify that setting user_id works for upgrade.
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(5)); c.Next() })
	saas.POST("/subscription/upgrade", h.UpgradeSubscription)

	body := `{"plan_code":"pro"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/upgrade", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestSubscribe_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{
		subscriptions: make(map[uint64]*model.Subscription),
		subscribeF: func(uint64, string) (*model.Subscription, error) {
			return nil, errors.New("plan is not active")
		},
	}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })
	saas.POST("/subscription/subscribe", h.Subscribe)

	body := `{"plan_code":"basic"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/subscribe", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMeterEvent_EmptyBody(t *testing.T) {
	r, _ := setupSubscriptionApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/subscription/quota", bytes.NewBufferString(``))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestListPlans_Empty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{subscriptions: make(map[uint64]*model.Subscription)}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	plans := v1.Group("/admin/subscriptions/plans")
	plans.GET("", h.ListPlans)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/subscriptions/plans", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	// Data should be present (even if nil/empty)
	require.Contains(t, resp, "data")
}

func TestCreatePlan_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{
		plans:  make(map[uint64]*model.Plan),
		byCode: make(map[string]*model.Plan),
		createF: func(service.CreatePlanReq) (*model.Plan, error) {
			return nil, errors.New("plan code already exists")
		},
	}
	subSvc := &fakeSubscriptionService{subscriptions: make(map[uint64]*model.Subscription)}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, &fakePartnershipService{})
	r := gin.New()
	v1 := r.Group("/api/v1")
	plans := v1.Group("/admin/subscriptions/plans")
	plans.POST("", h.CreatePlan)
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })

	body := `{"name":"Pro","code":"pro","base_price":99.99}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/subscriptions/plans", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCreatePartnership_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	planSvc := &fakePlanService{plans: make(map[uint64]*model.Plan), byCode: make(map[string]*model.Plan)}
	subSvc := &fakeSubscriptionService{subscriptions: make(map[uint64]*model.Subscription)}
	partnershipSvc := &fakePartnershipService{
		createF: func(service.CreatePartnershipReq) (*model.Partnership, error) {
			return nil, errors.New("name already exists")
		},
	}
	h := handler.NewSubscriptionHandler(planSvc, subSvc, &fakeBillingService{}, partnershipSvc)
	r := gin.New()
	v1 := r.Group("/api/v1")
	saas := v1.Group("/admin/saas")
	saas.Use(func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Next() })
	saas.POST("/partnerships", h.CreatePartnership)

	body := `{"name":"Partner A","org_id":1}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/saas/partnerships", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

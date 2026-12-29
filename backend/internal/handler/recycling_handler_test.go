package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/plastic-chain/backend/internal/domain/engagement"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
)

type mockRecyclingService struct {
	recognizeFunc             func(userID uint64, imageBase64 string) (string, float64, error)
	submitOrderFunc           func(userID uint64, req model.RecyclingOrderCreateRequest) (*model.RecyclingOrder, error)
	getDispatchFunc           func(orderID uint64) (*model.DispatchTask, []service.CandidatePoint, error)
	listOrdersFunc            func(userID uint64, page, pageSize int) ([]*model.RecyclingOrder, int64, error)
	getCarbonAccountFunc      func(userID uint64) (*model.CarbonAccount, error)
	submitReturnFunc          func(userID uint64, orderID uint64) error
	verifyOrderFunc           func(code string, verifierID uint64, pointID uint64) (*service.VerifyResult, error)
	rejectOrderFunc           func(code, reason, reasonCode string) error
	renewVerifyCodeFunc       func(userID, orderID uint64) (*model.RecyclingOrder, error)
	incrementStockFunc        func(pointID uint64, weightKg float64) error
	reportIssueFunc           func(pointID, adminID uint64, desc string) error
	countPendingFunc          func() (int64, error)
	listByStatusFunc          func(status string, page, pageSize int) ([]model.RecyclingOrder, int64, error)
	listPendingForManagerFunc func(managerUserID uint64, page, pageSize int) ([]model.RecyclingOrder, int64, uint64, error)
	previewOrderFunc          func(materialType string, inputKg float64) (float64, float64, float64, string, string, string, string, []string)
	getOrderByCodeFunc        func(code string) (*model.RecyclingOrder, error)
	buildInstantFeedbackFunc  func(status engagement.FeedbackStatus, order *model.RecyclingOrder, verifiedPoints int) (*engagement.InstantFeedback, error)
	getPersonalImpactFunc     func() (*engagement.PersonalImpactView, error)
}

func (m *mockRecyclingService) Recognize(userID uint64, imageBase64 string) (string, float64, error) {
	if m.recognizeFunc != nil {
		return m.recognizeFunc(userID, imageBase64)
	}
	return "PET", 0.95, nil
}

func (m *mockRecyclingService) SubmitOrder(userID uint64, req model.RecyclingOrderCreateRequest) (*model.RecyclingOrder, error) {
	if m.submitOrderFunc != nil {
		return m.submitOrderFunc(userID, req)
	}
	return &model.RecyclingOrder{ID: 1, Status: "PENDING"}, nil
}

func (m *mockRecyclingService) GetDispatchResult(orderID uint64) (*model.DispatchTask, []service.CandidatePoint, error) {
	if m.getDispatchFunc != nil {
		return m.getDispatchFunc(orderID)
	}
	return nil, nil, nil
}

func (m *mockRecyclingService) GetUserOrders(userID uint64, page, pageSize int) ([]*model.RecyclingOrder, int64, error) {
	if m.listOrdersFunc != nil {
		return m.listOrdersFunc(userID, page, pageSize)
	}
	return []*model.RecyclingOrder{}, 0, nil
}

func (m *mockRecyclingService) GetCarbonAccount(userID uint64) (*model.CarbonAccount, error) {
	if m.getCarbonAccountFunc != nil {
		return m.getCarbonAccountFunc(userID)
	}
	return &model.CarbonAccount{TotalCarbonReductionKg: 0}, nil
}

func (m *mockRecyclingService) SubmitReturn(userID uint64, orderID uint64) error {
	if m.submitReturnFunc != nil {
		return m.submitReturnFunc(userID, orderID)
	}
	return nil
}

func (m *mockRecyclingService) VerifyOrder(code string, verifierID uint64, pointID uint64) (*service.VerifyResult, error) {
	if m.verifyOrderFunc != nil {
		return m.verifyOrderFunc(code, verifierID, pointID)
	}
	return &service.VerifyResult{Order: &model.RecyclingOrder{Status: "VERIFIED"}, PointsAwarded: 10}, nil
}

func (m *mockRecyclingService) RejectOrder(code, reason, reasonCode string) error {
	if m.rejectOrderFunc != nil {
		return m.rejectOrderFunc(code, reason, reasonCode)
	}
	return nil
}

func (m *mockRecyclingService) RenewVerifyCode(userID, orderID uint64) (*model.RecyclingOrder, error) {
	if m.renewVerifyCodeFunc != nil {
		return m.renewVerifyCodeFunc(userID, orderID)
	}
	return &model.RecyclingOrder{ID: orderID, Status: "PENDING_VERIFY", VerifyCode: "654321"}, nil
}

func (m *mockRecyclingService) IncrementStockKg(pointID uint64, weightKg float64) error {
	if m.incrementStockFunc != nil {
		return m.incrementStockFunc(pointID, weightKg)
	}
	return nil
}

func (m *mockRecyclingService) ReportIssue(pointID, adminID uint64, desc string) error {
	if m.reportIssueFunc != nil {
		return m.reportIssueFunc(pointID, adminID, desc)
	}
	return nil
}

func (m *mockRecyclingService) CountPending() (int64, error) {
	if m.countPendingFunc != nil {
		return m.countPendingFunc()
	}
	return 0, nil
}

func (m *mockRecyclingService) ListPendingForManager(managerUserID uint64, page, pageSize int) ([]model.RecyclingOrder, int64, uint64, error) {
	if m.listPendingForManagerFunc != nil {
		return m.listPendingForManagerFunc(managerUserID, page, pageSize)
	}
	return nil, 0, 0, nil
}

func (m *mockRecyclingService) ListByStatus(status string, page, pageSize int) ([]model.RecyclingOrder, int64, error) {
	if m.listByStatusFunc != nil {
		return m.listByStatusFunc(status, page, pageSize)
	}
	return []model.RecyclingOrder{}, 0, nil
}

func (m *mockRecyclingService) PreviewOrder(materialType string, inputKg float64) (float64, float64, float64, string, string, string, string, []string) {
	if m.previewOrderFunc != nil {
		return m.previewOrderFunc(materialType, inputKg)
	}
	return 10, 5.0, 0.5, "kg", "v1", "1kg -> 0.5kg carbon", "standard", []string{}
}

func (m *mockRecyclingService) GetOrderByCode(code string) (*model.RecyclingOrder, error) {
	if m.getOrderByCodeFunc != nil {
		return m.getOrderByCodeFunc(code)
	}
	return nil, errcode.ErrNotFound
}

// BuildInstantFeedback implements service.RecyclingService (F2). The mock
// delegates when a test installs a func; otherwise it builds a faithful ack
// from the order so handlers that embed instant_feedback in their responses
// exercise the real code path under test.
func (m *mockRecyclingService) BuildInstantFeedback(status engagement.FeedbackStatus, order *model.RecyclingOrder, verifiedPoints int) (*engagement.InstantFeedback, error) {
	if m.buildInstantFeedbackFunc != nil {
		return m.buildInstantFeedbackFunc(status, order, verifiedPoints)
	}
	if order == nil {
		return nil, fmt.Errorf("nil order")
	}
	estimate := order.PendingPoints
	if estimate == 0 {
		estimate = int(order.InfluencePoints)
	}
	carbonKg := order.CarbonReductionKg
	if carbonKg == 0 {
		carbonKg = order.CarbonScore
	}
	fb, err := engagement.InstantFeedbackFor(status, order.ID, estimate, verifiedPoints, carbonKg, 0, "feedback.recycle_"+string(status))
	if err != nil {
		return nil, err
	}
	return &fb, nil
}

func (m *mockRecyclingService) GetPersonalImpact(_ uint64) (*engagement.PersonalImpactView, error) {
	if m.getPersonalImpactFunc != nil {
		return m.getPersonalImpactFunc()
	}
	return &engagement.PersonalImpactView{}, nil
}

func TestRecyclingHandler_Recognize(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"image_base64":"data:image/png;base64,abc123"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling/recognize", strings.NewReader(body))
	c.Set("user_id", uint64(1))

	svc.Recognize(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRecyclingHandler_Recognize_MissingImage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling/recognize", nil)
	c.Set("user_id", uint64(1))

	svc.Recognize(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_UploadImage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling/upload", nil)

	svc.UploadImage(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_SubmitOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"material_type":"PET","est_weight_kg":1.5}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling-orders", strings.NewReader(body))
	c.Set("user_id", uint64(1))

	svc.SubmitOrder(c)
	assert.Equal(t, http.StatusCreated, w.Code)
}

// 续期核销码：10 分钟窗口经常短于「走到回收点」的路程，必须有换码路径，
// 否则这些订单会永久卡在 PENDING_VERIFY（货已交、积分永远不到账）。
func TestRecyclingHandler_RenewVerifyCode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var gotUser, gotOrder uint64
	svc := NewRecyclingHandler(&mockRecyclingService{
		renewVerifyCodeFunc: func(userID, orderID uint64) (*model.RecyclingOrder, error) {
			gotUser, gotOrder = userID, orderID
			return &model.RecyclingOrder{
				ID:                  orderID,
				Status:              "PENDING_VERIFY",
				VerifyCode:          "654321",
				VerifyCodeExpiresAt: time.Now().Add(10 * time.Minute),
			}, nil
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling-orders/7/renew-code", nil)
	c.Params = gin.Params{{Key: "id", Value: "7"}}
	c.Set("user_id", uint64(3))

	svc.RenewVerifyCode(c)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, uint64(3), gotUser, "续期必须用调用者身份，不能信任 body")
	assert.Equal(t, uint64(7), gotOrder)
	assert.Contains(t, w.Body.String(), "654321")
	assert.Contains(t, w.Body.String(), "verify_code_expires_at")
}

func TestRecyclingHandler_RenewVerifyCode_Rejects(t *testing.T) {
	cases := []struct {
		name   string
		param  string
		err    error
		expect int
	}{
		{"订单不存在", "9", errcode.ErrNotFound, http.StatusNotFound},
		{"别人的订单", "9", errcode.ErrForbiddenAccess, http.StatusForbidden},
		{"已核验/已拒绝", "9", errcode.ErrOrderAlreadyVerified, http.StatusConflict},
		{"非法 id", "abc", nil, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			svc := NewRecyclingHandler(&mockRecyclingService{
				renewVerifyCodeFunc: func(uint64, uint64) (*model.RecyclingOrder, error) {
					return nil, tc.err
				},
			})
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling-orders/"+tc.param+"/renew-code", nil)
			c.Params = gin.Params{{Key: "id", Value: tc.param}}
			c.Set("user_id", uint64(1))

			svc.RenewVerifyCode(c)
			assert.Equal(t, tc.expect, w.Code)
			// 拒绝时不能顺手把码回给调用方。
			assert.NotContains(t, w.Body.String(), "verify_code\"")
		})
	}
}

func TestRecyclingHandler_SubmitOrder_BadRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling-orders", nil)
	c.Set("user_id", uint64(1))

	svc.SubmitOrder(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// A zero/negative declared weight fails the gt=0 binding tag before the service
// is called, mirroring the RecyclingOrderCreateRequest contract.
func TestRecyclingHandler_SubmitOrder_NonPositiveWeightRejected(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	for _, body := range []string{
		`{"material_type":"PET","est_weight_kg":0}`,
		`{"material_type":"PET","est_weight_kg":-1.2}`,
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling-orders", strings.NewReader(body))
		c.Set("user_id", uint64(1))
		svc.SubmitOrder(c)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	}
}

// The service-boundary invalid-param error maps to 400, not a 500.
func TestRecyclingHandler_SubmitOrder_InvalidParamMapsBadRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{
		submitOrderFunc: func(userID uint64, req model.RecyclingOrderCreateRequest) (*model.RecyclingOrder, error) {
			return nil, errcode.ErrInvalidParam
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"material_type":"PET","est_weight_kg":1.5}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling-orders", strings.NewReader(body))
	c.Set("user_id", uint64(1))

	svc.SubmitOrder(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_ListOrders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/recycling-orders?page=1&page_size=10", nil)
	c.Set("user_id", uint64(1))

	svc.ListOrders(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRecyclingHandler_GetCarbonAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/recycling/carbon-account", nil)
	c.Set("user_id", uint64(1))

	svc.GetCarbonAccount(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRecyclingHandler_SubmitReturn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"order_id":123}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling-orders/return", strings.NewReader(body))
	c.Set("user_id", uint64(1))

	svc.SubmitReturn(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRecyclingHandler_SubmitReturn_MissingOrderID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling-orders/return", nil)
	c.Set("user_id", uint64(1))

	svc.SubmitReturn(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_VerifyDelivery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"verification_code":"ABC123"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/verify-delivery", strings.NewReader(body))
	c.Set("m_admin_id", uint64(999))

	svc.VerifyDelivery(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRecyclingHandler_VerifyDelivery_BadRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/verify-delivery", nil)

	svc.VerifyDelivery(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_VerifyDelivery_CodeInvalid(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{
		verifyOrderFunc: func(code string, verifierID uint64, pointID uint64) (*service.VerifyResult, error) {
			return nil, errcode.ErrVerifyCodeInvalid
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"verification_code":"INVALID"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/verify-delivery", strings.NewReader(body))
	c.Set("m_admin_id", uint64(999))

	svc.VerifyDelivery(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_VerifyDelivery_AlreadyVerified(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{
		verifyOrderFunc: func(code string, verifierID uint64, pointID uint64) (*service.VerifyResult, error) {
			return nil, errcode.ErrOrderAlreadyVerified
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"verification_code":"USED"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/verify-delivery", strings.NewReader(body))
	c.Set("m_admin_id", uint64(999))

	svc.VerifyDelivery(c)
	assert.Equal(t, http.StatusConflict, w.Code)
}

func TestRecyclingHandler_RejectOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"verification_code":"ABC123","reason":"Bad quality"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/reject", strings.NewReader(body))

	svc.RejectOrder(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRecyclingHandler_RejectOrder_BadRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/reject", nil)

	svc.RejectOrder(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_RejectOrder_CodeInvalid(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{
		rejectOrderFunc: func(code, reason, reasonCode string) error {
			return errcode.ErrVerifyCodeInvalid
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"verification_code":"INVALID"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/reject", strings.NewReader(body))

	svc.RejectOrder(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_RejectOrder_InvalidReasonCode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"verification_code":"ABC123","reason":"Bad quality","reason_code":"HACKED"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/reject", strings.NewReader(body))

	svc.RejectOrder(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_RegisterStock(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"recovery_point_id":1,"weight_kg":5.0}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/stock", strings.NewReader(body))

	svc.RegisterStock(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRecyclingHandler_RegisterStock_BadRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/stock", nil)

	svc.RegisterStock(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_ReportIssue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"recovery_point_id":1,"description":"Broken scale"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/report-issue", strings.NewReader(body))
	c.Set("m_admin_id", uint64(999))

	svc.ReportIssue(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRecyclingHandler_ReportIssue_MissingFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/report-issue", nil)
	c.Set("m_admin_id", uint64(999))

	svc.ReportIssue(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_GetDashboard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/m/recycling-dashboard", nil)

	svc.GetDashboard(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRecyclingHandler_PreviewOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"input_kg":2.5,"material_type":"PET"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling-orders/preview", strings.NewReader(body))

	svc.PreviewOrder(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRecyclingHandler_PreviewOrder_BadRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling-orders/preview", nil)

	svc.PreviewOrder(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_SubmitOrder_NoRecoveryPoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{
		submitOrderFunc: func(userID uint64, req model.RecyclingOrderCreateRequest) (*model.RecyclingOrder, error) {
			return nil, errcode.ErrNoAvailableRecoveryPoint
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling-orders", nil)
	c.Set("user_id", uint64(1))
	c.BindJSON(&struct {
		MaterialType string  `json:"material_type" binding:"required"`
		EstWeightKg  float64 `json:"est_weight_kg" binding:"required"`
	}{MaterialType: "PET", EstWeightKg: 1.0})

	svc.SubmitOrder(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_SubmitOrder_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{
		submitOrderFunc: func(userID uint64, req model.RecyclingOrderCreateRequest) (*model.RecyclingOrder, error) {
			return nil, assert.AnError
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling-orders", nil)
	c.Set("user_id", uint64(1))
	c.BindJSON(&struct {
		MaterialType string  `json:"material_type" binding:"required"`
		EstWeightKg  float64 `json:"est_weight_kg" binding:"required"`
	}{MaterialType: "PET", EstWeightKg: 1.0})

	svc.SubmitOrder(c)
	// SubmitOrder errors map to BadRequest for business logic errors
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_GetCarbonAccount_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{
		getCarbonAccountFunc: func(userID uint64) (*model.CarbonAccount, error) {
			return nil, assert.AnError
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/recycling/carbon-account", nil)
	c.Set("user_id", uint64(1))

	svc.GetCarbonAccount(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestRecyclingHandler_RegisterStock_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{
		incrementStockFunc: func(pointID uint64, weightKg float64) error {
			return assert.AnError
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"recovery_point_id":1,"weight_kg":5.0}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/stock", strings.NewReader(body))

	svc.RegisterStock(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestRecyclingHandler_ReportIssue_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{
		reportIssueFunc: func(pointID, adminID uint64, desc string) error {
			return assert.AnError
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"recovery_point_id":1,"description":"Broken scale"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/report-issue", strings.NewReader(body))
	c.Set("m_admin_id", uint64(999))

	svc.ReportIssue(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecyclingHandler_HandleVerifyError_Expired(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// Force the error path by mocking VerifyOrder to return expired error
	mockSvc := &mockRecyclingService{
		verifyOrderFunc: func(code string, verifierID uint64, pointID uint64) (*service.VerifyResult, error) {
			return nil, errcode.ErrVerifyCodeExpired
		},
	}
	handler := NewRecyclingHandler(mockSvc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"verification_code":"EXPIRED"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/verify-delivery", strings.NewReader(body))
	c.Set("m_admin_id", uint64(999))

	handler.VerifyDelivery(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// TestRecyclingHandler_SubmitOrder_InstantFeedback verifies the F2/P1-4 C-end
// contract: the deposit response carries an instant_feedback block whose
// optimistic estimate is present (the <1.2s positive signal), so the client
// renders a number at the moment of action instead of a blank spinner.
func TestRecyclingHandler_SubmitOrder_InstantFeedback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockSvc := &mockRecyclingService{
		submitOrderFunc: func(userID uint64, req model.RecyclingOrderCreateRequest) (*model.RecyclingOrder, error) {
			return &model.RecyclingOrder{
				ID:            42,
				Status:        "PENDING_VERIFY",
				VerifyCode:    "ABC123",
				CarbonScore:   0.8,
				PendingPoints: 10,
			}, nil
		},
	}
	handler := NewRecyclingHandler(mockSvc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"material_type":"PET","est_weight_kg":2.0}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/recycling-orders", strings.NewReader(body))
	c.Set("user_id", uint64(1))

	handler.SubmitOrder(c)
	assert.Equal(t, http.StatusCreated, w.Code)

	// The submit response is wrapped in the response.Created `data` envelope.
	var resp struct {
		Data struct {
			InstantFeedback *engagement.InstantFeedback `json:"instant_feedback"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal submit response: %v\nbody=%s", err, w.Body.String())
	}
	if resp.Data.InstantFeedback == nil {
		t.Fatalf("F2: submit response must carry instant_feedback, got none\nbody=%s", w.Body.String())
	}
	if resp.Data.InstantFeedback.Event != "recycle_submitted" {
		t.Fatalf("expected event recycle_submitted, got %q", resp.Data.InstantFeedback.Event)
	}
	if resp.Data.InstantFeedback.EstimatePoints != 10 {
		t.Fatalf("expected optimistic estimate_points 10, got %d", resp.Data.InstantFeedback.EstimatePoints)
	}
}

// TestRecyclingHandler_VerifyDelivery_InstantFeedback verifies the F2 second
// beat: the verify response carries a calibrated instant_feedback whose
// verified number + disclosed delta reconcile the optimistic estimate.
func TestRecyclingHandler_VerifyDelivery_InstantFeedback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockSvc := &mockRecyclingService{
		verifyOrderFunc: func(code string, verifierID uint64, pointID uint64) (*service.VerifyResult, error) {
			return &service.VerifyResult{
				Order:         &model.RecyclingOrder{ID: 42, Status: "VERIFIED", PendingPoints: 10, CarbonScore: 0.8},
				PointsAwarded: 12,
			}, nil
		},
	}
	handler := NewRecyclingHandler(mockSvc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"verification_code":"ABC123"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/verify-delivery", strings.NewReader(body))
	c.Set("m_admin_id", uint64(999))

	handler.VerifyDelivery(c)
	assert.Equal(t, http.StatusOK, w.Code)

	// The verify response is wrapped in the response.Success `data` envelope.
	var resp struct {
		Data struct {
			InstantFeedback *engagement.InstantFeedback `json:"instant_feedback"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal verify response: %v\nbody=%s", err, w.Body.String())
	}
	if resp.Data.InstantFeedback == nil {
		t.Fatalf("F2: verify response must carry instant_feedback, got none\nbody=%s", w.Body.String())
	}
	if resp.Data.InstantFeedback.Event != "recycle_verified" {
		t.Fatalf("expected event recycle_verified, got %q", resp.Data.InstantFeedback.Event)
	}
	if resp.Data.InstantFeedback.VerifiedPoints != 12 {
		t.Fatalf("expected verified_points 12, got %d", resp.Data.InstantFeedback.VerifiedPoints)
	}
}

// ===== GET /m/pending-orders（点位待核验队列） =====

// 队列只给尾号，不给完整核销码——码是取积分的凭证。
func TestRecyclingHandler_GetPendingOrders_MasksCodeTail(t *testing.T) {
	gin.SetMode(gin.TestMode)
	expires := time.Now().Add(5 * time.Minute)
	svc := NewRecyclingHandler(&mockRecyclingService{
		listPendingForManagerFunc: func(managerUserID uint64, page, pageSize int) ([]model.RecyclingOrder, int64, uint64, error) {
			assert.Equal(t, uint64(16), managerUserID)
			return []model.RecyclingOrder{
				{ID: 90, MaterialType: "PET", WeightKg: 2.5, PendingPoints: 25, Status: "PENDING_VERIFY", VerifyCode: "471058", VerifyCodeExpiresAt: expires},
			}, 1, 4, nil
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/m/pending-orders", nil)
	c.Set("m_admin_id", uint64(16))

	svc.GetPendingOrders(c)

	assert.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.NotContains(t, body, "471058")
	assert.Contains(t, body, `"verify_code_tail":"058"`)
	assert.Contains(t, body, `"recovery_point_id":4`)
	assert.Contains(t, body, `"expired":false`)
}

// 同一页两个订单尾号撞车时，尾号不能用于识别，页面必须能看出来。
func TestRecyclingHandler_GetPendingOrders_FlagsAmbiguousTail(t *testing.T) {
	gin.SetMode(gin.TestMode)
	expires := time.Now().Add(-time.Minute)
	svc := NewRecyclingHandler(&mockRecyclingService{
		listPendingForManagerFunc: func(uint64, int, int) ([]model.RecyclingOrder, int64, uint64, error) {
			return []model.RecyclingOrder{
				{ID: 90, VerifyCode: "471058", VerifyCodeExpiresAt: expires},
				{ID: 91, VerifyCode: "990058", VerifyCodeExpiresAt: expires},
				{ID: 92, VerifyCode: "123777", VerifyCodeExpiresAt: expires},
			}, 3, 4, nil
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/m/pending-orders", nil)
	c.Set("m_admin_id", uint64(16))

	svc.GetPendingOrders(c)

	assert.Equal(t, http.StatusOK, w.Code)
	var got struct {
		Data struct {
			Orders []pendingOrderView `json:"orders"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Len(t, got.Data.Orders, 3)
	assert.True(t, got.Data.Orders[0].TailAmbiguous)
	assert.True(t, got.Data.Orders[1].TailAmbiguous)
	assert.False(t, got.Data.Orders[2].TailAmbiguous, "唯一尾号不该被标成有歧义")
	assert.True(t, got.Data.Orders[0].Expired, "过期码要标出来，现场才知道要请用户续期")
}

// 未选点位的单要能被认出来：它不是「别人的料」，而是「还没归属、谁收到归谁」。
func TestRecyclingHandler_GetPendingOrders_FlagsUnassigned(t *testing.T) {
	gin.SetMode(gin.TestMode)
	expires := time.Now().Add(5 * time.Minute)
	svc := NewRecyclingHandler(&mockRecyclingService{
		listPendingForManagerFunc: func(uint64, int, int) ([]model.RecyclingOrder, int64, uint64, error) {
			return []model.RecyclingOrder{
				{ID: 88, RecoveryPointID: 0, VerifyCode: "471058", VerifyCodeExpiresAt: expires},
				{ID: 89, RecoveryPointID: 4, VerifyCode: "990112", VerifyCodeExpiresAt: expires},
			}, 2, 4, nil
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/m/pending-orders", nil)
	c.Set("m_admin_id", uint64(16))

	svc.GetPendingOrders(c)

	assert.Equal(t, http.StatusOK, w.Code)
	var got struct {
		Data struct {
			Orders []pendingOrderView `json:"orders"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Len(t, got.Data.Orders, 2)
	assert.True(t, got.Data.Orders[0].Unassigned, "recovery_point_id=0 的单必须标成未归属")
	assert.False(t, got.Data.Orders[1].Unassigned, "本点位单不能被误标")
}

// 账号没绑点位 = 没有队列可读，403 而不是空列表。
func TestRecyclingHandler_GetPendingOrders_UnboundIsForbidden(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewRecyclingHandler(&mockRecyclingService{
		listPendingForManagerFunc: func(uint64, int, int) ([]model.RecyclingOrder, int64, uint64, error) {
			return nil, 0, 0, errcode.ErrForbiddenAccess
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/m/pending-orders", nil)
	c.Set("m_admin_id", uint64(16))

	svc.GetPendingOrders(c)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), `"code":2007`)
}

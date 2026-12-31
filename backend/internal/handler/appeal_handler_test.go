package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// mockAppealService is a stub for the AppealService interface; each method
// delegates to a func field so a single test can wire the exact error/return
// under inspection without a real repository or database.
type mockAppealService struct {
	submitFunc   func(userID uint64, req service.AppealSubmitRequest) (*model.Appeal, error)
	listMineFunc func(userID uint64, page, pageSize int) ([]model.Appeal, int64, error)
	getMineFunc  func(id, userID uint64) (*model.Appeal, error)
	listFunc     func(status string, page, pageSize int) ([]model.Appeal, int64, error)
	resolveFunc  func(id, handlerID uint64, status, resolution string) error
	overviewFunc func() (map[string]int64, error)
}

func (m *mockAppealService) Submit(userID uint64, req service.AppealSubmitRequest) (*model.Appeal, error) {
	return m.submitFunc(userID, req)
}

func (m *mockAppealService) ListMine(userID uint64, page, pageSize int) ([]model.Appeal, int64, error) {
	return m.listMineFunc(userID, page, pageSize)
}

func (m *mockAppealService) GetMine(id, userID uint64) (*model.Appeal, error) {
	return m.getMineFunc(id, userID)
}

func (m *mockAppealService) List(status string, page, pageSize int) ([]model.Appeal, int64, error) {
	return m.listFunc(status, page, pageSize)
}

func (m *mockAppealService) Resolve(id, handlerID uint64, status, resolution string) error {
	return m.resolveFunc(id, handlerID, status, resolution)
}

func (m *mockAppealService) Overview() (map[string]int64, error) {
	return m.overviewFunc()
}

// appealCtx builds a bare gin context with a recorder, JSON body and optional
// path params. The recorder is returned so tests can assert the HTTP code.
func appealCtx(method, target, body string, params gin.Params) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = params
	c.Request = httptest.NewRequest(method, target, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return c, w
}

func TestAppealSubmit_Unauthorized(t *testing.T) {
	h := NewAppealHandler(&mockAppealService{})
	c, w := appealCtx(http.MethodPost, "/api/v1/appeals", `{}`, nil)
	// no user_id set on purpose
	h.Submit(c)
	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestAppealSubmit_BadJSON(t *testing.T) {
	h := NewAppealHandler(&mockAppealService{})
	c, w := appealCtx(http.MethodPost, "/api/v1/appeals", `{`, nil)
	c.Set("user_id", uint64(1))
	h.Submit(c)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAppealSubmit_RejectedPayload(t *testing.T) {
	cases := map[string]error{
		"invalid":      service.ErrAppealInvalid,
		"not-eligible": service.ErrAppealOrderNotEligible,
		"duplicate":    service.ErrAppealDuplicate,
	}
	for name, err := range cases {
		t.Run(name, func(t *testing.T) {
			svc := &mockAppealService{submitFunc: func(uint64, service.AppealSubmitRequest) (*model.Appeal, error) {
				return nil, err
			}}
			h := NewAppealHandler(svc)
			c, w := appealCtx(http.MethodPost, "/api/v1/appeals", `{"order_id":1}`, nil)
			c.Set("user_id", uint64(1))
			h.Submit(c)
			require.Equal(t, http.StatusBadRequest, w.Code)
		})
	}
}

func TestAppealSubmit_InternalError(t *testing.T) {
	svc := &mockAppealService{submitFunc: func(uint64, service.AppealSubmitRequest) (*model.Appeal, error) {
		return nil, errors.New("db down")
	}}
	h := NewAppealHandler(svc)
	c, w := appealCtx(http.MethodPost, "/api/v1/appeals", `{"order_id":1}`, nil)
	c.Set("user_id", uint64(1))
	h.Submit(c)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAppealSubmit_Success(t *testing.T) {
	svc := &mockAppealService{submitFunc: func(uint64, service.AppealSubmitRequest) (*model.Appeal, error) {
		return &model.Appeal{ID: 7, OrderID: 1, Status: "OPEN"}, nil
	}}
	h := NewAppealHandler(svc)
	c, w := appealCtx(http.MethodPost, "/api/v1/appeals", `{"order_id":1,"reason_code":"WEIGHT_OUTLIER"}`, nil)
	c.Set("user_id", uint64(1))
	h.Submit(c)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestAppealResolve_InvalidID(t *testing.T) {
	h := NewAppealHandler(&mockAppealService{})
	c, w := appealCtx(http.MethodPost, "/api/v1/admin/appeals/abc/resolve", `{"status":"RESOLVED"}`,
		gin.Params{{Key: "id", Value: "abc"}})
	c.Set("admin_id", uint64(9))
	h.Resolve(c)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAppealResolve_BadJSON(t *testing.T) {
	h := NewAppealHandler(&mockAppealService{})
	c, w := appealCtx(http.MethodPost, "/api/v1/admin/appeals/1/resolve", `{`,
		gin.Params{{Key: "id", Value: "1"}})
	c.Set("admin_id", uint64(9))
	h.Resolve(c)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAppealResolve_InvalidStatus(t *testing.T) {
	h := NewAppealHandler(&mockAppealService{})
	c, w := appealCtx(http.MethodPost, "/api/v1/admin/appeals/1/resolve", `{"status":"REJECTED"}`,
		gin.Params{{Key: "id", Value: "1"}})
	c.Set("admin_id", uint64(9))
	h.Resolve(c)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAppealResolve_TransitionRejected(t *testing.T) {
	svc := &mockAppealService{resolveFunc: func(uint64, uint64, string, string) error {
		return service.ErrAppealTransition
	}}
	h := NewAppealHandler(svc)
	c, w := appealCtx(http.MethodPost, "/api/v1/admin/appeals/1/resolve", `{"status":"RESOLVED"}`,
		gin.Params{{Key: "id", Value: "1"}})
	c.Set("admin_id", uint64(9))
	h.Resolve(c)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAppealResolve_NotFound(t *testing.T) {
	svc := &mockAppealService{resolveFunc: func(uint64, uint64, string, string) error {
		return errcode.ErrNotFound
	}}
	h := NewAppealHandler(svc)
	c, w := appealCtx(http.MethodPost, "/api/v1/admin/appeals/1/resolve", `{"status":"RESOLVED"}`,
		gin.Params{{Key: "id", Value: "1"}})
	c.Set("admin_id", uint64(9))
	h.Resolve(c)
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestAppealResolve_InternalError(t *testing.T) {
	svc := &mockAppealService{resolveFunc: func(uint64, uint64, string, string) error {
		return errors.New("db down")
	}}
	h := NewAppealHandler(svc)
	c, w := appealCtx(http.MethodPost, "/api/v1/admin/appeals/1/resolve", `{"status":"RESOLVED"}`,
		gin.Params{{Key: "id", Value: "1"}})
	c.Set("admin_id", uint64(9))
	h.Resolve(c)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAppealResolve_Success(t *testing.T) {
	svc := &mockAppealService{resolveFunc: func(uint64, uint64, string, string) error { return nil }}
	h := NewAppealHandler(svc)
	c, w := appealCtx(http.MethodPost, "/api/v1/admin/appeals/1/resolve", `{"status":"CLOSED","resolution":"用户撤回"}`,
		gin.Params{{Key: "id", Value: "1"}})
	c.Set("admin_id", uint64(9))
	h.Resolve(c)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestAppealGetMine_NotFoundOrForbidden(t *testing.T) {
	cases := map[string]error{
		"forbidden": errcode.ErrForbiddenAccess,
		"not-found": errcode.ErrNotFound,
	}
	for name, err := range cases {
		t.Run(name, func(t *testing.T) {
			svc := &mockAppealService{getMineFunc: func(uint64, uint64) (*model.Appeal, error) {
				return nil, err
			}}
			h := NewAppealHandler(svc)
			c, w := appealCtx(http.MethodGet, "/api/v1/appeals/1", "",
				gin.Params{{Key: "id", Value: "1"}})
			c.Set("user_id", uint64(1))
			h.GetMine(c)
			require.Equal(t, http.StatusNotFound, w.Code)
		})
	}
}

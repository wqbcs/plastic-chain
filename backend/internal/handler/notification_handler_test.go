package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
)

type mockNotificationService struct {
	notifyFunc    func(userID uint64, eventType, title, body, refType string, refID uint64) error
	broadcastFunc func(audience []uint64, eventType, title, body, refType string, refID uint64) (int64, error)
	listFunc      func(userID uint64, page, pageSize int) ([]model.Notification, int64, error)
	markReadFunc  func(id, userID uint64) error
	markAllFunc   func(userID uint64) (int64, error)
	unreadFunc    func(userID uint64) (int64, error)
	statsFunc     func(userID uint64) (service.NotificationStats, error)
	globalFunc    func() (service.NotificationGlobalStats, error)
	prefsFunc     func(userID uint64) (map[string]bool, error)
	setPrefFunc   func(userID uint64, eventType string, enabled bool) error
}

func (m *mockNotificationService) Notify(userID uint64, eventType, title, body, refType string, refID uint64) error {
	if m.notifyFunc != nil {
		return m.notifyFunc(userID, eventType, title, body, refType, refID)
	}
	return nil
}

func (m *mockNotificationService) Broadcast(audience []uint64, eventType, title, body, refType string, refID uint64) (int64, error) {
	if m.broadcastFunc != nil {
		return m.broadcastFunc(audience, eventType, title, body, refType, refID)
	}
	return 1, nil
}

func (m *mockNotificationService) ListForUser(userID uint64, page, pageSize int) ([]model.Notification, int64, error) {
	if m.listFunc != nil {
		return m.listFunc(userID, page, pageSize)
	}
	return []model.Notification{}, 0, nil
}

func (m *mockNotificationService) MarkRead(id, userID uint64) error {
	if m.markReadFunc != nil {
		return m.markReadFunc(id, userID)
	}
	return nil
}

func (m *mockNotificationService) MarkAllRead(userID uint64) (int64, error) {
	if m.markAllFunc != nil {
		return m.markAllFunc(userID)
	}
	return 0, nil
}

func (m *mockNotificationService) UnreadCount(userID uint64) (int64, error) {
	if m.unreadFunc != nil {
		return m.unreadFunc(userID)
	}
	return 0, nil
}

func (m *mockNotificationService) Stats(userID uint64) (service.NotificationStats, error) {
	if m.statsFunc != nil {
		return m.statsFunc(userID)
	}
	return service.NotificationStats{Unread: 0, Total: 0}, nil
}

func (m *mockNotificationService) GlobalStats() (service.NotificationGlobalStats, error) {
	if m.globalFunc != nil {
		return m.globalFunc()
	}
	return service.NotificationGlobalStats{Total: 0, Read: 0}, nil
}

func (m *mockNotificationService) Preferences(userID uint64) (map[string]bool, error) {
	if m.prefsFunc != nil {
		return m.prefsFunc(userID)
	}
	return map[string]bool{}, nil
}

func (m *mockNotificationService) SetPreference(userID uint64, eventType string, enabled bool) error {
	if m.setPrefFunc != nil {
		return m.setPrefFunc(userID, eventType, enabled)
	}
	return nil
}

func TestNotificationHandler_Preferences(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{prefsFunc: func(uint64) (map[string]bool, error) {
		return map[string]bool{"planet_unlock": false}, nil
	}}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/notifications/preferences", nil)
	c.Set("user_id", uint64(1))

	h.Preferences(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "planet_unlock")
}

func TestNotificationHandler_SetPreference_RejectsUnknownEvent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/notifications/preferences",
		strings.NewReader(`{"event_type":"typo_event","enabled":false}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", uint64(1))

	h.SetPreference(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestNotificationHandler_SetPreference_OK(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var gotEvent string
	var gotEnabled bool
	svc := &mockNotificationService{setPrefFunc: func(_ uint64, eventType string, enabled bool) error {
		gotEvent, gotEnabled = eventType, enabled
		return nil
	}}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/notifications/preferences",
		strings.NewReader(`{"event_type":"planet_unlock","enabled":false}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", uint64(1))

	h.SetPreference(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "planet_unlock", gotEvent)
	assert.False(t, gotEnabled)
}

func TestNotificationHandler_List(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/notifications?page=1&page_size=20", nil)
	c.Set("user_id", uint64(1))

	h.List(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestNotificationHandler_Stats(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/notifications/stats", nil)
	c.Set("user_id", uint64(1))

	h.Stats(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestNotificationHandler_Settings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/notifications/settings", nil)

	h.Settings(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestNotificationHandler_Read(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/notifications/123/read", nil)
	c.Set("user_id", uint64(1))
	c.Params = []gin.Param{{Key: "id", Value: "123"}}

	h.Read(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestNotificationHandler_Read_BadID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/notifications/abc/read", nil)
	c.Set("user_id", uint64(1))

	h.Read(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestNotificationHandler_Read_Unauthorized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/notifications/123/read", nil)

	h.Read(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestNotificationHandler_ReadAll(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/notifications/read-all", nil)
	c.Set("user_id", uint64(1))

	h.ReadAll(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestNotificationHandler_Broadcast(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"audience":[1,2],"event_type":"contest_start","title":"Alert","body":"Test"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/notifications/broadcast", strings.NewReader(body))
	c.Set("user_id", uint64(999))

	h.Broadcast(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestNotificationHandler_Broadcast_MissingFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/notifications/broadcast", nil)

	h.Broadcast(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestNotificationHandler_AdminStats(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/notifications/stats", nil)
	c.Set("user_id", uint64(999))

	h.AdminStats(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---- Error path tests ----

func TestNotificationHandler_ReadAll_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{
		markAllFunc: func(userID uint64) (int64, error) {
			return 0, fmt.Errorf("mark all read failed")
		},
	}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/notifications/read-all", nil)
	c.Set("user_id", uint64(1))

	h.ReadAll(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestNotificationHandler_AdminStats_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{
		globalFunc: func() (service.NotificationGlobalStats, error) {
			return service.NotificationGlobalStats{}, fmt.Errorf("global stats failed")
		},
	}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/notifications/stats", nil)
	c.Set("user_id", uint64(999))

	h.AdminStats(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestNotificationHandler_List_Unauthorized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/notifications", nil)

	h.List(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestNotificationHandler_Stats_Unauthorized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockNotificationService{}
	h := NewNotificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/notifications/stats", nil)

	h.Stats(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

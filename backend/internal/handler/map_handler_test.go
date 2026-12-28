package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockLocationService struct {
	points      []model.RecoveryPoint
	nearestArgs *[3]float64
}

func (m *mockLocationService) HaversineKm(aLat, aLng, bLat, bLng float64) float64 { return 0 }

func (m *mockLocationService) Nearest(lat, lng float64, limit int) ([]service.RecoveryPointWithDist, error) {
	if m.nearestArgs != nil {
		m.nearestArgs[0] = lat
		m.nearestArgs[1] = lng
	}
	d := 12.5
	// 有桩数据时按桩数据返回：否则「带坐标」分支永远只看到写死的那一条，
	// 想验证该分支的字段剥离就只能靠猜。
	if len(m.points) > 0 {
		out := make([]service.RecoveryPointWithDist, 0, len(m.points))
		for _, p := range m.points {
			dist := d
			out = append(out, service.RecoveryPointWithDist{RecoveryPoint: p, DistanceM: &dist})
		}
		return out, nil
	}
	return []service.RecoveryPointWithDist{{
		RecoveryPoint: model.RecoveryPoint{ID: 1, Name: "A"},
		DistanceM:     &d,
	}}, nil
}

func (m *mockLocationService) ListActive(limit int) ([]service.RecoveryPointWithDist, error) {
	out := make([]service.RecoveryPointWithDist, 0, len(m.points))
	for _, p := range m.points {
		out = append(out, service.RecoveryPointWithDist{RecoveryPoint: p})
	}
	return out, nil
}

func newMapCtx(t *testing.T, target string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, target, nil)
	return c, w
}

func TestMapHandler_GetNearby(t *testing.T) {
	h := NewMapHandler(&mockLocationService{})
	c, w := newMapCtx(t, "/api/v1/recovery-points/near?lat=39.9&lng=116.4")
	h.GetNearby(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// 只有一半坐标是客户端 bug：方向不明，宁可 400 也不猜。
func TestMapHandler_GetNearby_OnlyLat(t *testing.T) {
	h := NewMapHandler(&mockLocationService{})
	c, w := newMapCtx(t, "/api/v1/recovery-points/near?lat=39.9")
	h.GetNearby(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMapHandler_GetNearby_OnlyLng(t *testing.T) {
	h := NewMapHandler(&mockLocationService{})
	c, w := newMapCtx(t, "/api/v1/recovery-points/near?lng=116.4")
	h.GetNearby(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMapHandler_GetNearby_InvalidLat(t *testing.T) {
	h := NewMapHandler(&mockLocationService{})
	c, w := newMapCtx(t, "/api/v1/recovery-points/near?lat=abc&lng=116.4")
	h.GetNearby(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// 不带坐标不是错误：返回真实点位列，origin=null，distance_m=null。
// 这是「定位被拒」时的诚实降级路径，必须 200 且不能伪造距离。
func TestMapHandler_GetNearby_WithoutCoordinatesReturnsUndistancedList(t *testing.T) {
	svc := &mockLocationService{points: []model.RecoveryPoint{
		{ID: 7, Name: "兰工坪校区东门回收点", Lat: 36.054778, Lng: 103.777496, Status: "ACTIVE"},
		{ID: 8, Name: "彭家坪校区东门回收点", Lat: 36.056462, Lng: 103.742257, Status: "ACTIVE"},
	}}
	h := NewMapHandler(svc)
	c, w := newMapCtx(t, "/api/v1/recovery-points/near?limit=20")
	h.GetNearby(c)

	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Data struct {
			Origin *struct {
				Lat float64 `json:"lat"`
				Lng float64 `json:"lng"`
			} `json:"origin"`
			Points []map[string]any `json:"points"`
			Count  int              `json:"count"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))

	assert.Nil(t, body.Data.Origin, "无坐标请求必须回 origin=null，不能用 0,0 假装有定位")
	assert.Equal(t, 2, body.Data.Count)
	require.Len(t, body.Data.Points, 2)
	for _, p := range body.Data.Points {
		v, ok := p["distance_m"]
		assert.True(t, ok, "distance_m 必须存在（值可为 null），前端靠它判断有无距离")
		assert.Nil(t, v, "没有坐标就没有距离，distance_m 必须是 null 而不是 0")
	}
}

// 「附近点位」是匿名游客也能打开的页面，直接序列化 model.RecoveryPoint 会把
// M 端管理员的登录手机号一并送出去（登录凭据 = 手机号 + 口令，等于公开一个因子）。
// 这条用例守的是响应体裁，不是某个字段名有没有被用到。
func TestMapHandler_GetNearby_NeverExposesVerifierCredentials(t *testing.T) {
	svc := &mockLocationService{points: []model.RecoveryPoint{
		{
			ID:            9,
			Name:          "已配核验员的点位",
			Status:        "ACTIVE",
			ContactPhone:  "13900000001",
			ManagerUserID: 16,
		},
	}}
	h := NewMapHandler(svc)
	c, w := newMapCtx(t, "/api/v1/recovery-points/near?lat=36.05&lng=103.78")
	h.GetNearby(c)
	require.Equal(t, http.StatusOK, w.Code)

	body := w.Body.String()
	for _, leaked := range []string{"contact_phone", "13900000001", "manager_user_id"} {
		assert.NotContains(t, body, leaked, "C 端点位响应泄漏了运营侧字段 %q", leaked)
	}
	// 换成了用户能直接消费的事实：这个点位现在有没有人能核销。
	assert.Contains(t, body, `"verifier_ready":true`)

	// 带坐标分支同样不能泄漏（两个分支是两份独立代码路径）。
	var parsed struct {
		Data struct {
			Points []map[string]any `json:"points"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &parsed))
	require.Len(t, parsed.Data.Points, 1)
	assert.Equal(t, true, parsed.Data.Points[0]["verifier_ready"])
}

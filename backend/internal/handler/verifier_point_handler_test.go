package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// fakePointReader 记录被查询的 id，让「越权时根本没查库」这件事可断言。
// byID 只在测多点位列表时用：单点位用例继续走 point/err 两个字段。
type fakePointReader struct {
	point *model.RecoveryPoint
	byID  map[uint64]*model.RecoveryPoint
	err   error
	seen  []uint64
}

func (f *fakePointReader) FindByID(id uint64) (*model.RecoveryPoint, error) {
	f.seen = append(f.seen, id)
	if f.byID != nil {
		if p, ok := f.byID[id]; ok {
			return p, nil
		}
		return nil, errcode.ErrNotFound
	}
	return f.point, f.err
}

// newPointRouter 模拟 mAuth 组：中间件把本账号点位放进 context，再交给 handler。
func newPointRouter(repo *fakePointReader, boundIDs []uint64) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if boundIDs != nil {
			c.Set("m_point_ids", boundIDs)
		}
		c.Set("m_admin_id", uint64(16))
		c.Next()
	})
	h := NewVerifierPointHandler(repo)
	r.GET("/api/v1/m/point", h.GetMyPoint)
	r.GET("/api/v1/m/points", h.ListMyPoints)
	return r
}

func doGetPoint(r *gin.Engine, path string) (*httptest.ResponseRecorder, map[string]interface{}) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	r.ServeHTTP(w, req)
	var body map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w, body
}

func demoPoint(id uint64) *model.RecoveryPoint {
	days := 7
	return &model.RecoveryPoint{
		ID:               id,
		Name:             "[演示] 校园东门回收点",
		Status:           "ACTIVE",
		CurrentStockKg:   22.7,
		CapacityPerDayKg: 200,
		ClearedDaysAgo:   &days,
		ContactPhone:     "13900000001",
		ManagerUserID:    16,
	}
}

func TestGetMyPoint_DefaultsToFirstBoundPoint(t *testing.T) {
	repo := &fakePointReader{point: demoPoint(4)}
	r := newPointRouter(repo, []uint64{4, 5})

	w, body := doGetPoint(r, "/api/v1/m/point")

	require.Equal(t, http.StatusOK, w.Code)
	require.EqualValues(t, []uint64{4}, repo.seen, "不指定时取绑定的第一个点位")
	point := body["data"].(map[string]interface{})["point"].(map[string]interface{})
	require.EqualValues(t, 4, point["id"])
	require.EqualValues(t, 22.7, point["current_stock_kg"])
	require.EqualValues(t, 200, point["capacity_per_day_kg"])
	require.EqualValues(t, 7, point["cleared_days_ago"])
}

func TestGetMyPoint_ExplicitPointMustBeMine(t *testing.T) {
	repo := &fakePointReader{point: demoPoint(5)}
	r := newPointRouter(repo, []uint64{4, 5})

	w, _ := doGetPoint(r, "/api/v1/m/point?point_id=5")

	require.Equal(t, http.StatusOK, w.Code)
	require.EqualValues(t, []uint64{5}, repo.seen)
}

// 核心用例：核验员只能读自己绑的点位。别人的点返回 403，而且**根本没查库** ——
// 连「这个点位存不存在」都不该告诉未授权的人。
func TestGetMyPoint_RejectsOtherPointWithoutQuery(t *testing.T) {
	repo := &fakePointReader{point: demoPoint(1)}
	r := newPointRouter(repo, []uint64{4})

	w, body := doGetPoint(r, "/api/v1/m/point?point_id=1")

	require.Equal(t, http.StatusForbidden, w.Code)
	require.Empty(t, repo.seen, "越权请求不能触达数据层")
	require.Contains(t, body["message"], "not bound")
}

func TestGetMyPoint_RejectsUnboundAccount(t *testing.T) {
	repo := &fakePointReader{point: demoPoint(4)}
	r := newPointRouter(repo, []uint64{}) // 中间件放行了但集合为空

	w, _ := doGetPoint(r, "/api/v1/m/point")

	require.Equal(t, http.StatusForbidden, w.Code)
	require.Empty(t, repo.seen)
}

func TestGetMyPoint_MissingPointReturns404(t *testing.T) {
	repo := &fakePointReader{err: errcode.ErrNotFound}
	r := newPointRouter(repo, []uint64{4})

	w, _ := doGetPoint(r, "/api/v1/m/point")

	require.Equal(t, http.StatusNotFound, w.Code)
}

// 安全断言：M 端点位响应复用了 C 端 DTO，运营字段不能在类型层面漏出去。
// contact_phone 是核验员登录的唯一凭据之一，manager_user_id 是绑定关系。
func TestGetMyPoint_NeverLeaksOperationalFields(t *testing.T) {
	repo := &fakePointReader{point: demoPoint(4)}
	r := newPointRouter(repo, []uint64{4})

	w, _ := doGetPoint(r, "/api/v1/m/point")

	raw := w.Body.String()
	require.NotContains(t, raw, "contact_phone")
	require.NotContains(t, raw, "13900000001")
	require.NotContains(t, raw, "manager_user_id")
}

func TestGetMyPoint_MalformedPointID(t *testing.T) {
	repo := &fakePointReader{point: demoPoint(4)}
	r := newPointRouter(repo, []uint64{4})

	w, _ := doGetPoint(r, "/api/v1/m/point?point_id=abc")

	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Empty(t, repo.seen)
}

// ---------------------------------------------------------------------------
// GET /m/points：多点位核验员核销时要选落点
// ---------------------------------------------------------------------------

// 两个点都要出来，顺序按绑定顺序（前端默认选第一个，顺序决定默认值），
// 并且同样不能泄漏运营字段。
func TestListMyPoints_ReturnsEveryBoundPointInBindingOrder(t *testing.T) {
	repo := &fakePointReader{byID: map[uint64]*model.RecoveryPoint{
		7: demoPoint(7),
		4: demoPoint(4),
	}}
	r := newPointRouter(repo, []uint64{4, 7})

	w, body := doGetPoint(r, "/api/v1/m/points")

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, []uint64{4, 7}, repo.seen)

	data, ok := body["data"].(map[string]interface{})
	require.True(t, ok, "envelope should carry data")
	points, ok := data["points"].([]interface{})
	require.True(t, ok)
	require.Len(t, points, 2)

	first, _ := points[0].(map[string]interface{})
	require.EqualValues(t, 4, first["id"])
	second, _ := points[1].(map[string]interface{})
	require.EqualValues(t, 7, second["id"])

	raw := w.Body.String()
	require.NotContains(t, raw, "contact_phone")
	require.NotContains(t, raw, "manager_user_id")
}

// 绑定关系里指着一个已删除的点位（后台只解了半边）时，跳过它、其余照常返回，
// 不要因为一条陈旧绑定让整页 500 —— 那样核验员连自己有哪几个点都看不到。
func TestListMyPoints_SkipsStaleBindingInsteadOfFailing(t *testing.T) {
	repo := &fakePointReader{byID: map[uint64]*model.RecoveryPoint{
		4: demoPoint(4),
		// 5 不存在：模拟绑定残留
	}}
	r := newPointRouter(repo, []uint64{4, 5})

	w, body := doGetPoint(r, "/api/v1/m/points")

	require.Equal(t, http.StatusOK, w.Code)
	data, _ := body["data"].(map[string]interface{})
	points, _ := data["points"].([]interface{})
	require.Len(t, points, 1)
	only, _ := points[0].(map[string]interface{})
	require.EqualValues(t, 4, only["id"])
}

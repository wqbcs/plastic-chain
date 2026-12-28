package handler

// ShareTokenHandler 分享令牌端点测试（sqlite 内存库 + 真实仓储）。
// 由原 stub_handlers_test.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// ---- ShareTokenHandler tests ----

// ADR-025 批次三：ShareToken 域改为真实规格——真实 ShareTokenService
// （sqlite 内存库 + 真实仓储）+ carbonOf 函数值注入。
func newShareTokenSvc(t *testing.T) *service.ShareTokenService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ShareToken{}))
	return service.NewShareTokenService(repository.NewShareTokenRepository(db))
}

func TestShareTokenHandler_UserCarbon(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := newShareTokenSvc(t)
	token, err := svc.Generate(7, "carbon", 3600)
	require.NoError(t, err)
	h := NewShareTokenHandler(svc, func(userID uint64) (float64, error) { return 88.5, nil })
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/share/carbon/"+token.Token, nil)
	c.Params = []gin.Param{{Key: "token", Value: token.Token}}
	h.UserCarbon(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "88.5")
}

func TestShareTokenHandler_Create(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewShareTokenHandler(newShareTokenSvc(t), func(userID uint64) (float64, error) { return 0, nil })
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(7))
	// admin 代签必须显式给 user_id：本路由在 AdminAuth 组下，context 里没有 user_id
	// （原实现靠 mustUserID，必然 401——见 ADR-035）。
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/share-tokens",
		strings.NewReader(`{"user_id":7,"scope":"carbon:read","ttl_seconds":3600}`))
	c.Request.Header.Set("Content-Type", "application/json")
	h.Create(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "token")
}

func TestShareTokenHandler_Revoke(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := newShareTokenSvc(t)
	token, err := svc.Generate(7, "carbon", 3600)
	require.NoError(t, err)
	h := NewShareTokenHandler(svc, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/share-tokens/"+token.Token, nil)
	c.Params = []gin.Param{{Key: "token", Value: token.Token}}
	h.Revoke(c)
	assert.Equal(t, http.StatusOK, w.Code)
	// 撤销后令牌必须不可再通过校验（负空间断言）
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = httptest.NewRequest(http.MethodGet, "/api/v1/share/carbon/"+token.Token, nil)
	c2.Params = []gin.Param{{Key: "token", Value: token.Token}}
	h2 := NewShareTokenHandler(svc, func(userID uint64) (float64, error) { return 88.5, nil })
	h2.UserCarbon(c2)
	assert.Equal(t, http.StatusNotFound, w2.Code)
}

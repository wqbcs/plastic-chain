package middleware_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/plastic-chain/backend/internal/middleware"
	"github.com/plastic-chain/backend/internal/model"
)

var errcodeProbe = errors.New("db exploded")

type fakeBindingRepo struct {
	points []model.RecoveryPoint
	err    error
	seen   uint64
}

func (f *fakeBindingRepo) ListByManagerUserID(managerUserID uint64) ([]model.RecoveryPoint, error) {
	f.seen = managerUserID
	return f.points, f.err
}

// newBoundRouter 模拟 mAuth 组：先把中间件认定的身份塞进 context，再跑待测中间件。
func newBoundRouter(repo middleware.VerifierPointLookup, identity any) *gin.Engine {
	r := gin.New()
	r.GET("/probe", func(c *gin.Context) {
		if identity != nil {
			c.Set("m_admin_id", identity)
		}
	}, middleware.RequireVerifierBinding(repo), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	return r
}

func TestRequireVerifierBinding_AllowsBoundAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeBindingRepo{points: []model.RecoveryPoint{{ID: 4, Name: "演示点"}}}
	r := newBoundRouter(repo, uint64(16))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/probe", nil)
	r.HandleContext(c)

	require.Equal(t, http.StatusOK, w.Code)
	require.EqualValues(t, 16, repo.seen, "必须按令牌里的账号去查，不能信请求体")
}

// 核心用例：后台解绑 / 改绑之后，旧 JWT 还在有效期内，但不能再核销。
func TestRequireVerifierBinding_RejectsUnboundAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeBindingRepo{points: nil}
	r := newBoundRouter(repo, uint64(16))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/probe", nil)
	r.HandleContext(c)

	require.Equal(t, http.StatusForbidden, w.Code)
	// 403 用的是业务层同一个 ForbiddenAccess 码，前端不必为这条路径再造原因。
	require.Contains(t, w.Body.String(), `"code":2007`)
}

func TestRequireVerifierBinding_RejectsMissingIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeBindingRepo{points: []model.RecoveryPoint{{ID: 4}}}
	r := newBoundRouter(repo, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/probe", nil)
	r.HandleContext(c)

	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestRequireVerifierBinding_NilRepoFailsOpen(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := newBoundRouter(nil, uint64(16))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/probe", nil)
	r.HandleContext(c)

	// 挂漏仓储不该让线下核销整体不可用（构造处必挂由集成层保证）。
	require.Equal(t, http.StatusOK, w.Code)
}

func TestRequireVerifierBinding_RepoErrorIsServerError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeBindingRepo{err: errcodeProbe}
	r := newBoundRouter(repo, uint64(16))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/probe", nil)
	r.HandleContext(c)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

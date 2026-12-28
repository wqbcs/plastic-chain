package handler

// 碳分享链路（S-04）的自助签发与公开视图测试。
//
// 守的是三件事：
//  1. 普通用户能签出自己的分享链接（不需要管理员），否则分享永远不可验证；
//  2. TTL 被夹在 [1h, 7d]：既不会签出几分钟就失效的废链接，也不会签出永久公开；
//  3. 公开视图返回有效期，落地页才能对访问者说清「这条链接哪天打不开」。
import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newMintHandler(t *testing.T) (*ShareTokenHandler, *service.ShareTokenService) {
	t.Helper()
	svc := newShareTokenSvc(t)
	return NewShareTokenHandler(svc, func(userID uint64) (float64, error) { return 42.5, nil }), svc
}

func TestShareTokenHandler_MintSelf(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("未登录 401", func(t *testing.T) {
		h, _ := newMintHandler(t)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/carbon-accounts/me/share-token", nil)
		h.MintSelf(c)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("空 body 走默认 7 天", func(t *testing.T) {
		h, svc := newMintHandler(t)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_id", uint64(7))
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/carbon-accounts/me/share-token", nil)
		h.MintSelf(c)

		require.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"share_path":"/share/carbon/`)
		assert.Contains(t, w.Body.String(), `"scope":"carbon:read"`)
		assert.Contains(t, w.Body.String(), `"ttl_seconds":604800`)

		// 令牌真的可用：拿返回的 token 去查，能读到 42.5
		token := extractToken(t, w.Body.String())
		rec, err := svc.Lookup(token)
		require.NoError(t, err)
		assert.Equal(t, uint64(7), rec.UserID)
	})

	t.Run("TTL 越界被夹紧", func(t *testing.T) {
		cases := map[int]int{60: 3600, 0: 604800, 99999999: 604800, 7200: 7200}
		for in, want := range cases {
			h, _ := newMintHandler(t)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Set("user_id", uint64(7))
			body := strings.NewReader(`{"ttl_seconds":` + itoa(in) + `}`)
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/carbon-accounts/me/share-token", body)
			c.Request.Header.Set("Content-Type", "application/json")
			h.MintSelf(c)
			require.Equal(t, http.StatusOK, w.Code, "ttl=%d", in)
			assert.Contains(t, w.Body.String(), `"ttl_seconds":`+itoa(want), "ttl=%d 应夹到 %d", in, want)
		}
	})
}

func TestShareTokenHandler_UserCarbon_DisclosesExpiry(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, svc := newMintHandler(t)
	token, err := svc.Generate(9, "carbon:read", 3600)
	require.NoError(t, err)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/share/carbon/"+token.Token, nil)
	c.Params = []gin.Param{{Key: "token", Value: token.Token}}
	h.UserCarbon(c)

	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, `"carbon_kg":42.5`)
	assert.Contains(t, body, `"scope":"carbon:read"`)
	// 有效期是落地页对访问者的承诺，不能缺
	assert.Contains(t, body, `"expires_at":"`)
	assert.Contains(t, body, `"share_path":"/share/carbon/`)
}

func TestShareTokenHandler_AdminCreateNeedsUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, _ := newMintHandler(t)

	// admin 组里没有 user_id 上下文，必须从 body 取：缺了就 400，而不是 401 让人以为是没登录
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/share-tokens",
		strings.NewReader(`{"scope":"carbon:read"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	h.Create(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// 带上 user_id 就能签
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/share-tokens",
		strings.NewReader(`{"user_id":31}`))
	c2.Request.Header.Set("Content-Type", "application/json")
	h.Create(c2)
	require.Equal(t, http.StatusOK, w2.Code)
	assert.Contains(t, w2.Body.String(), `"share_path":"/share/carbon/`)
}

func extractToken(t *testing.T, body string) string {
	t.Helper()
	const marker = `"token":"`
	i := strings.Index(body, marker)
	require.Greater(t, i, -1, "response has no token: %s", body)
	rest := body[i+len(marker):]
	j := strings.Index(rest, `"`)
	require.GreaterOrEqual(t, j, 64, "token looks too short: %s", rest[:min(j, 20)])
	return rest[:j]
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b []byte
	for v > 0 {
		b = append([]byte{byte('0' + v%10)}, b...)
		v /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

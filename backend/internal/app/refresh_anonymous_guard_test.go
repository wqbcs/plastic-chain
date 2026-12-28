package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/middleware"
	"github.com/plastic-chain/backend/pkg/jwt"
)

// 背景（真实事故链路，不是假想）：
//   P0-4 把 refresh token 搬进 HttpOnly Cookie 之后，refreshRateKey 仍然只看请求体，
//   于是**所有**真实换发都落到 `ip:` 这一档；再叠加「匿名访客每次刷新页面都打一枪
//   /auth/refresh」，一个宿舍出口共享的 3 个爆发额度很快耗光，接着真实用户换发拿到 429
//   被判掉线。这两条测试分别守住「按用户计数」和「匿名请求不记账」。

func testRefreshRouter() (*gin.Engine, *bool) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	reached := false
	r.POST("/api/v1/auth/refresh", rejectAnonymousRefresh(), func(c *gin.Context) {
		reached = true
		c.Status(http.StatusOK)
	})
	return r, &reached
}

func refreshRequest(body string, cookieToken string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if cookieToken != "" {
		req.AddCookie(&http.Cookie{Name: middleware.RefreshCookieName, Value: cookieToken})
	}
	return req
}

// Cookie 里的 refresh token 必须决定 key：否则校园 NAT 下整栋楼共用一个 IP 配额。
func TestRefreshRateKeyUsesCookieToken(t *testing.T) {
	token, err := jwt.GenerateRefreshToken(424242, "user")
	if err != nil {
		t.Fatalf("生成 refresh token 失败: %v", err)
	}

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	// 请求体是空的 —— 这正是 P0-4 之后的真实形态（JS 发不出 refresh token）。
	c.Request = refreshRequest("", token)

	if got, want := refreshRateKey(c), "uid:424242"; got != want {
		t.Fatalf("Cookie 换发的 key = %q，期望 %q（按用户计数被绕回 IP 了）", got, want)
	}
}

// 匿名请求（既无 Cookie 也无 body token）必须被限流前的闸门直接 401，且不消耗配额。
func TestRejectAnonymousRefreshAborts(t *testing.T) {
	r, reached := testRefreshRouter()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, refreshRequest("", ""))

	if *reached {
		t.Fatalf("匿名刷新被放行到了 handler：限流器会替它记账，最终把真实用户挤掉线")
	}
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("状态码 = %d，期望 401", w.Code)
	}
	if !strings.Contains(w.Body.String(), "40101") {
		t.Fatalf("响应体应当带业务码 40101（前端据此跳登录），实际: %s", w.Body.String())
	}
}

// 带令牌的请求必须原样放行到底层 handler —— 闸门不能误伤真实换发。
func TestRejectAnonymousRefreshLetsTokenThrough(t *testing.T) {
	token, err := jwt.GenerateRefreshToken(7, "user")
	if err != nil {
		t.Fatalf("生成 refresh token 失败: %v", err)
	}

	// ① Cookie 携带
	r, reached := testRefreshRouter()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, refreshRequest("", token))
	if !*reached || w.Code != http.StatusOK {
		t.Fatalf("带 Cookie 的刷新被误伤：reached=%v code=%d", *reached, w.Code)
	}

	// ② 旧协议：请求体携带（小程序端），且读过 body 之后必须还原给下游
	r2, reached2 := testRefreshRouter()
	w2 := httptest.NewRecorder()
	r2.ServeHTTP(w2, refreshRequest(`{"refresh_token":"`+token+`"}`, ""))
	if !*reached2 || w2.Code != http.StatusOK {
		t.Fatalf("旧协议（body 携带 refresh_token）被误伤：reached=%v code=%d", *reached2, w2.Code)
	}
}

// body 被闸门读过之后要还原，否则 handler 的 ShouldBindJSON 会拿到空 body（静默 401）。
func TestRefreshGuardRestoresBodyForHandler(t *testing.T) {
	token, err := jwt.GenerateRefreshToken(8, "user")
	if err != nil {
		t.Fatalf("生成 refresh token 失败: %v", err)
	}

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = refreshRequest(`{"refresh_token":"`+token+`"}`, "")

	rejectAnonymousRefresh()(c)

	var bound struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := c.ShouldBindJSON(&bound); err != nil || bound.RefreshToken != token {
		t.Fatalf("闸门没有把 body 还原给 handler: err=%v token=%q", err, bound.RefreshToken)
	}
}

package handler

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/pkg/dppsig"
)

func newRing(t *testing.T) (*dppsig.KeyRing, ed25519.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成密钥失败：%v", err)
	}
	ring, err := dppsig.NewKeyRing(dppsig.KeyRingConfig{
		PrivateKey: base64.RawURLEncoding.EncodeToString(priv.Seed()),
		Kid:        "test-kid",
		NotBefore:  "2026-01-01T00:00:00Z",
		NotAfter:   "2027-01-01T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("构造密钥环失败：%v", err)
	}
	return ring, pub
}

func serveJWKS(t *testing.T, h *DPKeysHandler) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/open/.well-known/dpp-keys.json", h.JWKS)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/open/.well-known/dpp-keys.json", nil)
	r.ServeHTTP(w, req)
	return w
}

// TestJWKSDisabledReturns404 未配置密钥时必须明确说「未启用」，
// 不能返回空 keys 让第三方误判成配置事故。
func TestJWKSDisabledReturns404(t *testing.T) {
	w := serveJWKS(t, NewDPKeysHandler(nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("未启用时应返回 404，实际 %d", w.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是 JSON：%v", err)
	}
	msg, _ := body["message"].(string)
	if msg != "offline signature not enabled in this deployment" {
		t.Fatalf("说明文案不对：%q", msg)
	}
}

// TestJWKSEnabledIsBareJWKS 启用后返回的必须是**裸 JWKS**，
// 第三方工具（Node / WebCrypto / 独立 Python）按 keys[] 直接取，不需要剥信封。
func TestJWKSEnabledIsBareJWKS(t *testing.T) {
	ring, pub := newRing(t)
	w := serveJWKS(t, NewDPKeysHandler(ring))
	if w.Code != http.StatusOK {
		t.Fatalf("启用后应返回 200，实际 %d（body=%s）", w.Code, w.Body.String())
	}
	var set dppsig.JWKS
	if err := json.Unmarshal(w.Body.Bytes(), &set); err != nil {
		t.Fatalf("响应不是合法 JWKS：%v", err)
	}
	if len(set.Keys) != 1 {
		t.Fatalf("应只有当前 1 个公钥，实际 %d", len(set.Keys))
	}
	k := set.Keys[0]
	if k.Kid != "test-kid" || k.Kty != "OKP" || k.Crv != "Ed25519" {
		t.Fatalf("公钥条目形状不对：%+v", k)
	}
	got, err := dppsig.ParseJWK(k)
	if err != nil {
		t.Fatalf("公示的公钥解析失败：%v", err)
	}
	if !got.Equal(pub) {
		t.Fatal("公示的公钥与私钥不对应")
	}
	// 裸 JWKS：顶层不应出现本站信封字段
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if _, ok := raw["code"]; ok {
		t.Fatal("返回了本站 API 信封，第三方工具无法直接消费")
	}
}

// TestJWKSHasCacheAndCORS 公钥要可缓存、且能被任意站点跨域读取。
// 这里同时断言 Allow-Credentials 被去掉：与 `*` 同时存在会让浏览器拒绝整个响应。
func TestJWKSHasCacheAndCORS(t *testing.T) {
	ring, _ := newRing(t)
	w := serveJWKS(t, NewDPKeysHandler(ring))
	if got := w.Header().Get("Cache-Control"); got != "public, max-age=300" {
		t.Fatalf("Cache-Control 不对：%q", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("第三方必须能跨域取公钥，实际 %q", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Fatalf("Allow-Credentials 与通配来源冲突，应当去掉，实际 %q", got)
	}
}

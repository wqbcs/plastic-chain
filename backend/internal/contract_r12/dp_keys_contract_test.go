// 契约测试：ADR-032 公钥公示端点（GET /api/v1/open/.well-known/dpp-keys.json）。
//
// 为什么这个端点必须有端到端契约测试，而不是只测 handler：
// 它的价值全在「第三方从公开地址拿到公钥就能自己验」这条链路上。链路里任何一环
// 坏了（路由挂到了要密钥的组、被登录中间件拦、返回了本站信封、CORS 头与
// Allow-Credentials 打架），handler 单测都照样绿，而第三方实际什么也拿不到。
package contract_r12

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/dppsig"
	"gorm.io/gorm"
)

const dpKeysPath = "/api/v1/open/.well-known/dpp-keys.json"

func buildAppForKeys(t *testing.T) (http.Handler, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.Organization{},
		&model.SysConfig{},
		&model.ProductionBatch{},
		&model.BatchPassport{},
		&model.RecyclingOrder{},
		&model.CarbonCoefficient{},
		&model.CertRecord{},
		&model.CarbonAccount{},
		&model.SourceRecord{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return app.BuildApp(db), db
}

func getJSON(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	h.ServeHTTP(w, req)
	return w
}

// TestPublicJWKSIsKeylessAndBare 验「不登录、不带密钥也能取到裸 JWKS」。
func TestPublicJWKSIsKeylessAndBare(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成密钥失败：%v", err)
	}
	t.Setenv("JWT_SECRET", strings.Repeat("k", 40))
	// config.Load 要求 DB 凭证存在（它只做校验，不会真的连库 ——
	// BuildApp 用的是本测试传入的 sqlite 内存库）。不设这两项会让 Load 失败，
	// BuildApp 落到兜底配置，于是 DPP_SIGN_* 根本不会被读到，测试测不到真实路由。
	t.Setenv("DB_USER", "contract")
	t.Setenv("DB_PASSWORD", "contract-pass")
	t.Setenv("DPP_SIGN_KEY", base64.RawURLEncoding.EncodeToString(priv.Seed()))
	t.Setenv("DPP_SIGN_KID", "contract-kid")
	t.Setenv("DPP_SIGN_NOT_BEFORE", "2026-01-01T00:00:00Z")
	t.Setenv("DPP_SIGN_NOT_AFTER", "2027-12-31T23:59:59Z")

	h, _ := buildAppForKeys(t)
	w := getJSON(t, h, dpKeysPath)
	if w.Code != http.StatusOK {
		t.Fatalf("公钥端点应 200 且免密钥，实际 %d（body=%s）", w.Code, w.Body.String())
	}
	var set dppsig.JWKS
	if err := json.Unmarshal(w.Body.Bytes(), &set); err != nil {
		t.Fatalf("响应不是合法 JWKS：%v（body=%s）", err, w.Body.String())
	}
	if len(set.Keys) != 1 {
		t.Fatalf("应公示 1 个当前公钥，实际 %d", len(set.Keys))
	}
	if set.Keys[0].Kid != "contract-kid" {
		t.Fatalf("kid 不对：%q", set.Keys[0].Kid)
	}
	pub, err := dppsig.ParseJWK(set.Keys[0])
	if err != nil {
		t.Fatalf("公示公钥解析失败：%v", err)
	}
	if !pub.Equal(priv.Public()) {
		t.Fatal("公示的公钥与私钥不对应")
	}
	// 裸 JWKS：不能是本站 {code,message,data} 信封
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if _, ok := raw["code"]; ok {
		t.Fatal("返回了本站信封，第三方工具无法直接消费")
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("浏览器端第三方验证需要通配 CORS，实际 %q", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Fatalf("Allow-Credentials 与通配来源冲突，实际 %q", got)
	}
}

// TestPublicJWKSDisabledContract 未配置签名密钥时，端点必须明确说「未启用」。
// 这条同时守住一个更隐蔽的失败模式：401/403（被某个鉴权中间件顺手拦下）
// 会让 C 端把「本部署没开签名」误读成「你的客户端没权限」。
func TestPublicJWKSDisabledContract(t *testing.T) {
	t.Setenv("JWT_SECRET", strings.Repeat("k", 40))
	t.Setenv("DB_USER", "contract")
	t.Setenv("DB_PASSWORD", "contract-pass")
	os.Unsetenv("DPP_SIGN_KEY")
	os.Unsetenv("DPP_SIGN_KID")

	h, _ := buildAppForKeys(t)
	w := getJSON(t, h, dpKeysPath)
	if w.Code == http.StatusUnauthorized || w.Code == http.StatusForbidden {
		t.Fatalf("公钥端点不能被鉴权拦住（第三方将无法取公钥），实际 %d", w.Code)
	}
	if w.Code != http.StatusNotFound {
		t.Fatalf("未启用对外签名时应 404 明说，实际 %d（body=%s）", w.Code, w.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是 JSON：%v", err)
	}
	if msg, _ := body["message"].(string); msg == "" {
		t.Fatal("未启用时也要有一句可读的说明，不能只有状态码")
	}
}

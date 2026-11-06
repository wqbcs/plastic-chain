// Package e2e 承载「真实全栈」端到端测试：用 sqlite(:memory:) + app.BuildApp
// 起真实的 gin 引擎，全部请求走 HTTP(httptest)，不走 mock 服务层。
//
// 与 internal/contract_r12 的分工：
//   - contract_* 验证「单个端点的契约形状」（字段在不在、状态码对不对）；
//   - e2e 验证「一条用户旅程能否真的走通」，并把每一步的真实响应摘要落盘，
//     失败时能从日志直接看出是哪一步、服务端回了什么，而不是只有 PASS/FAIL。
//
// 本文件只覆盖 L1（注册 → 登录 → /users/me）。L2（投递→积分）、L3（兑换→核销）
// 留待后续单元，刻意不在本轮展开。
package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

// TestE2EL1 跑通 L1 三段：注册 → 登录 → /users/me。
//
// 关于「注册」的口径：本后端没有 /auth/register（手机号+密码）端点。
// C 端的注册与登录都收敛在 POST /api/v1/auth/wechat-login：
// 首次调用用 code 派生 openid 并落库（同时发 50 分新人积分），
// 此后同一 code 再次调用即命中已有用户 —— 所以第 1 步就是「注册」，
// 第 2 步是「登录」（同一身份二次签发 token）。这不是用别的手段绕，
// 而是本系统真实的身份链路。
func TestE2EL1(t *testing.T) {
	engine, db := setupE2E(t)
	lg := newStepLog(t)

	const code = "e2e-l1-user-001"
	// E2E 未配置 WECHAT_APPID/SECRET，走非生产演示通道：openid = "demo:" + code。
	// 注意 code 必须是稳定值（生产由 code2session 换取稳定 openid），否则会
	// 每次登录都新建账号。
	const openID = "demo:" + code

	// ===== Step 1 / 注册 =====
	// 新 openid → authService 建用户 + 建碳账户 + 记 50 分登录奖励。
	w := doJSON(t, engine, http.MethodPost, "/api/v1/auth/wechat-login", "", gin.H{"code": code})
	body := mustStatus(t, w, http.StatusOK, "step1 register")
	env := decodeEnvelope(t, body, "step1 register")
	mustCodeZero(t, env, "step1 register")
	var reg loginData
	mustData(t, env, &reg, "step1 register")
	if reg.UserID == 0 {
		t.Fatalf("step1: user_id 为 0，注册未落库；body=%s", body)
	}
	if reg.Role != "user" {
		t.Fatalf("step1: role=%q，期望 user；body=%s", reg.Role, body)
	}
	if len(reg.AccessToken) < 64 {
		t.Fatalf("step1: access_token 过短(len=%d)；body=%s", len(reg.AccessToken), body)
	}
	if !hasRefreshCookie(w) {
		t.Fatalf("step1: 未下发 refresh cookie(%s)；Set-Cookie=%v", "pc_rt", w.Result().Header.Values("Set-Cookie"))
	}
	lg.step("step1 注册(wechat-login 首次)  POST /api/v1/auth/wechat-login  status=%d code=%d user_id=%d role=%s token_len=%d refresh_cookie=set",
		w.Code, env.Code, reg.UserID, reg.Role, len(reg.AccessToken))

	// 注册的副作用必须在库里真实存在，不能只看响应字段。
	var userCount int64
	if err := db.Model(&model.User{}).Where("open_id = ?", openID).Count(&userCount).Error; err != nil {
		t.Fatalf("step1: 统计 users 失败: %v", err)
	}
	if userCount != 1 {
		t.Fatalf("step1: open_id=%s 的用户数=%d，期望 1（重复注册或未落库）", openID, userCount)
	}
	lg.step("step1 副作用核对  db.users[open_id=%s].count=%d  (期望 1)", openID, userCount)

	// ===== Step 2 / 登录 =====
	// 同一 code 再次登录：必须命中同一用户，不得新建第二个账号。
	w2 := doJSON(t, engine, http.MethodPost, "/api/v1/auth/wechat-login", "", gin.H{"code": code})
	body2 := mustStatus(t, w2, http.StatusOK, "step2 login")
	env2 := decodeEnvelope(t, body2, "step2 login")
	mustCodeZero(t, env2, "step2 login")
	var login loginData
	mustData(t, env2, &login, "step2 login")
	if login.UserID != reg.UserID {
		t.Fatalf("step2: 二次登录 user_id=%d，与注册时 %d 不一致（身份漂移）；body=%s", login.UserID, reg.UserID, body2)
	}
	if len(login.AccessToken) < 64 {
		t.Fatalf("step2: access_token 过短(len=%d)；body=%s", len(login.AccessToken), body2)
	}
	if err := db.Model(&model.User{}).Where("open_id = ?", openID).Count(&userCount).Error; err != nil {
		t.Fatalf("step2: 统计 users 失败: %v", err)
	}
	if userCount != 1 {
		t.Fatalf("step2: 登录后 open_id=%s 的用户数=%d，期望 1（登录不应建号）", openID, userCount)
	}
	lg.step("step2 登录(wechat-login 二次)  POST /api/v1/auth/wechat-login  status=%d code=%d user_id=%d(与注册一致)  db.users.count=%d",
		w2.Code, env2.Code, login.UserID, userCount)

	// ===== Step 3 / /users/me =====
	// 复用第 2 步的 token（不重新签发），验证 token 在后续请求里可用。
	w3 := doJSON(t, engine, http.MethodGet, "/api/v1/users/me", login.AccessToken, nil)
	body3 := mustStatus(t, w3, http.StatusOK, "step3 /users/me")
	env3 := decodeEnvelope(t, body3, "step3 /users/me")
	mustCodeZero(t, env3, "step3 /users/me")
	var me meData
	mustData(t, env3, &me, "step3 /users/me")

	u := me.User
	if u.ID != login.UserID {
		t.Fatalf("step3: /users/me 返回 id=%d，期望 %d；body=%s", u.ID, login.UserID, body3)
	}
	if u.OpenID != openID {
		t.Fatalf("step3: open_id=%q，期望 %q；body=%s", u.OpenID, openID, body3)
	}
	if u.Status != "ACTIVE" {
		t.Fatalf("step3: status=%q，期望 ACTIVE；body=%s", u.Status, body3)
	}
	if u.PointsBalance != 50 {
		t.Fatalf("step3: points_balance=%d，期望 50（新人登录奖励）；body=%s", u.PointsBalance, body3)
	}
	if u.TotalRecycledCount != 0 {
		t.Fatalf("step3: total_recycled_count=%d，期望 0（尚未投递）；body=%s", u.TotalRecycledCount, body3)
	}
	lg.step("step3 读取 /users/me  GET /api/v1/users/me  status=%d code=%d id=%d open_id=%s nickname=%q status=%s points_balance=%d total_recycled_kg=%.2f total_recycled_count=%d",
		w3.Code, env3.Code, u.ID, u.OpenID, u.Nickname, u.Status, u.PointsBalance, u.TotalRecycledKg, u.TotalRecycledCount)

	// 未带 token 的同端点必须被拒 —— 证明上面那次 200 真的是鉴权通过，而不是匿名放行。
	w4 := doJSON(t, engine, http.MethodGet, "/api/v1/users/me", "", nil)
	body4 := mustStatus(t, w4, http.StatusUnauthorized, "step3b /users/me 无 token")
	lg.step("step3b 反证(无 token)  GET /api/v1/users/me  status=%d body=%s", w4.Code, snippet(body4))
}

// ===== 环境搭建 =====

// setupE2E 起一套全新的内存库 + 真实引擎。
//
// 迁移方式选 AutoMigrate 而非 goose：仓库内的 migrations/*.sql 是 MySQL 方言
// （ENUM / AFTER），sqlite 无法直接执行；且 goose 未进 go.mod。
// AutoMigrate 只作用于本进程内的 :memory: 库，不触碰任何生产/已有库，
// 因此不存在「测试污染生产路径」的风险。后续若要跑 goose 迁移，需单独引入
// sqlite 方言版本，属于独立单元。
func setupE2E(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()

	// 让 config.Load() 走确定性路径；即便 .env 缺失，BuildApp 也有兜底。
	// secret 必须 ≥32 字符：否则 jwt.Init 会拒绝并静默落到默认密钥分支，
	// 测试虽仍能过，但走的不是生产同款初始化路径（且日志会多一条 warning）。
	t.Setenv("JWT_SECRET", "e2e-l1-test-jwt-secret-32-chars-min!!")
	t.Setenv("DB_USER", "x")
	t.Setenv("DB_PASSWORD", "x")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	// :memory: 的每条连接是独立库；限制为单连接，保证读写看到同一份数据。
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}

	if err := db.AutoMigrate(
		&model.User{},
		// 登录会签发并落库 refresh token（split-token 方案的 HttpOnly cookie 内容），
		// 缺这张表会让 wechat-login 在 500 上失败。
		&model.RefreshToken{},
		&model.ExchangeItem{},
		&model.ExchangeOrder{},
		&model.RecoveryPoint{},
		&model.SysConfig{},
		&model.RecyclingOrder{},
		&model.PointsTransaction{},
		&model.Challenge{},
		&model.Team{},
		&model.TeamMember{},
		&model.CarbonAccount{},
		&model.Organization{},
		&model.ContestTemplate{},
		&model.ContestTemplateOrg{},
		&model.Product{},
		&model.Notification{},
		&model.ProductionBatch{},
		&model.CertRecord{},
		&model.SourceRecord{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	return app.BuildApp(db), db
}

// ===== 响应结构 =====

type envelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type loginData struct {
	UserID      uint64 `json:"user_id"`
	Role        string `json:"role"`
	AccessToken string `json:"access_token"`
}

type meData struct {
	User struct {
		ID                 uint64  `json:"id"`
		OpenID             string  `json:"open_id"`
		Nickname           string  `json:"nickname"`
		Status             string  `json:"status"`
		PointsBalance      int     `json:"points_balance"`
		TotalRecycledKg    float64 `json:"total_recycled_kg"`
		TotalRecycledCount int     `json:"total_recycled_count"`
	} `json:"user"`
}

// ===== 请求 / 断言辅助 =====

func doJSON(t *testing.T, h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func mustStatus(t *testing.T, w *httptest.ResponseRecorder, want int, label string) string {
	t.Helper()
	body := w.Body.String()
	if w.Code != want {
		t.Fatalf("%s: 状态码=%d，期望 %d；body=%s", label, w.Code, want, snippet(body))
	}
	return body
}

func decodeEnvelope(t *testing.T, body, label string) envelope {
	t.Helper()
	var env envelope
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("%s: 响应不是合法 JSON: %v；body=%s", label, err, snippet(body))
	}
	return env
}

func mustCodeZero(t *testing.T, env envelope, label string) {
	t.Helper()
	if env.Code != 0 {
		t.Fatalf("%s: 信封 code=%d message=%q，期望 0", label, env.Code, env.Message)
	}
}

func mustData(t *testing.T, env envelope, v any, label string) {
	t.Helper()
	if len(env.Data) == 0 {
		t.Fatalf("%s: 信封 data 为空", label)
	}
	if err := json.Unmarshal(env.Data, v); err != nil {
		t.Fatalf("%s: 解析 data 失败: %v；data=%s", label, err, snippet(string(env.Data)))
	}
}

func hasRefreshCookie(w *httptest.ResponseRecorder) bool {
	for _, c := range w.Result().Cookies() {
		if c.Name == "pc_rt" && c.Value != "" {
			return true
		}
	}
	return false
}

func snippet(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 300 {
		return s[:300] + "..."
	}
	return s
}

// ===== 日志落盘 =====

// stepLog 把每一步的真实响应摘要同时写进 t.Log 与仓库根 tmp/<name>.log。
// 每次运行会重建文件（保留最后一次完整旅程的痕迹）。
//
// 每个 L 单元各用一个文件名（L1 → e2e_l1.log，L2 → e2e_l2.log）：go test 会
// 并行跑不同包的测试，同一文件互相覆盖会让证据变成「最后一个跑完的旅程」，
// 排查时看不出到底是哪一段断的。
type stepLog struct {
	t    *testing.T
	file *os.File
}

// newStepLog 保留 L1 的默认入口（e2e_l1.log）。
func newStepLog(t *testing.T) *stepLog {
	t.Helper()
	return newStepLogNamed(t, "e2e_l1.log")
}

// newStepLogNamed 按单元名落盘，供 L2/L3 复用同一套摘要格式。
func newStepLogNamed(t *testing.T, name string) *stepLog {
	t.Helper()
	dir := filepath.Join(repoRoot(t), "tmp")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建日志目录失败: %v", err)
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("创建日志文件失败: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })

	l := &stepLog{t: t, file: f}
	l.step("# E2E 开始 %s  log=%s  db=sqlite(:memory:)  engine=app.BuildApp",
		time.Now().Format(time.RFC3339), name)
	return l
}

func (l *stepLog) step(format string, args ...any) {
	l.t.Helper()
	line := fmt.Sprintf(format, args...)
	l.t.Log(line)
	_, _ = fmt.Fprintln(l.file, line)
}

// repoRoot 通过本文件位置反推仓库根，避免依赖 go test 的工作目录。
// backend/internal/e2e → 上三级即仓库根。
func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatalf("无法定位测试源文件路径")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

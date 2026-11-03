// L2 端到端：已登录用户 → 投递（预览 → 提交）→ M 端核销 → 积分到账。
//
// 与 L1 的关系：复用 e2e_l1_test.go 的 setupE2E / doJSON / stepLog，不重复造夹具。
// 与 L3 的边界：本文件**不碰兑换**（那是 L3），只覆盖"投递这条腿"能否真的把
// 积分写进余额与流水。
//
// 一个必须说清的业务事实：提交（submit）**不发放积分**，它只落一条
// PENDING_VERIFY 订单；积分与 total_recycled_count 都在 M 端扫码核销
// （POST /api/v1/m/verify-delivery）的那一刻才写。因此 L2 的旅程必须包含核销，
// 否则"积分到账"这一步在库里根本不存在——本测试用断言把这一点钉死（提交后
// 余额不变），避免以后有人误把积分挪到提交时就发放。
package e2e

import (
	"math"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/crypto"
	"gorm.io/gorm"
)

// TestE2EL2 跑通 L2：登录 → 预览 → 提交 → M 端核销 → 余额/流水/次数真实变化。
func TestE2EL2(t *testing.T) {
	engine, db := setupE2E(t)
	migrateL2Tables(t, db)
	lg := newStepLogNamed(t, "e2e_l2.log")

	const (
		code     = "e2e-l2-user-001"
		material = "PET"
		weightKg = 2.0
		// 新人登录奖励（见 service/auth_service.go WechatLogin）。
		startBalance = 50
	)

	// ===== Step 1 / 登录 =====
	// 只调用一次 wechat-login：该端点 per-IP 限流 burst=2，本轮不再二次调用
	// （L1 已经覆盖了"同身份二次登录"）。这一次调用同时完成建号与拿 token。
	w := doJSON(t, engine, http.MethodPost, "/api/v1/auth/wechat-login", "", gin.H{"code": code})
	body := mustStatus(t, w, http.StatusOK, "step1 login")
	env := decodeEnvelope(t, body, "step1 login")
	mustCodeZero(t, env, "step1 login")
	var login loginData
	mustData(t, env, &login, "step1 login")
	if login.UserID == 0 || len(login.AccessToken) < 64 {
		t.Fatalf("step1: 登录响应异常 user_id=%d token_len=%d；body=%s", login.UserID, len(login.AccessToken), body)
	}
	lg.step("step1 登录(仅一次 wechat-login)  status=%d code=%d user_id=%d role=%s token_len=%d",
		w.Code, env.Code, login.UserID, login.Role, len(login.AccessToken))

	// 基线：余额 50、回收次数 0（这两项是后续断言的参照，不能靠假设）。
	baseMe := readMe(t, engine, login.AccessToken)
	if baseMe.User.PointsBalance != startBalance || baseMe.User.TotalRecycledCount != 0 {
		t.Fatalf("step1 基线不符: points_balance=%d(期望 %d) total_recycled_count=%d(期望 0)",
			baseMe.User.PointsBalance, startBalance, baseMe.User.TotalRecycledCount)
	}
	lg.step("step1 基线 /users/me  points_balance=%d total_recycled_count=%d",
		baseMe.User.PointsBalance, baseMe.User.TotalRecycledCount)

	// ===== Step 2 / 投递预览 =====
	w2 := doJSON(t, engine, http.MethodPost, "/api/v1/recycling-orders/preview", login.AccessToken,
		gin.H{"input_kg": weightKg, "material_type": material})
	body2 := mustStatus(t, w2, http.StatusOK, "step2 preview")
	env2 := decodeEnvelope(t, body2, "step2 preview")
	mustCodeZero(t, env2, "step2 preview")
	var preview previewData
	mustData(t, env2, &preview, "step2 preview")
	if preview.EstimatedPoints <= 0 || preview.EstimatedCarbonKg <= 0 {
		t.Fatalf("step2: 预览估计值异常 points=%.4f carbon=%.4f；body=%s",
			preview.EstimatedPoints, preview.EstimatedCarbonKg, body2)
	}
	// 核销时的实际发放口径：round(weight×10 + carbon×0.1)（calcInfluencePoints）。
	expectedPoints := int(math.Round(preview.EstimatedPoints))
	lg.step("step2 预览  status=%d code=%d material=%s weight=%.2f estimated_points=%.4f(=实发 %d) estimated_carbon_kg=%.4f factor=%.2f",
		w2.Code, env2.Code, material, weightKg, preview.EstimatedPoints, expectedPoints,
		preview.EstimatedCarbonKg, preview.FactorValue)

	// ===== Step 3 / 提交 =====
	w3 := doJSON(t, engine, http.MethodPost, "/api/v1/recycling-orders/submit", login.AccessToken,
		gin.H{"material_type": material, "est_weight_kg": weightKg})
	body3 := mustStatus(t, w3, http.StatusCreated, "step3 submit")
	env3 := decodeEnvelope(t, body3, "step3 submit")
	mustCodeZero(t, env3, "step3 submit")
	var submit submitData
	mustData(t, env3, &submit, "step3 submit")
	if submit.OrderID == 0 || submit.VerificationCode == "" || submit.Status != "PENDING_VERIFY" {
		t.Fatalf("step3: 订单字段异常 id=%d code=%q status=%q；body=%s",
			submit.OrderID, submit.VerificationCode, submit.Status, body3)
	}
	if math.Abs(submit.CarbonScore-preview.EstimatedCarbonKg) > 1e-6 {
		t.Fatalf("step3: carbon_score=%.4f 与预览 %.4f 不一致（同一 wallet 计算链应一致）",
			submit.CarbonScore, preview.EstimatedCarbonKg)
	}
	// 关键反证：提交只是落单，余额与次数都不该动。
	afterSubmit := readMe(t, engine, login.AccessToken)
	if afterSubmit.User.PointsBalance != startBalance || afterSubmit.User.TotalRecycledCount != 0 {
		t.Fatalf("step3: 提交后余额/次数被提前改动 balance=%d count=%d（积分只应在核销时发放）",
			afterSubmit.User.PointsBalance, afterSubmit.User.TotalRecycledCount)
	}
	lg.step("step3 提交  status=%d code=%d order_id=%d verify_code=%s status=%s carbon_score=%.4f | 提交后余额仍=%d 次数仍=%d",
		w3.Code, env3.Code, submit.OrderID, submit.VerificationCode, submit.Status,
		submit.CarbonScore, afterSubmit.User.PointsBalance, afterSubmit.User.TotalRecycledCount)

	// ===== Step 4 / 种子真实点位 + 点位管理员 =====
	// 造数说明：仓库没有"注册 M 端账号"的对外接口（生产由运营后台创建），也
	// 没有可直接用于端到端登录的种子账号，测试只能直接写 in-memory 库。这里只
	// 造账号行与点位行，**不绕过**任何 HTTP 鉴权：下面的 manager token 仍由
	// BuildApp 里 jwt.Init 的同一把密钥签发，经由真实 MAdminAuth 与真实
	// VerifyDelivery handler 完成核销。
	manager, point := seedManagerAndPoint(t, db, "e2e-l2")
	lg.step("step4 种子数据  manager_user_id=%d point_id=%d point_name=%q stock_kg=%.2f capacity_kg=%.2f",
		manager.ID, point.ID, point.Name, point.CurrentStockKg, point.CapacityPerDayKg)

	// ===== Step 5 / M 端真实登录（/m/login → contact_phone + bcrypt 密码）=====
	// 00003 迁移补上 recovery_points.contact_phone 之后，这里走真实登录端点拿
	// manager token（不再签发 token 绕过）。三次调用都在 m/login 的 5 次突发
	// 限流额度内：成功 1 次 + 错误密码 1 次 + 不存在手机号 1 次。
	w5 := doJSON(t, engine, http.MethodPost, "/api/v1/m/login", "",
		gin.H{"phone": e2eManagerPhone, "password": e2eManagerPassword})
	body5 := mustStatus(t, w5, http.StatusOK, "step5 m-login")
	env5 := decodeEnvelope(t, body5, "step5 m-login")
	mustCodeZero(t, env5, "step5 m-login")
	var mLogin mLoginData
	mustData(t, env5, &mLogin, "step5 m-login")
	if mLogin.MAdminID != manager.ID || mLogin.Role != "manager" || len(mLogin.Token) < 64 {
		t.Fatalf("step5: M 端登录异常 m_admin_id=%d(期望 %d) role=%q token_len=%d；body=%s",
			mLogin.MAdminID, manager.ID, mLogin.Role, len(mLogin.Token), body5)
	}
	managerToken := mLogin.Token
	lg.step("step5 M端登录  status=%d code=%d m_admin_id=%d role=%s token_len=%d",
		w5.Code, env5.Code, mLogin.MAdminID, mLogin.Role, len(managerToken))

	// 5b/5c：错误密码与不存在手机号必须同为 401，且不泄露是哪一个失败。
	w5b := doJSON(t, engine, http.MethodPost, "/api/v1/m/login", "",
		gin.H{"phone": e2eManagerPhone, "password": "wrong-password"})
	body5b := mustStatus(t, w5b, http.StatusUnauthorized, "step5b m-login 错误密码")
	w5c := doJSON(t, engine, http.MethodPost, "/api/v1/m/login", "",
		gin.H{"phone": "13900000000", "password": e2eManagerPassword})
	body5c := mustStatus(t, w5c, http.StatusUnauthorized, "step5c m-login 不存在手机号")
	lg.step("step5b/5c 反证  wrong_password=%d body=%s | unknown_phone=%d body=%s",
		w5b.Code, snippet(body5b), w5c.Code, snippet(body5c))

	// ===== Step 6 / 扫码核销 → 积分到账 =====
	w6 := doJSON(t, engine, http.MethodPost, "/api/v1/m/verify-delivery", managerToken,
		gin.H{"verification_code": submit.VerificationCode})
	body6 := mustStatus(t, w6, http.StatusOK, "step6 verify")
	env6 := decodeEnvelope(t, body6, "step6 verify")
	mustCodeZero(t, env6, "step6 verify")
	var verify verifyData
	mustData(t, env6, &verify, "step6 verify")
	if verify.Status != "VERIFIED" || verify.OrderID != submit.OrderID || verify.Points != expectedPoints {
		t.Fatalf("step6: 核销响应异常 status=%q order_id=%d(期望 %d) points=%d(期望 %d)；body=%s",
			verify.Status, verify.OrderID, submit.OrderID, verify.Points, expectedPoints, body6)
	}
	lg.step("step6 核销  status=%d code=%d order_id=%d order_status=%s points_awarded=%d",
		w6.Code, env6.Code, verify.OrderID, verify.Status, verify.Points)

	// ===== Step 7 / 余额、次数、重量 =====
	afterVerify := readMe(t, engine, login.AccessToken)
	if afterVerify.User.TotalRecycledCount != 1 {
		t.Fatalf("step7: total_recycled_count=%d，期望 1（按次数计，不按重量）",
			afterVerify.User.TotalRecycledCount)
	}
	if math.Abs(afterVerify.User.TotalRecycledKg-weightKg) > 0.01 {
		t.Fatalf("step7: total_recycled_kg=%.2f，期望 %.2f", afterVerify.User.TotalRecycledKg, weightKg)
	}

	// ===== Step 8 / 积分流水 =====
	// 首次核销触发"每日首投加倍"（gamification.daily_bonus_multiplier 默认 2，
	// 本夹具的 sys_configs 为空）。因此真实余额变化 = 基础分 + 等额加成，
	// 流水里应有两条 EARN：RECYCLE_VERIFY 与 DAILY_BONUS。断言直接按真实流水
	// 推导总额，不写死"只涨 base"这种与实现不符的期望。
	ledger := readLedger(t, engine, login.AccessToken)
	var baseTx, bonusTx *ledgerItem
	for i := range ledger.Items {
		it := &ledger.Items[i]
		switch it.SourceType {
		case "RECYCLE_VERIFY":
			baseTx = it
		case "DAILY_BONUS":
			bonusTx = it
		}
	}
	if baseTx == nil {
		t.Fatalf("step8: 流水中缺 RECYCLE_VERIFY 记录；items=%+v", ledger.Items)
	}
	if baseTx.Type != "EARN" {
		t.Fatalf("step8: 回收流水方向=%q，期望 EARN（投递是获取积分，不是消耗）", baseTx.Type)
	}
	if baseTx.Amount != expectedPoints || baseTx.SourceID == "" {
		t.Fatalf("step8: 回收流水 amount=%d(期望 %d) source_id=%q", baseTx.Amount, expectedPoints, baseTx.SourceID)
	}
	if baseTx.BalanceAfter != startBalance+expectedPoints {
		t.Fatalf("step8: 回收流水 balance_after=%d(期望 %d)", baseTx.BalanceAfter, startBalance+expectedPoints)
	}
	if bonusTx == nil {
		t.Fatalf("step8: 流水中缺 DAILY_BONUS 记录（首投加倍未生效）；items=%+v", ledger.Items)
	}
	if bonusTx.Type != "EARN" || bonusTx.Amount != expectedPoints {
		t.Fatalf("step8: 首投加倍流水异常 type=%q amount=%d(默认倍率 2 时等于基础分 %d)",
			bonusTx.Type, bonusTx.Amount, expectedPoints)
	}
	wantBalance := startBalance + baseTx.Amount + bonusTx.Amount
	if afterVerify.User.PointsBalance != wantBalance {
		t.Fatalf("step8: points_balance=%d，期望 %d（起始 %d + 基础分 %d + 首投加倍 %d）",
			afterVerify.User.PointsBalance, wantBalance, startBalance, baseTx.Amount, bonusTx.Amount)
	}
	lg.step("step7/8 余额与流水  points_balance=%d(expected %d) total_recycled_count=%d total_recycled_kg=%.2f",
		afterVerify.User.PointsBalance, wantBalance, afterVerify.User.TotalRecycledCount, afterVerify.User.TotalRecycledKg)
	lg.step("step8 流水  RECYCLE_VERIFY: type=%s amount=%d balance_after=%d source_id=%s status=%s | DAILY_BONUS: type=%s amount=%d balance_after=%d",
		baseTx.Type, baseTx.Amount, baseTx.BalanceAfter, baseTx.SourceID, baseTx.Status,
		bonusTx.Type, bonusTx.Amount, bonusTx.BalanceAfter)

	// ===== Step 9 / 库内副作用：订单归属与点位库存 =====
	var order model.RecyclingOrder
	if err := db.First(&order, submit.OrderID).Error; err != nil {
		t.Fatalf("step9: 读订单失败: %v", err)
	}
	if order.Status != "VERIFIED" || order.VerifiedBy == nil || *order.VerifiedBy != manager.ID {
		t.Fatalf("step9: 订单状态/核销人异常 status=%q verified_by=%v", order.Status, order.VerifiedBy)
	}
	if order.RecoveryPointID != point.ID || order.PointAttribution != model.AttributionVerifier {
		t.Fatalf("step9: 归属未按核销人落库 point_id=%d(期望 %d) attribution=%q(期望 %q)",
			order.RecoveryPointID, point.ID, order.PointAttribution, model.AttributionVerifier)
	}
	var stockPoint model.RecoveryPoint
	if err := db.First(&stockPoint, point.ID).Error; err != nil {
		t.Fatalf("step9: 读点位失败: %v", err)
	}
	if math.Abs(stockPoint.CurrentStockKg-weightKg) > 0.01 {
		t.Fatalf("step9: 点位库存=%.2f，期望 %.2f（核销应加库存）",
			stockPoint.CurrentStockKg, weightKg)
	}
	var acct model.CarbonAccount
	if err := db.Where("user_id = ?", login.UserID).First(&acct).Error; err != nil {
		t.Fatalf("step9: 读碳账户失败: %v", err)
	}
	if acct.CyclesCompleted != 1 || math.Abs(acct.TotalCarbonReductionKg-preview.EstimatedCarbonKg) > 0.01 {
		t.Fatalf("step9: 碳账户 cycles=%d(期望 1) total_kg=%.4f(期望 %.4f)",
			acct.CyclesCompleted, acct.TotalCarbonReductionKg, preview.EstimatedCarbonKg)
	}
	lg.step("step9 库内副作用  order.status=%s verified_by=%v recovery_point_id=%d attribution=%s | point.stock_kg=%.2f | carbon_account.cycles=%d total_kg=%.4f",
		order.Status, *order.VerifiedBy, order.RecoveryPointID, order.PointAttribution,
		stockPoint.CurrentStockKg, acct.CyclesCompleted, acct.TotalCarbonReductionKg)

	// ===== Step 10 / 反证：未登录不能投递 =====
	w10 := doJSON(t, engine, http.MethodPost, "/api/v1/recycling-orders/submit", "",
		gin.H{"material_type": material, "est_weight_kg": weightKg})
	body10 := mustStatus(t, w10, http.StatusUnauthorized, "step10 submit 无 token")
	lg.step("step10 反证(无 token)  status=%d body=%s", w10.Code, snippet(body10))

	// ===== Step 11 / 反证：非法参数被拒 =====
	w11 := doJSON(t, engine, http.MethodPost, "/api/v1/recycling-orders/submit", login.AccessToken,
		gin.H{"material_type": material}) // 缺 est_weight_kg
	body11 := mustStatus(t, w11, http.StatusBadRequest, "step11 submit 缺 est_weight_kg")
	lg.step("step11 反证(非法参数)  status=%d body=%s", w11.Code, snippet(body11))

	// 订单 user_id 必须是登录用户本人（防越权落单）。
	if order.UserId != login.UserID {
		t.Fatalf("step9: 订单 user_id=%d，期望 %d", order.UserId, login.UserID)
	}
}

// ===== 环境扩展 =====

// migrateL2Tables 补 L1 夹具未覆盖、但 L2 旅程会触达的表。
//
// 为什么需要：L1 的 AutoMigrate 只迁账号链路必需的表；L2 会查询碳系数
// （carbon_coefficients）、写核销效果账本（verify_effects）、凭证事件
// （credential_events）、并在提交时查邀请关系（invite_relations）。缺表不会
// 让业务失败（这些副作用都是 best-effort），但会刷出一堆 "no such table" 日志，
// 把真实错误淹掉。全部仍只作用于本进程的 :memory: 库。
func migrateL2Tables(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.AutoMigrate(
		&model.CarbonCoefficient{},
		&model.VerifyEffect{},
		&model.CredentialEvent{},
		&model.InviteRelation{},
		&model.DispatchTask{},
	); err != nil {
		t.Fatalf("l2 automigrate: %v", err)
	}
}

const (
	e2eManagerPhone    = "13800138000"
	e2eManagerPassword = "e2e-manager-pass"
)

// seedManagerAndPoint 造一个点位 + 它的管理员账号。
//
// 造数理由：本仓库没有"注册 M 端账号"的对外接口（生产由运营后台创建），
// 端到端测试无法也不应新开这样的入口。这里只写两行数据（账号 + 点位）：
// 账号口令按生产口径写成 bcrypt 哈希，点位写 contact_phone 与 manager_user_id，
// 随后由真实的 POST /m/login 用「手机号 + 密码」换 manager token。
func seedManagerAndPoint(t *testing.T, db *gorm.DB, suffix string) (*model.User, *model.RecoveryPoint) {
	t.Helper()

	hash, err := crypto.BcryptHash(e2eManagerPassword, 4)
	if err != nil {
		t.Fatalf("hash manager password: %v", err)
	}
	manager := &model.User{
		OpenID:       "e2e_manager_" + suffix,
		Nickname:     "E2E 点位管理员",
		PasswordHash: hash,
		Status:       "ACTIVE",
	}
	if err := db.Create(manager).Error; err != nil {
		t.Fatalf("seed manager: %v", err)
	}

	point := &model.RecoveryPoint{
		Name:             "E2E 真实回收点",
		Address:          "上海市某校园回收站",
		Lat:              31.2300000,
		Lng:              121.4700000,
		ManagerUserID:    manager.ID,
		ContactPhone:     e2eManagerPhone,
		Status:           "ACTIVE",
		CurrentStockKg:   0,
		CapacityPerDayKg: 100,
	}
	if err := db.Create(point).Error; err != nil {
		t.Fatalf("seed recovery point: %v", err)
	}
	return manager, point
}

// ===== 响应结构（仅 L2 需要的补充）=====

type previewData struct {
	EstimatedPoints   float64 `json:"estimated_points"`
	EstimatedCarbonKg float64 `json:"estimated_carbon_kg"`
	FactorValue       float64 `json:"factor_value"`
	EstimatedWeightKg float64 `json:"estimated_weight_kg"`
	MaterialType      string  `json:"material_type"`
}

type mLoginData struct {
	MAdminID uint64 `json:"m_admin_id"`
	Role     string `json:"role"`
	Token    string `json:"token"`
}

type submitData struct {
	OrderID          uint64  `json:"order_id"`
	VerificationCode string  `json:"verification_code"`
	CarbonScore      float64 `json:"carbon_score"`
	Status           string  `json:"status"`
}

type verifyData struct {
	Status  string `json:"status"`
	Points  int    `json:"points"`
	OrderID uint64 `json:"order_id"`
}

type ledgerItem struct {
	Amount       int    `json:"amount"`
	BalanceAfter int    `json:"balance_after"`
	Type         string `json:"type"`
	SourceType   string `json:"source_type"`
	SourceID     string `json:"source_id"`
	Description  string `json:"description"`
	Status       string `json:"status"`
}

type ledgerData struct {
	Items      []ledgerItem `json:"items"`
	Pagination struct {
		Page     int   `json:"page"`
		PageSize int   `json:"page_size"`
		Total    int64 `json:"total"`
	} `json:"pagination"`
}

func readMe(t *testing.T, h http.Handler, token string) meData {
	t.Helper()
	w := doJSON(t, h, http.MethodGet, "/api/v1/users/me", token, nil)
	body := mustStatus(t, w, http.StatusOK, "read /users/me")
	env := decodeEnvelope(t, body, "read /users/me")
	mustCodeZero(t, env, "read /users/me")
	var me meData
	mustData(t, env, &me, "read /users/me")
	return me
}

func readLedger(t *testing.T, h http.Handler, token string) ledgerData {
	t.Helper()
	w := doJSON(t, h, http.MethodGet, "/api/v1/points/ledger?page=1&size=50", token, nil)
	body := mustStatus(t, w, http.StatusOK, "read /points/ledger")
	env := decodeEnvelope(t, body, "read /points/ledger")
	mustCodeZero(t, env, "read /points/ledger")
	var ledger ledgerData
	mustData(t, env, &ledger, "read /points/ledger")
	return ledger
}

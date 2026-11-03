// 并发单元：同一用户并行发起 20 次兑换下单，验证自提码唯一性与「不超卖、不透支」。
//
// 与 L1/L2/L3 的分工：那三条验证「一条旅程能不能走通」，本文件验证
// 「20 条同样的旅程同时涌进来时，共享状态会不会互相踩」。具体盯四件事：
//  1. self_pickup_code 全唯一（响应内唯一 + 库内无重复）；
//  2. 不出现 5xx —— 出现即说明有未处理的事务/锁错误被吞成了内部错误；
//  3. 终态等式严格成立：库存 = 初始 − 成功数×数量，余额 = 初始 − 成功数×单价；
//  4. SPEND 流水逐笔 balance_after 不同 —— 若并发扣分复用了同一份余额快照，
//     这里会直接暴露。
//
// 关于并发强度的诚实说明：sqlite(:memory:) 配 SetMaxOpenConns(1) 会把 DB 操作
// 串行化，所以本用例压的主要是 handler/服务层共享状态与随机码生成，而不是
// 跨连接的写竞争（后者要 MySQL 集成环境才压得出来）。即便如此，任何一处
// 共享状态写错（例如复用随机种子、读旧余额写流水）在这里也会变红。
//
// 余额通过真实投递链路补足（50 分新人分 + 4kg PET 核销），不直接改库，
// 避免出现「余额够但没有任何流水」的脏起点。
package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
)

// TestE2EConcurrentPickupCodes 并行 20 次兑换下单，校验自提码唯一与资金/库存守恒。
func TestE2EConcurrentPickupCodes(t *testing.T) {
	engine, db := setupE2E(t)
	migrateL2Tables(t, db)
	lg := newStepLogNamed(t, "e2e_concurrency.log")

	const (
		concurrency = 20
		price       = 5  // 单价（分）：20 单共需 100 分
		stockInit   = 20 // 库存恰好等于并发数，任何多扣都会立刻显现
		userCode    = "e2e-conc-user-001"
		material    = "PET"
		weightKg    = 4.0
	)

	// ===== Step 0 / 种子商品 =====
	item := seedExchangeItem(t, db, "并发兑换商品", price, stockInit, model.SupplyTypePartnerPickup)
	lg.step("step0 种子商品  item=%d 单价=%d分 库存=%d 计划并发=%d", item.ID, price, stockInit, concurrency)

	// ===== Step 1 / 用户登录（仅一次，避免触碰 wechat-login burst=2）=====
	w1 := doJSON(t, engine, http.MethodPost, "/api/v1/auth/wechat-login", "", gin.H{"code": userCode})
	b1 := mustStatus(t, w1, http.StatusOK, "step1 login")
	e1 := decodeEnvelope(t, b1, "step1 login")
	mustCodeZero(t, e1, "step1 login")
	var login loginData
	mustData(t, e1, &login, "step1 login")
	if login.UserID == 0 || len(login.AccessToken) < 64 {
		t.Fatalf("step1: 登录异常 user_id=%d token_len=%d", login.UserID, len(login.AccessToken))
	}

	// ===== Step 2 / 投递补足余额（真实链路）=====
	w2 := doJSON(t, engine, http.MethodPost, "/api/v1/recycling-orders/preview", login.AccessToken,
		gin.H{"input_kg": weightKg, "material_type": material})
	b2 := mustStatus(t, w2, http.StatusOK, "step2 preview")
	e2 := decodeEnvelope(t, b2, "step2 preview")
	mustCodeZero(t, e2, "step2 preview")
	var preview previewData
	mustData(t, e2, &preview, "step2 preview")

	w2b := doJSON(t, engine, http.MethodPost, "/api/v1/recycling-orders/submit", login.AccessToken,
		gin.H{"material_type": material, "est_weight_kg": weightKg})
	b2b := mustStatus(t, w2b, http.StatusCreated, "step2 submit")
	e2b := decodeEnvelope(t, b2b, "step2 submit")
	mustCodeZero(t, e2b, "step2 submit")
	var deposit submitData
	mustData(t, e2b, &deposit, "step2 submit")

	manager, point := seedManagerAndPoint(t, db, "e2e-conc")
	w2c := doJSON(t, engine, http.MethodPost, "/api/v1/m/login", "",
		gin.H{"phone": e2eManagerPhone, "password": e2eManagerPassword})
	b2c := mustStatus(t, w2c, http.StatusOK, "step2 m-login")
	e2c := decodeEnvelope(t, b2c, "step2 m-login")
	mustCodeZero(t, e2c, "step2 m-login")
	var mLogin mLoginData
	mustData(t, e2c, &mLogin, "step2 m-login")
	if mLogin.MAdminID != manager.ID || mLogin.Role != "manager" || len(mLogin.Token) < 64 {
		t.Fatalf("step2: M 端登录异常 m_admin_id=%d(期望 %d) role=%q", mLogin.MAdminID, manager.ID, mLogin.Role)
	}

	w2d := doJSON(t, engine, http.MethodPost, "/api/v1/m/verify-delivery", mLogin.Token,
		gin.H{"verification_code": deposit.VerificationCode})
	b2d := mustStatus(t, w2d, http.StatusOK, "step2 verify")
	e2d := decodeEnvelope(t, b2d, "step2 verify")
	mustCodeZero(t, e2d, "step2 verify")

	startBalance := readMe(t, engine, login.AccessToken).User.PointsBalance
	if startBalance < concurrency*price {
		t.Fatalf("step2: 补足后余额=%d，不足 %d 单 × %d 分；preview=%.4f verify=%s",
			startBalance, concurrency, price, preview.EstimatedPoints, snippet(b2d))
	}
	lg.step("step2 投递补足  preview=%.4f | verify status=%d | start_balance=%d（需 %d）",
		preview.EstimatedPoints, w2d.Code, startBalance, concurrency*price)

	// ===== Step 3 / 20 个 goroutine 同时下单 =====
	type result struct {
		status int
		body   string
	}
	results := make([]result, concurrency)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			// 这里刻意不复用 doJSON：它内部用 t.Fatalf，在子 goroutine 里
			// 调 FailNow 只终止该 goroutine，测试会继续跑成假绿。
			var buf bytes.Buffer
			_ = json.NewEncoder(&buf).Encode(gin.H{
				"item_id": item.ID, "quantity": 1, "pickup_point_id": point.ID,
			})
			req := httptest.NewRequest(http.MethodPost, "/api/v1/exchange-orders/create", &buf)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+login.AccessToken)
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)
			results[i] = result{status: rec.Code, body: rec.Body.String()}
		}(i)
	}
	close(start)
	wg.Wait()

	// ===== Step 4 / 汇总 + 唯一性 =====
	created := make([]orderData, 0, concurrency)
	statusCount := map[int]int{}
	conflictMsgs := map[string]int{}
	var others []string
	for i, r := range results {
		statusCount[r.status]++
		var env envelope
		if err := json.Unmarshal([]byte(r.body), &env); err != nil {
			t.Fatalf("step3 #%d: 响应不是合法 JSON: %v；body=%s", i, err, snippet(r.body))
		}
		switch r.status {
		case http.StatusCreated:
			mustCodeZero(t, env, "step3 create order")
			var od orderData
			mustData(t, env, &od, "step3 create order")
			created = append(created, od)
		case http.StatusConflict:
			conflictMsgs[env.Message]++
			if env.Message != "insufficient_points" && env.Message != "insufficient_stock" {
				t.Fatalf("step3 #%d: 409 message=%q，只允许容量耗尽类冲突", i, env.Message)
			}
		default:
			others = append(others, "#"+strconv.Itoa(i)+" status="+strconv.Itoa(r.status)+" body="+snippet(r.body))
		}
	}
	if len(others) > 0 {
		t.Fatalf("step3: 出现非 201/409 响应（含 5xx）%d 条: %v", len(others), others)
	}
	if len(created)+lenConflicts(conflictMsgs) != concurrency {
		t.Fatalf("step3: 成功 %d + 冲突 %d ≠ %d", len(created), lenConflicts(conflictMsgs), concurrency)
	}

	respCodes := map[string]int{}
	for _, od := range created {
		if len(od.SelfPickupCode) != 12 {
			t.Fatalf("step3: 自提码长度=%d(%q)，期望 12 位", len(od.SelfPickupCode), od.SelfPickupCode)
		}
		if od.Status != "PENDING" || od.PointsSpent != price {
			t.Fatalf("step3: 订单响应异常 %+v", od)
		}
		respCodes[od.SelfPickupCode]++
	}
	for code, n := range respCodes {
		if n != 1 {
			t.Fatalf("step3: 自提码 %q 在响应内出现 %d 次", code, n)
		}
	}
	if len(respCodes) != len(created) {
		t.Fatalf("step3: 自提码唯一数=%d ≠ 成功订单数=%d", len(respCodes), len(created))
	}

	// 库内核对：成功数与订单数一致、自提码无重复、且与响应逐条一致。
	var dbCodes []string
	if err := db.Model(&model.ExchangeOrder{}).Where("user_id = ?", login.UserID).
		Pluck("self_pickup_code", &dbCodes).Error; err != nil {
		t.Fatalf("step3: 读取库内自提码失败: %v", err)
	}
	if len(dbCodes) != len(created) {
		t.Fatalf("step3: 库内订单数=%d ≠ 成功数=%d（有 409 却落了单，或成功却未落单）", len(dbCodes), len(created))
	}
	dbCodeSet := map[string]int{}
	for _, c := range dbCodes {
		dbCodeSet[c]++
	}
	for c, n := range dbCodeSet {
		if n != 1 {
			t.Fatalf("step3: 库内自提码 %q 重复 %d 次", c, n)
		}
		if respCodes[c] != 1 {
			t.Fatalf("step3: 库内自提码 %q 不在响应集合中（响应与落库不一致）", c)
		}
	}

	// ===== Step 5 / 守恒：库存、余额、流水 =====
	successes := len(created)
	var itemAfter model.ExchangeItem
	if err := db.First(&itemAfter, item.ID).Error; err != nil {
		t.Fatalf("step3: 读商品失败: %v", err)
	}
	wantStock := stockInit - successes
	if itemAfter.StockQuantity != wantStock {
		t.Fatalf("step3: 库存终态=%d，期望 %d（%d − 成功 %d）", itemAfter.StockQuantity, wantStock, stockInit, successes)
	}

	endBalance := readMe(t, engine, login.AccessToken).User.PointsBalance
	wantBalance := startBalance - price*successes
	if endBalance != wantBalance {
		t.Fatalf("step3: 余额终态=%d，期望 %d（%d − %d×%d）", endBalance, wantBalance, startBalance, successes, price)
	}

	ledger := readLedger(t, engine, login.AccessToken)
	spendCount, spendSum := 0, 0
	balanceAfter := map[int]int{}
	for _, it := range ledger.Items {
		if it.SourceType != "EXCHANGE" {
			continue
		}
		if it.Type != "SPEND" || it.Amount != -price || it.Status != "SETTLED" {
			t.Fatalf("step3: SPEND 流水异常 %+v", it)
		}
		spendCount++
		spendSum += it.Amount
		balanceAfter[it.BalanceAfter]++
	}
	if spendCount != successes || spendSum != -price*successes {
		t.Fatalf("step3: EXCHANGE 流水 %d 条合计 %d，期望 %d 条合计 %d",
			spendCount, spendSum, successes, -price*successes)
	}
	if len(balanceAfter) != successes {
		t.Fatalf("step3: balance_after 唯一值=%d ≠ 流水数=%d（并发扣分复用了同一余额快照）",
			len(balanceAfter), successes)
	}

	lg.step("step3 并发下单  n=%d | 201=%d 409=%d other=%d | 唯一码=%d(库内=%d 去重=%d) | 库存=%d(期望%d) 余额=%d(期望%d) | SPEND=%d 条 合计=%d balance_after唯一=%d",
		concurrency, len(created), lenConflicts(conflictMsgs), len(others),
		len(respCodes), len(dbCodes), len(dbCodeSet),
		itemAfter.StockQuantity, wantStock, endBalance, wantBalance,
		spendCount, spendSum, len(balanceAfter))
	if lenConflicts(conflictMsgs) > 0 {
		lg.step("step3 冲突明细（容量耗尽属预期内）: %v", conflictMsgs)
	}
}

// lenConflicts 汇总 409 条数（按 message 分桶）。
func lenConflicts(msgs map[string]int) int {
	n := 0
	for _, c := range msgs {
		n += c
	}
	return n
}

// rawPost 在 goroutine 里发起请求但**不调用 t.***：
// testing.T 的 FailNow 只能终止当前 goroutine，在子 goroutine 里用会得到假绿。
func rawPost(engine *gin.Engine, path, token string) (int, string) {
	req := httptest.NewRequest(http.MethodPost, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// TestE2EConcurrentCancelVsPickup 同一订单并发「取消 + 核销」：恰好 1 成功。
//
// 这两条路径都必须以 `id + user_id + status='PENDING'` 的条件更新为闸门，
// 数据库层面只可能命中一条：赢了的那条改状态，输的那条拿 409。
// 若实现退化成「先查后写」，两者都可能通过前置校验，结果就是
// 「既退了积分又核销了订单」——这条用例会直接抓住它。
//
// 跑 5 轮。谁赢由 goroutine 调度与 DB 串行化共同决定，不硬编码赢家；
// 分支断言覆盖两种结果，每轮校验「回补只跟取消赢家绑定」：取消赢 →
// 余额/库存回到本轮起点且 RETURN +1；核销赢 → 余额/库存各自少 5/1 且 RETURN 不变。
// 实测 5 轮均为取消赢（先启动的 goroutine 先拿到唯一连接），这不改变
// 「恰好 1 成功」的核心断言，核销赢分支由 handler 层并发用例与既有 L3 覆盖。
func TestE2EConcurrentCancelVsPickup(t *testing.T) {
	engine, db := setupE2E(t)
	migrateL2Tables(t, db)
	lg := newStepLogNamed(t, "e2e_cancel_race.log")

	const (
		price  = 5
		rounds = 5
	)

	item := seedExchangeItem(t, db, "并发取消/核销商品", price, rounds, model.SupplyTypePartnerPickup)

	w0 := doJSON(t, engine, http.MethodPost, "/api/v1/auth/wechat-login", "", gin.H{"code": "e2e-race-user-001"})
	b0 := mustStatus(t, w0, http.StatusOK, "step0 login")
	e0 := decodeEnvelope(t, b0, "step0 login")
	mustCodeZero(t, e0, "step0 login")
	var login loginData
	mustData(t, e0, &login, "step0 login")
	_, point := seedManagerAndPoint(t, db, "e2e-race")

	cancelWins, pickupWins := 0, 0
	returnCount := int64(0)
	lg.step("step0 种子 item=%d(单价%d 库存%d) 并发轮次=%d", item.ID, price, rounds, rounds)

	for round := 0; round < rounds; round++ {
		balanceBefore := readMe(t, engine, login.AccessToken).User.PointsBalance
		stockBefore := itemStockOf(t, db, item.ID)

		w := doJSON(t, engine, http.MethodPost, "/api/v1/exchange-orders/create", login.AccessToken,
			gin.H{"item_id": item.ID, "quantity": 1, "pickup_point_id": point.ID})
		bw := mustStatus(t, w, http.StatusCreated, "step1 create order")
		ew := decodeEnvelope(t, bw, "step1 create order")
		mustCodeZero(t, ew, "step1 create order")
		var od orderData
		mustData(t, ew, &od, "step1 create order")

		cancelPath := "/api/v1/exchange-orders/" + u64s(od.OrderID) + "/cancel"
		pickupPath := "/api/v1/exchange-orders/" + u64s(od.OrderID) + "/confirm-pickup"

		var cancelCode, pickupCode int
		var cancelBody, pickupBody string
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			cancelCode, cancelBody = rawPost(engine, cancelPath, login.AccessToken)
		}()
		go func() {
			defer wg.Done()
			<-start
			pickupCode, pickupBody = rawPost(engine, pickupPath, login.AccessToken)
		}()
		close(start)
		wg.Wait()

		success, conflicts := 0, 0
		for _, code := range []int{cancelCode, pickupCode} {
			switch code {
			case http.StatusOK:
				success++
			case http.StatusConflict:
				conflicts++
			default:
				t.Fatalf("round %d: 出现 201/409 之外的响应 cancel=%d(%s) pickup=%d(%s)",
					round, cancelCode, snippet(cancelBody), pickupCode, snippet(pickupBody))
			}
		}
		if success != 1 || conflicts != 1 {
			t.Fatalf("round %d: 成功=%d 冲突=%d，必须恰好 1 成功 1 冲突 (cancel=%d pickup=%d)",
				round, success, conflicts, cancelCode, pickupCode)
		}

		var final model.ExchangeOrder
		if err := db.First(&final, od.OrderID).Error; err != nil {
			t.Fatalf("round %d: 读订单失败: %v", round, err)
		}
		var nReturn int64
		if err := db.Model(&model.PointsTransaction{}).
			Where("user_id = ? AND type = ?", login.UserID, "RETURN").Count(&nReturn).Error; err != nil {
			t.Fatalf("round %d: 统计 RETURN 流水失败: %v", round, err)
		}

		switch final.Status {
		case "CANCELLED":
			if cancelCode != http.StatusOK || pickupCode != http.StatusConflict {
				t.Fatalf("round %d: 终态 CANCELLED 但 cancel=%d pickup=%d", round, cancelCode, pickupCode)
			}
			if got := readMe(t, engine, login.AccessToken).User.PointsBalance; got != balanceBefore {
				t.Fatalf("round %d: 取消赢后余额=%d，期望回到 %d", round, got, balanceBefore)
			}
			if got := itemStockOf(t, db, item.ID); got != stockBefore {
				t.Fatalf("round %d: 取消赢后库存=%d，期望回到 %d", round, got, stockBefore)
			}
			if nReturn != returnCount+1 {
				t.Fatalf("round %d: RETURN 流水=%d，期望 %d（取消赢必须且只回补一次）", round, nReturn, returnCount+1)
			}
			returnCount++
			cancelWins++
		case "COMPLETED":
			if pickupCode != http.StatusOK || cancelCode != http.StatusConflict {
				t.Fatalf("round %d: 终态 COMPLETED 但 cancel=%d pickup=%d", round, cancelCode, pickupCode)
			}
			if got := readMe(t, engine, login.AccessToken).User.PointsBalance; got != balanceBefore-price {
				t.Fatalf("round %d: 核销赢后余额=%d，期望 %d（不得回补）", round, got, balanceBefore-price)
			}
			if got := itemStockOf(t, db, item.ID); got != stockBefore-1 {
				t.Fatalf("round %d: 核销赢后库存=%d，期望 %d", round, got, stockBefore-1)
			}
			if nReturn != returnCount {
				t.Fatalf("round %d: RETURN 流水=%d，期望 %d（核销赢不得回补）", round, nReturn, returnCount)
			}
			pickupWins++
		default:
			t.Fatalf("round %d: 终态=%s，只能是 CANCELLED / COMPLETED", round, final.Status)
		}

		lg.step("round%d 并发取消+核销  order=%d | cancel=%d pickup=%d | 终态=%s | balance=%d stock=%d | RETURN累计=%d",
			round, od.OrderID, cancelCode, pickupCode, final.Status,
			readMe(t, engine, login.AccessToken).User.PointsBalance, itemStockOf(t, db, item.ID), nReturn)
	}

	if cancelWins+pickupWins != rounds {
		t.Fatalf("轮次统计异常 cancelWins=%d pickupWins=%d rounds=%d", cancelWins, pickupWins, rounds)
	}
	lg.step("summary 取消赢=%d 核销赢=%d | 最终 balance=%d stock=%d RETURN=%d",
		cancelWins, pickupWins, readMe(t, engine, login.AccessToken).User.PointsBalance,
		itemStockOf(t, db, item.ID), returnCount)
}

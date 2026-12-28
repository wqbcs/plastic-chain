package service

import (
	"errors"
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
	"gorm.io/gorm"
)

// ============================================================================
// S8 归属真源化 —— 测试意图
//
// 这一组测试的对象不是"代码有没有跑通"，而是一句业务断言：
//
//	一笔订单归属于哪个回收点，由**核销人是谁**决定，而不是由客户端声称。
//
// 因此每个用例都按"如果这句断言是假的，什么会露馅"来构造，而不是按
// "把 happy path 再走一遍"来构造。特别是：声称与核销**故意设成不同的点**，
// 只有真的以核销人为准才会通过；歧义场景**故意造两个点**，只有真的拒绝
// 猜测才会通过。
//
// 背景：在 S8 之前，VerifyOrder 这条路径的测试覆盖率是 0。原有两个回收测试
// 都只走 SubmitOrder/GetUserOrders。这正是 S4 记下的教训——夹具越干净，
// 盲区越大——所以这里刻意把脏数据（悬空点位、一人多点、仓储未接线）当成
// 一等公民来建模。
// ============================================================================

// attributionFixture wires a RecyclingService with the real repositories that
// VerifyOrder actually touches. carbonRepo / pointsRepo are non-nil because
// VerifyOrder dereferences them unconditionally; the optional collaborators
// (notification / team / gamification / dispatch) stay nil on purpose so the
// test exercises the same degraded wiring the constructor documents.
type attributionFixture struct {
	db            *gorm.DB
	svc           RecyclingService
	userRepo      *repository.UserRepository
	recoveryRepo  *repository.RecoveryPointRepository
	recyclingRepo *repository.RecyclingOrderRepository
}

func newAttributionFixture(t *testing.T, wireRecoveryRepo bool) *attributionFixture {
	t.Helper()
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)

	wired := recoveryRepo
	if !wireRecoveryRepo {
		wired = nil
	}

	svc := NewRecyclingService(
		recyclingRepo, userRepo, carbonRepo, wired, pointsRepo,
		nil, nil, nil, nil, nil, nil, nil, nil, db,
	)
	return &attributionFixture{
		db:            db,
		svc:           svc,
		userRepo:      userRepo,
		recoveryRepo:  recoveryRepo,
		recyclingRepo: recyclingRepo,
	}
}

func (f *attributionFixture) mustUser(t *testing.T, openID string) *model.User {
	t.Helper()
	u := &model.User{OpenID: openID, Nickname: openID, Status: "ACTIVE"}
	if err := f.userRepo.Create(u); err != nil {
		t.Fatalf("create user %s: %v", openID, err)
	}
	return u
}

func (f *attributionFixture) mustPoint(t *testing.T, name string, managerID uint64) *model.RecoveryPoint {
	t.Helper()
	p := &model.RecoveryPoint{
		Name: name, Address: name + "路1号", Lat: 30, Lng: 120,
		ManagerUserID: managerID, Status: "ACTIVE", CapacityPerDayKg: 1000,
	}
	if err := f.db.Create(p).Error; err != nil {
		t.Fatalf("create point %s: %v", name, err)
	}
	return p
}

// mustSubmit submits an order for user with an optional declared point.
func (f *attributionFixture) mustSubmit(t *testing.T, userID, declaredPoint uint64, weight float64) *model.RecyclingOrder {
	t.Helper()
	o, err := f.svc.SubmitOrder(userID, model.RecyclingOrderCreateRequest{
		MaterialType:    "PET",
		WeightKg:        weight,
		ImageBase64:     "data",
		RecoveryPointID: declaredPoint,
	})
	if err != nil {
		t.Fatalf("SubmitOrder(declared=%d): %v", declaredPoint, err)
	}
	return o
}

// reload reads the persisted row, not the in-memory struct. Every assertion
// about attribution goes through here: the service also mutates the returned
// order for convenience, and asserting on that would happily pass even if the
// UPDATE never reached the database.
func (f *attributionFixture) reload(t *testing.T, id uint64) *model.RecyclingOrder {
	t.Helper()
	var row model.RecyclingOrder
	if err := f.db.First(&row, id).Error; err != nil {
		t.Fatalf("reload order %d: %v", id, err)
	}
	return &row
}

func (f *attributionFixture) stockOf(t *testing.T, pointID uint64) float64 {
	t.Helper()
	var p model.RecoveryPoint
	if err := f.db.First(&p, pointID).Error; err != nil {
		t.Fatalf("reload point %d: %v", pointID, err)
	}
	return p.CurrentStockKg
}

// ---------------------------------------------------------------------------
// 核心断言：事实优先于声称
// ---------------------------------------------------------------------------

// TestVerifierOverridesClientDeclaredPoint is the load-bearing test of S8.
//
// 用户下单时声称去 A 点，实际把塑料送到了 B 点、由 B 点管理员扫码核销。
// 平台亲眼见到的事实是 B。若归属仍记在 A，就意味着任何调用方都能靠改一个
// 整数把覆盖率灌到任意省份——而区域覆盖矩阵是参赛佐证材料。
func TestVerifierOverridesClientDeclaredPoint(t *testing.T) {
	f := newAttributionFixture(t, true)
	owner := f.mustUser(t, "s8_owner")
	verifier := f.mustUser(t, "s8_verifier")

	pointA := f.mustPoint(t, "A声称点", 0)
	pointB := f.mustPoint(t, "B核销点", verifier.ID)

	order := f.mustSubmit(t, owner.ID, pointA.ID, 3.0)
	if order.PointAttribution != model.AttributionDeclared {
		t.Fatalf("submit should mark DECLARED, got %q", order.PointAttribution)
	}

	if _, err := f.svc.VerifyOrder(order.VerifyCode, verifier.ID, 0); err != nil {
		t.Fatalf("VerifyOrder: %v", err)
	}

	row := f.reload(t, order.ID)
	if row.RecoveryPointID != pointB.ID {
		t.Fatalf("attribution must follow the verifier: want point %d (B), got %d",
			pointB.ID, row.RecoveryPointID)
	}
	if row.PointAttribution != model.AttributionVerifier {
		t.Fatalf("provenance must record VERIFIER, got %q", row.PointAttribution)
	}

	// 库存必须跟着**事实**走，不是跟着声称走。这条比归属字段更硬：
	// 库存喂给派单的容量过滤器，记错点位会让 A 显得更满、B 显得更空。
	if got := f.stockOf(t, pointB.ID); got != 3.0 {
		t.Fatalf("verifier's point should absorb the weight: want 3.0, got %v", got)
	}
	if got := f.stockOf(t, pointA.ID); got != 0 {
		t.Fatalf("declared-but-unused point must stay untouched: got %v", got)
	}
}

// TestRefusesToGuessWhenVerifierManagesMultiplePoints locks the "no fabrication"
// rule. manager_user_id 没有唯一索引，一人管多点是合法状态。仓储原有的
// FindByManagerUserID 用 .First() 会静默返回 ID 最小的那个——对 M 端首页只是
// 随便挑一个，对归属就是编造。
func TestRefusesToGuessWhenVerifierManagesMultiplePoints(t *testing.T) {
	f := newAttributionFixture(t, true)
	owner := f.mustUser(t, "s8_owner_multi")
	verifier := f.mustUser(t, "s8_verifier_multi")

	declared := f.mustPoint(t, "声称点", 0)
	first := f.mustPoint(t, "管辖点1", verifier.ID)  // 更小的 ID —— .First() 会挑中它
	second := f.mustPoint(t, "管辖点2", verifier.ID) // 更大的 ID

	order := f.mustSubmit(t, owner.ID, declared.ID, 2.0)
	if _, err := f.svc.VerifyOrder(order.VerifyCode, verifier.ID, 0); err != nil {
		t.Fatalf("VerifyOrder: %v", err)
	}

	row := f.reload(t, order.ID)
	if row.RecoveryPointID == first.ID {
		t.Fatalf("ambiguity was resolved by row order — that is fabrication, not attribution "+
			"(order landed on point %d, the lowest managed ID)", first.ID)
	}
	if row.RecoveryPointID == second.ID {
		t.Fatalf("ambiguity was resolved by picking the other managed point %d", second.ID)
	}
	if row.RecoveryPointID != declared.ID {
		t.Fatalf("ambiguous verification must leave the pre-existing attribution intact: want %d, got %d",
			declared.ID, row.RecoveryPointID)
	}
	// 归属没有被本次核销改写，血缘就必须仍然是下单时的 DECLARED，
	// 而不是被升格成 VERIFIER —— 否则佐证包会声称"这条经过核销人确认"。
	if row.PointAttribution != model.AttributionDeclared {
		t.Fatalf("provenance must not be upgraded to VERIFIER on an ambiguous verify, got %q",
			row.PointAttribution)
	}
}

// TestVerifierWithNoManagedPointLeavesOrderHonestlyUnattributed covers the
// 运营/管理员代核销 case: the verifier is a real human but manages no point.
// 正确行为是**如实留白**（交给 S7 对账作为具名调节项报出来），而不是随手
// 挂到一个看起来合理的点上。
func TestVerifierWithNoManagedPointLeavesOrderHonestlyUnattributed(t *testing.T) {
	f := newAttributionFixture(t, true)
	owner := f.mustUser(t, "s8_owner_orphan")
	admin := f.mustUser(t, "s8_admin_no_point")
	bystander := f.mustPoint(t, "旁观点", 0)

	// 不声称点位：这是 SubmitOrder 允许的（RecoveryPointID 无 binding:"required"）。
	order := f.mustSubmit(t, owner.ID, 0, 4.0)
	if order.PointAttribution != "" {
		t.Fatalf("no declared point should leave provenance empty, got %q", order.PointAttribution)
	}

	if _, err := f.svc.VerifyOrder(order.VerifyCode, admin.ID, 0); err != nil {
		t.Fatalf("VerifyOrder must still succeed (verification is the money path): %v", err)
	}

	row := f.reload(t, order.ID)
	if row.Status != "VERIFIED" {
		t.Fatalf("order should be VERIFIED, got %s", row.Status)
	}
	if row.RecoveryPointID != 0 {
		t.Fatalf("unattributable order must stay unattributed, got point %d", row.RecoveryPointID)
	}
	if got := f.stockOf(t, bystander.ID); got != 0 {
		t.Fatalf("no point may absorb an unattributed order, bystander stock=%v", got)
	}
}

// TestAttributionAndStatusLandInTheSameWrite guards against a "verified but
// unattributed" intermediate state. 若归属和状态分两次写，中间态一旦崩在
// 那里，后面谁也说不清那是 bug 残留还是真的无法归属。
func TestAttributionAndStatusLandInTheSameWrite(t *testing.T) {
	f := newAttributionFixture(t, true)
	owner := f.mustUser(t, "s8_owner_atomic")
	verifier := f.mustUser(t, "s8_verifier_atomic")
	point := f.mustPoint(t, "原子点", verifier.ID)

	order := f.mustSubmit(t, owner.ID, 0, 1.5)
	if _, err := f.svc.VerifyOrder(order.VerifyCode, verifier.ID, 0); err != nil {
		t.Fatalf("VerifyOrder: %v", err)
	}

	row := f.reload(t, order.ID)
	switch {
	case row.Status == "VERIFIED" && row.PointAttribution == model.AttributionVerifier &&
		row.RecoveryPointID == point.ID:
		// the only acceptable combination
	default:
		t.Fatalf("status/attribution must be consistent in one write: status=%s point=%d provenance=%q",
			row.Status, row.RecoveryPointID, row.PointAttribution)
	}
	if row.VerifiedBy == nil || *row.VerifiedBy != verifier.ID {
		t.Fatalf("verified_by must record the actor, got %v", row.VerifiedBy)
	}
}

// ---------------------------------------------------------------------------
// 下单侧：悬空引用是硬错误
// ---------------------------------------------------------------------------

// TestSubmitRejectsDanglingRecoveryPoint. recovery_point_id 在 schema 上没有
// 外键约束，此前客户端传什么就落什么。选择硬拒绝而不是静默降级为 0：客户端
// 引用了不存在的资源是 400 类错误；改成 0 会把客户端 bug 和真实的"用户没选
// 点位"混成同一种状态。
func TestSubmitRejectsDanglingRecoveryPoint(t *testing.T) {
	f := newAttributionFixture(t, true)
	owner := f.mustUser(t, "s8_owner_dangling")

	_, err := f.svc.SubmitOrder(owner.ID, model.RecyclingOrderCreateRequest{
		MaterialType:    "PET",
		WeightKg:        2.0,
		ImageBase64:     "data",
		RecoveryPointID: 999999,
	})
	if !errors.Is(err, errcode.ErrRecoveryPointNotFound) {
		t.Fatalf("want ErrRecoveryPointNotFound, got %v", err)
	}

	// 拒绝必须是原子的：不能留下一条半成品订单。
	var n int64
	if err := f.db.Model(&model.RecyclingOrder{}).Count(&n).Error; err != nil {
		t.Fatalf("count orders: %v", err)
	}
	if n != 0 {
		t.Fatalf("rejected submission must not persist an order, found %d rows", n)
	}
}

// TestSubmitWithoutPointSkipsExistenceCheck: 0 不是"不存在的点位"，是"没选点位"。
// 两者必须走不同分支，否则整个不带定位、不选点的 C 端主流程会被 S8 打死。
func TestSubmitWithoutPointSkipsExistenceCheck(t *testing.T) {
	f := newAttributionFixture(t, true)
	owner := f.mustUser(t, "s8_owner_nopoint")

	order, err := f.svc.SubmitOrder(owner.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET", WeightKg: 1.0, ImageBase64: "data",
	})
	if err != nil {
		t.Fatalf("submitting without a point must stay legal: %v", err)
	}
	if order.RecoveryPointID != 0 || order.PointAttribution != "" {
		t.Fatalf("expected no attribution, got point=%d provenance=%q",
			order.RecoveryPointID, order.PointAttribution)
	}
}

// TestSubmitAcceptsInactivePointByDesign pins a deliberate boundary: S8 校验的是
// **存在性**，不是**可用性**。停用点位仍接受声称，因为：
//   - 派单侧已用 ListActive() 过滤，不会把新单派过去；
//   - 归属最终以核销人为准，声称本身影响不了佐证材料；
//   - 反过来硬拒绝会让一个临时停用的点把已经站在门口的用户卡死在流程中间。
//
// 这条测试的作用是：将来若有人想改成"停用即拒绝"，必须先删掉这个断言，
// 从而被迫意识到自己在改一个有意为之的边界，而不是修一个疏漏。
func TestSubmitAcceptsInactivePointByDesign(t *testing.T) {
	f := newAttributionFixture(t, true)
	owner := f.mustUser(t, "s8_owner_inactive")
	p := f.mustPoint(t, "停用点", 0)
	if err := f.db.Model(&model.RecoveryPoint{}).Where("id = ?", p.ID).
		UpdateColumn("status", "INACTIVE").Error; err != nil {
		t.Fatalf("deactivate point: %v", err)
	}

	order, err := f.svc.SubmitOrder(owner.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET", WeightKg: 1.0, ImageBase64: "data", RecoveryPointID: p.ID,
	})
	if err != nil {
		t.Fatalf("existence check must not become an availability check: %v", err)
	}
	if order.PointAttribution != model.AttributionDeclared {
		t.Fatalf("want DECLARED, got %q", order.PointAttribution)
	}
}

// ---------------------------------------------------------------------------
// 装配退化：未接线不得升级为 panic
// ---------------------------------------------------------------------------

// TestVerifyDoesNotPanicWhenRecoveryRepoUnwired is a regression test for a real
// nil-panic found while writing these tests.
//
// AdjustStockKg 内部解引用 r.db。核销路径此前无条件调用它，于是任何
// recoveryRepo=nil 的装配（既有测试就是这么构造服务的）只要碰上一笔带点位的
// 订单就会 panic —— 把一次装配错误升级成核销链路 500。之所以一直没暴露，
// 是因为在 S8 之前没有任何测试走过 VerifyOrder。
func TestVerifyDoesNotPanicWhenRecoveryRepoUnwired(t *testing.T) {
	f := newAttributionFixture(t, false) // recoveryRepo 未接线
	owner := f.mustUser(t, "s8_owner_unwired")
	verifier := f.mustUser(t, "s8_verifier_unwired")
	point := f.mustPoint(t, "未接线点", verifier.ID)

	// 未接线时存在性校验被跳过（大声记日志），订单照常带点位落库。
	order := f.mustSubmit(t, owner.ID, point.ID, 2.0)
	if order.RecoveryPointID != point.ID {
		t.Fatalf("unwired submit should still carry the declared point, got %d", order.RecoveryPointID)
	}

	res, err := f.svc.VerifyOrder(order.VerifyCode, verifier.ID, 0)
	if err != nil {
		t.Fatalf("verification must survive a missing recovery repo: %v", err)
	}
	if res.Order.Status != "VERIFIED" {
		t.Fatalf("want VERIFIED, got %s", res.Order.Status)
	}
	// 归属不得被"猜"出来：没有仓储就没有查询能力，只能沿用声称值。
	row := f.reload(t, order.ID)
	if row.PointAttribution != model.AttributionDeclared {
		t.Fatalf("unwired verify must not claim VERIFIER provenance, got %q", row.PointAttribution)
	}
}

// TestSubmitDoesNotPanicWhenRecoveryRepoUnwired: 未接线时放行而不是全盘拒绝——
// 否则一个周边依赖没接好会让整个 C 端投放不可用。
func TestSubmitDoesNotPanicWhenRecoveryRepoUnwired(t *testing.T) {
	f := newAttributionFixture(t, false)
	owner := f.mustUser(t, "s8_owner_unwired_submit")

	// 故意用一个数据库里根本不存在的 ID：未接线时无从校验，只能放行。
	order, err := f.svc.SubmitOrder(owner.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET", WeightKg: 1.0, ImageBase64: "data", RecoveryPointID: 424242,
	})
	if err != nil {
		t.Fatalf("unwired submit must degrade, not fail: %v", err)
	}
	if order.RecoveryPointID != 424242 {
		t.Fatalf("want the declared id preserved, got %d", order.RecoveryPointID)
	}
}

// ---------------------------------------------------------------------------
// 仓储层：ListByManagerUserID 的契约
// ---------------------------------------------------------------------------

// TestListByManagerUserIDReturnsEveryPoint is what makes the "refuse to guess"
// rule possible at all: if the repository collapsed the result to one row,
// the service could never tell "one point" from "several".
func TestListByManagerUserIDReturnsEveryPoint(t *testing.T) {
	f := newAttributionFixture(t, true)
	mgr := f.mustUser(t, "s8_mgr_list")
	f.mustPoint(t, "点1", mgr.ID)
	f.mustPoint(t, "点2", mgr.ID)
	f.mustPoint(t, "别人的点", 99999)

	got, err := f.recoveryRepo.ListByManagerUserID(mgr.ID)
	if err != nil {
		t.Fatalf("ListByManagerUserID: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 managed points, got %d", len(got))
	}
	for _, p := range got {
		if p.ManagerUserID != mgr.ID {
			t.Fatalf("leaked another manager's point %d", p.ID)
		}
	}

	// managerUserID=0 是"未指派"的哨兵值，不是一个真实管理员。
	// 若这里返回所有 manager_user_id=0 的点，核销时就会把它们全部当成
	// 某个人的管辖范围。
	orphans, err := f.recoveryRepo.ListByManagerUserID(0)
	if err != nil {
		t.Fatalf("ListByManagerUserID(0): %v", err)
	}
	if len(orphans) != 0 {
		t.Fatalf("manager id 0 must resolve to nothing, got %d points", len(orphans))
	}
}

// TestExistsByIDTreatsAbsenceAsAnAnswer: 不存在不是错误，是一个答案。
// 若用 (bool, error) 里的 error 表达"没找到"，调用方就必须区分
// "查不到" 和 "查不了"，而这两件事需要完全相反的处理。
func TestExistsByIDTreatsAbsenceAsAnAnswer(t *testing.T) {
	f := newAttributionFixture(t, true)
	p := f.mustPoint(t, "存在点", 0)

	ok, err := f.recoveryRepo.ExistsByID(p.ID)
	if err != nil || !ok {
		t.Fatalf("existing point: ok=%v err=%v", ok, err)
	}
	ok, err = f.recoveryRepo.ExistsByID(p.ID + 10000)
	if err != nil {
		t.Fatalf("absence must not be reported as an error: %v", err)
	}
	if ok {
		t.Fatal("missing point reported as existing")
	}
	ok, err = f.recoveryRepo.ExistsByID(0)
	if err != nil || ok {
		t.Fatalf("id 0 is 'no point selected', never an existing row: ok=%v err=%v", ok, err)
	}
}

// ---------------------------------------------------------------------------
// 隔离性
// ---------------------------------------------------------------------------

// TestAttributionDoesNotBleedBetweenVerifiers: 两个管理员各管一个点，各核销
// 一单。若归属实现里混进了任何"取第一个/取最近一次"的共享状态，这里会串。
func TestAttributionDoesNotBleedBetweenVerifiers(t *testing.T) {
	f := newAttributionFixture(t, true)
	owner := f.mustUser(t, "s8_owner_bleed")
	v1 := f.mustUser(t, "s8_v1")
	v2 := f.mustUser(t, "s8_v2")
	p1 := f.mustPoint(t, "点位一", v1.ID)
	p2 := f.mustPoint(t, "点位二", v2.ID)

	o1 := f.mustSubmit(t, owner.ID, 0, 1.0)
	o2 := f.mustSubmit(t, owner.ID, 0, 2.0)

	if _, err := f.svc.VerifyOrder(o1.VerifyCode, v1.ID, 0); err != nil {
		t.Fatalf("verify o1: %v", err)
	}
	if _, err := f.svc.VerifyOrder(o2.VerifyCode, v2.ID, 0); err != nil {
		t.Fatalf("verify o2: %v", err)
	}

	if got := f.reload(t, o1.ID).RecoveryPointID; got != p1.ID {
		t.Fatalf("o1 should belong to p1(%d), got %d", p1.ID, got)
	}
	if got := f.reload(t, o2.ID).RecoveryPointID; got != p2.ID {
		t.Fatalf("o2 should belong to p2(%d), got %d", p2.ID, got)
	}
	if got := f.stockOf(t, p1.ID); got != 1.0 {
		t.Fatalf("p1 stock want 1.0, got %v", got)
	}
	if got := f.stockOf(t, p2.ID); got != 2.0 {
		t.Fatalf("p2 stock want 2.0, got %v", got)
	}
}

// TestAttributionConstantsAreDistinctAndStable guards the provenance vocabulary
// itself. 这些字符串会直接出现在参赛佐证包里；若两个常量取值相同，血缘就变成
// 了一个永远为真的标签，而任何审查者都看不出来。
func TestAttributionConstantsAreDistinctAndStable(t *testing.T) {
	all := map[string]string{
		"verifier": model.AttributionVerifier,
		"dispatch": model.AttributionDispatch,
		"declared": model.AttributionDeclared,
	}
	seen := map[string]string{}
	for name, v := range all {
		if v == "" {
			t.Fatalf("%s constant is empty — empty means 'unset' in the service, "+
				"so an empty constant would silently disable provenance", name)
		}
		if prev, dup := seen[v]; dup {
			t.Fatalf("constants %s and %s share the value %q", prev, name, v)
		}
		seen[v] = name
	}
	// 取值被写进数据库并出现在导出材料里，改动等于一次数据迁移。
	if model.AttributionVerifier != "VERIFIER" ||
		model.AttributionDispatch != "DISPATCH" ||
		model.AttributionDeclared != "DECLARED" {
		t.Fatal("provenance values are persisted; changing them requires a migration, " +
			"not just an edit")
	}
}

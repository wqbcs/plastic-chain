package service

import (
	"errors"
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// ============================================================================
// 多点位核验员「这袋料落在哪个点」—— 测试意图
//
// 一个核验员管多个点位是真实场景（一个站点几个投放箱、一个片区几个回收点）。
// 这种账号核销**未归属单**（用户下单时没选点）时，服务端不允许猜，于是订单
// 核销完归属仍是 0，库存 AdjustStockKg 被整段跳过：真实收到的塑料在系统里
// 不存在，而派单容量过滤器读的正是这个库存，点位越显空就越继续被派单。
//
// 线上痕迹：订单 129/130 的 verify_effects 里只有 POINTS / CARBON，没有 STOCK。
// 演示库里同一条链的起因是 seeddemo 幂等失效、把四个同名演示点位都绑到了同一
// 个核验员名下（见 cmd/seeddemo/ensureDemoPoint 的注释）。
//
// 所以 M 端要能把「进了哪个点」这一个事实交上来，服务端要做的是校验这份
// 事实真属于他 —— 而不是替他挑一个。
// ============================================================================

// TestChosenPointAttributesUnattributedOrderAndCountsStock 覆盖主路径：
// 管两个点的核验员在核销时指定了第二个点，订单必须归到那一个点、库存必须加、
// 并且 StockCounted 要为 true（M 端靠它决定要不要对核销员说"料没记进库"）。
func TestChosenPointAttributesUnattributedOrderAndCountsStock(t *testing.T) {
	f := newAttributionFixture(t, true)
	owner := f.mustUser(t, "chosen_owner")
	verifier := f.mustUser(t, "chosen_verifier_multi")

	first := f.mustPoint(t, "管辖点1", verifier.ID)
	second := f.mustPoint(t, "管辖点2", verifier.ID)
	// 一个不属于他的点，用来确认"选点"不是"随便挑个点"。
	f.mustPoint(t, "别人的点", 0)

	// 未归属单：用户下单时没选点位。
	order := f.mustSubmit(t, owner.ID, 0, 3.0)

	res, err := f.svc.VerifyOrder(order.VerifyCode, verifier.ID, second.ID)
	if err != nil {
		t.Fatalf("VerifyOrder with chosen point: %v", err)
	}
	if !res.StockCounted {
		t.Fatalf("chosen-point verify must report StockCounted=true")
	}
	if res.AttributedPointID != second.ID {
		t.Fatalf("result attributed point = %d, want %d", res.AttributedPointID, second.ID)
	}

	row := f.reload(t, order.ID)
	if row.RecoveryPointID != second.ID {
		t.Fatalf("order point = %d, want the chosen %d (first managed is %d — picking it would be a guess)",
			row.RecoveryPointID, second.ID, first.ID)
	}
	if row.PointAttribution != model.AttributionVerifier {
		t.Fatalf("provenance = %q, want %q", row.PointAttribution, model.AttributionVerifier)
	}
	if row.Status != "VERIFIED" {
		t.Fatalf("status = %s, want VERIFIED", row.Status)
	}
	if got := f.stockOf(t, second.ID); got != 3.0 {
		t.Fatalf("chosen point stock = %v, want 3.0 — the plastic is physically there", got)
	}
	if got := f.stockOf(t, first.ID); got != 0 {
		t.Fatalf("the other managed point must not absorb the load, stock=%v", got)
	}
}

// TestChosenPointMustBelongToVerifier 守住边界：核验员点了别的点位，整单核销
// 必须被拒绝，而且订单状态不能动 —— 否则任何人都能靠传一个整数往别人的点位
// 灌库存，把容量与区域覆盖数据一起污染。
func TestChosenPointMustBelongToVerifier(t *testing.T) {
	f := newAttributionFixture(t, true)
	owner := f.mustUser(t, "foreign_owner")
	verifier := f.mustUser(t, "foreign_verifier")
	f.mustPoint(t, "自己的点", verifier.ID)
	foreign := f.mustPoint(t, "别人的点", 0)

	order := f.mustSubmit(t, owner.ID, 0, 2.0)

	_, err := f.svc.VerifyOrder(order.VerifyCode, verifier.ID, foreign.ID)
	if !errors.Is(err, errcode.ErrForbiddenAccess) {
		t.Fatalf("want ErrForbiddenAccess, got %v", err)
	}

	row := f.reload(t, order.ID)
	if row.Status != "PENDING_VERIFY" {
		t.Fatalf("a refused verify must not touch the order, status=%s", row.Status)
	}
	if got := f.stockOf(t, foreign.ID); got != 0 {
		t.Fatalf("foreign point stock must stay 0, got %v", got)
	}
}

// TestUnattributedVerifyWithoutChoiceReportsStockNotCounted 钉住"诚实披露"这一半：
// 管多个点又不选点，核销仍然成功（积分/碳是钱，不能连带失败），但结果必须
// 明确说"库存没记"。少了这一条，M 端就没有办法区分"全都入账了"和"料记丢了"。
func TestUnattributedVerifyWithoutChoiceReportsStockNotCounted(t *testing.T) {
	f := newAttributionFixture(t, true)
	owner := f.mustUser(t, "nocount_owner")
	verifier := f.mustUser(t, "nocount_verifier_multi")
	f.mustPoint(t, "管辖点1", verifier.ID)
	f.mustPoint(t, "管辖点2", verifier.ID)

	order := f.mustSubmit(t, owner.ID, 0, 1.5)

	res, err := f.svc.VerifyOrder(order.VerifyCode, verifier.ID, 0)
	if err != nil {
		t.Fatalf("VerifyOrder: %v", err)
	}
	if res.StockCounted {
		t.Fatalf("multi-point verifier without a choice must report StockCounted=false")
	}
	if res.AttributedPointID != 0 {
		t.Fatalf("unattributed order must report point 0, got %d", res.AttributedPointID)
	}
	if res.PointsAwarded <= 0 {
		t.Fatalf("points must still be credited, got %d", res.PointsAwarded)
	}
}

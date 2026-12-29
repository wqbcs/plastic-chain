package service

import (
	"strings"
	"testing"

	"github.com/plastic-chain/backend/internal/model"
)

// SP-8 接线验收：SubmitOrder 落库前必须真的跑过扫描器，把风险结论写回订单。
// 纯函数规则覆盖在 fraud_scanner_test.go；这里只钉住「下单回路确实调用了扫描器」。

func TestSubmitOrder_FlagsHeavyOrderAsRisk(t *testing.T) {
	f := newDeclaredPointFixture(t)

	order, err := f.svc.SubmitOrder(f.userID, model.RecyclingOrderCreateRequest{
		MaterialType:    "PET",
		WeightKg:        30.0, // 超过默认重量上限 20kg → WEIGHT_OUTLIER
		OriginLat:       f.nearPoint.Lat,
		OriginLng:       f.nearPoint.Lng,
		RecoveryPointID: f.chosenNear.ID,
	})
	if err != nil {
		t.Fatalf("SubmitOrder: %v", err)
	}

	if order.RiskLevel != FraudLevelRisk {
		t.Fatalf("重量离群单应为 RISK，实际 %s（score=%d）", order.RiskLevel, order.RiskScore)
	}
	if order.RiskScore <= 0 {
		t.Fatalf("风险分必须 > 0，实际 %d", order.RiskScore)
	}
	if !strings.Contains(order.RiskFlags, FraudWeightOutlier) {
		t.Fatalf("风险规则码应包含 %s，实际 %s", FraudWeightOutlier, order.RiskFlags)
	}
	if order.RiskScannedAt == nil {
		t.Fatalf("扫描时间必须落库（RiskScannedAt 非空）")
	}
}

func TestSubmitOrder_CleanOrderStaysOK(t *testing.T) {
	f := newDeclaredPointFixture(t)

	order, err := f.svc.SubmitOrder(f.userID, model.RecyclingOrderCreateRequest{
		MaterialType:    "PET",
		WeightKg:        3.0,
		OriginLat:       f.nearPoint.Lat,
		OriginLng:       f.nearPoint.Lng,
		RecoveryPointID: f.chosenNear.ID,
	})
	if err != nil {
		t.Fatalf("SubmitOrder: %v", err)
	}

	if order.RiskLevel != FraudLevelOK {
		t.Fatalf("正常单应为 OK，实际 %s", order.RiskLevel)
	}
	if order.RiskScore != 0 {
		t.Fatalf("干净单风险分应为 0，实际 %d", order.RiskScore)
	}
	if order.RiskFlags != "" {
		t.Fatalf("干净单不应落规则码，实际 %s", order.RiskFlags)
	}
	if order.RiskScannedAt == nil {
		t.Fatalf("即便干净单也应记录扫描时间")
	}
}

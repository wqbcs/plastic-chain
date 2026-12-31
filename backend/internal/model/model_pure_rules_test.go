package model

import "testing"

// 申诉状态机：仅 OPEN → RESOLVED / CLOSED 合法；终态不可迁出，同状态不算迁移。
func TestAppealCanTransition(t *testing.T) {
	allowed := [][2]string{
		{AppealOpen, AppealResolved},
		{AppealOpen, AppealClosed},
	}
	for _, m := range allowed {
		if !AppealCanTransition(m[0], m[1]) {
			t.Errorf("%s→%s 应允许", m[0], m[1])
		}
	}

	rejected := [][2]string{
		{AppealOpen, AppealOpen},       // 同状态
		{AppealResolved, AppealOpen},   // 终态迁出
		{AppealClosed, AppealOpen},      // 终态迁出
		{AppealResolved, AppealClosed}, // 终态迁出
		{AppealOpen, "BOGUS"},          // 非法目标
	}
	for _, m := range rejected {
		if AppealCanTransition(m[0], m[1]) {
			t.Errorf("%s→%s 应拒绝", m[0], m[1])
		}
	}
}

func TestIsAppealReason(t *testing.T) {
	valid := []string{AppealReasonMaterialMismatch, AppealReasonWeightDiff, AppealReasonNotOffsite, AppealReasonOther}
	for _, c := range valid {
		if !IsAppealReason(c) {
			t.Errorf("理由码 %s 应合法", c)
		}
	}
	for _, c := range []string{"", "UNKNOWN", "WEIGHT_DIFF "} {
		if IsAppealReason(c) {
			t.Errorf("理由码 %q 应非法", c)
		}
	}
}

func TestUserRole(t *testing.T) {
	empty := User{Role: ""}
	if empty.GetRole() != "user" {
		t.Errorf("空角色应默认 user，实得 %q", empty.GetRole())
	}
	admin := User{Role: "admin"}
	if admin.GetRole() != "admin" || !admin.IsAdmin() {
		t.Error("admin 角色判定失败")
	}
	normal := User{Role: "user"}
	if normal.IsAdmin() {
		t.Error("普通用户不应判为 admin")
	}
}

func TestRecyclingOrder_IsRealSource(t *testing.T) {
	cases := []struct {
		source string
		want   bool
	}{
		{"", true},          // 存量行空值按真实处理
		{DataSourceReal, true},
		{DataSourceDemo, false},
		{DataSourceTest, false},
	}
	for _, c := range cases {
		o := RecyclingOrder{DataSource: c.source}
		if got := o.IsRealSource(); got != c.want {
			t.Errorf("DataSource=%q 真实口径=%v，期望 %v", c.source, got, c.want)
		}
	}
}

func TestDeriveStockStatus(t *testing.T) {
	cases := []struct {
		qty  int
		want string
	}{
		{-3, StockStatusOutOfStock},
		{0, StockStatusOutOfStock},
		{1, StockStatusLow},
		{LowStockThreshold, StockStatusLow},
		{LowStockThreshold + 1, StockStatusSufficient},
		{500, StockStatusSufficient},
	}
	for _, c := range cases {
		if got := DeriveStockStatus(c.qty); got != c.want {
			t.Errorf("库存 %d → %s，期望 %s", c.qty, got, c.want)
		}
	}
}

func TestMeteringMetricRoundTrip(t *testing.T) {
	metrics := []MeteringMetric{MetricPassport, MetricAPICall, MetricLCA, MetricAIDocument, MetricStorageGB}
	for _, m := range metrics {
		if got := MeteringMetricFromString(m.Code()); got != m {
			t.Errorf("Code()=%q 反推得 %v，期望 %v", m.Code(), got, m)
		}
	}
	if MeteringMetricFromString("not-a-metric") != MetricInvalid {
		t.Error("未知计量码应回 MetricInvalid")
	}
	if MetricInvalid.Code() != "unknown" {
		t.Error("无效计量码 Code() 应为 unknown")
	}
}

func TestPartnerTierCommissionRate(t *testing.T) {
	cases := []struct {
		tier  PartnerTier
		rate  float64
	}{
		{PartnerTierReferral, 0.20},
		{PartnerTierSolution, 0.25},
		{PartnerTierStrategic, 0.30},
	}
	for _, c := range cases {
		if c.tier.CommissionRate() != c.rate {
			t.Errorf("tier %v 佣金率=%v，期望 %v", c.tier, c.tier.CommissionRate(), c.rate)
		}
	}
	if PartnerTier(99).CommissionRate() != 0 {
		t.Error("未知 tier 佣金率应为 0")
	}
}

func TestGenerateIdempotencyKey(t *testing.T) {
	a := GenerateIdempotencyKey(7, MetricPassport, 12)
	b := GenerateIdempotencyKey(7, MetricPassport, 12)
	if a != b {
		t.Error("同输入幂等键必须确定一致")
	}
	c := GenerateIdempotencyKey(8, MetricAPICall, 12)
	if a == c {
		t.Error("不同订阅/计量码应产出不同键")
	}
}

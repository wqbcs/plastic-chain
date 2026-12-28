package model

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestRecoveryPointPublic_StripsOperatorFields 是本 DTO 的存在理由：
// C 端的 JSON 一旦重新出现 contact_phone / manager_user_id，M 端管理员的
// 登录凭据就等于公开。这条用例直接对序列化结果断言，不依赖字段是否被使用。
func TestRecoveryPointPublic_StripsOperatorFields(t *testing.T) {
	p := RecoveryPoint{
		ID:            7,
		Name:          "兰工坪校区东门回收点",
		Address:       "兰州市七里河区",
		Lat:           36.05,
		Lng:           103.77,
		ManagerUserID: 16,
		ContactPhone:  "13900000001",
		Status:        "ACTIVE",
		QRCodeURL:     "https://example.com/q.png",
	}

	raw, err := json.Marshal(p.Public())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	body := string(raw)

	for _, leaked := range []string{"contact_phone", "13900000001", "manager_user_id", `"16"`} {
		if strings.Contains(body, leaked) {
			t.Fatalf("C 端视图泄漏了 %q：%s", leaked, body)
		}
	}

	// 该留的必须还在：点位名/坐标是页面的主信息，剥字段不能顺手剥掉业务字段。
	for _, kept := range []string{"兰工坪校区东门回收点", `"lat":36.05`, "qr_code_url", "verifier_ready"} {
		if !strings.Contains(body, kept) {
			t.Fatalf("C 端视图丢了 %q：%s", kept, body)
		}
	}
}

func TestRecoveryPoint_HasVerifier(t *testing.T) {
	cases := []struct {
		name     string
		point    RecoveryPoint
		expected bool
	}{
		{"两者都没有（真实库现状）", RecoveryPoint{}, false},
		{"只有手机号，没绑账号", RecoveryPoint{ContactPhone: "13900000001"}, false},
		{"只有账号，没手机号——登录查不到", RecoveryPoint{ManagerUserID: 16}, false},
		{"配齐", RecoveryPoint{ContactPhone: "13900000001", ManagerUserID: 16}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.point.HasVerifier(); got != c.expected {
				t.Fatalf("HasVerifier = %v, want %v", got, c.expected)
			}
			if got := c.point.Public().VerifierReady; got != c.expected {
				t.Fatalf("VerifierReady = %v, want %v", got, c.expected)
			}
		})
	}
}

// TestRecoveryPointPublic_CarriesUnmeasuredRadiusAsNil：
// service_radius_m 为 nil 表示「没做过步行圈测算」，前端据此不画圈。
// 序列化成 0 会让地图上冒出一个半径 0 的圆圈——最糟的是它看起来像「已测算」。
func TestRecoveryPointPublic_CarriesUnmeasuredRadiusAsNil(t *testing.T) {
	raw, err := json.Marshal(RecoveryPoint{ID: 1}.Public())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"service_radius_m":null`) {
		t.Fatalf("未测算的半径必须序列化为 null：%s", raw)
	}
}

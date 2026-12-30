package dppsig

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

// 未配置私钥与 kid 时，NewKeyRing 必须返回 (nil, nil) —— 调用方据此走
// 「如实说未启用」分支，而不是把空环当成已启用签名。
func TestNewKeyRing_NilWhenUnconfigured(t *testing.T) {
	ring, err := NewKeyRing(KeyRingConfig{})
	if err != nil {
		t.Fatalf("未配置不应报错: %v", err)
	}
	if ring != nil {
		t.Fatal("未配置应返回 nil 环")
	}
}

// nil 环的所有方法都必须安全降级，不能解空指针，也不能返回看似有效的产物。
func TestNilKeyRing_SafeDegraded(t *testing.T) {
	var ring *KeyRing

	if ring.Enabled() {
		t.Fatal("nil 环不应启用")
	}
	if ring.Kid() != "" {
		t.Fatal("nil 环 kid 应为空")
	}
	if _, err := ring.Sign(map[string]any{"a": 1}, "2026-01-01T00:00:00Z"); err == nil {
		t.Fatal("nil 环签名必须返回明确错误，不能静默出签名")
	}
	if keys := ring.JWKS().Keys; len(keys) != 0 {
		t.Fatal("nil 环 JWKS 必须为空 keys，不能公示公钥")
	}
	if ring.Verify(map[string]any{"a": 1}, Signature{}) {
		t.Fatal("nil 环验证必须 false")
	}
	if ring.KnowsKid("any-kid") {
		t.Fatal("nil 环不应认识任何 kid")
	}
}

// 配了私钥却漏配 kid：这是配了一半，不是未启用，必须报错而不是静默降级。
func TestNewKeyRing_MissingKidRejected(t *testing.T) {
	_, err := NewKeyRing(KeyRingConfig{PrivateKey: strings.Repeat("a", 64), Kid: ""})
	if err == nil {
		t.Fatal("配了私钥缺 kid 必须报错")
	}
	if !strings.Contains(err.Error(), "kid") {
		t.Fatalf("错误应说明缺 kid，实得: %v", err)
	}
}

// 私钥既不是 hex 也不是 base64url，解码必须失败透传。
func TestNewKeyRing_BadPrivateKeyRejected(t *testing.T) {
	_, err := NewKeyRing(KeyRingConfig{PrivateKey: "!!!not-a-private-key!!!", Kid: "k1"})
	if err == nil {
		t.Fatal("私钥不可解码必须报错")
	}
}

// 退役公钥 JSON 整体非法：解析失败必须报错，不能丢一句注释就放行。
func TestNewKeyRing_RetiredJSONMalformed(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	_, err = NewKeyRing(KeyRingConfig{
		PrivateKey:  hex.EncodeToString(priv.Seed()),
		Kid:         "cur",
		RetiredKeys: "[{not-json",
	})
	if err == nil {
		t.Fatal("退役公钥 JSON 非法必须报错")
	}
	if !strings.Contains(err.Error(), "JSON") {
		t.Fatalf("错误应指明 JSON 解析失败，实得: %v", err)
	}
}

// 退役公钥里重复出现当前 kid：第三方按 kid 取公钥会取到不确定的那把，必须拒。
func TestNewKeyRing_RetiredDuplicateCurrentKid(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen pub: %v", err)
	}
	dup, err := json.Marshal([]JWK{NewJWK("cur", pub, "", "")})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	_, err = NewKeyRing(KeyRingConfig{
		PrivateKey:  hex.EncodeToString(priv.Seed()),
		Kid:         "cur",
		RetiredKeys: string(dup),
	})
	if err == nil {
		t.Fatal("退役公钥重复当前 kid 必须报错")
	}
	if !strings.Contains(err.Error(), "cur") {
		t.Fatalf("错误应点名重复的 kid，实得: %v", err)
	}
}

// 退役公钥本身不可用（x 非法 base64url）：必须报错并点名坏 kid。
func TestNewKeyRing_RetiredInvalidJWKRejected(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	bad := `[{"kty":"OKP","crv":"Ed25519","kid":"bad","x":"!!!not-base64url!!!"}]`
	_, err = NewKeyRing(KeyRingConfig{
		PrivateKey:  hex.EncodeToString(priv.Seed()),
		Kid:         "cur",
		RetiredKeys: bad,
	})
	if err == nil {
		t.Fatal("退役公钥不可用必须报错")
	}
	if !strings.Contains(err.Error(), "bad") {
		t.Fatalf("错误应点名坏 kid，实得: %v", err)
	}
}

// 健康环：JWKS 同时公示当前与退役公钥，当前 kid 签名往返可验。
func TestNewKeyRing_JWKSExposesCurrentAndRetired(t *testing.T) {
	oldPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen old: %v", err)
	}
	_, curPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen cur: %v", err)
	}
	retired, err := json.Marshal([]JWK{NewJWK("old", oldPub, "", "")})
	if err != nil {
		t.Fatalf("marshal retired: %v", err)
	}
	ring, err := NewKeyRing(KeyRingConfig{
		PrivateKey:  hex.EncodeToString(curPriv.Seed()),
		Kid:         "cur",
		RetiredKeys: string(retired),
	})
	if err != nil {
		t.Fatalf("NewKeyRing: %v", err)
	}
	if !ring.Enabled() {
		t.Fatal("已配置环应启用")
	}
	if ring.Kid() != "cur" {
		t.Fatalf("kid=%q，期望 cur", ring.Kid())
	}
	if n := len(ring.JWKS().Keys); n != 2 {
		t.Fatalf("JWKS 应含当前+退役共 2 把，实得 %d", n)
	}
	view := map[string]any{"batch_no": "X1"}
	sig, err := ring.Sign(view, "2026-01-01T00:00:00Z")
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if !ring.Verify(view, sig) {
		t.Fatal("当前 kid 的签名验不过")
	}
}

package certseal

import (
	"os"
	"strings"
	"testing"
)

// All test keys are >= 32 characters to satisfy minCertSealKeyLen.
const (
	testK1Key = "k1-test-key-32-chars-min-extra!!"
	testK2Key = "k2-test-key-32-chars-min-extra!!"
	testK3Key = "k3-test-key-32-chars-min-extra!!"
)

func TestKeyManagerActiveID(t *testing.T) {
	os.Setenv("CERT_SEAL_KEY", testK1Key)
	defer os.Unsetenv("CERT_SEAL_KEY")

	m, err := NewKeyManager("not-the-jwt-secret")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.ActiveID() != "k1" {
		t.Fatalf("expected active key 'k1', got %q", m.ActiveID())
	}
}

func TestKeyManagerVersionedKey(t *testing.T) {
	os.Setenv("CERT_SEAL_KEY_Vk2", testK2Key)
	defer os.Unsetenv("CERT_SEAL_KEY_Vk2")

	m, err := NewKeyManager("not-the-jwt-secret")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !m.HasKey("k2") {
		t.Fatal("k2 must be present")
	}
	// k1 should also exist via fallback (no CERT_SEAL_KEY set, but let's check).
	if m.HasKey("k1") {
		t.Fatal("k1 should not exist when only v2 is set")
	}
	if m.ActiveID() != "k2" {
		t.Fatalf("expected active key 'k2', got %q", m.ActiveID())
	}
}

func TestKeyManagerRejectsShortKey(t *testing.T) {
	os.Setenv("CERT_SEAL_KEY_Vk3", "tooshort")
	defer os.Unsetenv("CERT_SEAL_KEY_Vk3")

	_, err := NewKeyManager("not-the-jwt-secret")
	if err == nil {
		t.Fatal("expected error for short versioned key")
	}
	if !strings.Contains(err.Error(), "32 characters") {
		t.Fatalf("wrong error message: %v", err)
	}
}

func TestKeyManagerRejectsJWTReuse(t *testing.T) {
	jwtSecret := "jwt-secret-key-32-characters-long-!!!!!!"
	os.Setenv("CERT_SEAL_KEY", jwtSecret)
	defer os.Unsetenv("CERT_SEAL_KEY")

	_, err := NewKeyManager(jwtSecret)
	if err == nil {
		t.Fatal("expected error when CERT_SEAL_KEY equals JWT_SECRET")
	}
	if !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("wrong error message: %v", err)
	}
}

func TestKeyManagerVersionedRejectsJWTReuse(t *testing.T) {
	jwtSecret := "jwt-secret-key-32-characters-long-!!!!!!"
	os.Setenv("CERT_SEAL_KEY_Vk2", jwtSecret)
	defer os.Unsetenv("CERT_SEAL_KEY_Vk2")

	_, err := NewKeyManager(jwtSecret)
	if err == nil {
		t.Fatal("expected error when versioned key equals JWT_SECRET")
	}
	if !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("wrong error message: %v", err)
	}
}

func TestKeyManagerVersionsSorted(t *testing.T) {
	os.Setenv("CERT_SEAL_KEY_Vk3", testK3Key)
	os.Setenv("CERT_SEAL_KEY_Vk1", testK1Key)
	defer func() {
		os.Unsetenv("CERT_SEAL_KEY_Vk3")
		os.Unsetenv("CERT_SEAL_KEY_Vk1")
	}()

	m, err := NewKeyManager("not-the-jwt-secret")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ids := m.VersionIDs()
	if len(ids) != 2 || ids[0] != "k1" || ids[1] != "k3" {
		t.Fatalf("expected sorted ids [k1 k3], got %v", ids)
	}
}

func TestSealerWithKeyManagerSealsWithActiveKey(t *testing.T) {
	os.Setenv("CERT_SEAL_KEY", testK1Key)
	os.Setenv("CERT_SEAL_KEY_Vk2", testK2Key)
	defer func() {
		os.Unsetenv("CERT_SEAL_KEY")
		os.Unsetenv("CERT_SEAL_KEY_Vk2")
	}()

	m, err := NewKeyManager("not-the-jwt-secret")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s := New("")
	s.SetKeyManager(m)

	if !s.Enabled() {
		t.Fatal("sealer with key manager must be enabled")
	}
	if !strings.HasPrefix(s.Algo(), AlgoHMACChainV1+"/") {
		t.Fatalf("expected algo to contain key id suffix, got %q", s.Algo())
	}
}

func TestSealerKeyRotationVerifyOldSeal(t *testing.T) {
	// Build two sealers with different keys to simulate rotation.
	s1 := New(testK1Key)
	in := Input{Seq: 1, PrevSeal: GenesisSeal, CertNo: "CERT-A", PayloadHash: "h1", SealAlgo: s1.Algo()}
	seal1 := s1.Seal(in)
	if seal1 == "" {
		t.Fatal("expected non-empty seal with k1")
	}

	// Rotate: new sealer with k2.
	s2 := New(testK2Key)
	in2 := Input{Seq: 2, PrevSeal: seal1, CertNo: "CERT-B", PayloadHash: "h2", SealAlgo: s2.Algo()}
	seal2 := s2.Seal(in2)
	if seal2 == "" {
		t.Fatal("expected non-empty seal with k2")
	}

	// After rotation, s1 cannot verify s2's seal (different key).
	if s1.Verify(in2, seal2) {
		t.Fatal("s1 (k1) must not verify a seal signed with k2")
	}
	// s2 cannot verify s1's seal (different key).
	if s2.Verify(in, seal1) {
		t.Fatal("s2 (k2) must not verify a seal signed with k1")
	}
	// Each sealer verifies its own seal.
	if !s1.Verify(in, seal1) {
		t.Fatal("s1 must verify its own seal")
	}
	if !s2.Verify(in2, seal2) {
		t.Fatal("s2 must verify its own seal")
	}
}

func TestSealerKeyRotationVerifyWithKeyManager(t *testing.T) {
	// Simulate a rotation scenario with a single key manager.
	os.Setenv("CERT_SEAL_KEY", testK1Key)
	os.Setenv("CERT_SEAL_KEY_Vk2", testK2Key)
	defer func() {
		os.Unsetenv("CERT_SEAL_KEY")
		os.Unsetenv("CERT_SEAL_KEY_Vk2")
	}()

	m, err := NewKeyManager("not-the-jwt-secret")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s := New("")
	s.SetKeyManager(m)

	// Seal with k1 (legacy fallback).
	// Seal() uses s.Algo() which returns "HMAC-SHA256-CHAIN-V1/k1".
	// We MUST set SealAlgo on the Input so Verify() can parse the same key id
	// later (it reads the id from SealAlgo, not from s.Algo()).
	in1 := Input{Seq: 1, PrevSeal: GenesisSeal, CertNo: "CERT-A", PayloadHash: "h1", SealAlgo: s.Algo()}
	seal1 := s.Seal(in1)
	if seal1 == "" {
		t.Fatal("expected non-empty seal")
	}
	if !s.Verify(in1, seal1) {
		t.Fatal("sealer must verify seal from k1")
	}

	// After rotation, active key is k2.
	// Seal a new record with k2.
	in2 := Input{Seq: 2, PrevSeal: seal1, CertNo: "CERT-B", PayloadHash: "h2", SealAlgo: s.Algo()}
	seal2 := s.Seal(in2)
	if seal2 == "" {
		t.Fatal("expected non-empty seal after rotation")
	}
	if !s.Verify(in2, seal2) {
		t.Fatal("sealer must verify seal from k2")
	}
	// Old seal still verifies (key manager still has k1, SealAlgo on in1 carries /k1).
	if !s.Verify(in1, seal1) {
		t.Fatal("old seal must still verify after rotation")
	}
}

func TestParseKeyID(t *testing.T) {
	if got := parseKeyID(AlgoHMACChainV1 + "/k2"); got != "k2" {
		t.Fatalf("expected 'k2', got %q", got)
	}
	if got := parseKeyID(AlgoHMACChainV1); got != "k1" {
		t.Fatalf("expected 'k1' for bare algo, got %q", got)
	}
	if got := parseKeyID(""); got != "k1" {
		t.Fatalf("expected 'k1' for empty algo, got %q", got)
	}
	if got := parseKeyID(AlgoNone); got != "k1" {
		t.Fatalf("expected 'k1' for NONE, got %q", got)
	}
}

func TestKeyManagerNoKeys(t *testing.T) {
	// No keys set at all.
	_, err := NewKeyManager("not-the-jwt-secret")
	if err == nil {
		t.Fatal("expected error when no keys are configured")
	}
}

// TestSealerKeyManagerRejectsUnknownKeyID 堵的是"已退役/未知密钥编号"这条负路径：
// 一条记录的 seal_algo 指向 manager 里没有的 key id（k99），Verify 必须判 false，
// 且不能悄悄回退到当前活动密钥去重算通过。未知 key ≠ 篡改，只是无法核验——
// 交由调用方决定如何上报，但校验层绝不能放行。
func TestSealerKeyManagerRejectsUnknownKeyID(t *testing.T) {
	os.Setenv("CERT_SEAL_KEY", testK1Key)
	os.Setenv("CERT_SEAL_KEY_Vk2", testK2Key)
	defer func() {
		os.Unsetenv("CERT_SEAL_KEY")
		os.Unsetenv("CERT_SEAL_KEY_Vk2")
	}()

	m, err := NewKeyManager("not-the-jwt-secret")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s := New("")
	s.SetKeyManager(m)

	in1 := Input{Seq: 1, PrevSeal: GenesisSeal, CertNo: "CERT-A", PayloadHash: "h1", SealAlgo: s.Algo()}
	seal1 := s.Seal(in1)
	if seal1 == "" {
		t.Fatal("expected non-empty seal")
	}

	// 把记录标注成已不存在的密钥 k99，印章本身仍是 k1 签的。
	unknown := in1
	unknown.SealAlgo = AlgoHMACChainV1 + "/k99"
	if s.Verify(unknown, seal1) {
		t.Fatal("record stamped with an unknown/retired key id must not verify, even with a genuine seal")
	}
}

// TestSealerKeyManagerRejectsEmptySuffixKeyID 算法串带斜杠但后缀为空时，
// 解析出的空 id 也查不到密钥，同样必须判 false，不能落到 k1。
func TestSealerKeyManagerRejectsEmptySuffixKeyID(t *testing.T) {
	os.Setenv("CERT_SEAL_KEY", testK1Key)
	defer os.Unsetenv("CERT_SEAL_KEY")

	m, err := NewKeyManager("not-the-jwt-secret")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s := New("")
	s.SetKeyManager(m)

	in1 := Input{Seq: 1, PrevSeal: GenesisSeal, CertNo: "CERT-A", PayloadHash: "h1", SealAlgo: s.Algo()}
	seal1 := s.Seal(in1)

	blank := in1
	blank.SealAlgo = AlgoHMACChainV1 + "/"
	if s.Verify(blank, seal1) {
		t.Fatal("empty key id suffix must not fall back to a managed key")
	}
}

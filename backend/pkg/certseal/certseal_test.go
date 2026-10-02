package certseal

import (
	"encoding/hex"
	"testing"
)

const testKey = "s10-test-signing-key-not-a-real-secret"

func baseInput() Input {
	return Input{
		Seq:         7,
		PrevSeal:    "aa11bb22",
		CertNo:      "CERT-20260811-123456",
		PayloadHash: "cafebabe",
	}
}

// ── 基本性质 ────────────────────────────────────────────────────────────────

func TestSealIsDeterministic(t *testing.T) {
	s := New(testKey)
	a, b := s.Seal(baseInput()), s.Seal(baseInput())
	if a != b {
		t.Fatalf("same input must yield same seal:\n  %s\n  %s", a, b)
	}
	if len(a) != 64 {
		t.Fatalf("HMAC-SHA256 hex must be 64 chars, got %d (%q)", len(a), a)
	}
	if _, err := hex.DecodeString(a); err != nil {
		t.Fatalf("seal must be valid hex: %v", err)
	}
}

// TestSealDependsOnKey 是本轮修复的**全部意义**所在：没有密钥的人算不出印章。
// 若这个测试红了，说明印章又退化成了任何人都能重算的裸哈希。
func TestSealDependsOnKey(t *testing.T) {
	in := baseInput()
	a := New(testKey).Seal(in)
	b := New(testKey + "x").Seal(in)
	if a == b {
		t.Fatal("different keys produced the same seal — the key is not actually mixed in")
	}
}

func TestVerifyAcceptsGenuineSeal(t *testing.T) {
	s := New(testKey)
	in := baseInput()
	if !s.Verify(in, s.Seal(in)) {
		t.Fatal("a freshly computed seal must verify")
	}
}

// ── 逐字段篡改 ──────────────────────────────────────────────────────────────

// TestVerifyRejectsAnyFieldMutation 逐个字段改一位，印章都必须失效。
// 表驱动是为了防止漏掉字段——新增字段却忘了纳入 frame() 时，
// 这里加一行就能立刻暴露。
func TestVerifyRejectsAnyFieldMutation(t *testing.T) {
	s := New(testKey)
	genuine := baseInput()
	seal := s.Seal(genuine)

	mutations := map[string]Input{
		"seq":          {Seq: 8, PrevSeal: "aa11bb22", CertNo: "CERT-20260811-123456", PayloadHash: "cafebabe"},
		"prev_seal":    {Seq: 7, PrevSeal: "aa11bb23", CertNo: "CERT-20260811-123456", PayloadHash: "cafebabe"},
		"cert_no":      {Seq: 7, PrevSeal: "aa11bb22", CertNo: "CERT-20260811-123457", PayloadHash: "cafebabe"},
		"payload_hash": {Seq: 7, PrevSeal: "aa11bb22", CertNo: "CERT-20260811-123456", PayloadHash: "cafebabf"},
	}
	for name, m := range mutations {
		if s.Verify(m, seal) {
			t.Errorf("mutating %s must invalidate the seal, but it still verified", name)
		}
	}
}

// TestSealBindsPayloadHash 是攻击者最想走的那条路：改了金额、重算了公开的
// payload_hash，然后指望印章还认。印章把 payload_hash 吃进去了，所以不认。
func TestSealBindsPayloadHash(t *testing.T) {
	s := New(testKey)
	honest := baseInput()
	forged := baseInput()
	forged.PayloadHash = "deadbeef" // 攻击者改完内容后自行重算出的新 sha256

	if s.Seal(honest) == s.Seal(forged) {
		t.Fatal("recomputing payload_hash must not preserve the seal")
	}
	if s.Verify(forged, s.Seal(honest)) {
		t.Fatal("the old seal must not validate the forged payload")
	}
}

// ── 拼接歧义攻击 ────────────────────────────────────────────────────────────

// TestFramingResistsFieldBoundaryCollision 攻击的是"朴素字符串拼接"这个实现。
//
// 若 frame() 只是把字段接起来，("ab","c") 与 ("a","bc") 会拼出同一串字节，
// 两组不同的证书数据共享同一个印章——攻击者可以把 A 的合法印章挪到 B 上，
// 密钥没泄露，防护却没了。长度前缀把边界写死在字节流里，这类碰撞整类消失。
func TestFramingResistsFieldBoundaryCollision(t *testing.T) {
	s := New(testKey)
	left := Input{Seq: 1, PrevSeal: "ab", CertNo: "c", PayloadHash: "x"}
	right := Input{Seq: 1, PrevSeal: "a", CertNo: "bc", PayloadHash: "x"}

	if s.Seal(left) == s.Seal(right) {
		t.Fatal(`("ab","c") 与 ("a","bc") 得到了同一个印章：字段边界丢失，印章可跨证书挪用`)
	}
}

// TestFramingResistsEmptyFieldCollision 空字段是边界歧义最容易漏掉的角落：
// ("", "ab") 与 ("ab", "") 在朴素拼接下同样不可区分。
func TestFramingResistsEmptyFieldCollision(t *testing.T) {
	s := New(testKey)
	left := Input{Seq: 1, PrevSeal: "", CertNo: "ab", PayloadHash: "h"}
	right := Input{Seq: 1, PrevSeal: "ab", CertNo: "", PayloadHash: "h"}

	if s.Seal(left) == s.Seal(right) {
		t.Fatal(`("","ab") 与 ("ab","") 得到了同一个印章：空字段没有被长度前缀区分开`)
	}
}

// ── 链式绑定 ────────────────────────────────────────────────────────────────

// TestSealBindsPreviousSeal 是"删一条记录能不能被发现"的地基：
// 后一条的印章吃了前一条的印章，前面少一条，后面全部对不上。
func TestSealBindsPreviousSeal(t *testing.T) {
	s := New(testKey)
	n1 := Input{Seq: 1, PrevSeal: GenesisSeal, CertNo: "CERT-A", PayloadHash: "h1"}
	seal1 := s.Seal(n1)

	n2 := Input{Seq: 2, PrevSeal: seal1, CertNo: "CERT-B", PayloadHash: "h2"}
	seal2 := s.Seal(n2)

	// 攻击者删掉第 1 条，试图让第 2 条直接挂在创世上。
	relinked := Input{Seq: 2, PrevSeal: GenesisSeal, CertNo: "CERT-B", PayloadHash: "h2"}
	if s.Verify(relinked, seal2) {
		t.Fatal("把 prev_seal 改回创世后印章仍然有效——删除攻击不可见")
	}
}

// TestGenesisSealIsNotEmptyString 防的是"空串即创世"这个偷懒实现。
// 若创世标记就是空串，攻击者把某条记录的 prev_seal 抹空，
// 删除就伪装成了"这里是一条新链的开头"。给起点一个专有名字才堵得死。
func TestGenesisSealIsNotEmptyString(t *testing.T) {
	if GenesisSeal == "" {
		t.Fatal("GenesisSeal 不能是空串：那样'被抹掉的链接'与'链的起点'无法区分")
	}
	s := New(testKey)
	atGenesis := Input{Seq: 1, PrevSeal: GenesisSeal, CertNo: "C", PayloadHash: "h"}
	wiped := Input{Seq: 1, PrevSeal: "", CertNo: "C", PayloadHash: "h"}
	if s.Seal(atGenesis) == s.Seal(wiped) {
		t.Fatal("创世链接与被抹空的链接产生了同一个印章")
	}
}

// ── 降级路径 ────────────────────────────────────────────────────────────────

func TestDisabledSealerProducesNoSeal(t *testing.T) {
	s := New("")
	if s.Enabled() {
		t.Fatal("空密钥必须视为未启用")
	}
	if got := s.Seal(baseInput()); got != "" {
		t.Fatalf("未启用时不得产出印章，得到 %q", got)
	}
	if s.Algo() != AlgoNone {
		t.Fatalf("未启用时算法名必须是 %s，得到 %s", AlgoNone, s.Algo())
	}
}

// TestDisabledSealerNeverVerifies 堵的是最危险的一种降级写法：
// 未配密钥时 Seal 返回 ""，若 Verify 也拿 "" 去比 ""，就会得出"校验通过"。
// 那等于没配密钥的部署自称每一行都完好——**比不校验更糟，因为它在撒谎**。
func TestDisabledSealerNeverVerifies(t *testing.T) {
	s := New("")
	if s.Verify(baseInput(), "") {
		t.Fatal(`未启用时 Verify(in, "") 返回了 true：空印章比对成功 = 谎报完好`)
	}
	if s.Verify(baseInput(), New(testKey).Seal(baseInput())) {
		t.Fatal("未启用时不得判定任何印章有效")
	}
}

func TestEnabledSealerReportsAlgo(t *testing.T) {
	if got := New(testKey).Algo(); got != AlgoHMACChainV1 {
		t.Fatalf("算法名必须是 %s，得到 %s", AlgoHMACChainV1, got)
	}
}

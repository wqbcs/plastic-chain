package dppsig

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture 目录里放的是 Node 侧签发出来的真实护照与 JWKS。
// 用它来验，等价于「Go 与 Node 逐字节一致」——比两边各写一份再人工比对可靠。
func fixturePath(name string) string {
	return filepath.Join("..", "..", "..", "docs", "verify", "fixtures", name)
}

type passportEnvelope struct {
	Data struct {
		Dpp        json.RawMessage `json:"dpp"`
		Signatures []Signature     `json:"signatures"`
	} `json:"data"`
}

func loadPassport(t *testing.T, name string) (map[string]any, []Signature) {
	t.Helper()
	raw, err := os.ReadFile(fixturePath(name))
	if err != nil {
		t.Fatalf("读 fixture 失败（找不到 %s）：%v", name, err)
	}
	var env passportEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("fixture 解析失败：%v", err)
	}
	if len(env.Data.Signatures) == 0 {
		t.Fatalf("fixture %s 没有 signatures，测不出东西", name)
	}
	view, err := DecodeView(env.Data.Dpp)
	if err != nil {
		t.Fatalf("护照字段解析失败：%v", err)
	}
	return view, env.Data.Signatures
}

func loadFailedKey(t *testing.T, kid string) ed25519.PublicKey {
	t.Helper()
	raw, err := os.ReadFile(fixturePath("jwks-sample.json"))
	if err != nil {
		t.Fatalf("读 JWKS fixture 失败：%v", err)
	}
	var set JWKS
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatalf("JWKS 解析失败：%v", err)
	}
	for _, k := range set.Keys {
		if k.Kid != kid {
			continue
		}
		pub, err := ParseJWK(k)
		if err != nil {
			t.Fatalf("公钥解析失败：%v", err)
		}
		return pub
	}
	t.Fatalf("JWKS 里没有 kid=%s", kid)
	return nil
}

// TestFixtureSignatureVerifies 是这一批最重要的一个测试：
// 用 Go 的 JCS + 长度框定 + sha256 + Ed25519 验 Node 签出来的护照。
// 它验得过，就说明两侧口径**逐字节**一致（差一个字节验签必然失败）。
func TestFixtureSignatureVerifies(t *testing.T) {
	view, sigs := loadPassport(t, "passport-sample.json")
	sig := sigs[0]
	pub := loadFailedKey(t, sig.Kid)
	if !Verify(pub, view, sig) {
		t.Fatal("Go 验不过 Node 签的护照：口径已经漂移")
	}
}

// TestTamperedFixtureFails 改动一个字段（碳足迹 192.4 → 577.2）必须验不过。
// 这条防的是「验签实现恒返回 true」这种假通过。
func TestTamperedFixtureFails(t *testing.T) {
	view, sigs := loadPassport(t, "passport-sample-tampered.json")
	sig := sigs[0]
	pub := loadFailedKey(t, sig.Kid)
	if Verify(pub, view, sig) {
		t.Fatal("篡改过的护照（碳足迹被改）竟然验过了")
	}
}

// TestSignedAtRebinding 把 signed_at 往前挪一年，签名必须失效。
// 长度框定就是为了这个：不加长度前缀，JCS 文本尾部与时间戳可以拼出同一串字节。
func TestSignedAtRebinding(t *testing.T) {
	view, sigs := loadPassport(t, "passport-sample.json")
	sig := sigs[0]
	pub := loadFailedKey(t, sig.Kid)
	sig.SignedAt = "2025-12-27T00:00:00Z"
	if Verify(pub, view, sig) {
		t.Fatal("改了 signed_at 还能验过：签名没有绑定时间点")
	}
}

// TestUnknownKidFails 换一个 kid 必须验不过（kid 参与签名消息）。
func TestUnknownKidFails(t *testing.T) {
	view, sigs := loadPassport(t, "passport-sample.json")
	sig := sigs[0]
	sig.Kid = "demo-2025-06"
	pub := loadFailedKey(t, "demo-2026-12") // 故意拿当前公钥验
	if Verify(pub, view, sig) {
		t.Fatal("kid 被换掉还能验过")
	}
}

func TestSignVerifyRoundTrip(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成密钥失败：%v", err)
	}
	view := map[string]any{
		"batch_no":           "SL2026TEST001",
		"carbon_footprint_kg": 12.34,
		"recycled_content_pct": 85.5,
		"certified":            true,
		"seal_hash":            "should-be-dropped",
		"algo":                 "HMAC-SHA256-CHAIN-V1",
		"payload_hash":         "should-be-dropped",
		"note":                 nil,
		"tags":                 []any{"a", "b"},
	}
	sig, err := Sign(priv, view, "test-kid", "2026-12-27T00:00:00Z")
	if err != nil {
		t.Fatalf("签名失败：%v", err)
	}
	if sig.Algo != Algo || sig.PublicKeyURL != JwksPath {
		t.Fatalf("签名条目自描述字段不对：%+v", sig)
	}
	if !Verify(pub, view, sig) {
		t.Fatal("自己签的自己验不过")
	}

	// 内部印章字段不参与签名：把 seal_hash 改掉，签名仍应有效
	mutated := map[string]any{}
	for k, v := range view {
		mutated[k] = v
	}
	mutated["seal_hash"] = "tampered"
	if !Verify(pub, mutated, sig) {
		t.Fatal("seal_hash 本不该参与对外签名，却影响了验签结论")
	}

	// 业务字段改一个字节必须失效
	mutated["carbon_footprint_kg"] = 12.35
	if Verify(pub, mutated, sig) {
		t.Fatal("改了业务字段还能验过")
	}
}

func TestSignableFieldsDropsInternalOnly(t *testing.T) {
	in := map[string]any{
		"batch_no":     "SL1",
		"seal_hash":    "x",
		"algo":         "x",
		"payload_hash": "x",
	}
	out := SignableFields(in)
	if len(out) != 1 {
		t.Fatalf("应当只剩 1 个字段，实际 %d：%v", len(out), out)
	}
	if out["batch_no"] != "SL1" {
		t.Fatalf("业务字段被误删：%v", out)
	}
	if len(in) != 4 {
		t.Fatal("SignableFields 不该改动入参")
	}
}

// TestESNumber 对照 JS 的 Number.prototype.toString 实测值。
// 这些期望值是从 node 里一条条打印出来的，不是凭印象写的。
func TestESNumber(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{0, "0"},
		{1, "1"},
		{1.5, "1.5"},
		{192.4, "192.4"},
		{85.5, "85.5"},
		{1200, "1200"},
		{0.1, "0.1"},
		{1.0 / 3.0, "0.3333333333333333"},
		{1e20, "100000000000000000000"},
		{1e21, "1e+21"},
		{1e-6, "0.000001"},
		{1e-7, "1e-7"},
		{1.2345e-7, "1.2345e-7"},
		{9.999999e20, "999999900000000000000"},
	}
	for _, c := range cases {
		got, err := esNumber(c.in)
		if err != nil {
			t.Fatalf("esNumber(%v) 报错：%v", c.in, err)
		}
		if got != c.want {
			t.Errorf("esNumber(%v) = %q，期望 %q（JS 口径）", c.in, got, c.want)
		}
	}
	// -0 在 JS 里也输出 "0"
	negZero, err := esNumber(0)
	if err != nil || negZero != "0" {
		t.Fatalf("-0 应输出 \"0\"，实际 %q err=%v", negZero, err)
	}
}

// TestJCSKeyOrderUTF16 键排序按 UTF-16 code unit，而不是 UTF-8 byte 序。
// 差异点：emoji（代理对 D83D....）在 UTF-16 里排在 U+E000 之前，在 UTF-8 里排在之后。
// 只断言相对顺序，不比较整串：U+E000 是私用区字符、没有字形，
// 整串比较时终端上看不出差别，容易写出「看起来一样却不等」的用例。
func TestJCSKeyOrderUTF16(t *testing.T) {
	view := map[string]any{
		"\uE000":       1,
		"\U0001F600":   2,
		"a":             3,
	}
	got, err := JCS(view)
	if err != nil {
		t.Fatalf("JCS 报错：%v", err)
	}
	s := string(got)
	atA := strings.Index(s, "\"a\"")
	atEmoji := strings.Index(s, "\""+"\U0001F600"+"\"")
	atPrivate := strings.Index(s, "\""+"\uE000"+"\"")
	if atA < 0 || atEmoji < 0 || atPrivate < 0 {
		t.Fatalf("三个键都应出现在输出里：%q", s)
	}
	if !(atA < atEmoji && atEmoji < atPrivate) {
		t.Fatalf("键序不符合 UTF-16 口径（期望 a < emoji < U+E000）：%q", s)
	}
}

func TestJCSRejectsUnsupported(t *testing.T) {
	if _, err := JCS(map[string]any{"x": make(chan int)}); err == nil {
		t.Fatal("不支持的类型应当报错，而不是静默输出")
	}
	if _, err := JCS(math.NaN()); err == nil {
		t.Fatal("NaN 应当报错")
	}
}

func TestDecodePrivateKey(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成密钥失败：%v", err)
	}
	seed := priv.Seed()

	// hex seed
	fromHex, err := DecodePrivateKey(hex.EncodeToString(seed))
	if err != nil || !fromHex.Equal(priv) {
		t.Fatalf("hex seed 解出的私钥不对：%v", err)
	}
	// base64url seed
	fromB64, err := DecodePrivateKey(b64url(seed))
	if err != nil || !fromB64.Equal(priv) {
		t.Fatalf("base64url seed 解出的私钥不对：%v", err)
	}
	// 完整 64 字节私钥（hex）
	fromFull, err := DecodePrivateKey(hex.EncodeToString(priv))
	if err != nil || !fromFull.Equal(priv) {
		t.Fatalf("完整私钥解出的结果不对：%v", err)
	}
	// 长度不对必须报错，不能「先跑起来」
	if _, err := DecodePrivateKey(hex.EncodeToString(seed[:16])); err == nil {
		t.Fatal("16 字节私钥应当报错")
	}
	if _, err := DecodePrivateKey(""); err == nil {
		t.Fatal("空私钥应当报错")
	}
}

func TestParseJWKRejectsBadShape(t *testing.T) {
	if _, err := ParseJWK(JWK{Kty: "RSA", Crv: "Ed25519", X: "AAAA"}); err == nil {
		t.Fatal("RSA 公钥应当被拒绝")
	}
	if _, err := ParseJWK(JWK{Kty: "OKP", Crv: "Ed25519", X: "AAAA"}); err == nil {
		t.Fatal("长度不对的公钥应当被拒绝")
	}
}

// TestEscapedStringMatchesJS JSON.stringify 的最小转义集：只有 " \ 与控制字符要转义，
// 中文与 emoji 原样输出（Go 的 encoding/json 默认会保证 ASCII，这是与 JS 的分叉点）。
func TestEscapedStringMatchesJS(t *testing.T) {
	got, err := JCS(map[string]any{"k": "再生 PET 切片（rPET）😀\n"})
	if err != nil {
		t.Fatalf("JCS 报错：%v", err)
	}
	want := "{\"k\":\"再生 PET 切片（rPET）😀\\n\"}"
	if string(got) != want {
		t.Fatalf("字符串转义与 JS 不一致：\n实际 %s\n期望 %s", string(got), want)
	}
	if strings.Contains(string(got), `\u`) {
		t.Fatal("中文被转成了 \\u 转义，JS 不会这么输出")
	}
}

// TestSignableFieldsDropsDisplayAndLang 展示层字段与 lang 不得进入签名。
//
// 若不排除：同一份护照在中文页与英文页会得到两份不同签名，第三方跨语言比对
// 会把「正常本地化」判成「内容被改」——制造假警报比漏报更伤信任。
func TestSignableFieldsDropsDisplayAndLang(t *testing.T) {
	view := map[string]any{
		"batch_no":             "SL2026PET001",
		"output_kg":            960.0,
		"product_name_display": "再生 PET 切片",
		"material_type_display": "聚对苯二甲酸乙二醇酯",
		"status_display":       "已完成",
		"lang":                 "en-US",
		"seal_hash":            "deadbeef",
		"algo":                 "HMAC-SHA256-CHAIN-V1",
		"payload_hash":         "cafebabe",
	}
	got := SignableFields(view)
	for _, k := range []string{"product_name_display", "material_type_display", "status_display", "lang", "seal_hash", "algo", "payload_hash"} {
		if _, ok := got[k]; ok {
			t.Fatalf("%q 不该参与签名（它属于展示层 / 元信息 / 内部簿记）", k)
		}
	}
	if got["batch_no"] != "SL2026PET001" || got["output_kg"] != 960.0 {
		t.Fatalf("业务字段被误删：%+v", got)
	}
}

// TestKeyRingVerifyAcceptsRetiredKid 密钥轮换之后，旧 kid 签过的护照仍要能验过。
//
// 若验证只认当前 kid，轮换那一刻全量历史护照会集体「验不过」，
// 用户体感等同于「护照被篡改」——那是信任事故，不是运维动作。
func TestKeyRingVerifyAcceptsRetiredKid(t *testing.T) {
	oldPub, oldPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen old key: %v", err)
	}
	_, curPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen cur key: %v", err)
	}
	retired, err := json.Marshal([]JWK{NewJWK("old-kid", oldPub, "2025-01-01T00:00:00Z", "2026-01-01T00:00:00Z")})
	if err != nil {
		t.Fatalf("marshal retired: %v", err)
	}
	ring, err := NewKeyRing(KeyRingConfig{
		PrivateKey:  hex.EncodeToString(curPriv.Seed()),
		Kid:         "new-kid",
		RetiredKeys: string(retired),
	})
	if err != nil {
		t.Fatalf("NewKeyRing: %v", err)
	}
	view := map[string]any{"batch_no": "SL2025HDPE005", "output_kg": 64.2}
	oldSig, err := Sign(oldPriv, view, "old-kid", "2025-12-01T00:00:00Z")
	if err != nil {
		t.Fatalf("Sign old: %v", err)
	}
	if !ring.KnowsKid("old-kid") {
		t.Fatal("退役 kid 未公示")
	}
	if !ring.Verify(view, oldSig) {
		t.Fatal("退役 kid 的签名验不过：轮换会变成一次信任事故")
	}
	if ring.KnowsKid("never-existed") {
		t.Fatal("未知 kid 被当成认识")
	}
}

package eidas

// 本文件是「先红后绿」证据链的一部分，由质量测试官写入，**禁止修改被测实现**。
//
// 背景（团长实测）：
//   pkg/eidas/eidas.go:390 VerifySignatureOnly 只做三件事——
//     (a) 比对证书序列号；(b) base64 可解码；(c) 签名长度 == RSA key size。
//   它**完全不做 RSA 验签**，源码注释自认 "we just check signature structure"。
//   该函数被生产路径 internal/service/batch_passport_service.go:642 调用，
//   用于三态校验（seal / eidas / content）的 eidas 分支 —— 即：
//   任意长度正确的伪造字节串都能让"eIDAS 电子签章"这一态判定为通过。
//
// 本文件两类用例，缺一不可：
//   1) 「漏洞存在性证明」：断言伪造字节**当前会被放行**。修复前它必须是绿的
//      （绿 = 漏洞确实存在）；一旦有人修好实现，它会转红 —— 这是修复已生效的
//      信号，届时把该用例改写为下面的反向断言并删除。
//   2) 「修复后必须失败」的反向断言：现在**必须红**。它们红了才证明这条链路
//      真的在漏；绿了才允许放行发布（门禁 G-01 / G-01a）。

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// grepRepo 在仓库内按相对路径读取文件并逐行匹配关键字，返回命中的行号。
// 只做只读检索，避免测试对实现产生任何副作用。
func grepRepo(t *testing.T, keyword, relPath string) []int {
	t.Helper()
	// 测试运行目录 = backend/pkg/eidas；仓库根在其上两级。这里给多个候选前缀，
	// 兼容从仓库根执行 `go test ./...` 与从 backend 执行两种情况。
	candidates := []string{
		"../../" + relPath,
		"../../../" + relPath,
		"backend/" + relPath,
	}
	var b []byte
	var err error
	for _, c := range candidates {
		b, err = os.ReadFile(c)
		if err == nil {
			break
		}
	}
	if err != nil {
		t.Fatalf("读取 %s 失败（已尝试 %v）：%v", relPath, candidates, err)
	}
	var hits []int
	for i, line := range strings.Split(string(b), "\n") {
		if strings.Contains(line, keyword) {
			hits = append(hits, i+1)
		}
	}
	return hits
}

// newRedTestManager 生成一个独立的测试用 Manager（2048 位 RSA，序列号固定）。
func newRedTestManager(t *testing.T, serial int64) *Manager {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: "Red Test Org"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("CreateCertificate: %v", err)
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: func() []byte { b, _ := x509.MarshalPKCS8PrivateKey(key); return b }(),
	}))
	m, err := NewManager(certPEM, keyPEM, "red-test-key")
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	return m
}

// sigLen 返回该 Manager 期望的 RSA 签名长度（字节）。
func sigLen(t *testing.T, m *Manager) int {
	t.Helper()
	pub, ok := m.certificate.PublicKey.(*rsa.PublicKey)
	if !ok {
		t.Fatalf("certificate public key is not RSA")
	}
	return (pub.N.BitLen() + 7) / 8
}

// ---------------------------------------------------------------------------
// 类别一（已结案）：漏洞存在性证明
//
// 原 TestVerifySignatureOnly*_{EXPOSES_VULN} 两条用例断言"伪造字节会被放行"，
// 作为漏洞存在的事实记录。2026-10-02 修复落地（VerifySignatureOnly 改为
// 真验签并要求传入被签内容）后，这两条如预期转红，按用例自带说明删除，
// 改由下方类别二的反向断言长期把守。删除记录保留在此，避免日后被误读为
// "从未验证过"。
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// 类别二：修复后必须失败（现在必须红）
// ---------------------------------------------------------------------------

// TestVerifySignatureOnlyMustRejectRandomGarbage_RED 反向断言：等长随机字节必须被拒绝。
func TestVerifySignatureOnlyMustRejectRandomGarbage_RED(t *testing.T) {
	m := newRedTestManager(t, 1)
	n := sigLen(t, m)
	garbage := make([]byte, n)
	if _, err := rand.Read(garbage); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	// 传入一段"被签内容"（长度任意）：真验签必须证明 signature 与它匹配。
	signedPayload := []byte(`{"batch_no":"BATCH-ATTACK","payload_hash":"deadbeef"}`)
	err := m.VerifySignatureOnly(base64.StdEncoding.EncodeToString(garbage), m.CertSerialNumber(), signedPayload)
	if err == nil {
		t.Errorf("P0 安全漏洞：%d 字节随机伪造数据被 VerifySignatureOnly 判为验签通过。"+
			"该函数未做任何 RSA 验签（仅比对长度），不能用于生产三态校验的 eidas 分支。", n)
	}
}

// TestVerifySignatureOnlyMustRejectForeignKeySignature_RED 反向断言：
// 由**另一把合法 RSA 私钥**签出的、长度完全相同的签名，必须被拒绝。
// 这是最贴近真实攻击的形态：攻击者有自己的密钥，能生成长度合规的"真签名"。
func TestVerifySignatureOnlyMustRejectForeignKeySignature_RED(t *testing.T) {
	victim := newRedTestManager(t, 1)
	attacker := newRedTestManager(t, 1) // 序列号同为 1，排除序列号分支的影响

	// 攻击者用**自己的**私钥对任意消息签一个合法 PKCS#1 v1.5 签名
	digest := sha256.Sum256([]byte("attacker-controlled payload"))
	sig, err := rsa.SignPKCS1v15(rand.Reader, attacker.privateKey, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("attacker SignPKCS1v15: %v", err)
	}
	if len(sig) != sigLen(t, victim) {
		t.Skipf("两把密钥长度不同（%d vs %d），本用例不适用", len(sig), sigLen(t, victim))
	}

	// 受害者用自己的证书/序列号去验攻击者签出的签名，被签内容由攻击者给定。
	got := victim.VerifySignatureOnly(base64.StdEncoding.EncodeToString(sig), victim.CertSerialNumber(), []byte("attacker-controlled payload"))
	if got == nil {
		t.Errorf("P0 安全漏洞：由攻击者私钥签出的 %d 字节签名被判为验签通过。"+
			"VerifySignatureOnly 未校验证书公钥与签名的数学关系。", len(sig))
	}
}

// TestVerifySignatureOnlyMustBindPayload_RED 结构性断言：
// 验签函数必须接收被签内容（payload / payloadHash / 原始消息）作为入参，
// 否则"签名与内容绑定"在数学上无从谈起 —— 长度校验永远绑不住内容。
// 用反射检查是为了让本文件在字段缺失时仍能编译并保持可读的红。
func TestVerifySignatureOnlyMustBindPayload_RED(t *testing.T) {
	m := newRedTestManager(t, 1)
	fn := reflect.ValueOf(m.VerifySignatureOnly)
	if fn.Kind() != reflect.Func {
		t.Fatalf("VerifySignatureOnly 不是函数")
	}
	// 期望：>=3 个入参（sealHash, serialNumber, 被签内容…）
	if fn.Type().NumIn() < 3 {
		t.Errorf("P0 设计缺陷：VerifySignatureOnly 只有 %d 个入参 %v，"+
			"没有任何被签内容入参，无法把签名绑定到具体批次/载荷。"+
			"修复方向：改为 Verify(input SealInput, output *SealOutput) 或增加 payloadHash 入参。",
			fn.Type().NumIn(), fn.Type())
	}
}

// TestVerifySignatureOnlyMustNotBeCalledFromProduction_RED 溯源断言：
// 该函数不得出现在生产写路径/校验路径中。当前 batch_passport_service.go:642 正在调用它。
// 我们只做「是否存在更安全替代路径」的静态核对（Verify 才是真验签），
// 并在此记录调用点，由实施阶段改为调用 Verify 或删除该函数。
func TestVerifySignatureOnlyMustNotBeCalledFromProduction_RED(t *testing.T) {
	const callSite = "internal/service/batch_passport_service.go:642"
	found := grepRepo(t, "VerifySignatureOnly", "internal/service/batch_passport_service.go")
	if len(found) == 0 {
		t.Logf("未发现生产调用点（%s 可能已被清理）", callSite)
		return
	}
	t.Errorf("P0：伪验签仍被生产路径调用，共 %d 处，其中 %s。"+
		"eidas 分支的判定结果因此不具备证据力。修复方向：改用 Manager.Verify(input, output)（真验签）或删除该函数。",
		len(found), callSite)
}

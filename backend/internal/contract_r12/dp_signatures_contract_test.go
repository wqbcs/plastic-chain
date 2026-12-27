// 契约测试：护照响应里携带的对外签名，必须能被**第三方在拿到响应的那一刻验过**。
//
// 这一组测试的存在理由：签名最容易出现的失败不是「算错了」，而是
// 「签的字段集合与返回的字段集合不是同一份」。那种情况下：
//   - 我们自己的单测全绿（签与验用的是同一个内部 view）；
//   - 用户永远验不过（他拿到的是本地化 / 脱敏之后的那份 JSON）。
// 所以这里刻意**从响应体里取 dpp 再验**，而不是从数据库或 service 里取。
//
// 第二层理由（2026-12 追加）：签名必须**落库**。
// 若签名在每次读取时现算，改库之后下一次请求就会得到一份与改后内容匹配的新签名，
// 第三方越认真验、被糊弄得越彻底。这里因此也断言「改库不改签名 → 验不过」。
package contract_r12

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/dppsig"
	"gorm.io/gorm"
)

const sigBatchNo = "PB-KEYS-000001"

// seedPassport 造一条已完成的护照（**不带**签名：签名由 signAndPersist 写入）。
// 字段刻意覆盖：浮点、布尔指针、omitempty 的空值与非空值 ——
// 这三类是「签的字段与返回的字段不一致」的高发区。
func seedPassport(t *testing.T, db *gorm.DB) {
	t.Helper()
	certified := true
	p := &model.BatchPassport{
		BatchNo:            sigBatchNo,
		OrgID:              1,
		MaterialType:       "PET",
		ProductName:        "再生 PET 切片",
		InputKg:            1200,
		OutputKg:           960,
		RecycledContentPct: 85.5,
		CarbonFootprintKg:  192.4,
		Certified:          &certified,
		CertNo:             "CERT-CN-2026-0007",
		CertType:           "GB/T 24067-2024",
		SealHash:           "64692b948006deab48f8991d7c514f7598812f3ffc80a48ff6fb404c8b5bdee9",
		Algo:               "HMAC-SHA256-CHAIN-V1",
		Status:             "DONE",
		Boundary:           "cradle-to-gate",
		StandardVersion:    "GB/T 24067-2024",
		AllocationMethod:   "mass",
		PrimaryDataPct:     72.5,
		TemporalScope:      "2026-11",
		GeoScope:           "CN-GS-LZ",
	}
	if err := db.Create(p).Error; err != nil {
		t.Fatalf("seed passport: %v", err)
	}
	if p.UpdatedAt.IsZero() || p.CreatedAt.IsZero() {
		t.Fatal("护照缺少 created_at / updated_at，签名没有可绑定的时间点")
	}
}

// signAndPersist 模拟「服务端签发」这一步：先取**规范视图**（无语言、无裁剪），
// 对它签一份，再把签名写进 dpp_signatures 列。
//
// 为什么不手搓 view：手搓的字段集合一定与 toView 的真实输出有差（omitempty、
// 指针字段、时间格式），那样造出来的签名验不过自己返回的 payload，
// 测试就会从「验证实现」退化成「验证测试作者的记忆」。
func signAndPersist(t *testing.T, h http.Handler, db *gorm.DB, batchNo string, kid string, priv ed25519.PrivateKey) dppsig.Signature {
	t.Helper()
	view, sigs := decodeDPPSigned(t, getDPP(t, h, batchNo, ""))
	if len(sigs) != 0 {
		t.Fatalf("落库签名之前响应里不该有签名（body 可能被错误地现算签名了）")
	}
	signedAt, _ := view["updated_at"].(string)
	if signedAt == "" {
		t.Fatal("view 里没有 updated_at，无法确定签发时刻")
	}
	sig, err := dppsig.Sign(priv, view, kid, signedAt)
	if err != nil {
		t.Fatalf("签发失败：%v", err)
	}
	blob, err := json.Marshal([]dppsig.Signature{sig})
	if err != nil {
		t.Fatalf("签名序列化失败：%v", err)
	}
	if err := db.Exec("UPDATE batch_passports SET dpp_signatures = ? WHERE batch_no = ?", string(blob), batchNo).Error; err != nil {
		t.Fatalf("写回签名失败：%v", err)
	}
	return sig
}

func getDPP(t *testing.T, h http.Handler, batchNo, lang string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/"+batchNo, nil)
	if lang != "" {
		req.Header.Set("Accept-Language", lang)
	}
	h.ServeHTTP(w, req)
	return w
}

// decodeDPPSigned 从响应体里取出 dpp（数字保留精度）与 signatures。
func decodeDPPSigned(t *testing.T, w *httptest.ResponseRecorder) (map[string]any, []dppsig.Signature) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("护照端点应 200，实际 %d（body=%s）", w.Code, w.Body.String())
	}
	var env struct {
		Data struct {
			Dpp        json.RawMessage    `json:"dpp"`
			Signatures []dppsig.Signature `json:"signatures"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("响应解析失败：%v（body=%s）", err, w.Body.String())
	}
	view, err := dppsig.DecodeView(env.Data.Dpp)
	if err != nil {
		t.Fatalf("dpp 解析失败：%v", err)
	}
	return view, env.Data.Signatures
}

// signerEnv 配好一套可用的签名环境，返回当前 kid 的私钥以便本地验签。
func signerEnv(t *testing.T) (kid string, priv ed25519.PrivateKey) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成密钥失败：%v", err)
	}
	kid = "contract-kid"
	t.Setenv("JWT_SECRET", strings.Repeat("j", 40))
	t.Setenv("CERT_SEAL_KEY", strings.Repeat("c", 40))
	t.Setenv("DB_USER", "contract")
	t.Setenv("DB_PASSWORD", "contract-pass")
	t.Setenv("DPP_SIGN_KEY", base64.RawURLEncoding.EncodeToString(key.Seed()))
	t.Setenv("DPP_SIGN_KID", kid)
	t.Setenv("DPP_SIGN_NOT_BEFORE", "2026-01-01T00:00:00Z")
	t.Setenv("DPP_SIGN_NOT_AFTER", "2027-12-31T23:59:59Z")
	return kid, key
}

// TestPassportCarriesVerifiableSignature 正常路径：响应带签名，且用**响应里那份 dpp** 验得过。
func TestPassportCarriesVerifiableSignature(t *testing.T) {
	kid, priv := signerEnv(t)
	h, db := buildAppForKeys(t)
	seedPassport(t, db)
	signAndPersist(t, h, db, sigBatchNo, kid, priv)

	view, sigs := decodeDPPSigned(t, getDPP(t, h, sigBatchNo, ""))
	if len(sigs) != 1 {
		t.Fatalf("护照应携带 1 条对外签名，实际 %d（body 里可能是未启用签名）", len(sigs))
	}
	sig := sigs[0]
	if sig.Algo != dppsig.Algo || sig.Kid != kid {
		t.Fatalf("签名条目自描述字段不对：%+v", sig)
	}
	if sig.PublicKeyURL != dppsig.JwksPath {
		t.Fatalf("公钥地址不对：%q", sig.PublicKeyURL)
	}
	if sig.SignedAt == "" {
		t.Fatal("signed_at 为空：签名没绑定时间点")
	}
	if !dppsig.Verify(priv.Public().(ed25519.PublicKey), view, sig) {
		t.Fatal("响应里的签名验不过自己返回的 dpp —— 签的字段与返回的字段不是同一份")
	}
}

// TestPassportSignaturePublishesMatchingKey 公钥端点公示的密钥必须能验响应里的签名。
// 这条把「护照端点」与「JWKS 端点」绑在一起验：任何一边改口径，这条先红。
func TestPassportSignaturePublishesMatchingKey(t *testing.T) {
	kid, priv := signerEnv(t)
	h, db := buildAppForKeys(t)
	seedPassport(t, db)
	signAndPersist(t, h, db, sigBatchNo, kid, priv)

	view, sigs := decodeDPPSigned(t, getDPP(t, h, sigBatchNo, ""))
	if len(sigs) == 0 {
		t.Fatal("没有签名，无法验证公钥公示")
	}
	// 走真实 HTTP 拿公钥，而不是从内存里取 —— 第三方就是这么取的
	w := getJSON(t, h, dpKeysPath)
	if w.Code != http.StatusOK {
		t.Fatalf("公钥端点应 200，实际 %d", w.Code)
	}
	var set dppsig.JWKS
	if err := json.Unmarshal(w.Body.Bytes(), &set); err != nil {
		t.Fatalf("JWKS 解析失败：%v", err)
	}
	var pub ed25519.PublicKey
	for _, k := range set.Keys {
		if k.Kid != sigs[0].Kid {
			continue
		}
		p, err := dppsig.ParseJWK(k)
		if err != nil {
			t.Fatalf("公示公钥解析失败：%v", err)
		}
		pub = p
	}
	if pub == nil {
		t.Fatalf("JWKS 里找不到 kid=%s 的公钥", sigs[0].Kid)
	}
	if !dppsig.Verify(pub, view, sigs[0]) {
		t.Fatal("用**公示的公钥**验不过护照签名")
	}
}

// TestSignatureCoversLocalizedPayload 带 Accept-Language 时，签名仍必须对得上。
//
// *_display 是展示层字段、已排除在签名之外：同一份护照在中文页与英文页必须是
// **同一份承诺**。若哪天有人把展示字段塞回签名，这里立刻红。
func TestSignatureCoversLocalizedPayload(t *testing.T) {
	kid, priv := signerEnv(t)
	h, db := buildAppForKeys(t)
	seedPassport(t, db)
	signAndPersist(t, h, db, sigBatchNo, kid, priv)

	view, sigs := decodeDPPSigned(t, getDPP(t, h, sigBatchNo, "en-US"))
	if len(sigs) == 0 {
		t.Fatal("本地化响应里没有签名")
	}
	if !dppsig.Verify(priv.Public().(ed25519.PublicKey), view, sigs[0]) {
		t.Fatal("本地化后的 payload 验不过签名：签名口径没有跟着实际返回的字段走")
	}
}

// TestTamperedPayloadFailsVerification 改动响应里的一个业务字段必须验不过。
// 这条防「Verify 恒返回 true」这种假通过。
func TestTamperedPayloadFailsVerification(t *testing.T) {
	kid, priv := signerEnv(t)
	h, db := buildAppForKeys(t)
	seedPassport(t, db)
	signAndPersist(t, h, db, sigBatchNo, kid, priv)

	view, sigs := decodeDPPSigned(t, getDPP(t, h, sigBatchNo, ""))
	if len(sigs) == 0 {
		t.Fatal("没有签名")
	}
	view["carbon_footprint_kg"] = json.Number("577.2")
	if dppsig.Verify(priv.Public().(ed25519.PublicKey), view, sigs[0]) {
		t.Fatal("改了碳足迹还能验过")
	}
}

// TestDatabaseTamperDoesNotRenewSignature 改库不换签名 —— 本条是「落库 vs 现算」的分水岭。
//
// 若签名在读取时现算，攻击者改掉 output_kg 之后，下一次请求会拿到一份覆盖新值的
// 新签名，第三方无论怎么验都通过。落库之后，库里那份签名仍指向旧内容，一验就露。
func TestDatabaseTamperDoesNotRenewSignature(t *testing.T) {
	kid, priv := signerEnv(t)
	h, db := buildAppForKeys(t)
	seedPassport(t, db)
	signAndPersist(t, h, db, sigBatchNo, kid, priv)

	if err := db.Exec("UPDATE batch_passports SET output_kg = ? WHERE batch_no = ?", 4800.0, sigBatchNo).Error; err != nil {
		t.Fatalf("改库失败：%v", err)
	}

	view, sigs := decodeDPPSigned(t, getDPP(t, h, sigBatchNo, ""))
	if len(sigs) == 0 {
		t.Fatal("改库之后签名消失了：库里应仍有原签名")
	}
	if dppsig.Verify(priv.Public().(ed25519.PublicKey), view, sigs[0]) {
		t.Fatal("改库之后签名仍然验得过 —— 说明签名在读取时被现算（等于给篡改盖章）")
	}
}

// TestVerifyEndpointReportsSignature 联合验证端点必须报签名层状态。
//
// 此前 /verify 只报 seal / eidas / content，第三方拿到 valid:true 会以为护照整体可信，
// 而对外签名压根没被验过。
func TestVerifyEndpointReportsSignature(t *testing.T) {
	kid, priv := signerEnv(t)
	h, db := buildAppForKeys(t)
	seedPassport(t, db)
	signAndPersist(t, h, db, sigBatchNo, kid, priv)

	w := getJSON(t, h, "/api/v1/open/cert/chain/dpp/"+sigBatchNo+"/verify")
	if w.Code != http.StatusOK {
		t.Fatalf("联合验证端点应 200，实际 %d（body=%s）", w.Code, w.Body.String())
	}
	var env struct {
		Data struct {
			Valid          bool   `json:"valid"`
			SignatureState string `json:"signature_state"`
			SignatureKid   string `json:"signature_kid"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("解析失败：%v（body=%s）", err, w.Body.String())
	}
	if env.Data.SignatureState != "valid" {
		t.Fatalf("签名应报 valid，实际 %q（body=%s）", env.Data.SignatureState, w.Body.String())
	}
	if env.Data.SignatureKid != kid {
		t.Fatalf("签名 kid 应为 %q，实际 %q", kid, env.Data.SignatureKid)
	}
	// valid 还取决于封印（本用例的 seal_hash 是任意值，seal_valid 必然 false），
	// 这里只断言签名层被如实报出来 —— 「签名有效不因封印无效而被抹掉」。
	if env.Data.Valid && env.Data.SignatureState != "valid" {
		t.Fatal("valid=true 时签名字段不能是别的状态")
	}
}

// TestVerifyEndpointFlagsBrokenSignature 签名存在但内容对不上 → 联合验证必须判无效。
func TestVerifyEndpointFlagsBrokenSignature(t *testing.T) {
	kid, priv := signerEnv(t)
	h, db := buildAppForKeys(t)
	seedPassport(t, db)
	signAndPersist(t, h, db, sigBatchNo, kid, priv)

	// 改业务字段，签名留在原地（模拟「有人动了库」）。
	if err := db.Exec("UPDATE batch_passports SET carbon_footprint_kg = ? WHERE batch_no = ?", 577.2, sigBatchNo).Error; err != nil {
		t.Fatalf("改库失败：%v", err)
	}

	w := getJSON(t, h, "/api/v1/open/cert/chain/dpp/"+sigBatchNo+"/verify")
	if w.Code != http.StatusOK {
		t.Fatalf("联合验证端点应 200，实际 %d", w.Code)
	}
	var env struct {
		Data struct {
			Valid          bool   `json:"valid"`
			SignatureState string `json:"signature_state"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if env.Data.SignatureState != "invalid" {
		t.Fatalf("签名与内容对不上时应报 invalid，实际 %q", env.Data.SignatureState)
	}
	if env.Data.Valid {
		t.Fatal("签名验不过时 valid 不能仍为 true —— 这是接口替架构说假话")
	}
}

// TestVerifyEndpointReportsAbsentForLegacy 历史护照（无签名）应报 absent，且不因此判无效。
func TestVerifyEndpointReportsAbsentForLegacy(t *testing.T) {
	signerEnv(t)
	h, db := buildAppForKeys(t)
	seedPassport(t, db)

	w := getJSON(t, h, "/api/v1/open/cert/chain/dpp/"+sigBatchNo+"/verify")
	var env struct {
		Data struct {
			Valid          bool   `json:"valid"`
			SignatureState string `json:"signature_state"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("解析失败：%v（body=%s）", err, w.Body.String())
	}
	if env.Data.SignatureState != "absent" {
		t.Fatalf("未签过的护照应报 absent，实际 %q", env.Data.SignatureState)
	}
}

// TestNoSignaturesWhenDisabled 未配置签名密钥时，响应里**不应出现** signatures 字段。
// 出现空数组会让前端误判「签了但为空」，而实际是这台机器根本没开签名。
func TestNoSignaturesWhenDisabled(t *testing.T) {
	t.Setenv("JWT_SECRET", strings.Repeat("j", 40))
	t.Setenv("CERT_SEAL_KEY", strings.Repeat("c", 40))
	t.Setenv("DB_USER", "contract")
	t.Setenv("DB_PASSWORD", "contract-pass")
	t.Setenv("DPP_SIGN_KEY", "")
	t.Setenv("DPP_SIGN_KID", "")

	h, db := buildAppForKeys(t)
	seedPassport(t, db)

	w := getDPP(t, h, sigBatchNo, "")
	if w.Code != http.StatusOK {
		t.Fatalf("护照端点应 200，实际 %d", w.Code)
	}
	var raw struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if _, ok := raw.Data["signatures"]; ok {
		t.Fatalf("未启用签名时不该出现 signatures 字段：%s", w.Body.String())
	}
}

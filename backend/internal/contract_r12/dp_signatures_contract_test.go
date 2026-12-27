// 契约测试：护照响应里携带的对外签名，必须能被**第三方在拿到响应的那一刻验过**。
//
// 这一组测试的存在理由：签名最容易出现的失败不是「算错了」，而是
// 「签的字段集合与返回的字段集合不是同一份」。那种情况下：
//   - 我们自己的单测全绿（签与验用的是同一个内部 view）；
//   - 用户永远验不过（他拿到的是本地化 / 脱敏之后的那份 JSON）。
// 所以这里刻意**从响应体里取 dpp 再验**，而不是从数据库或 service 里取。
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

// seedSignedPassport 造一条已完成的护照。
// 字段刻意覆盖：浮点、布尔指针、omitempty 的空值与非空值 ——
// 这三类是「签的字段与返回的字段不一致」的高发区。
func seedSignedPassport(t *testing.T, db *gorm.DB) {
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
			Dpp        json.RawMessage     `json:"dpp"`
			Signatures []dppsig.Signature  `json:"signatures"`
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

// signerEnv 配好一套可用的签名环境，返回当前 kid 的 base64url 私钥种子以便本地验签。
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
	seedSignedPassport(t, db)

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
	signerEnv(t)
	h, db := buildAppForKeys(t)
	seedSignedPassport(t, db)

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

// TestSignatureCoversLocalizedPayload 带 Accept-Language 时，签名仍必须对得上前端看到的 payload。
// 若实现把签名建在「本地化之前的字段」上，这里就会红 —— 而这一步是海外用户唯一会走的路。
func TestSignatureCoversLocalizedPayload(t *testing.T) {
	_, priv := signerEnv(t)
	h, db := buildAppForKeys(t)
	seedSignedPassport(t, db)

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
	_, priv := signerEnv(t)
	h, db := buildAppForKeys(t)
	seedSignedPassport(t, db)

	view, sigs := decodeDPPSigned(t, getDPP(t, h, sigBatchNo, ""))
	if len(sigs) == 0 {
		t.Fatal("没有签名")
	}
	view["carbon_footprint_kg"] = json.Number("577.2")
	if dppsig.Verify(priv.Public().(ed25519.PublicKey), view, sigs[0]) {
		t.Fatal("改了碳足迹还能验过")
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
	seedSignedPassport(t, db)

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

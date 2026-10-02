package contract_r12

// ===== R12 CO-3 对抗验证测试（QA 独立视角，不采信任何“已通过”声明）=====
//
// 本文件由 QA 工程师独立编写，覆盖 team-lead 给定的 7 条对抗不变量：
//   1. 只读 API 无登录可读 + 无 PII 泄漏
//   2. PayloadHash 可复现 + 篡改可感知
//   3. 撤销隐藏徽章 + 保留历史 + 写 REVOKE 审计
//   4. 类型白名单拒绝（非 PROCESSING_SHOP/ENTERPRISE）
//   5. URL 白名单拒绝（非 http/https）
//   6. 生产者派生正确（已认证 / 未认证显式标记）
//   7. 过期灰显逻辑（IsExpired + ProducerView.is_expired）
//
// 复用同包 contract_r12 的 setupR12CO3 / doPut / markOrgCert / seedTraceChain
// / getSource / doGet / mustDecode 帮助函数，仅新增本文件私有帮助函数。
// 数据库为纯内存 sqlite，所有聚合在 Go 侧完成，无 DB 专属函数。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// qaUTC8 是 QA 测试用的 UTC+8 时区（与 service 包 formatDateUTC8 对齐）。
var qaUTC8 = time.FixedZone("UTC+8", 8*3600)

// openGetQA 发送带 API Key 但不带 JWT 的只读 GET 请求（模拟第三方无登录读取）。
func openGetQA(t *testing.T, r *gin.Engine, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-Api-Key", "r12-secret-key")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// decodeOpenQA 解码只读 verify 响应的 data 字段（断言 code==0）。
func decodeOpenQA(t *testing.T, w *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var resp struct {
		Code int                    `json:"code"`
		Data map[string]interface{} `json:"data"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("open code: want 0, got %d (body=%s)", resp.Code, w.Body.String())
	}
	return resp.Data
}

// assertBadParamQA 断言响应为 400 + errcode.BadRequestParam（参数类拒绝）。
func assertBadParamQA(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d (body=%s)", w.Code, w.Body.String())
	}
	var e struct {
		Code int `json:"code"`
	}
	mustDecode(t, w, &e)
	if e.Code != errcode.BadRequestParam {
		t.Fatalf("want errcode.BadRequestParam(%d), got %d (body=%s)", errcode.BadRequestParam, e.Code, w.Body.String())
	}
}

// localCanonical 复刻 producerCertCanonical（§7.2 规范字段顺序），用于第三方独立
// 复算 payload_hash，验证可复现性与防篡改。
type localCanonical struct {
	SubjectType   string `json:"subject_type"`
	SubjectID     uint64 `json:"subject_id"`
	CertType      string `json:"cert_type"`
	CertNo        string `json:"cert_no"`
	Certified     bool   `json:"certified"`
	CertIssuedAt  string `json:"cert_issued_at"`
	CertExpiresAt string `json:"cert_expires_at"`
}

func recomputeQA(o *model.Organization, issued, expires *time.Time) string {
	c := localCanonical{
		SubjectType:   model.CertSubjectProducer,
		SubjectID:     o.ID,
		CertType:      o.CertType,
		CertNo:        o.CertNo,
		Certified:     true,
		CertIssuedAt:  fmtSubjectDateQA(issued),
		CertExpiresAt: fmtSubjectDateQA(expires),
	}
	b, _ := json.Marshal(c)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// fmtSubjectDateQA 复刻 service.formatDateUTC8：nil→""；否则 UTC+8 RFC3339。
func fmtSubjectDateQA(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.In(qaUTC8).Format(time.RFC3339)
}

// ============================================================================
// 不变量 1：只读 API 无登录可读 + 不泄漏 PII
// ============================================================================

// TestQAOpenNoLoginNoPII 验证 GET /open/org-cert/:org_id 在无 JWT（无登录）但
// 持 API Key 时正常返回，且响应体不得含任何 PII 字段。
func TestQAOpenNoLoginNoPII(t *testing.T) {
	r, adminToken, _, orgID, _ := setupR12CO3(t)

	// 标记认证并填充尽量多的字段（含可能被误带出的联系方式类字段若实现有误）。
	issued := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	expires := time.Date(2030, 3, 1, 0, 0, 0, 0, time.UTC)
	markOrgCert(t, r, adminToken, orgID, map[string]interface{}{
		"certified":        true,
		"cert_type":        "RCS",
		"cert_no":          "RCS-QA-1",
		"cert_issued_at":   issued.Format(time.RFC3339),
		"cert_expires_at":  expires.Format(time.RFC3339),
		"cert_logo_url":    "https://cdn.example.com/logo.png",
		"factory_tour_url": "https://cdn.example.com/tour.mp4",
	})

	path := fmt.Sprintf("/api/v1/open/org-cert/%d", orgID)

	// (a) 无 JWT、持 API Key -> 200（无登录可读）。
	w := openGetQA(t, r, path)
	if w.Code != http.StatusOK {
		t.Fatalf("open without JWT (api key only): want 200, got %d (%s)", w.Code, w.Body.String())
	}
	data := decodeOpenQA(t, w)

	// (b) 核心公开 ESG 字段存在。
	for _, k := range []string{"name", "certified", "cert_type", "cert_no", "payload_hash", "verify_url"} {
		if _, ok := data[k]; !ok {
			t.Errorf("open resp missing public field %q (keys=%v)", k, keysOf(data))
		}
	}
	if data["certified"] != true {
		t.Errorf("open resp certified want true, got %v", data["certified"])
	}
	if len(data["payload_hash"].(string)) != 64 {
		t.Errorf("open resp payload_hash want 64 hex chars, got %v", data["payload_hash"])
	}

	// (c) 不得泄漏任何 PII（联系方式 / 地址 / 管理员名 / 证件等）。
	piiKeys := []string{
		"phone", "mobile", "tel", "email", "mail", "contact", "address", "addr",
		"admin_name", "adminname", "administrator", "password", "passwd",
		"id_card", "idcard", "id_number", "real_name", "username", "openid", "wechat",
	}
	for _, k := range piiKeys {
		if v, ok := data[k]; ok {
			t.Errorf("PII LEAK: open resp must not contain key %q (value=%v)", k, v)
		}
	}
	// 审计时间线也不得带出管理员名。
	if auditRaw, ok := data["audit_summary"]; ok {
		if arr, ok := auditRaw.([]interface{}); ok {
			for _, it := range arr {
				if m, ok := it.(map[string]interface{}); ok {
					if _, has := m["name"]; has {
						t.Errorf("PII LEAK: audit_summary must not contain 'name' (admin name)")
					}
					if _, has := m["admin_name"]; has {
						t.Errorf("PII LEAK: audit_summary must not contain 'admin_name'")
					}
				}
			}
		}
	}

	// (d) 无 API Key、无 JWT -> 必须被拒（端点并非对全匿名开放，仅对持有 API Key
	//     的第三方“无登录”可读；非法请求返回 401 / APIKeyInvalid）。
	reqNoKey := httptest.NewRequest(http.MethodGet, path, nil)
	wNoKey := httptest.NewRecorder()
	r.ServeHTTP(wNoKey, reqNoKey)
	if wNoKey.Code != http.StatusUnauthorized {
		t.Fatalf("open without api key: want 401, got %d (%s)", wNoKey.Code, wNoKey.Body.String())
	}
	var noKeyBody struct {
		Code int `json:"code"`
	}
	mustDecode(t, wNoKey, &noKeyBody)
	if noKeyBody.Code != errcode.APIKeyInvalid {
		t.Errorf("open without api key: want code %d, got %d", errcode.APIKeyInvalid, noKeyBody.Code)
	}

	// 透明记录实际返回字段，供 team-lead 核对公开面。
	keys := keysOf(data)
	sort.Strings(keys)
	t.Logf("open verify resp keys (no-PII): %v", keys)
}

// keysOf 返回 map 的所有 key（用于错误与日志）。
func keysOf(m map[string]interface{}) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	return ks
}

// ============================================================================
// 不变量 2：PayloadHash 可复现 + 篡改可感知
// ============================================================================

// TestQAPayloadHashReproducibleAndTamperEvident 验证 (a) 对一条已认证组织，第三
// 方用规范字段独立复算的 hash 与开放 API 返回的 hash 完全一致；(b) 篡改任一规范
// 字段（cert_no / cert_type）后，开放 API 返回的 hash 必须变化（防篡改）。
func TestQAPayloadHashReproducibleAndTamperEvident(t *testing.T) {
	r, adminToken, _, orgID, db := setupR12CO3(t)

	issued := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	expires := time.Date(2031, 6, 1, 0, 0, 0, 0, time.UTC)
	certType, certNo := "RCS", "RCS-QA-HASH"
	markOrgCert(t, r, adminToken, orgID, map[string]interface{}{
		"certified":        true,
		"cert_type":        certType,
		"cert_no":          certNo,
		"cert_issued_at":   issued.Format(time.RFC3339),
		"cert_expires_at":  expires.Format(time.RFC3339),
		"cert_logo_url":    "https://cdn.example.com/logo.png",
		"factory_tour_url": "https://cdn.example.com/tour.mp4",
	})

	path := fmt.Sprintf("/api/v1/open/org-cert/%d", orgID)

	// 读取开放 API 的 hash。
	w := openGetQA(t, r, path)
	data := decodeOpenQA(t, w)
	storedHash, _ := data["payload_hash"].(string)
	if len(storedHash) != 64 {
		t.Fatalf("unexpected stored hash: %q", storedHash)
	}

	// 从 DB 读取持久化后的 org（日期列已截断，复算必须与之完全一致）。
	org, err := repository.NewOrganizationRepository(db).FindByID(orgID)
	if err != nil {
		t.Fatalf("find org: %v", err)
	}
	expect := recomputeQA(org, &issued, &expires)
	if expect != storedHash {
		t.Fatalf("payload_hash NOT reproducible:\n  stored = %s\n  local  = %s", storedHash, expect)
	}

	// 篡改 cert_no：重新标记，开放 API hash 必须改变。
	markOrgCert(t, r, adminToken, orgID, map[string]interface{}{
		"certified": true,
		"cert_type": certType,
		"cert_no":   "RCS-QA-HASH-TAMPERED",
	})
	w2 := openGetQA(t, r, path)
	data2 := decodeOpenQA(t, w2)
	newHash, _ := data2["payload_hash"].(string)
	if newHash == storedHash {
		t.Errorf("tampering cert_no must change payload_hash, but it stayed %s", storedHash)
	}
	// 并用新 cert_no 独立复算，确认与开放 API 新 hash 一致。
	org2, err := repository.NewOrganizationRepository(db).FindByID(orgID)
	if err != nil {
		t.Fatalf("find org2: %v", err)
	}
	if recomputeQA(org2, &issued, &expires) != newHash {
		t.Errorf("post-tamper hash not reproducible from new cert_no")
	}

	// 篡改 cert_type（不改 cert_no）：hash 也必须改变。
	markOrgCert(t, r, adminToken, orgID, map[string]interface{}{
		"certified": true,
		"cert_type": "GRS",
		"cert_no":   "RCS-QA-HASH-TAMPERED",
	})
	w3 := openGetQA(t, r, path)
	data3 := decodeOpenQA(t, w3)
	if data3["payload_hash"].(string) == newHash {
		t.Errorf("tampering cert_type must change payload_hash, but it stayed %s", newHash)
	}
}

// ============================================================================
// 不变量 3：撤销隐藏徽章 + 保留历史 + 写 REVOKE 审计
// ============================================================================

// TestQARevokeHidesBadgeKeepsHistoryAudits 验证撤销后 VerifyOrgCert 返回
// certified=false（徽章隐藏），组织记录保留 CertType/CertNo 历史值，并写入一条
// REVOKE 审计。
func TestQARevokeHidesBadgeKeepsHistoryAudits(t *testing.T) {
	r, adminToken, _, orgID, db := setupR12CO3(t)

	markOrgCert(t, r, adminToken, orgID, map[string]interface{}{
		"certified": true, "cert_type": "ESG", "cert_no": "ESG-QA-REV",
	})

	// 撤销前：开放 API 报告已认证。
	path := fmt.Sprintf("/api/v1/open/org-cert/%d", orgID)
	w := openGetQA(t, r, path)
	if decodeOpenQA(t, w)["certified"] != true {
		t.Fatalf("pre-revoke: want certified=true")
	}

	// 撤销。
	markOrgCert(t, r, adminToken, orgID, map[string]interface{}{"certified": false})

	// 撤销后：开放 API 报告 certified=false。
	w = openGetQA(t, r, path)
	post := decodeOpenQA(t, w)
	if post["certified"] != false {
		t.Errorf("post-revoke: want certified=false, got %v", post["certified"])
	}

	// 组织记录保留历史 CertType/CertNo。
	org, err := repository.NewOrganizationRepository(db).FindByID(orgID)
	if err != nil {
		t.Fatalf("find org: %v", err)
	}
	if org.Certified {
		t.Errorf("org.Certified should be false after revoke")
	}
	if org.CertType != "ESG" {
		t.Errorf("historical cert_type must be preserved, got %q", org.CertType)
	}
	if org.CertNo != "ESG-QA-REV" {
		t.Errorf("historical cert_no must be preserved, got %q", org.CertNo)
	}

	// 审计：MARK 然后 REVOKE，且存在 REVOKE 动作。
	logs, err := repository.NewOrgCertAuditLogRepository(db).ListByOrg(orgID)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if len(logs) < 2 {
		t.Fatalf("want >=2 audit entries (MARK+REVOKE), got %d", len(logs))
	}
	var sawRevoke bool
	for _, l := range logs {
		if l.Action == model.OrgCertActionRevoke {
			sawRevoke = true
		}
	}
	if !sawRevoke {
		t.Errorf("no REVOKE audit entry found (actions=%v)", actionsOf(logs))
	}
}

func actionsOf(logs []model.OrgCertAuditLog) []string {
	out := make([]string, 0, len(logs))
	for _, l := range logs {
		out = append(out, l.Action)
	}
	return out
}

// ============================================================================
// 不变量 4：类型白名单拒绝（非 PROCESSING_SHOP/ENTERPRISE）
// ============================================================================

// TestQATypeWhitelistRejectsNonShop 验证对非白名单类型（SCHOOL）组织调用标记认证
// 返回 errcode.BadRequestParam（HTTP 400）被拒绝。
func TestQATypeWhitelistRejectsNonShop(t *testing.T) {
	r, adminToken, _, _, db := setupR12CO3(t)

	// 直接落库一个非白名单（学校）组织。
	school := &model.Organization{Name: "某校", Type: model.OrgTypeSchool, Status: "ACTIVE"}
	if err := db.Create(school).Error; err != nil {
		t.Fatalf("seed school: %v", err)
	}

	// 用 admin PUT 尝试标记认证。
	body := map[string]interface{}{
		"certified": true,
		"cert_type": "RCS",
		"cert_no":   "RCS-SCHOOL",
	}
	w := doPut(t, r, fmt.Sprintf("/api/v1/admin/organizations/%d", school.ID), adminToken, body)
	assertBadParamQA(t, w)

	// 确认该组织未被错误认证（DB 中 Certified 仍为 false）。
	org, err := repository.NewOrganizationRepository(db).FindByID(school.ID)
	if err != nil {
		t.Fatalf("find school: %v", err)
	}
	if org.Certified {
		t.Errorf("school org must NOT be certified after rejected mark")
	}
}

// ============================================================================
// 不变量 5：URL 白名单拒绝（非 http/https）
// ============================================================================

// TestQAURLWhitelistRejectsBadSchemes 验证 FactoryTourURL / CertLogoURL 传入
// 非 http/https（ftp://、javascript:、file://）时被拒绝；合法 https 通过。
func TestQAURLWhitelistRejectsBadSchemes(t *testing.T) {
	r, adminToken, _, orgID, db := setupR12CO3(t)

	base := func() map[string]interface{} {
		return map[string]interface{}{
			"certified": true,
			"cert_type": "RCS",
			"cert_no":   "RCS-URL",
		}
	}

	// ftp:// 工厂参观视频 -> 拒绝
	b1 := base()
	b1["factory_tour_url"] = "ftp://evil.example.com/tour.mp4"
	w1 := doPut(t, r, fmt.Sprintf("/api/v1/admin/organizations/%d", orgID), adminToken, b1)
	assertBadParamQA(t, w1)

	// javascript: 徽标 -> 拒绝
	b2 := base()
	b2["cert_logo_url"] = "javascript:alert(1)"
	w2 := doPut(t, r, fmt.Sprintf("/api/v1/admin/organizations/%d", orgID), adminToken, b2)
	assertBadParamQA(t, w2)

	// file:// 工厂参观视频 -> 拒绝
	b3 := base()
	b3["factory_tour_url"] = "file:///etc/passwd"
	w3 := doPut(t, r, fmt.Sprintf("/api/v1/admin/organizations/%d", orgID), adminToken, b3)
	assertBadParamQA(t, w3)

	// 即使不标记认证（仅更新 URL）也须拦截非法 scheme。
	b4 := map[string]interface{}{"factory_tour_url": "ftp://x"}
	w4 := doPut(t, r, fmt.Sprintf("/api/v1/admin/organizations/%d", orgID), adminToken, b4)
	assertBadParamQA(t, w4)

	// 合法 https -> 通过（标记成功）。
	b5 := base()
	b5["cert_logo_url"] = "https://cdn.example.com/logo.png"
	b5["factory_tour_url"] = "https://cdn.example.com/tour.mp4"
	markOrgCert(t, r, adminToken, orgID, b5)

	org, err := repository.NewOrganizationRepository(db).FindByID(orgID)
	if err != nil {
		t.Fatalf("find org: %v", err)
	}
	if !org.Certified {
		t.Errorf("valid https urls should allow marking")
	}
	if org.FactoryTourURL != "https://cdn.example.com/tour.mp4" {
		t.Errorf("factory_tour_url not persisted: %q", org.FactoryTourURL)
	}
}

// ============================================================================
// 不变量 6：生产者派生正确（已认证 / 未认证显式标记）
// ============================================================================

// TestQAProducerDerivationCertifiedAndUncertified 验证 GetSourceProduct 的
// producer 段：(a) 来自已认证组织 -> certified=true 且带类型/编号；(b) 来自未认证
// 组织 -> 显式 certified=false（区别于“无组织”），且 name 仍是该组织名。
func TestQAProducerDerivationCertifiedAndUncertified(t *testing.T) {
	r, adminToken, _, _, db := setupR12CO3(t)

	// 一个真实存在但初始未认证的企业组织。
	ent := &model.Organization{Name: "某再生工厂", Type: model.OrgTypeEnterprise, Status: "ACTIVE"}
	if err := db.Create(ent).Error; err != nil {
		t.Fatalf("seed ent: %v", err)
	}
	code := seedTraceChain(t, db, ent.ID)

	// (b) 未认证组织作为 producer：显式 certified=false。
	data := getSource(t, r, code)
	producer := data["producer"].(map[string]interface{})
	if producer["certified"] != false {
		t.Errorf("uncertified org producer: want certified=false, got %v", producer["certified"])
	}
	if producer["name"] != "某再生工厂" {
		t.Errorf("uncertified org producer name: want 某再生工厂, got %v", producer["name"])
	}
	if v, ok := producer["cert_type"]; ok && v != "" {
		t.Errorf("uncertified org producer cert_type should be empty, got %v", v)
	}

	// (a) 标记认证后，producer 派生为已认证。
	markOrgCert(t, r, adminToken, ent.ID, map[string]interface{}{
		"certified": true, "cert_type": "GRS", "cert_no": "GRS-QA-DERIVE",
	})
	data = getSource(t, r, code)
	producer = data["producer"].(map[string]interface{})
	if producer["certified"] != true {
		t.Errorf("certified org producer: want certified=true, got %v", producer["certified"])
	}
	if producer["cert_type"] != "GRS" {
		t.Errorf("certified org producer cert_type: want GRS, got %v", producer["cert_type"])
	}
	if producer["cert_no"] != "GRS-QA-DERIVE" {
		t.Errorf("certified org producer cert_no: want GRS-QA-DERIVE, got %v", producer["cert_no"])
	}
	if len(producer["payload_hash"].(string)) != 64 {
		t.Errorf("certified org producer payload_hash: want 64 hex, got %v", producer["payload_hash"])
	}
}

// ============================================================================
// 不变量 7：过期灰显逻辑（IsExpired + ProducerView.is_expired）
// ============================================================================

// TestQAExpiredGreyState 验证 (a) 模型 IsExpired() 在“已认证且过期日<今日”时返回
// true，其余情况 false；(b) 通过溯源端点返回的 ProducerView 暴露 is_expired 供 C 端
// 灰显（前端 Trace.vue 依据 producer.is_expired 渲染灰态，而非开放 verify API）。
//
// 注：开放只读 API VerifyOrgCert 返回的 OrgCertVerifyResp 当前【不含】is_expired
// 字段（仅含 name/certified/cert_type/cert_no/payload_hash/verify_url/audit_summary）。
// C 端灰显依赖溯源端点 ProducerView.is_expired，本测试据此判定；开放 API 缺该字段
// 列为“已知差异/建议增强”，不阻塞合并（见交付报告）。
func TestQAExpiredGreyState(t *testing.T) {
	// (a) 模型级 IsExpired。
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	future := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)

	certPast := &model.Organization{Certified: true, CertExpiresAt: &past}
	if !certPast.IsExpired() {
		t.Errorf("certified + past expiry should be expired")
	}
	certFuture := &model.Organization{Certified: true, CertExpiresAt: &future}
	if certFuture.IsExpired() {
		t.Errorf("certified + future expiry should NOT be expired")
	}
	uncertPast := &model.Organization{Certified: false, CertExpiresAt: &past}
	if uncertPast.IsExpired() {
		t.Errorf("not certified should never be expired")
	}
	noExpiry := &model.Organization{Certified: true}
	if noExpiry.IsExpired() {
		t.Errorf("certified without expiry should NOT be expired")
	}
}

// TestQAExpiredGreyStateEOF 是过期灰显的端到端检验：通过溯源端点返回的
// ProducerView 暴露 is_expired 供 C 端灰显（前端 Trace.vue 依据 producer.is_expired
// 渲染灰态，而非开放 verify API）。
//
// 注：开放只读 API VerifyOrgCert 返回的 OrgCertVerifyResp 当前【不含】is_expired
// 字段（仅含 name/certified/cert_type/cert_no/payload_hash/verify_url/audit_summary）。
// C 端灰显依赖溯源端点 ProducerView.is_expired，本测试据此判定；开放 API 缺该字段
// 列为“已知差异/建议增强”，不阻塞合并（见交付报告）。
func TestQAExpiredGreyStateEOF(t *testing.T) {
	r, adminToken, _, orgID, db := setupR12CO3(t)

	// 过期
	expiredAt := time.Now().AddDate(0, 0, -10)
	markOrgCert(t, r, adminToken, orgID, map[string]interface{}{
		"certified":       true,
		"cert_type":       "RCS",
		"cert_no":         "RCS-QA-EXP",
		"cert_expires_at": expiredAt.Format(time.RFC3339),
	})
	code := seedTraceChain(t, db, orgID)
	data := getSource(t, r, code)
	producer := data["producer"].(map[string]interface{})
	if producer["certified"] != true {
		t.Errorf("expired org still certified (badge shown), got %v", producer["certified"])
	}
	if producer["is_expired"] != true {
		t.Errorf("expired org producer.is_expired want true, got %v", producer["is_expired"])
	}
	if producer["cert_expires_at"] == nil || producer["cert_expires_at"] == "" {
		t.Errorf("expired org should expose cert_expires_at for display")
	}

	// 刷新为未来有效期 -> is_expired=false。
	future := time.Now().AddDate(1, 0, 0)
	markOrgCert(t, r, adminToken, orgID, map[string]interface{}{
		"cert_expires_at": future.Format(time.RFC3339),
	})
	data = getSource(t, r, code)
	producer = data["producer"].(map[string]interface{})
	if producer["is_expired"] != false {
		t.Errorf("future expiry producer.is_expired want false, got %v", producer["is_expired"])
	}

	// 文档化：开放 verify API（OrgCertVerifyResp）不含 is_expired。
	path := fmt.Sprintf("/api/v1/open/org-cert/%d", orgID)
	w := openGetQA(t, r, path)
	openData := decodeOpenQA(t, w)
	if _, ok := openData["is_expired"]; ok {
		t.Logf("NOTE: open verify resp DOES expose is_expired (good)")
	} else {
		t.Logf("KNOWN GAP: open verify resp does NOT expose is_expired; C-end grey relies on trace ProducerView.is_expired")
	}
}

package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/jwt"
	"github.com/stretchr/testify/require"
)

// ===== 对抗性补充用例（严过关 / QA）=====
// 复用既有 open_handler_test.go 的 helpers：setupOpen / doOpenGet / decodeCode /
// openAPIKey / issueUserCert。本文件只新增对抗用例，不删除/修改既有用例。

// doOpenGetWithHeader issues a GET with an explicit header value (even empty).
func doOpenGetWithHeader(t *testing.T, r *gin.Engine, path, key, val string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set(key, val)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// issueTeamCert issues a TEAM certificate via the JWT-protected C-end endpoint
// (caller must be the team captain) and returns its cert_no.
func issueTeamCert(t *testing.T, r *gin.Engine, captainUserID, teamID uint64) string {
	t.Helper()
	token, err := jwt.GenerateAccessToken(captainUserID, "user")
	require.NoError(t, err)
	body := `{"subject_type":"TEAM","subject_id":` + strconvUI(teamID) + `}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/certificates/issue",
		strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	var b struct {
		Data struct {
			CertNo string `json:"cert_no"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&b))
	require.NotEmpty(t, b.Data.CertNo)
	return b.Data.CertNo
}

func strconvUI(v uint64) string {
	return strconv.FormatUint(v, 10)
}

// ===== 1. APIKey 鉴权域（增补空串/大小写/空格/跨端点同源）=====

func TestOpenApiKeyEmptyStringHeader(t *testing.T) {
	r, _ := setupOpen(t)
	// Header present but empty string -> 401 / 2008.
	w := doOpenGetWithHeader(t, r, "/api/v1/open/leaderboard/team", "X-Api-Key", "")
	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Equal(t, errcode.APIKeyInvalid, decodeCode(t, w))
}

func TestOpenApiKeyCaseSensitiveWrong(t *testing.T) {
	r, _ := setupOpen(t)
	// Wrong case of the valid key -> 401 / 2008 (no case-insensitive match).
	w := doOpenGetWithHeader(t, r, "/api/v1/open/leaderboard/team", "X-Api-Key", strings.ToUpper(openAPIKey))
	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Equal(t, errcode.APIKeyInvalid, decodeCode(t, w))
}

func TestOpenApiKeyWhitespaceRejected(t *testing.T) {
	r, _ := setupOpen(t)
	// Leading/trailing whitespace -> treated as a different key -> 401 / 2008.
	w := doOpenGetWithHeader(t, r, "/api/v1/open/leaderboard/team", "X-Api-Key", " "+openAPIKey+" ")
	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Equal(t, errcode.APIKeyInvalid, decodeCode(t, w))
}

func TestOpenApiKeyCrossEndpointSameKey(t *testing.T) {
	r, _ := setupOpen(t)
	// The SAME api key must unlock both the legacy /carbon/public and the new
	// /open/* surface (single key system, reused middleware.APIKeyAuth).
	wCarbon := doOpenGet(t, r, "/api/v1/carbon/public?user_id=1", openAPIKey)
	require.Equal(t, http.StatusOK, wCarbon.Code, "legacy /carbon/public must accept the open api key")

	wOpen := doOpenGet(t, r, "/api/v1/open/leaderboard/team", openAPIKey)
	require.Equal(t, http.StatusOK, wOpen.Code, "new /open surface must accept the same key")
}

// ===== 2. 限流（429）：跨组共享 + body code + Retry-After + 顺序突发 =====

// Exhausting the quota on /open must also reject the legacy /carbon/public,
// proving /open and /carbon share one carbonLimiter instance.
func TestOpenRateLimitSharedOpenToCarbon(t *testing.T) {
	r, _ := setupOpen(t)
	for i := 0; i < 5; i++ {
		require.Equal(t, http.StatusOK, doOpenGet(t, r, "/api/v1/open/carbon/1", openAPIKey).Code)
	}
	// 6th request on the OTHER group should now be rate-limited (shared bucket).
	w := doOpenGet(t, r, "/api/v1/carbon/public?user_id=1", openAPIKey)
	require.Equal(t, http.StatusTooManyRequests, w.Code)
	require.Equal(t, 429, decodeCode(t, w))
}

// Symmetric: exhausting on /carbon must reject /open.
func TestOpenRateLimitSharedCarbonToOpen(t *testing.T) {
	r, _ := setupOpen(t)
	for i := 0; i < 5; i++ {
		require.Equal(t, http.StatusOK, doOpenGet(t, r, "/api/v1/carbon/public?user_id=1", openAPIKey).Code)
	}
	w := doOpenGet(t, r, "/api/v1/open/leaderboard/team", openAPIKey)
	require.Equal(t, http.StatusTooManyRequests, w.Code)
	require.Equal(t, 429, decodeCode(t, w))
}

// The rejection must carry both HTTP 429 and envelope code 429.
func TestOpenRateLimitBodyCode(t *testing.T) {
	r, _ := setupOpen(t)
	codes := make([]int, 0, 6)
	for i := 0; i < 6; i++ {
		codes = append(codes, doOpenGet(t, r, "/api/v1/open/carbon/1", openAPIKey).Code)
	}
	for i := 0; i < 5; i++ {
		require.Equal(t, http.StatusOK, codes[i])
	}
	require.Equal(t, http.StatusTooManyRequests, codes[5])
	// The 6th response body envelope code must be 429 (not just HTTP status).
	w := doOpenGet(t, r, "/api/v1/open/carbon/1", openAPIKey)
	require.Equal(t, 429, decodeCode(t, w))
}

// Retry-After header must be present on a rejected request.
func TestOpenRateLimitRetryAfterHeader(t *testing.T) {
	r, _ := setupOpen(t)
	for i := 0; i < 5; i++ {
		doOpenGet(t, r, "/api/v1/open/carbon/1", openAPIKey)
	}
	w := doOpenGet(t, r, "/api/v1/open/carbon/1", openAPIKey)
	require.Equal(t, http.StatusTooManyRequests, w.Code)
	retryAfter := w.Header().Get("Retry-After")
	require.NotEmpty(t, retryAfter, "Retry-After header must be set on 429")
	n, err := strconv.Atoi(retryAfter)
	require.NoError(t, err)
	require.GreaterOrEqual(t, n, 1)
}

// Rapid sequential burst >10 with one key: first 5 pass (burst), rest 429.
func TestOpenRateLimitSequentialBurst(t *testing.T) {
	r, _ := setupOpen(t)
	const n = 12
	codes := make([]int, 0, n)
	for i := 0; i < n; i++ {
		codes = append(codes, doOpenGet(t, r, "/api/v1/open/carbon/1", openAPIKey).Code)
	}
	for i := 0; i < 5; i++ {
		require.Equal(t, http.StatusOK, codes[i], "burst allows the first 5")
	}
	for i := 5; i < n; i++ {
		require.Equal(t, http.StatusTooManyRequests, codes[i], "requests beyond burst are throttled")
	}
}

// ===== 3. E3 防篡改核心（增补 TEAM 证书 + 篡改 carbon_kg 字段）=====

// A TEAM certificate must verify with subject_type=TEAM and subject_name
// returned (team names are non-sensitive), unlike USER (redacted).
func TestOpenVerifyCertTeamSubjectName(t *testing.T) {
	r, db := setupOpen(t)
	var tm model.Team
	require.NoError(t, db.Where("invite_code = ?", "OPNTM").First(&tm).Error)
	certNo := issueTeamCert(t, r, 2, tm.ID) // user 2 is the captain

	w := doOpenGet(t, r, "/api/v1/open/cert/verify/"+certNo, openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Code int `json:"code"`
		Data struct {
			SubjectType string  `json:"subject_type"`
			SubjectName string  `json:"subject_name"`
			CarbonKg    float64 `json:"carbon_kg"`
			Verified    bool    `json:"verified"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.Equal(t, 0, body.Code)
	require.Equal(t, model.CertSubjectTeam, body.Data.SubjectType)
	require.True(t, body.Data.Verified)
	require.Equal(t, "OpenTeam", body.Data.SubjectName, "TEAM subject_name must be returned (non-PII)")
	require.Equal(t, 50.0, body.Data.CarbonKg, "team carbon = 30 (u2) + 20 (u3)")
}

// Tampering the carbon_kg (not just the hash) must break verification, proving
// the payload hash binds the whole canonical payload — not only the hash column.
func TestOpenVerifyCertTamperedCarbonKg(t *testing.T) {
	r, db := setupOpen(t)
	certNo := issueUserCert(t, r, 1)

	// Simulate a data-layer tamper: change the stored carbon_kg.
	require.NoError(t, db.Model(&model.CertRecord{}).
		Where("cert_no = ?", certNo).
		Update("carbon_kg", 999.9).Error)

	w := doOpenGet(t, r, "/api/v1/open/cert/verify/"+certNo, openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Data struct {
			CarbonKg float64 `json:"carbon_kg"`
			Verified bool    `json:"verified"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.Equal(t, 999.9, body.Data.CarbonKg, "tampered value is reflected")
	require.False(t, body.Data.Verified, "altered carbon_kg must fail verification (no false positive)")
}

// The stored payload_hash must be stable (deterministic recompute) across
// repeated verify calls — a clean cert never flips to false.
func TestOpenVerifyCertHashStable(t *testing.T) {
	r, _ := setupOpen(t)
	certNo := issueUserCert(t, r, 1)

	var first, second struct {
		Data struct {
			PayloadHash string `json:"payload_hash"`
			Verified    bool   `json:"verified"`
		} `json:"data"`
	}
	w1 := doOpenGet(t, r, "/api/v1/open/cert/verify/"+certNo, openAPIKey)
	require.NoError(t, json.NewDecoder(w1.Body).Decode(&first))
	w2 := doOpenGet(t, r, "/api/v1/open/cert/verify/"+certNo, openAPIKey)
	require.NoError(t, json.NewDecoder(w2.Body).Decode(&second))

	require.Equal(t, first.Data.PayloadHash, second.Data.PayloadHash, "hash must be stable")
	require.True(t, first.Data.Verified)
	require.True(t, second.Data.Verified)
}

// ===== 4. E2 隐私/契约（增补 PII 全字段扫描 + points 独立断言 + team 维度聚合）=====

// The open carbon view must never leak PII (open_id / phone / issued_by …).
func TestOpenUserCarbonNoPII(t *testing.T) {
	r, _ := setupOpen(t)
	w := doOpenGet(t, r, "/api/v1/open/carbon/1", openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)

	raw := strings.ToLower(w.Body.String())
	for _, forbidden := range []string{"open_id", "openid", "phone", "issued_by", "issuedby"} {
		require.NotContains(t, raw, forbidden, "open carbon view must not expose PII field %q", forbidden)
	}
}

// points must come straight from User.PointsBalance, verified independently by
// mutating the User row and re-reading (not trusting the service's self-report).
func TestOpenUserCarbonPointsIndependent(t *testing.T) {
	r, db := setupOpen(t)
	// Independent assertion baseline.
	w := doOpenGet(t, r, "/api/v1/open/carbon/1", openAPIKey)
	var before struct {
		Data struct {
			Points int `json:"points"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&before))
	require.Equal(t, 3200, before.Data.Points)

	// Mutate the underlying User.PointsBalance directly (DB-layer change).
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", 1).Update("points_balance", 777).Error)

	w2 := doOpenGet(t, r, "/api/v1/open/carbon/1", openAPIKey)
	var after struct {
		Data struct {
			Points int `json:"points"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w2.Body).Decode(&after))
	require.Equal(t, 777, after.Data.Points, "points must reflect User.PointsBalance after a direct DB change")
}

// team dimension (?team_id=) total_carbon_reduction_kg must equal the same
// teamRepo.AggregateForTeams口径 used by the leaderboard (cross-validated), and
// points must be 0 for the team dimension.
func TestOpenUserCarbonTeamDimensionAggregation(t *testing.T) {
	r, db := setupOpen(t)
	var tm model.Team
	require.NoError(t, db.Where("invite_code = ?", "OPNTM").First(&tm).Error)

	w := doOpenGet(t, r, "/api/v1/open/carbon/1?team_id="+strconvUI(tm.ID), openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Data struct {
			TotalCarbonReductionKg float64 `json:"total_carbon_reduction_kg"`
			Points                 int     `json:"points"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.Equal(t, 50.0, body.Data.TotalCarbonReductionKg, "team aggregation must match leaderboard口径 (30+20)")
	require.Equal(t, 0, body.Data.Points, "team dimension points are 0")
}

// ===== 5. E1 输入回落（增补 scope/metric 非法值 + limit<=0 + 大 limit 有界）=====

func TestOpenLeaderboardScopeMetricFallback(t *testing.T) {
	r, _ := setupOpen(t)
	// Bogus / empty scope and metric must fall back to safe defaults (all/carbon)
	// and still return a 200 with the seeded team present.
	for _, q := range []string{"?scope=bogus", "?scope=", "?metric=bogus", "?metric="} {
		w := doOpenGet(t, r, "/api/v1/open/leaderboard/team"+q, openAPIKey)
		require.Equal(t, http.StatusOK, w.Code, "query %q must fall back, not error", q)
		var body struct {
			Data []struct {
				TeamName string `json:"team_name"`
			} `json:"data"`
		}
		require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
		require.NotEmpty(t, body.Data, "seeded team should appear under default scope/all")
		require.Equal(t, "OpenTeam", body.Data[0].TeamName)
	}
}

func TestOpenLeaderboardLimitNegativeFallback(t *testing.T) {
	r, _ := setupOpen(t)
	for _, q := range []string{"?limit=0", "?limit=-5"} {
		w := doOpenGet(t, r, "/api/v1/open/leaderboard/team"+q, openAPIKey)
		require.Equal(t, http.StatusOK, w.Code, "limit %q must fall back to default, not error", q)
		var body struct {
			Data []struct {
				TeamName string `json:"team_name"`
			} `json:"data"`
		}
		require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
		require.NotEmpty(t, body.Data)
	}
}

// A very large limit must be handled gracefully and bounded (no unbounded query).
// NOTE: the hard >100 -> 50 clamp is NOT implemented; GetTeamLeaderboard caps at
// len(all) and TeamAggRows caps the DB read at 1000, so behavior is safe.
// This is documented as a low-severity recommendation, not a gate-failing bug
// (PRD marks 100 as 建议/suggested; reference doc only mandates <=0 -> 50).
func TestOpenLeaderboardLimitLargeBounded(t *testing.T) {
	r, db := setupOpen(t)
	// Seed a few extra teams so the dataset is bigger than 1 but < 1000.
	for i := 0; i < 3; i++ {
		tm := &model.Team{Name: "Extra" + strconvUI(uint64(i)), Type: "FREE", Status: "ACTIVE", InviteCode: "EXT" + strconvUI(uint64(i))}
		require.NoError(t, db.Create(tm).Error)
	}
	// total teams = 1 seeded (OpenTeam) + 3 extra = 4.
	w := doOpenGet(t, r, "/api/v1/open/leaderboard/team?limit=9999", openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Data []struct {
			TeamID uint64 `json:"team_id"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.LessOrEqual(t, len(body.Data), 4, "limit must be bounded by the dataset, not unbounded")
	require.Greater(t, len(body.Data), 0)
}

// Each leaderboard entry must carry the full, intact field set.
func TestOpenLeaderboardEntryFieldsComplete(t *testing.T) {
	r, _ := setupOpen(t)
	w := doOpenGet(t, r, "/api/v1/open/leaderboard/team", openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)

	var raw struct {
		Data []map[string]json.RawMessage `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&raw))
	require.NotEmpty(t, raw.Data)

	required := []string{
		"rank", "team_id", "team_name", "avatar_url", "tier",
		"total_carbon_reduction_kg", "total_points", "member_count", "delta_vs_prev",
	}
	for i, entry := range raw.Data {
		for _, k := range required {
			_, ok := entry[k]
			require.True(t, ok, "entry %d missing field %q", i, k)
		}
		// rank is 1-based and sequential.
		var rank int
		require.NoError(t, json.Unmarshal(entry["rank"], &rank))
		require.Equal(t, i+1, rank)
		var tier string
		require.NoError(t, json.Unmarshal(entry["tier"], &tier))
		require.NotEmpty(t, tier)
	}
}

// ===== 6. T2 别名契约（逐字段等同，含扩展字段）=====

// /open/carbon?user_id=  and  /carbon/public?user_id=  must return identical
// derived fields (single source of truth: certSvc.GetPublicView). last_updated
// is per-request server time and may differ by sub-second, so it is excluded.
func TestOpenCarbonAliasFieldParity(t *testing.T) {
	r, _ := setupOpen(t)

	type view struct {
		TotalCarbonReductionKg float64  `json:"total_carbon_reduction_kg"`
		TotalRecycledKg        float64  `json:"total_recycled_kg"`
		CyclesCompleted        int      `json:"cycles_completed"`
		CertNo                 string   `json:"cert_no"`
		Level                  string   `json:"level"`
		BadgeLevel             string   `json:"badge_level"`
		LevelProgress          int      `json:"level_progress"`
		LastActivityAt         *string  `json:"last_activity_at"`
		Points                 int      `json:"points"`
	}

	var openView, legacyView view
	wOpen := doOpenGet(t, r, "/api/v1/open/carbon?user_id=1", openAPIKey)
	require.Equal(t, http.StatusOK, wOpen.Code)
	require.NoError(t, json.NewDecoder(wOpen.Body).Decode(&struct {
		Data *view `json:"data"`
	}{Data: &openView}))

	wLegacy := doOpenGet(t, r, "/api/v1/carbon/public?user_id=1", openAPIKey)
	require.Equal(t, http.StatusOK, wLegacy.Code)
	require.NoError(t, json.NewDecoder(wLegacy.Body).Decode(&struct {
		Data *view `json:"data"`
	}{Data: &legacyView}))

	require.Equal(t, openView, legacyView, "open and legacy carbon views must be field-identical (single source)")
}

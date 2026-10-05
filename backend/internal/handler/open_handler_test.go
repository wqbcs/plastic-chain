package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/jwt"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

// openAPIKey is the seeded carbon-wellbeing api key (SysConfig carbon.wellbeing.api_key).
const openAPIKey = "open-secret-key"

// setupOpen builds the real gin engine (via app.BuildApp) against an in-memory
// sqlite DB, seeds OPEN API fixtures, and returns the engine plus the DB handle
// (the DB handle lets tests mutate rows, e.g. to simulate tampering).
func setupOpen(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	os.Setenv("JWT_SECRET", "test-secret")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}

	// Migrate every table BuildApp (or the handlers under test) may touch.
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.ExchangeItem{},
		&model.ExchangeOrder{},
		&model.RecoveryPoint{},
		&model.SysConfig{},
		&model.RecyclingOrder{},
		&model.PointsTransaction{},
		&model.Challenge{},
		&model.Team{},
		&model.TeamMember{},
		&model.CarbonAccount{},
		&model.Organization{},
		&model.ContestTemplate{},
		&model.ContestTemplateOrg{},
		&model.Product{},
		&model.Notification{},
		&model.ProductionBatch{},
		&model.CertRecord{},
		&model.SourceRecord{},
	))

	// Users: user 1 has points + a carbon account; user 2 (captain) / 3 (member).
	require.NoError(t, db.Create(&model.User{OpenID: "o1", InviteCode: "O1INV", Nickname: "U1", PointsBalance: 3200}).Error)
	require.NoError(t, db.Create(&model.User{OpenID: "o2", InviteCode: "O2INV", Nickname: "U2"}).Error)
	require.NoError(t, db.Create(&model.User{OpenID: "o3", InviteCode: "O3INV", Nickname: "U3"}).Error)

	require.NoError(t, db.Create(&model.CarbonAccount{
		UserID: 1, TotalCarbonReductionKg: 86.4, TotalRecycledKg: 120,
		CyclesCompleted: 24, BadgeLevel: "SILVER", LevelProgress: 60,
	}).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: 2, TotalCarbonReductionKg: 30}).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: 3, TotalCarbonReductionKg: 20}).Error)

	// The single carbon-wellbeing api key.
	require.NoError(t, db.Create(&model.SysConfig{
		ConfigKey: "carbon.wellbeing.api_key", ConfigValue: openAPIKey,
	}).Error)

	// Team (user 2 captain, user 3 member) -> 50kg carbon aggregation.
	team := &model.Team{Name: "OpenTeam", Type: "CLASS", Status: "ACTIVE", InviteCode: "OPNTM", CaptainUserID: 2}
	require.NoError(t, db.Create(team).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: 2, Role: "captain"}).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: 3, Role: "member"}).Error)

	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	return app.BuildApp(db), db
}

// doOpenGet issues a GET to an /open/* endpoint with an optional X-Api-Key header.
func doOpenGet(t *testing.T, r *gin.Engine, path, apiKey string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if apiKey != "" {
		req.Header.Set("X-Api-Key", apiKey)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decodeCode(t *testing.T, w *httptest.ResponseRecorder) int {
	t.Helper()
	var b struct {
		Code int `json:"code"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&b))
	return b.Code
}

// issueUserCert issues a USER certificate for userID via the JWT-protected C-end
// endpoint and returns its cert_no (used by the E3 verify tests).
func issueUserCert(t *testing.T, r *gin.Engine, userID uint64) string {
	t.Helper()
	token, err := jwt.GenerateAccessToken(userID, "user")
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/certificates/issue",
		bytes.NewBufferString(`{"subject_type":"USER"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	var body struct {
		Data struct {
			CertNo string `json:"cert_no"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.NotEmpty(t, body.Data.CertNo)
	return body.Data.CertNo
}

// ===== API Key 对抗 =====

func TestOpenApiKeyAuth(t *testing.T) {
	r, _ := setupOpen(t)
	path := "/api/v1/open/leaderboard/team"

	// Missing key -> 401 / 2008.
	w := doOpenGet(t, r, path, "")
	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Equal(t, errcode.APIKeyInvalid, decodeCode(t, w))

	// Wrong key -> 401 / 2008.
	w = doOpenGet(t, r, path, "wrong-key")
	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Equal(t, errcode.APIKeyInvalid, decodeCode(t, w))

	// Valid key -> 200.
	w = doOpenGet(t, r, path, openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)
}

// ===== 限流 =====

func TestOpenRateLimit(t *testing.T) {
	r, _ := setupOpen(t)
	// The shared carbonLimiter allows a burst of 5; the 6th request with the
	// same key (open-secret-key) must be rejected with 429.
	path := "/api/v1/open/carbon/1"
	codes := make([]int, 0, 7)
	for i := 0; i < 6; i++ {
		codes = append(codes, doOpenGet(t, r, path, openAPIKey).Code)
	}
	for i := 0; i < 5; i++ {
		require.Equal(t, http.StatusOK, codes[i], "first 5 requests should pass (burst)")
	}
	require.Equal(t, http.StatusTooManyRequests, codes[5], "6th request should be rate-limited")
}

// ===== E1 团队榜 =====

func TestOpenTeamLeaderboard(t *testing.T) {
	r, _ := setupOpen(t)

	// Default params (no query) -> 200.
	w := doOpenGet(t, r, "/api/v1/open/leaderboard/team", openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)

	// Explicit scope/metric/limit.
	w = doOpenGet(t, r, "/api/v1/open/leaderboard/team?scope=all&metric=carbon&limit=10", openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Code int `json:"code"`
		Data []struct {
			Rank                   int     `json:"rank"`
			TeamID                 uint64  `json:"team_id"`
			TeamName               string  `json:"team_name"`
			Tier                   string  `json:"tier"`
			TotalCarbonReductionKg float64 `json:"total_carbon_reduction_kg"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.Equal(t, 0, body.Code)
	require.NotEmpty(t, body.Data, "seeded team should appear in the leaderboard")
	require.Equal(t, "OpenTeam", body.Data[0].TeamName)
	require.Equal(t, 50.0, body.Data[0].TotalCarbonReductionKg, "team carbon = 30 (u2) + 20 (u3)")
}

// ===== E2 用户碳视图 =====

func TestOpenUserCarbon(t *testing.T) {
	r, _ := setupOpen(t)
	w := doOpenGet(t, r, "/api/v1/open/carbon/1", openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Code int `json:"code"`
		Data struct {
			TotalCarbonReductionKg float64 `json:"total_carbon_reduction_kg"`
			TotalRecycledKg        float64 `json:"total_recycled_kg"`
			CyclesCompleted        int     `json:"cycles_completed"`
			CertNo                 string  `json:"cert_no"`
			Level                  string  `json:"level"`
			BadgeLevel             string  `json:"badge_level"`
			LevelProgress          int     `json:"level_progress"`
			LastActivityAt         *string `json:"last_activity_at"`
			Points                 int     `json:"points"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.Equal(t, 0, body.Code)
	require.Equal(t, 86.4, body.Data.TotalCarbonReductionKg)
	require.Equal(t, 120.0, body.Data.TotalRecycledKg)
	require.Equal(t, 24, body.Data.CyclesCompleted)
	require.Equal(t, "SILVER", body.Data.BadgeLevel)
	require.Equal(t, "SILVER", body.Data.Level, "Level is legacy alias of BadgeLevel")
	require.Equal(t, 60, body.Data.LevelProgress)
	require.Equal(t, 3200, body.Data.Points, "points = User.PointsBalance")
}

// TestOpenUserCarbonNotFound verifies a non-existent user returns a zero-value
// view (200, never 404) per the open API contract.
func TestOpenUserCarbonNotFound(t *testing.T) {
	r, _ := setupOpen(t)
	w := doOpenGet(t, r, "/api/v1/open/carbon/9999", openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Data struct {
			TotalCarbonReductionKg float64 `json:"total_carbon_reduction_kg"`
			Points                 int     `json:"points"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.Equal(t, 0.0, body.Data.TotalCarbonReductionKg)
	require.Equal(t, 0, body.Data.Points)
}

// ===== T2 兼容别名 =====

func TestOpenCarbonAlias(t *testing.T) {
	r, _ := setupOpen(t)
	w := doOpenGet(t, r, "/api/v1/open/carbon?user_id=1", openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Code int `json:"code"`
		Data struct {
			TotalCarbonReductionKg float64 `json:"total_carbon_reduction_kg"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.Equal(t, 0, body.Code)
	require.Equal(t, 86.4, body.Data.TotalCarbonReductionKg)
}

// ===== E3 证书验证 =====

func TestOpenVerifyCertTrue(t *testing.T) {
	r, _ := setupOpen(t)
	certNo := issueUserCert(t, r, 1)

	w := doOpenGet(t, r, "/api/v1/open/cert/verify/"+certNo, openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Code int `json:"code"`
		Data struct {
			SubjectType string  `json:"subject_type"`
			SubjectName string  `json:"subject_name"`
			CarbonKg    float64 `json:"carbon_kg"`
			IssuedAt    string  `json:"issued_at"`
			VerifyURL   string  `json:"verify_url"`
			PayloadHash string  `json:"payload_hash"`
			Verified    bool    `json:"verified"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.Equal(t, 0, body.Code)
	require.Equal(t, model.CertSubjectUser, body.Data.SubjectType)
	require.True(t, body.Data.Verified, "stored hash must recompute to verified")
	require.Equal(t, 86.4, body.Data.CarbonKg)
	require.NotEmpty(t, body.Data.IssuedAt)
	require.Equal(t, "/api/v1/open/cert/verify/"+certNo, body.Data.VerifyURL)
	require.Len(t, body.Data.PayloadHash, 64)
	require.Empty(t, body.Data.SubjectName, "USER subject_name must be redacted (no PII)")
}

func TestOpenVerifyCertTampered(t *testing.T) {
	r, db := setupOpen(t)
	certNo := issueUserCert(t, r, 1)

	// Simulate tampering: overwrite the stored payload hash.
	require.NoError(t, db.Model(&model.CertRecord{}).
		Where("cert_no = ?", certNo).
		Update("payload_hash", "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef").Error)

	w := doOpenGet(t, r, "/api/v1/open/cert/verify/"+certNo, openAPIKey)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Data struct {
			Verified    bool   `json:"verified"`
			PayloadHash string `json:"payload_hash"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.False(t, body.Data.Verified, "altered hash must fail verification")
	require.Equal(t, "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef", body.Data.PayloadHash)
}

func TestOpenVerifyCertNotFound(t *testing.T) {
	r, _ := setupOpen(t)
	w := doOpenGet(t, r, "/api/v1/open/cert/verify/CERT-20990101-000000", openAPIKey)
	require.Equal(t, http.StatusNotFound, w.Code)
	require.Equal(t, errcode.CertNotFound, decodeCode(t, w))
}

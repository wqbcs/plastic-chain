// Package contract holds httptest-based contract tests for the admin list
// endpoints. They drive the real gin engine built by app.BuildApp against an
// in-memory sqlite database, exercising the full middleware + handler + repo
// stack without any production code changes.
package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/jwt"
	"gorm.io/gorm"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

// setup builds the gin engine against a fresh in-memory sqlite DB, seeds it,
// and returns the engine plus a valid admin Bearer token.
//
// JWT_SECRET is set to "test-secret" so that config.Load() succeeds (env vars
// are non-empty) AND the engine's signing secret equals the one we mint tokens
// with below — i.e. the effective secret is "test-secret" as required by the
// contract. (The app.go fallback to "test-secret" only triggers when the env
// vars are EMPTY; here we satisfy the env requirement while keeping the secret
// identical to the one used for token generation.)
func setup(t *testing.T) (*gin.Engine, string) {
	t.Helper()

	os.Setenv("JWT_SECRET", "test-secret")
	os.Setenv("DB_USER", "x")
	os.Setenv("DB_PASSWORD", "x")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	// Keep the in-memory DB on a single connection so AutoMigrate and the
	// handler queries share the same database (sqlite :memory: is per-connection).
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}

	if err := db.AutoMigrate(
		&model.User{},
		&model.ExchangeItem{},
		&model.ExchangeOrder{},
		&model.RecoveryPoint{},
		&model.SysConfig{},
		// R10: GetDashboard now delegates to DashboardService.BuildSnapshot(),
		// which aggregates recycling_orders + points_transactions. The Challenge
		// table is queried by BuildApp.SeedIfEmpty(); migrating it silences the
		// harmless "no such table: challenges" log on every startup.
		&model.RecyclingOrder{},
		&model.PointsTransaction{},
		&model.Challenge{},
		&model.Team{}, &model.TeamMember{},
		// R11: the leaderboard aggregation joins carbon_accounts (and the team
		// seeding inserts carbon accounts), so the table must exist.
		&model.CarbonAccount{},
		// R12 第二波：联赛 / 游戏化 / 回收点地图 / 赛事 / 组织。
		&model.Organization{},
		&model.ContestTemplate{},
		&model.ContestTemplateOrg{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	seedData(t, db)

	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	adminToken, err := jwt.GenerateAccessToken(1, "admin")
	if err != nil {
		t.Fatalf("generate admin token: %v", err)
	}

	return app.BuildApp(db), adminToken
}

func seedData(t *testing.T, db *gorm.DB) {
	t.Helper()

	// InviteCode carries a uniqueIndex; assign distinct values to avoid a
	// uniqueness violation when inserting via gorm directly.
	users := []model.User{
		{OpenID: "openid_alice", InviteCode: "INVALICE", Nickname: "Alice", Phone: "13800000001", PointsBalance: 100, CarbonLevel: "L1", Status: "ACTIVE"},
		{OpenID: "openid_bob", InviteCode: "INVBOB", Nickname: "Bob", Phone: "13800000002", PointsBalance: 300, CarbonLevel: "L2", Status: "ACTIVE"},
		{OpenID: "openid_carol", InviteCode: "INVCAROL", Nickname: "Carol", Phone: "13900000003", PointsBalance: 200, CarbonLevel: "L1", Status: "INACTIVE"},
		{OpenID: "openid_dave", InviteCode: "INVDAVE", Nickname: "Dave", Phone: "13700000004", PointsBalance: 50, CarbonLevel: "L2", Status: "ACTIVE"},
		{OpenID: "openid_eve", InviteCode: "INVEVE", Nickname: "Eve", Phone: "13600000005", PointsBalance: 80, CarbonLevel: "L1", Status: "ACTIVE"},
		{OpenID: "openid_frank", InviteCode: "INVFRANK", Nickname: "Frank", Phone: "13500000006", PointsBalance: 60, CarbonLevel: "L2", Status: "ACTIVE"},
	}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatalf("seed user %d: %v", i, err)
		}
	}

	items := []model.ExchangeItem{
		{Name: "环保袋", Category: "袋类", RequiredPoints: 100, StockQuantity: 10, SupplyType: model.SupplyTypePartnerPickup, IsActive: true, SortOrder: 1},
		{Name: "普通杯", Category: "杯类", RequiredPoints: 50, StockQuantity: 20, SupplyType: model.SupplyTypePartnerPickup, IsActive: true, SortOrder: 2},
		{Name: "环保瓶", Category: "瓶类", RequiredPoints: 80, StockQuantity: 5, SupplyType: model.SupplyTypePartnerPickup, IsActive: true, SortOrder: 3},
		{Name: "塑料盒", Category: "盒类", RequiredPoints: 30, StockQuantity: 15, SupplyType: model.SupplyTypePartnerPickup, IsActive: true, SortOrder: 4},
	}
	for i := range items {
		if err := db.Create(&items[i]).Error; err != nil {
			t.Fatalf("seed item %d: %v", i, err)
		}
	}
	// Force 环保瓶 to be off-shelf (gorm default is true).
	if err := db.Model(&items[2]).Update("is_active", false).Error; err != nil {
		t.Fatalf("deactivate item: %v", err)
	}

	orders := []model.ExchangeOrder{
		{OrderNo: "ORD2024-001", UserID: 1, ItemID: 1, Quantity: 1, TotalPoints: 50, Status: "PENDING", PickupPointID: 1},
		{OrderNo: "ORD2024-002", UserID: 2, ItemID: 1, Quantity: 2, TotalPoints: 150, Status: "COMPLETED", PickupPointID: 1},
		{OrderNo: "ORD2023-003", UserID: 3, ItemID: 2, Quantity: 1, TotalPoints: 80, Status: "PENDING", PickupPointID: 2},
		{OrderNo: "ORD2023-004", UserID: 4, ItemID: 2, Quantity: 3, TotalPoints: 200, Status: "COMPLETED", PickupPointID: 2},
	}
	for i := range orders {
		if err := db.Create(&orders[i]).Error; err != nil {
			t.Fatalf("seed order %d: %v", i, err)
		}
	}

	// R11 team seeding (for team-leaderboard contract tests). Admin (user 1) is
	// intentionally NOT a member so /teams/mine returns 404 and join works.
	teams := []model.Team{
		{Name: "TeamAlpha", Type: "CLASS", Status: "ACTIVE", InviteCode: "LEAD1"},
		{Name: "TeamBeta", Type: "FREE", Status: "ACTIVE", InviteCode: "LEAD2"},
		{Name: "TeamGamma", Type: "DORM", Status: "ACTIVE", InviteCode: "LEAD3"},
		{Name: "TeamJoin", Type: "FREE", Status: "ACTIVE", InviteCode: "JOINCODE"},
	}
	for i := range teams {
		if err := db.Create(&teams[i]).Error; err != nil {
			t.Fatalf("seed team %d: %v", i, err)
		}
	}
	// One-team-per-user: each member is a distinct user with a carbon account.
	teamMembers := []struct {
		teamIdx int
		userID  uint64
		carbon  float64
		role    string
	}{
		{0, 2, 30, "captain"},
		{0, 3, 20, "member"},
		{1, 4, 40, "captain"},
		{2, 5, 10, "captain"},
		{3, 6, 5, "captain"},
	}
	for _, tm := range teamMembers {
		if err := db.Create(&model.TeamMember{TeamID: teams[tm.teamIdx].ID, UserID: tm.userID, Role: tm.role}).Error; err != nil {
			t.Fatalf("seed team member: %v", err)
		}
		if err := db.Create(&model.CarbonAccount{UserID: tm.userID, TotalCarbonReductionKg: tm.carbon}).Error; err != nil {
			t.Fatalf("seed carbon account: %v", err)
		}
	}
}

// listResp is the shared response envelope for the paginated list endpoints:
//
//	{ "code": 0, "message": "success",
//	  "data": { "items": [...], "pagination": { "page", "page_size", "total", "total_pages" } } }
type listResp struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Items      []map[string]interface{} `json:"items"`
		Pagination struct {
			Total      int64 `json:"total"`
			PageSize   int   `json:"page_size"`
			TotalPages int   `json:"total_pages"`
		} `json:"pagination"`
	} `json:"data"`
}

func doGet(t *testing.T, r *gin.Engine, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func doPost(t *testing.T, r *gin.Engine, path, token string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		t.Fatalf("encode body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func mustDecode(t *testing.T, w *httptest.ResponseRecorder, v interface{}) {
	t.Helper()
	if err := json.NewDecoder(w.Body).Decode(v); err != nil {
		t.Fatalf("decode body: %v\nbody: %s", err, w.Body.String())
	}
}

// expectedKeys reflects over a model struct and returns the set of json tags
// that must appear in the serialized list response (ignoring "-" and empty).
func expectedKeys(v interface{}) map[string]bool {
	out := map[string]bool{}
	typ := reflect.TypeOf(v)
	for i := 0; i < typ.NumField(); i++ {
		tag := typ.Field(i).Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		name := strings.Split(tag, ",")[0]
		if name == "" || name == "-" {
			continue
		}
		out[name] = true
	}
	return out
}

// assertDrift verifies that every expected json key of the model appears on the
// first returned item — a contract check that the response shape has not
// silently dropped fields.
func assertDrift(t *testing.T, items []map[string]interface{}, sample interface{}) {
	t.Helper()
	if len(items) == 0 {
		t.Fatalf("drift: no items to inspect")
	}
	for k := range expectedKeys(sample) {
		if _, ok := items[0][k]; !ok {
			t.Errorf("drift: response item missing expected json key %q", k)
		}
	}
}

// TestAdminAuth verifies the AdminAuth middleware: missing token -> 401,
// non-admin role -> 403.
func TestAdminAuth(t *testing.T) {
	r, adminToken := setup(t)
	_ = adminToken

	// No token.
	w := doGet(t, r, "/api/v1/admin/users", "")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("no token: want 401, got %d (%s)", w.Code, w.Body.String())
	}

	// Role "user" is not an admin.
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	userToken, err := jwt.GenerateAccessToken(1, "user")
	if err != nil {
		t.Fatalf("generate user token: %v", err)
	}
	w = doGet(t, r, "/api/v1/admin/users", userToken)
	if w.Code != http.StatusForbidden {
		t.Fatalf("user role: want 403, got %d (%s)", w.Code, w.Body.String())
	}
}

// TestUsersSearchSort verifies keyword fuzzy search, status filter, DESC sort
// by points_balance (with id ASC tiebreaker), and the response contract.
func TestUsersSearchSort(t *testing.T) {
	r, token := setup(t)
	path := "/api/v1/admin/users?page=1&page_size=5&keyword=138&order_by=points_balance&order_dir=desc"
	w := doGet(t, r, path, token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}

	var resp listResp
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.Pagination.Total != 2 {
		t.Fatalf("want total 2, got %d", resp.Data.Pagination.Total)
	}
	if len(resp.Data.Items) != 2 {
		t.Fatalf("want 2 items, got %d", len(resp.Data.Items))
	}

	for _, it := range resp.Data.Items {
		phone, _ := it["phone"].(string)
		if !strings.Contains(phone, "138") {
			t.Errorf("phone %q does not contain 138", phone)
		}
	}

	// Sorted by points_balance DESC.
	var prev float64
	for i, it := range resp.Data.Items {
		pb, _ := it["points_balance"].(float64)
		if i > 0 && pb > prev {
			t.Errorf("items not sorted by points_balance desc: %v after %v", pb, prev)
		}
		prev = pb
	}

	assertDrift(t, resp.Data.Items, model.User{})
}

// TestOrdersKeywordStatus verifies keyword + exact status filtering on orders.
func TestOrdersKeywordStatus(t *testing.T) {
	r, token := setup(t)
	path := "/api/v1/admin/orders?keyword=ORD2024&status=PENDING"
	w := doGet(t, r, path, token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}

	var resp listResp
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.Pagination.Total != 1 {
		t.Fatalf("want total 1, got %d", resp.Data.Pagination.Total)
	}
	if len(resp.Data.Items) != 1 {
		t.Fatalf("want 1 item, got %d", len(resp.Data.Items))
	}

	row := resp.Data.Items[0]
	status, _ := row["status"].(string)
	if status != "PENDING" {
		t.Errorf("want status PENDING, got %q", status)
	}
	orderNo, _ := row["order_no"].(string)
	if !strings.Contains(orderNo, "ORD2024") {
		t.Errorf("order_no %q does not contain ORD2024", orderNo)
	}

	assertDrift(t, resp.Data.Items, model.ExchangeOrder{})
}

// TestItemsDefaultOnShelf verifies that without is_active only on-shelf items
// are returned (Q4 ruling).
func TestItemsDefaultOnShelf(t *testing.T) {
	r, token := setup(t)
	w := doGet(t, r, "/api/v1/admin/exchange-items", token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}

	var resp listResp
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.Pagination.Total != 3 {
		t.Fatalf("want total 3 (on-shelf only), got %d", resp.Data.Pagination.Total)
	}

	assertDrift(t, resp.Data.Items, model.ExchangeItem{})
}

// TestItemsInactive verifies is_active=false returns only off-shelf items.
func TestItemsInactive(t *testing.T) {
	r, token := setup(t)
	w := doGet(t, r, "/api/v1/admin/exchange-items?is_active=false", token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}

	var resp listResp
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.Pagination.Total != 1 {
		t.Fatalf("want total 1 (inactive only), got %d", resp.Data.Pagination.Total)
	}
}

// TestItemsAll verifies is_active=all disables the on-shelf filter.
func TestItemsAll(t *testing.T) {
	r, token := setup(t)
	w := doGet(t, r, "/api/v1/admin/exchange-items?is_active=all", token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}

	var resp listResp
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.Pagination.Total != 4 {
		t.Fatalf("want total 4 (all), got %d", resp.Data.Pagination.Total)
	}
}

// TestItemsCategory verifies exact category filtering.
func TestItemsCategory(t *testing.T) {
	r, token := setup(t)
	path := "/api/v1/admin/exchange-items?category=瓶类&is_active=all"
	w := doGet(t, r, path, token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}

	var resp listResp
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.Pagination.Total != 1 {
		t.Fatalf("want total 1 (瓶类), got %d", resp.Data.Pagination.Total)
	}
}

// TestItemsKeyword verifies fuzzy keyword search on name/category.
func TestItemsKeyword(t *testing.T) {
	r, token := setup(t)
	path := "/api/v1/admin/exchange-items?keyword=瓶&is_active=all"
	w := doGet(t, r, path, token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}

	var resp listResp
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.Pagination.Total != 1 {
		t.Fatalf("want total 1 (keyword 瓶), got %d", resp.Data.Pagination.Total)
	}
}

// TestDashboardContract verifies the admin dashboard envelope shape.
func TestDashboardContract(t *testing.T) {
	r, token := setup(t)
	w := doGet(t, r, "/api/v1/admin/dashboard", token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}

	var resp struct {
		Code int                    `json:"code"`
		Data map[string]interface{} `json:"data"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if _, ok := resp.Data["pending_orders"]; !ok {
		t.Errorf("dashboard missing pending_orders key (got %v)", resp.Data)
	}
	if _, ok := resp.Data["recent_orders"]; !ok {
		t.Errorf("dashboard missing recent_orders key (got %v)", resp.Data)
	}
}

// TestTiebreakerStability proves the ", id ASC" tiebreaker keeps pagination
// stable: the union of ids across two pages equals all 4 seeded ids with no
// duplicates.
func TestTiebreakerStability(t *testing.T) {
	r, token := setup(t)

	seen := map[float64]bool{}
	for page := 1; page <= 2; page++ {
		path := fmt.Sprintf("/api/v1/admin/users?order_by=created_at&order_dir=desc&page_size=2&page=%d", page)
		w := doGet(t, r, path, token)
		if w.Code != http.StatusOK {
			t.Fatalf("page %d: want 200, got %d (%s)", page, w.Code, w.Body.String())
		}

		var resp listResp
		mustDecode(t, w, &resp)
		if resp.Code != 0 {
			t.Fatalf("page %d: want code 0, got %d", page, resp.Code)
		}
		for _, it := range resp.Data.Items {
			id, _ := it["id"].(float64)
			if seen[id] {
				t.Errorf("unstable pagination: duplicate id %v across pages", id)
			}
			seen[id] = true
		}
	}

	if len(seen) != 4 {
		t.Errorf("expected union of all 4 user ids, got %d: %v", len(seen), seen)
	}
}

// ===== R11 团队碳减排排行榜 契约测试 =====

// TestTeamLeaderboardContract verifies the C-end leaderboard envelope, the
// deterministic ordering (score DESC), and that every expected field is present.
func TestTeamLeaderboardContract(t *testing.T) {
	r, token := setup(t)
	w := doGet(t, r, "/api/v1/leaderboard/team?scope=all&metric=carbon&limit=50", token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}

	var resp struct {
		Code int `json:"code"`
		Data struct {
			Scope   string `json:"scope"`
			Metric  string `json:"metric"`
			Entries []struct {
				Rank                   int     `json:"rank"`
				TeamID                 float64 `json:"team_id"`
				TeamName               string  `json:"team_name"`
				Tier                   string  `json:"tier"`
				TotalCarbonReductionKg float64 `json:"total_carbon_reduction_kg"`
				TotalPoints            float64 `json:"total_points"`
				MemberCount            int     `json:"member_count"`
				DeltaVsPrev            float64 `json:"delta_vs_prev"`
			} `json:"entries"`
		} `json:"data"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.Scope != "all" || resp.Data.Metric != "carbon" {
		t.Fatalf("scope/metric mismatch: %s/%s", resp.Data.Scope, resp.Data.Metric)
	}
	if len(resp.Data.Entries) < 3 {
		t.Fatalf("want >= 3 teams in leaderboard, got %d", len(resp.Data.Entries))
	}
	// Deterministic order: score DESC.
	var prev float64
	for i, e := range resp.Data.Entries {
		if i > 0 && e.TotalCarbonReductionKg > prev {
			t.Errorf("entries not sorted by carbon DESC: %v after %v", e.TotalCarbonReductionKg, prev)
		}
		prev = e.TotalCarbonReductionKg
		// Carbon metric -> total_carbon_reduction_kg filled, total_points 0.
		if e.TotalCarbonReductionKg <= 0 {
			t.Errorf("team %v has non-positive carbon score", e.TeamID)
		}
		if e.Rank != i+1 {
			t.Errorf("rank mismatch: want %d got %d", i+1, e.Rank)
		}
	}
}

// TestTeamLeaderboardPointsMetric verifies the points metric fills total_points.
func TestTeamLeaderboardPointsMetric(t *testing.T) {
	r, token := setup(t)
	w := doGet(t, r, "/api/v1/leaderboard/team?scope=all&metric=points&limit=50", token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Entries []struct {
				TotalCarbonReductionKg float64 `json:"total_carbon_reduction_kg"`
				TotalPoints            float64 `json:"total_points"`
			} `json:"entries"`
		} `json:"data"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if len(resp.Data.Entries) == 0 {
		t.Fatalf("want teams in points leaderboard")
	}
	for _, e := range resp.Data.Entries {
		if e.TotalPoints <= 0 {
			t.Errorf("points metric but total_points=%v", e.TotalPoints)
		}
	}
}

// TestMyTeamNotFound verifies an unaffiliated user gets 404 from /teams/mine.
func TestMyTeamNotFound(t *testing.T) {
	r, token := setup(t)
	w := doGet(t, r, "/api/v1/teams/mine", token)
	if w.Code != http.StatusNotFound {
		t.Fatalf("want 404 (not in team), got %d (%s)", w.Code, w.Body.String())
	}
}

// TestJoinTeam verifies joining by invite code (200 + role) and the
// one-team-per-user guard (409 on a second attempt, 404 on a bad code).
func TestJoinTeam(t *testing.T) {
	r, token := setup(t)

	// Admin (user 1) is not in any team -> can join TeamJoin.
	w := doPost(t, r, "/api/v1/teams/join", token, map[string]string{"invite_code": "JOINCODE"})
	if w.Code != http.StatusOK {
		t.Fatalf("join: want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var ok struct {
		Code int `json:"code"`
		Data struct {
			Team struct {
				Name       string `json:"name"`
				InviteCode string `json:"invite_code"`
			} `json:"team"`
			Role string `json:"role"`
		} `json:"data"`
	}
	mustDecode(t, w, &ok)
	if ok.Code != 0 {
		t.Fatalf("join: want code 0, got %d", ok.Code)
	}
	if ok.Data.Role != "member" {
		t.Errorf("join: want role member, got %q", ok.Data.Role)
	}

	// Second attempt -> already in team (409).
	w2 := doPost(t, r, "/api/v1/teams/join", token, map[string]string{"invite_code": "JOINCODE"})
	if w2.Code != http.StatusConflict {
		t.Fatalf("rejoin: want 409, got %d (%s)", w2.Code, w2.Body.String())
	}

	// Bad code -> 404 (team not found).
	w3 := doPost(t, r, "/api/v1/teams/join", token, map[string]string{"invite_code": "NOPE"})
	if w3.Code != http.StatusNotFound {
		t.Fatalf("bad code: want 404, got %d (%s)", w3.Code, w3.Body.String())
	}
}

// TestAdminListTeams verifies the admin team list envelope { total, teams }.
func TestAdminListTeams(t *testing.T) {
	r, token := setup(t)
	w := doGet(t, r, "/api/v1/admin/teams", token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Total int `json:"total"`
			Teams []struct {
				ID                     float64 `json:"id"`
				Name                   string  `json:"name"`
				Type                   string  `json:"type"`
				MemberCount            int     `json:"member_count"`
				TotalCarbonReductionKg float64 `json:"total_carbon_reduction_kg"`
				Tier                   string  `json:"tier"`
				Status                 string  `json:"status"`
			} `json:"teams"`
		} `json:"data"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.Total < 3 {
		t.Fatalf("want >= 3 teams, got %d", resp.Data.Total)
	}
	if len(resp.Data.Teams) == 0 {
		t.Fatalf("want teams in response")
	}
	// Decorated fields present.
	if resp.Data.Teams[0].Tier == "" {
		t.Errorf("team row missing tier")
	}
	if resp.Data.Teams[0].MemberCount <= 0 {
		t.Errorf("team row missing member_count")
	}
}

// TestAdminCreateTeam verifies creating a team returns a team with an
// auto-generated invite code.
func TestAdminCreateTeam(t *testing.T) {
	r, token := setup(t)
	w := doPost(t, r, "/api/v1/admin/teams", token, map[string]interface{}{"name": "NewTeam", "type": "CLASS"})
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Team struct {
				ID         float64 `json:"id"`
				Name       string  `json:"name"`
				Type       string  `json:"type"`
				InviteCode string  `json:"invite_code"`
			} `json:"team"`
		} `json:"data"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.Team.ID == 0 {
		t.Errorf("created team has no id")
	}
	if resp.Data.Team.InviteCode == "" {
		t.Errorf("created team missing auto-generated invite code")
	}
}

// TestAdminTeamMembers verifies the admin member endpoint returns the team's
// members (read) with the expected shape.
func TestAdminTeamMembers(t *testing.T) {
	r, token := setup(t)

	// Discover a team id from the admin list.
	lw := doGet(t, r, "/api/v1/admin/teams", token)
	var list struct {
		Code int `json:"code"`
		Data struct {
			Teams []struct {
				ID float64 `json:"id"`
			} `json:"teams"`
		} `json:"data"`
	}
	mustDecode(t, lw, &list)
	if len(list.Data.Teams) == 0 {
		t.Fatalf("no teams to inspect members")
	}
	teamID := uint64(list.Data.Teams[0].ID)

	w := doGet(t, r, fmt.Sprintf("/api/v1/admin/teams/%d/members", teamID), token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			TeamID  float64 `json:"team_id"`
			Members []struct {
				Rank              int     `json:"rank"`
				UserID            float64 `json:"user_id"`
				Nickname          string  `json:"nickname"`
				IsCaptain         bool    `json:"is_captain"`
				CarbonReductionKg float64 `json:"carbon_reduction_kg"`
			} `json:"members"`
		} `json:"data"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.TeamID != float64(teamID) {
		t.Errorf("team_id mismatch: %v != %v", resp.Data.TeamID, teamID)
	}
	if len(resp.Data.Members) == 0 {
		t.Errorf("expected at least one member")
	}
}

// ===== R12 第二波 契约测试 =====

// TestGamificationCenterContract verifies /gamification/center returns the
// FE-8 center envelope (level / streak / today_double / badges / milestones).
func TestGamificationCenterContract(t *testing.T) {
	r, token := setup(t)
	w := doGet(t, r, "/api/v1/gamification/center", token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Level        string  `json:"level"`
			StreakDays   int     `json:"streak_days"`
			TodayDoubled bool    `json:"today_doubled"`
			BadgeLevel   string  `json:"badge_level"`
			NextLevelKg  float64 `json:"next_level_kg"`
			Badges       []struct {
				Key    string `json:"key"`
				Name   string `json:"name"`
				Earned bool   `json:"earned"`
			} `json:"badges"`
			Milestones []struct {
				CarbonKg float64 `json:"carbon_kg"`
				Reached  bool    `json:"reached"`
			} `json:"milestones"`
		} `json:"data"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.Level == "" {
		t.Errorf("center missing level")
	}
	// 本地 streak_recycler 徽章必须被合并（badgeSvc 为 nil 时亦然）。
	var hasStreakBadge bool
	for _, b := range resp.Data.Badges {
		if b.Key == "streak_recycler" {
			hasStreakBadge = true
		}
	}
	if !hasStreakBadge {
		t.Errorf("streak_recycler badge missing from center")
	}
	if len(resp.Data.Milestones) == 0 {
		t.Errorf("center missing milestones")
	}
}

// TestLeagueContract verifies /leaderboard/league returns the org-level league
// envelope with a deterministic OrgAggRows shape.
//
// 2026-12 修正：旧契约要求「至少含一个『未分组』桶」，等于把「把三支互不相干的
// 队伍折叠成一个伪组织并颁冠军」写进了测试。现在无组织的队伍不进组织榜，
// 组织表为空时 entries 允许为空——空榜是诚实的，假榜才不是。
func TestLeagueContract(t *testing.T) {
	r, token := setup(t)
	w := doGet(t, r, "/api/v1/leaderboard/league?scope=all&metric=carbon&limit=50", token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Scope   string `json:"scope"`
			Metric  string `json:"metric"`
			Entries []struct {
				Rank        int     `json:"rank"`
				OrgID       int64   `json:"organization_id"`
				OrgName     string  `json:"organization_name"`
				Tier        string  `json:"tier"`
				Score       float64 `json:"score"`
				MemberCount int     `json:"member_count"`
				TeamCount   int     `json:"team_count"`
			} `json:"entries"`
		} `json:"data"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.Scope != "all" || resp.Data.Metric != "carbon" {
		t.Fatalf("scope/metric mismatch: %s/%s", resp.Data.Scope, resp.Data.Metric)
	}
	// 允许空榜（组织表为空时诚实返回空），但绝不允许伪组织行混进来。
	for i, e := range resp.Data.Entries {
		if e.OrgID <= 0 {
			t.Fatalf("league must not rank a pseudo-organization (entry %d: id=%d name=%q)", i, e.OrgID, e.OrgName)
		}
		if e.Rank != i+1 {
			t.Errorf("league rank mismatch: want %d got %d", i+1, e.Rank)
		}
	}
}

// TestNearbyRecoveryPointsContract verifies /recovery-points/near returns
// { origin, points, count } and only ACTIVE points, sorted ascending by distance.
func TestNearbyRecoveryPointsContract(t *testing.T) {
	r, token := setup(t)
	w := doGet(t, r, "/api/v1/recovery-points/near?lat=31.23&lng=121.47&limit=20", token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Origin struct {
				Lat float64 `json:"lat"`
				Lng float64 `json:"lng"`
			} `json:"origin"`
			Points []struct {
				ID        float64 `json:"id"`
				Name      string  `json:"name"`
				DistanceM float64 `json:"distance_m"`
			} `json:"points"`
			Count int `json:"count"`
		} `json:"data"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
	if resp.Data.Origin.Lat != 31.23 || resp.Data.Origin.Lng != 121.47 {
		t.Errorf("origin echo mismatch: %+v", resp.Data.Origin)
	}
	if resp.Data.Count != len(resp.Data.Points) {
		t.Errorf("count %d != len(points) %d", resp.Data.Count, len(resp.Data.Points))
	}
	// 距离升序。
	var prev float64
	for _, p := range resp.Data.Points {
		if p.DistanceM < prev {
			t.Errorf("points not sorted by distance ascending")
		}
		prev = p.DistanceM
	}
}

// TestContestTemplatesActiveContract verifies the C-end contest-templates list
// envelope returns an array.
func TestContestTemplatesActiveContract(t *testing.T) {
	r, token := setup(t)
	w := doGet(t, r, "/api/v1/contest-templates", token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Templates []interface{} `json:"templates"`
		} `json:"data"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
}

// TestOrganizationsActiveContract verifies the C-end organizations list envelope.
func TestOrganizationsActiveContract(t *testing.T) {
	r, token := setup(t)
	w := doGet(t, r, "/api/v1/organizations", token)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Organizations []interface{} `json:"organizations"`
		} `json:"data"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("want code 0, got %d", resp.Code)
	}
}

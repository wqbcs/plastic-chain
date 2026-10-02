package repository

import (
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open in-memory sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.ExchangeItem{}, &model.ExchangeOrder{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	return db
}

type seedData struct {
	users  []model.User
	orders []model.ExchangeOrder
	items  []model.ExchangeItem
}

// seed inserts rows with KNOWN values so the assertions below are deterministic.
func seed(t *testing.T, db *gorm.DB) seedData {
	t.Helper()
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	users := []model.User{
		{OpenID: "open_1", Nickname: "Alice", Phone: "13800000001", PointsBalance: 100, Status: "ACTIVE", InviteCode: "INV0001", PasswordHash: "x", CreatedAt: base.Add(0 * time.Minute)},
		{OpenID: "open_2", Nickname: "Bob", Phone: "13800000002", PointsBalance: 300, Status: "ACTIVE", InviteCode: "INV0002", PasswordHash: "x", CreatedAt: base.Add(1 * time.Minute)},
		{OpenID: "open_3", Nickname: "Carol", Phone: "13900000003", PointsBalance: 200, Status: "INACTIVE", InviteCode: "INV0003", PasswordHash: "x", CreatedAt: base.Add(2 * time.Minute)},
		{OpenID: "open_4", Nickname: "Dave", Phone: "13700000004", PointsBalance: 50, Status: "ACTIVE", InviteCode: "INV0004", PasswordHash: "x", CreatedAt: base.Add(3 * time.Minute)},
	}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatalf("seed user %d: %v", i, err)
		}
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

	items := []model.ExchangeItem{
		{Name: "环保袋", Category: "袋类", RequiredPoints: 100, StockQuantity: 10, IsActive: true, SortOrder: 1},
		{Name: "普通杯", Category: "杯类", RequiredPoints: 50, StockQuantity: 20, IsActive: true, SortOrder: 2},
		{Name: "环保瓶", Category: "瓶类", RequiredPoints: 80, StockQuantity: 5, IsActive: false, SortOrder: 3},
		{Name: "塑料盒", Category: "盒类", RequiredPoints: 30, StockQuantity: 15, IsActive: true, SortOrder: 4},
	}
	for i := range items {
		if err := db.Create(&items[i]).Error; err != nil {
			t.Fatalf("seed item %d: %v", i, err)
		}
	}

	// The model's `is_active` has gorm:"default:true", so GORM's Create omits
	// the zero-value false and the DB applies its DEFAULT (true). Force the
	// inactive item explicitly via Update so the is_active filter is exercised.
	if err := db.Model(&items[2]).Update("is_active", false).Error; err != nil {
		t.Fatalf("force item inactive: %v", err)
	}

	return seedData{users: users, orders: orders, items: items}
}

// TestUserListAdminFilter_Keyword asserts server-side keyword search on phone
// returns ONLY matching rows and that total reflects the FILTERED count.
func TestUserListAdminFilter_Keyword(t *testing.T) {
	db := newTestDB(t)
	s := seed(t, db)
	repo := NewUserRepository(db)

	users, total, err := repo.ListAdminFilter(dto.ListQuery{Keyword: "138", Page: 1, PageSize: 100})
	if err != nil {
		t.Fatalf("ListAdminFilter: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected filtered total=2, got %d", total)
	}
	if len(users) != 2 {
		t.Fatalf("expected 2 users, got %d", len(users))
	}
	for _, u := range users {
		if !contains(u.Phone, "138") {
			t.Fatalf("returned user %d whose phone %q does not contain 138", u.ID, u.Phone)
		}
	}
	_ = s
}

// TestUserListAdminFilter_SortPoints asserts sort by points_balance desc.
func TestUserListAdminFilter_SortPoints(t *testing.T) {
	db := newTestDB(t)
	seed(t, db)
	repo := NewUserRepository(db)

	users, _, err := repo.ListAdminFilter(dto.ListQuery{OrderBy: "points_balance", OrderDir: "desc", Page: 1, PageSize: 100})
	if err != nil {
		t.Fatalf("ListAdminFilter: %v", err)
	}
	if len(users) != 4 {
		t.Fatalf("expected 4 users, got %d", len(users))
	}
	want := []int{300, 200, 100, 50}
	for i, u := range users {
		if u.PointsBalance != want[i] {
			t.Fatalf("row %d: expected points_balance=%d, got %d", i, want[i], u.PointsBalance)
		}
	}
}

// TestUserListAdminFilter_InjectionSafety asserts that a malicious order_by value
// falls back to the default column (created_at DESC) and never injects SQL.
func TestUserListAdminFilter_InjectionSafety(t *testing.T) {
	db := newTestDB(t)
	s := seed(t, db)
	repo := NewUserRepository(db)

	// Should NOT panic / error; the unknown sort key must be ignored and the
	// default "created_at DESC" ordering used instead. With no explicit order,
	// Apply honors the defaultDir ("DESC") so the latest-created user comes first.
	users, total, err := repo.ListAdminFilter(dto.ListQuery{OrderBy: "delete from users", Page: 1, PageSize: 100})
	if err != nil {
		t.Fatalf("ListAdminFilter with malicious order_by: %v", err)
	}
	if total != 4 {
		t.Fatalf("expected total=4, got %d", total)
	}
	// Default order is created_at DESC -> the user seeded last (Dave) comes first.
	if users[0].ID != s.users[3].ID {
		t.Fatalf("expected first row to be the latest-created user (id=%d), got id=%d", s.users[3].ID, users[0].ID)
	}
	if users[len(users)-1].ID != s.users[0].ID {
		t.Fatalf("expected last row to be the earliest-created user (id=%d), got id=%d", s.users[0].ID, users[len(users)-1].ID)
	}
}

// TestOrderListAllFilter_Status asserts status filter on orders.
func TestOrderListAllFilter_Status(t *testing.T) {
	db := newTestDB(t)
	seed(t, db)
	repo := NewExchangeOrderRepository(db)

	orders, total, err := repo.ListAllFilter(dto.ListQuery{Status: "PENDING", Page: 1, PageSize: 100})
	if err != nil {
		t.Fatalf("ListAllFilter: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected filtered total=2, got %d", total)
	}
	if len(orders) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(orders))
	}
	for _, o := range orders {
		if o.Status != "PENDING" {
			t.Fatalf("returned order %d with status %q != PENDING", o.ID, o.Status)
		}
	}
}

// TestItemListAdminFilter_KeywordAndActive asserts keyword + is_active="true"
// on items returns only active items whose name/category contains the keyword.
func TestItemListAdminFilter_KeywordAndActive(t *testing.T) {
	db := newTestDB(t)
	seed(t, db)
	repo := NewExchangeItemRepository(db)

	// "环保瓶" contains 环保 but is inactive, so it must be excluded by is_active="true".
	items, total, err := repo.ListAdminFilter(dto.ListQuery{Keyword: "环保", IsActive: "true", Page: 1, PageSize: 100})
	if err != nil {
		t.Fatalf("ListAdminFilter: %v", err)
	}
	if total != 1 {
		t.Fatalf("expected filtered total=1, got %d", total)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].Name != "环保袋" {
		t.Fatalf("expected item 环保袋, got %q", items[0].Name)
	}
	if !items[0].IsActive {
		t.Fatalf("returned item is not active")
	}
}

// TestItemListAdminFilter_KeywordInactiveExcluded asserts that WITHOUT is_active
// (the default "", which means "only on-shelf") the inactive 环保瓶 is excluded
// and only the active 环保袋 is returned. This is the Q4 default behaviour.
func TestItemListAdminFilter_KeywordInactiveExcluded(t *testing.T) {
	db := newTestDB(t)
	seed(t, db)
	repo := NewExchangeItemRepository(db)

	// No IsActive -> "" -> default only on-shelf.
	items, total, err := repo.ListAdminFilter(dto.ListQuery{Keyword: "环保", Page: 1, PageSize: 100})
	if err != nil {
		t.Fatalf("ListAdminFilter: %v", err)
	}
	if total != 1 {
		t.Fatalf("expected filtered total=1 (default only on-shelf), got %d", total)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].Name != "环保袋" {
		t.Fatalf("expected item 环保袋 (on-shelf), got %q", items[0].Name)
	}
}

// TestItemListAdminFilter_IsActiveFalse asserts is_active="false" returns only
// the off-shelf item (环保瓶).
func TestItemListAdminFilter_IsActiveFalse(t *testing.T) {
	db := newTestDB(t)
	seed(t, db)
	repo := NewExchangeItemRepository(db)

	items, total, err := repo.ListAdminFilter(dto.ListQuery{Keyword: "环保", IsActive: "false", Page: 1, PageSize: 100})
	if err != nil {
		t.Fatalf("ListAdminFilter: %v", err)
	}
	if total != 1 {
		t.Fatalf("expected filtered total=1, got %d", total)
	}
	if items[0].Name != "环保瓶" {
		t.Fatalf("expected item 环保瓶 (off-shelf), got %q", items[0].Name)
	}
}

// TestItemListAdminFilter_IsActiveAll asserts is_active="all" returns both the
// active and inactive items matching the keyword (no is_active filter applied).
func TestItemListAdminFilter_IsActiveAll(t *testing.T) {
	db := newTestDB(t)
	seed(t, db)
	repo := NewExchangeItemRepository(db)

	items, total, err := repo.ListAdminFilter(dto.ListQuery{Keyword: "环保", IsActive: "all", Page: 1, PageSize: 100})
	if err != nil {
		t.Fatalf("ListAdminFilter: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected filtered total=2 (active+inactive), got %d", total)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	names := map[string]bool{}
	for _, it := range items {
		names[it.Name] = true
	}
	if !names["环保袋"] || !names["环保瓶"] {
		t.Fatalf("expected 环保袋 + 环保瓶, got %v", names)
	}
}

// TestItemListAdminFilter_Category asserts exact category filter. Note 环保瓶 is
// the INACTIVE seed item, so to return it we pass IsActive:"all" to bypass the
// Q4 default ("only on-shelf"). Without that the on-shelf default would exclude
// 环保瓶 and this query would correctly return 0 rows.
func TestItemListAdminFilter_Category(t *testing.T) {
	db := newTestDB(t)
	seed(t, db)
	repo := NewExchangeItemRepository(db)

	items, total, err := repo.ListAdminFilter(dto.ListQuery{Category: "瓶类", IsActive: "all", Page: 1, PageSize: 100})
	if err != nil {
		t.Fatalf("ListAdminFilter: %v", err)
	}
	if total != 1 {
		t.Fatalf("expected filtered total=1, got %d", total)
	}
	if items[0].Name != "环保瓶" {
		t.Fatalf("expected item 环保瓶 (category=瓶类), got %q", items[0].Name)
	}
}

// TestItemListAdminFilter_KeywordAll asserts keyword "瓶" combined with
// is_active="all" returns only 环保瓶 (the only item whose name contains 瓶).
func TestItemListAdminFilter_KeywordAll(t *testing.T) {
	db := newTestDB(t)
	seed(t, db)
	repo := NewExchangeItemRepository(db)

	items, total, err := repo.ListAdminFilter(dto.ListQuery{Keyword: "瓶", IsActive: "all", Page: 1, PageSize: 100})
	if err != nil {
		t.Fatalf("ListAdminFilter: %v", err)
	}
	if total != 1 {
		t.Fatalf("expected filtered total=1, got %d", total)
	}
	if items[0].Name != "环保瓶" {
		t.Fatalf("expected item 环保瓶, got %q", items[0].Name)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

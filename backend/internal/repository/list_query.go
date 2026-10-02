package repository

import (
	"strings"

	"github.com/plastic-chain/backend/internal/dto"
	"gorm.io/gorm"
)

// Sort white-lists: frontend sort key -> real DB column. Only these columns may
// ever appear in an ORDER BY clause. Any value outside the white-list falls
// back to the caller-provided default column. This is the core SQL-injection
// guard: GORM does NOT escape column names passed to Order(), so never feeding
// raw user input into Order() is mandatory.
var (
	userAllowedSort = map[string]string{
		"created_at":     "created_at",
		"points_balance": "points_balance",
		"carbon_level":   "carbon_level",
		"id":             "id",
	}
	orderAllowedSort = map[string]string{
		"created_at":   "created_at",
		"total_points": "total_points",
		"status":       "status",
		"id":           "id",
	}
	itemAllowedSort = map[string]string{
		"sort_order":      "sort_order",
		"created_at":      "created_at",
		"required_points": "required_points",
		"stock_quantity":  "stock_quantity",
		"id":              "id",
	}
	// teamAllowedSort: team list sort white-list. The aggregated "score" and
	// "member_count" are NOT here — member_count is an aggregated value decorated
	// after the query (not a column on teams), and team ranking uses the C-end
	// leaderboard endpoint, not Apply. Allowing "member_count" here would emit a
	// bogus ORDER BY member_count and crash the admin list query.
	teamAllowedSort = map[string]string{
		"name":       "name",
		"created_at": "created_at",
		"type":       "type",
		"id":         "id",
	}
)

// Apply appends sort + order + pagination to an already-filtered *gorm.DB. It
// owns ONLY ordering and pagination; search/filter WHERE clauses are applied by
// the caller before invoking Apply.
//
// Safety contract (see docs/R9-integration-ARCHITECTURE.md §2.5):
//   - The column name comes exclusively from the allowedSort white-list (or the
//     constant defaultSort passed by the caller) — never from user input.
//   - The direction is limited to the two literals "ASC"/"DESC".
//   - No user-supplied string is ever concatenated into the SQL via fmt.Sprintf.
func Apply(db *gorm.DB, q dto.ListQuery, allowedSort map[string]string, defaultSort, defaultDir string) *gorm.DB {
	col, ok := allowedSort[q.OrderBy]
	if !ok || col == "" {
		col = defaultSort
	}

	dir := defaultDir
	switch {
	case strings.EqualFold(q.OrderDir, "desc"):
		dir = "DESC"
	case strings.EqualFold(q.OrderDir, "asc"):
		dir = "ASC"
	}

	// Every endpoint's ORDER BY is forced to carry ", id ASC" as a tiebreaker.
	// This keeps pagination stable (no row flicker when sort keys repeat) and
	// is injection-safe: both the column (white-list) and the literal ", id ASC"
	// are constants, never user input.
	db = db.Order(col + " " + dir + ", id ASC")
	db = db.Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize)
	return db
}

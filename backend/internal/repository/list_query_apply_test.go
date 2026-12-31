package repository

import (
	"strings"
	"testing"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// applyStmt 跑 Apply 但不执行，返回 DryRun 会话的 Statement。
func applyStmt(t *testing.T, db *gorm.DB, q dto.ListQuery, allowed map[string]string, defSort, defDir string) *gorm.Statement {
	t.Helper()
	base := db.Session(&gorm.Session{DryRun: true}).Model(&model.User{})
	return Apply(base, q, allowed, defSort, defDir).Statement
}

// orderRaw 取 ORDER BY 子句的原始表达式串（Apply 以单条常量串喂给 GORM Order）。
func orderRaw(stmt *gorm.Statement) string {
	ob, ok := stmt.Clauses["ORDER BY"]
	if !ok {
		return ""
	}
	cols := ob.Expression.(clause.OrderBy).Columns
	parts := make([]string, 0, len(cols))
	for _, c := range cols {
		parts = append(parts, c.Column.Name)
	}
	return strings.Join(parts, ", ")
}

// TestApply_WhitelistHitMapsColumn 白名单命中时使用真实列名，方向 DESC。
func TestApply_WhitelistHitMapsColumn(t *testing.T) {
	db := newTestDB(t)
	raw := orderRaw(applyStmt(t, db,
		dto.ListQuery{OrderBy: "points_balance", OrderDir: "desc", Page: 1, PageSize: 20},
		userAllowedSort, "created_at", "DESC"))

	require.Contains(t, raw, "points_balance")
	require.Contains(t, raw, "DESC")
	require.NotContains(t, raw, "created_at")
}

// TestApply_UnknownSortFallsBackToDefault 非法排序键回退默认列，绝不把用户输入拼进 ORDER BY。
func TestApply_UnknownSortFallsBackToDefault(t *testing.T) {
	db := newTestDB(t)
	raw := orderRaw(applyStmt(t, db,
		dto.ListQuery{OrderBy: "delete from users", OrderDir: "desc", Page: 1, PageSize: 20},
		userAllowedSort, "created_at", "DESC"))

	require.Contains(t, raw, "created_at")
	require.NotContains(t, raw, "delete from")
}

// TestApply_DirectionNormalization 方向大小写不敏感；未知方向回落默认方向。
func TestApply_DirectionNormalization(t *testing.T) {
	db := newTestDB(t)

	ascRaw := orderRaw(applyStmt(t, db,
		dto.ListQuery{OrderBy: "id", OrderDir: "ASC", Page: 1, PageSize: 20},
		userAllowedSort, "created_at", "DESC"))
	require.Contains(t, ascRaw, "ASC")
	require.NotContains(t, ascRaw, "DESC")

	lowerAsc := orderRaw(applyStmt(t, db,
		dto.ListQuery{OrderBy: "id", OrderDir: "asc", Page: 1, PageSize: 20},
		userAllowedSort, "created_at", "DESC"))
	require.Contains(t, lowerAsc, "ASC")

	unknownDir := orderRaw(applyStmt(t, db,
		dto.ListQuery{OrderBy: "id", OrderDir: "sideways", Page: 1, PageSize: 20},
		userAllowedSort, "created_at", "DESC"))
	require.Contains(t, unknownDir, "DESC")
}

// TestApply_PaginationOffsetLimit 分页偏移 = (Page-1)*PageSize，Limit=PageSize。
func TestApply_PaginationOffsetLimit(t *testing.T) {
	db := newTestDB(t)
	stmt := applyStmt(t, db,
		dto.ListQuery{OrderBy: "id", OrderDir: "asc", Page: 3, PageSize: 20},
		userAllowedSort, "created_at", "DESC")

	limit, ok := stmt.Clauses["LIMIT"].Expression.(clause.Limit)
	require.True(t, ok)
	require.NotNil(t, limit.Limit)
	require.Equal(t, 20, *limit.Limit)
	require.Equal(t, 40, limit.Offset)
}

// TestApply_TiebreakerAlwaysIdAsc 排序末尾恒带 id ASC 稳定分页兜底列。
func TestApply_TiebreakerAlwaysIdAsc(t *testing.T) {
	db := newTestDB(t)
	raw := orderRaw(applyStmt(t, db,
		dto.ListQuery{OrderBy: "points_balance", OrderDir: "desc", Page: 1, PageSize: 20},
		userAllowedSort, "created_at", "DESC"))

	require.Contains(t, raw, "id ASC")
}

// Package dto holds cross-cutting request/response data transfer objects shared
// by the handler and repository layers.
package dto

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// ListQuery is the unified server-side list query (pagination + search + sort)
// accepted by the admin list endpoints. Parameter naming follows
// docs/R9-integration-ARCHITECTURE.md §2.2 (architect ruling a091088 / Q1-Q8):
//
//	page       (1-based, default 1)
//	page_size  (default 20, hard cap 100)
//	keyword    fuzzy LIKE %keyword% (users: nickname/phone; orders: order_no; items: name/category)
//	status     exact filter (users / orders)
//	is_active  three-state string for items: "" (default only on-shelf) | "true" | "false" | "all"
//	category   exact category filter (items only)
//	order_by   white-listed sort column key
//	order_dir  "asc" | "desc" (case-insensitive; anything else -> "")
type ListQuery struct {
	Page       int
	PageSize   int
	Keyword    string
	Status     string
	IsActive   string
	Category   string
	CategoryL2 string
	Type       string
	OrderBy    string
	OrderDir   string
}

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// ParseListQuery reads and normalizes list query parameters from the request.
// All values are sanitized so downstream code never has to defend against bad
// pagination/sort inputs: page is >= 1, page_size is in [1, maxPageSize],
// order_dir is normalized to "ASC"/"DESC"/"", and is_active is reduced to one
// of the four canonical strings ("", "true", "false", "all").
//
// It reads the REAL snake_case parameter names (keyword / order_by / order_dir /
// category / status / is_active). The legacy names (q / sort / order) are no
// longer read — frontend T5 must send the new names.
func ParseListQuery(c *gin.Context) ListQuery {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page <= 0 {
		page = 1
	}

	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", strconv.Itoa(defaultPageSize)))
	switch {
	case pageSize <= 0:
		pageSize = defaultPageSize
	case pageSize > maxPageSize:
		pageSize = maxPageSize
	}

	keyword := c.DefaultQuery("keyword", "")
	status := c.DefaultQuery("status", "")
	category := c.DefaultQuery("category", "")
	categoryL2 := c.DefaultQuery("category_l2", "")
	teamType := c.DefaultQuery("type", "")

	// is_active three-state parse (per Q4): the DEFAULT behaviour is "only
	// on-shelf". An unknown value also collapses to "" (default only on-shelf).
	isActive := ""
	if raw, ok := c.GetQuery("is_active"); ok {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "true", "1":
			isActive = "true"
		case "false":
			isActive = "false"
		case "all":
			isActive = "all"
		default:
			isActive = ""
		}
	}

	orderBy := c.DefaultQuery("order_by", "")

	// order_dir normalization: only "asc"/"desc" are honored; anything else
	// collapses to "" and the white-list default direction decides.
	orderDir := strings.ToLower(strings.TrimSpace(c.DefaultQuery("order_dir", "")))
	if orderDir != "asc" && orderDir != "desc" {
		orderDir = ""
	}

	return ListQuery{
		Page:       page,
		PageSize:   pageSize,
		Keyword:    keyword,
		Status:     status,
		IsActive:   isActive,
		Category:   category,
		CategoryL2: categoryL2,
		Type:       teamType,
		OrderBy:    orderBy,
		OrderDir:   orderDir,
	}
}

package dto

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestParseListQuery_Defaults(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	q := ParseListQuery(c)
	assert.Equal(t, 1, q.Page)
	assert.Equal(t, 20, q.PageSize)
	assert.Empty(t, q.Keyword)
	assert.Empty(t, q.Status)
	assert.Empty(t, q.IsActive)
	assert.Empty(t, q.Category)
	assert.Empty(t, q.OrderBy)
	assert.Empty(t, q.OrderDir)
}

func TestParseListQuery_ExplicitValues(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/?page=2&page_size=50&keyword=test&status=pending&order_by=created_at&order_dir=desc", nil)

	q := ParseListQuery(c)
	assert.Equal(t, 2, q.Page)
	assert.Equal(t, 50, q.PageSize)
	assert.Equal(t, "test", q.Keyword)
	assert.Equal(t, "pending", q.Status)
	assert.Equal(t, "created_at", q.OrderBy)
	assert.Equal(t, "desc", q.OrderDir)
}

func TestParseListQuery_PageClamping(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/?page=-1", nil)

	q := ParseListQuery(c)
	assert.Equal(t, 1, q.Page) // negative -> default 1

	c.Request = httptest.NewRequest(http.MethodGet, "/?page=0", nil)
	q = ParseListQuery(c)
	assert.Equal(t, 1, q.Page) // zero -> default 1
}

func TestParseListQuery_PageSizeClamping(t *testing.T) {
	newCtx := func(raw string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/?"+raw, nil)
		return c
	}

	q := ParseListQuery(newCtx("page_size=0"))
	assert.Equal(t, 20, q.PageSize) // zero -> default

	q = ParseListQuery(newCtx("page_size=-5"))
	assert.Equal(t, 20, q.PageSize) // negative -> default

	q = ParseListQuery(newCtx("page_size=200"))
	assert.Equal(t, 100, q.PageSize) // hard cap maxPageSize
}

func TestParseListQuery_IsActive(t *testing.T) {
	tests := []struct {
		raw      string
		expected string
	}{
		{"true", "true"},
		{"1", "true"},
		{"false", "false"},
		{"all", "all"},
		{"unknown", ""},
		{"", ""},
		{"TRUE", "true"}, // case-insensitive
		{"false", "false"},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodGet, "/?is_active="+tt.raw, nil)
			q := ParseListQuery(c)
			assert.Equal(t, tt.expected, q.IsActive)
		})
	}
}

func TestParseListQuery_OrderDirNormalization(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"asc", "asc"},
		{"desc", "desc"},
		{"ASC", "asc"}, // case-insensitive
		{"DESC", "desc"},
		{"invalid", ""},
		{"", ""},
		{"random", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodGet, "/?order_dir="+tt.input, nil)
			q := ParseListQuery(c)
			assert.Equal(t, tt.expected, q.OrderDir)
		})
	}
}

func TestParseListQuery_CategoryFilters(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/?category=electronics&category_l2=phones&type=student", nil)

	q := ParseListQuery(c)
	assert.Equal(t, "electronics", q.Category)
	assert.Equal(t, "phones", q.CategoryL2)
	assert.Equal(t, "student", q.Type)
}

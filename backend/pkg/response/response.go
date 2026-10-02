package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// SuccessResponse returns a success JSON response with optional data
func SuccessResponse(c *gin.Context, code int, message string, data interface{}) {
	c.JSON(code, map[string]interface{}{
		"code":    code,
		"message": message,
		"data":    data,
	})
}

// Success returns a 200 OK response with data
func Success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, map[string]interface{}{
		"code":    0,
		"message": "success",
		"data":    data,
	})
}

// Created returns a 201 Created response
func Created(c *gin.Context, data interface{}) {
	c.JSON(http.StatusCreated, map[string]interface{}{
		"code":    0,
		"message": "created",
		"data":    data,
	})
}

// InternalError returns a 500 Internal Server Error response
func InternalError(c *gin.Context, message string) {
	c.JSON(http.StatusInternalServerError, map[string]interface{}{
		"code":    5001,
		"message": message,
		"data":    nil,
	})
}

// ErrorResponse returns an error JSON response
func Error(c *gin.Context, code int, message string) {
	c.JSON(code, map[string]interface{}{
		"code":    code,
		"message": message,
		"data":    nil,
	})
}

// BadRequest returns a bad request response (400)
func BadRequest(c *gin.Context, message string) {
	Error(c, http.StatusBadRequest, message)
}

// Unauthorized returns unauthorized response (401) with optional custom message
func Unauthorized(c *gin.Context, message ...string) {
	msg := "authentication required"
	if len(message) > 0 && message[0] != "" {
		msg = message[0]
	}
	Error(c, http.StatusUnauthorized, msg)
}

// NotFound returns a not-found response (404) with the given message
func NotFound(c *gin.Context, message string) {
	Error(c, http.StatusNotFound, message)
}

// PaginatedResponse creates and sends a paginated JSON response
func PaginatedResponse(c *gin.Context, items interface{}, total int, page, pageSize int) {
	if pageSize <= 0 {
		pageSize = 20
	}
	totalPages := (total + pageSize - 1) / pageSize

	c.JSON(http.StatusOK, map[string]interface{}{
		"code":    0,
		"message": "success",
		"data": map[string]interface{}{
			"items": items,
			"pagination": map[string]interface{}{
				"page":        page,
				"page_size":   pageSize,
				"total":       total,
				"total_pages": totalPages,
			},
		},
	})
}

// Paginated is a thin wrapper around PaginatedResponse that accepts a 64-bit
// total count (as returned by the repository layer).
func Paginated(c *gin.Context, items interface{}, total int64, page, pageSize int) {
	PaginatedResponse(c, items, int(total), page, pageSize)
}

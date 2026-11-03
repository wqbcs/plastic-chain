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

// PaginatedWithMore 在既有 pagination 结构上只增一个 has_more 字段：
// 字段名与既有 page/page_size/total/total_pages 保持一致，老客户端忽略新字段即可。
func PaginatedWithMore(c *gin.Context, items interface{}, total int64, page, pageSize int) {
	if pageSize <= 0 {
		pageSize = 20
	}
	if page < 1 {
		page = 1
	}
	totalPages := (int(total) + pageSize - 1) / pageSize
	hasMore := page*pageSize < int(total)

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
				"has_more":    hasMore,
			},
		},
	})
}

// CodeNotImplemented 是「路由已挂载、实现尚缺」的机器可读码。
// 与 ai-inference 侧 501 + 5100 的约定保持一致，便于跨端统一处理。
const CodeNotImplemented = 5100

// NotImplemented 返回 501 Not Implemented。
//
// 用于「路由已挂载但实现尚未完成」的端点。此前这类端点返回 200 + 空列表或
// 编造值（{"status":"ok"} / {"id":1} / {"token":"test-token"} / {"progress":0.5} …），
// 这是**对外撒谎**：调用方无从区分「还没实现」与「查过了确实没有数据」，
// 前端只会渲染出一个空壳页面，而路由层完全无法识别哪些端点是假的。
//
// 501 让「未实现」成为一个可判定、可观测、可盘点的状态：
//
//   - 前端可据此显示「功能建设中」，而不是把空列表当成「暂无数据」；
//   - 监控可按 code=5100 统计未实现端点的真实访问量，据以排实现优先级；
//   - 门禁可静态枚举全部 NotImplemented 调用做存量盘点（见 internal/qagate）。
//
// endpoint 必须是稳定的端点标识（如 "BatchPassportHandler.ListByOrg"），
// qagate 门禁会校验它与所在函数一致 —— 否则盘点清单会与代码脱节，
// 沦为又一处「声称与实现分离」。
func NotImplemented(c *gin.Context, endpoint string) {
	c.JSON(http.StatusNotImplemented, map[string]interface{}{
		"code":     CodeNotImplemented,
		"message":  "endpoint not implemented",
		"data":     nil,
		"endpoint": endpoint,
	})
}

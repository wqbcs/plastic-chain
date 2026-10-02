package handler

import (
	"strconv"
	"strings"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"

	"github.com/gin-gonic/gin"
)

// UserHandler handles user-related HTTP endpoints
type UserHandler struct {
	userService *service.UserService
}

func NewUserHandler(userService *service.UserService) *UserHandler {
	return &UserHandler{userService: userService}
}

// GetMe retrieves current user profile
func (h *UserHandler) GetMe(c *gin.Context) {
	userID, _ := c.Get("user_id")
	user, err := h.userService.GetMe(userID.(uint64))
	if err != nil {
		response.NotFound(c, "user not found")
		return
	}

	response.Success(c, gin.H{"user": user})
}

// MarkOnboarded records completion of the new-user onboarding guide (UX-1).
func (h *UserHandler) MarkOnboarded(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if err := h.userService.MarkOnboarded(userID.(uint64)); err != nil {
		response.InternalError(c, "mark onboarded failed")
		return
	}
	response.Success(c, gin.H{"onboarded": true})
}

// UpdateMe updates user profile
func (h *UserHandler) UpdateMe(c *gin.Context) {
	userID, _ := c.Get("user_id")

	var req map[string]string
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	if err := h.userService.UpdateMe(userID.(uint64), req); err != nil {
		response.InternalError(c, "update failed")
		return
	}

	response.Success(c, gin.H{"message": "profile updated"})
}

// ListUsers retrieves paginated users for admin view with server-side
// search/sort/pagination.
func (h *UserHandler) ListUsers(c *gin.Context) {
	q := dto.ParseListQuery(c)

	users, total, err := h.userService.ListUsers(q)
	if err != nil {
		response.InternalError(c, "failed to list users")
		return
	}

	response.Paginated(c, users, total, q.Page, q.PageSize)
}

// AdjustPoints adjusts user points balance by admin
func (h *UserHandler) AdjustPoints(c *gin.Context) {
	idStr := strings.TrimPrefix(c.Param("id"), "/users/")
	id, _ := strconv.ParseUint(idStr, 10, 64)

	var req struct {
		Amount      int    `json:"amount" binding:"required"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing amount or description")
		return
	}

	if err := h.userService.AdjustPoints(id, req.Amount, req.Description); err != nil {
		response.InternalError(c, "adjust points failed")
		return
	}

	response.Success(c, gin.H{"message": "points adjusted"})
}

// ListPointsTransactions returns the authenticated user's points ledger with
// pagination and optional sourceType filter (FE-11).
func (h *UserHandler) ListPointsTransactions(c *gin.Context) {
	userID, _ := c.Get("user_id")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	sourceType := c.Query("type")

	transactions, total, err := h.userService.ListPointsTransactions(userID.(uint64), page, pageSize, sourceType)
	if err != nil {
		response.InternalError(c, "failed to list points transactions")
		return
	}

	response.Paginated(c, transactions, total, page, pageSize)
}

package handler

// PlanetHandler / TaskHandler 游戏化（星球解锁 + 任务中心）端点。
// mustUserID 为包内共享的登录态提取助手（同包 ShareToken 域也用）。
// 本文件由 stub_handlers.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service/gamification"
	"github.com/plastic-chain/backend/pkg/response"
)

// PlanetHandler manages gamification planets.
type PlanetHandler struct {
	svc      gamification.PlanetService
	carbonOf func(userID uint64) (float64, error)
}

// NewPlanetHandler creates a PlanetHandler.
// carbonOf 是「按用户取累计减碳量」的诚实数据源（生产接
// repository.CarbonRepository.CarbonForUser）——以函数值注入，
// 避免 handler 为拿一个数字而依赖整个 repository 具体类型。
func NewPlanetHandler(svc gamification.PlanetService, carbonOf func(userID uint64) (float64, error)) *PlanetHandler {
	return &PlanetHandler{svc: svc, carbonOf: carbonOf}
}

// mustUserID 提取鉴权中间件注入的 user_id；缺失时响应 401 并返回 ok=false。
func mustUserID(c *gin.Context) (uint64, bool) {
	v, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "authentication required")
		return 0, false
	}
	uid, ok := v.(uint64)
	if !ok || uid == 0 {
		response.Unauthorized(c, "authentication required")
		return 0, false
	}
	return uid, true
}

func (h *PlanetHandler) ListPlanets(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	if h.svc == nil || h.carbonOf == nil {
		response.InternalError(c, "planet service unavailable")
		return
	}
	kg, err := h.carbonOf(uid)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	state, err := h.svc.ListPlanets(uid, kg)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, state)
}

func (h *PlanetHandler) GetNextPlanet(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	if h.svc == nil || h.carbonOf == nil {
		response.InternalError(c, "planet service unavailable")
		return
	}
	kg, err := h.carbonOf(uid)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	next, err := h.svc.GetNextPlanet(kg)
	if err != nil {
		// 当前实现中唯一错误路径是「全部星球已解锁」（见 planet_service.go）。
		response.NotFound(c, "all planets unlocked")
		return
	}
	response.Success(c, next)
}

func (h *PlanetHandler) CalculateProgress(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	if h.svc == nil || h.carbonOf == nil {
		response.InternalError(c, "planet service unavailable")
		return
	}
	kg, err := h.carbonOf(uid)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	next, err := h.svc.GetNextPlanet(kg)
	if err != nil {
		// 全部解锁：进度诚实为 100%。
		response.Success(c, gin.H{"progress": 100.0, "all_unlocked": true})
		return
	}
	response.Success(c, gin.H{
		"progress":        h.svc.CalculateProgress(kg, next.UnlockCarbonKg),
		"next_planet":     next.Code,
		"next_planet_kg":  next.UnlockCarbonKg,
		"total_carbon_kg": kg,
	})
}

// TaskHandler manages gamification tasks.
type TaskHandler struct {
	svc gamification.TaskService
}

// NewTaskHandler creates a new TaskHandler.
func NewTaskHandler(svc gamification.TaskService) *TaskHandler {
	return &TaskHandler{svc: svc}
}

// taskIDFromParam 解析 :id 路径参数；非法时响应 400 并返回 ok=false。
func taskIDFromParam(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "valid task id is required")
		return 0, false
	}
	return id, true
}

func (h *TaskHandler) ListActive(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	tasks, err := h.svc.ListActive()
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"tasks": tasks})
}

func (h *TaskHandler) GetDailyTasks(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	tasks, err := h.svc.GetDailyTasks()
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"tasks": tasks})
}

func (h *TaskHandler) GetWeeklyTasks(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	tasks, err := h.svc.GetWeeklyTasks()
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"tasks": tasks})
}

func (h *TaskHandler) GetTaskProgress(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	taskID, ok := taskIDFromParam(c)
	if !ok {
		return
	}
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	// 统计窗口取「当日 UTC」：服务层当前按周期无关实现，窗口语义显式留给调用方可见。
	now := time.Now().UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	progress, err := h.svc.GetProgress(uid, taskID, dayStart, dayStart.Add(24*time.Hour))
	if err != nil {
		response.NotFound(c, err.Error())
		return
	}
	response.Success(c, progress)
}

func (h *TaskHandler) UpdateTaskProgress(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	taskID, ok := taskIDFromParam(c)
	if !ok {
		return
	}
	var req struct {
		Increment float64 `json:"increment" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body: increment is required")
		return
	}
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	progress, err := h.svc.UpdateProgress(uid, taskID, req.Increment)
	if err != nil {
		response.NotFound(c, err.Error())
		return
	}
	response.Success(c, progress)
}

func (h *TaskHandler) ClaimReward(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	taskID, ok := taskIDFromParam(c)
	if !ok {
		return
	}
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	if err := h.svc.ClaimReward(uid, taskID); err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"claimed": true})
}

// ADR-025 §3 C 通道：ScenarioHandler / CarbonAssetHandler / MarketplaceHandler /
// TreeProjectHandler 已随路由一并移除（零调用方，v3 裁定砍掉的扩展面）。

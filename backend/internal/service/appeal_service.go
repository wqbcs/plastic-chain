package service

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// AppealService 处理用户对「被驳回 / 积分争议」回收单的申诉工单闭环（FE-10）。
//
// 定位：R14 §152 实测——口碑崩塌的直接诱因是「拒收无解释 + 客服失联」。此前产品内
// 没有任何用户侧申诉通道，被驳回只能离开产品去外部投诉。本服务把这条内部链路补上：
// 用户提交理由与证据 → 后台受理裁决 → 结论回告，全程可追溯。
//
// 状态合法性由纯函数 AppealCanTransition 把关（与 ProductionBatch 同款范式），
// service 层调用后落库，不把状态分支散落到 handler。
type AppealService interface {
	// Submit 用户就某笔被驳回订单提交申诉。订单必须属于本人且状态为 REJECTED，
	// 同一订单不允许存在未关闭的重复申诉。
	Submit(userID uint64, req AppealSubmitRequest) (*model.Appeal, error)
	// ListMine 拉取本人的申诉工单（C 端「我的申诉」）。
	ListMine(userID uint64, page, pageSize int) ([]model.Appeal, int64, error)
	// GetMine 取本人单条申诉；越权访问返回 ErrForbiddenAccess。
	GetMine(id, userID uint64) (*model.Appeal, error)
	// List 后台工单列表，可按状态过滤。
	List(status string, page, pageSize int) ([]model.Appeal, int64, error)
	// Resolve 后台裁决：OPEN → RESOLVED / CLOSED，写回处理人、结论与时间。
	Resolve(id, handlerID uint64, status, resolution string) error
	// Overview 后台按状态分组计数，供工单看板概览。
	Overview() (map[string]int64, error)
}

// AppealSubmitRequest 是 C 端提交申诉的请求体。
type AppealSubmitRequest struct {
	OrderID     uint64 `json:"order_id"`
	ReasonCode  string `json:"reason_code"`
	Description string `json:"description"`
	ImageURLs   string `json:"image_urls"`
}

var (
	// ErrAppealInvalid 参数不合法（理由码未知 / 描述超长等）。
	ErrAppealInvalid = errors.New("appeal: invalid appeal payload")
	// ErrAppealOrderNotEligible 订单不存在、不属于本人或未被驳回，不可申诉。
	ErrAppealOrderNotEligible = errors.New("appeal: order is not eligible for appeal")
	// ErrAppealDuplicate 同一订单已有未关闭申诉。
	ErrAppealDuplicate = errors.New("appeal: an open appeal for this order already exists")
	// ErrAppealTransition 非法状态迁移。
	ErrAppealTransition = errors.New("appeal: invalid appeal status transition")
)

// 申诉受理时限（天）：超时在后台列表高亮提示，首版只做阈值不做自动关闭。
const appealDueDays = 7

type appealService struct {
	repo        *repository.AppealRepository
	orderRepo   *repository.RecyclingOrderRepository
	notifier    NotificationService
}

// NewAppealService 构造申诉服务。notifier 可空：裁决回告失败不阻断落库。
func NewAppealService(repo *repository.AppealRepository, orderRepo *repository.RecyclingOrderRepository, notifier NotificationService) AppealService {
	return &appealService{repo: repo, orderRepo: orderRepo, notifier: notifier}
}

func (s *appealService) Submit(userID uint64, req AppealSubmitRequest) (*model.Appeal, error) {
	if req.OrderID == 0 || !model.IsAppealReason(req.ReasonCode) {
		return nil, ErrAppealInvalid
	}
	if len(req.Description) > 512 || len(req.ImageURLs) > 512 {
		return nil, ErrAppealInvalid
	}

	order, err := s.orderRepo.FindByID(req.OrderID)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			return nil, ErrAppealOrderNotEligible
		}
		return nil, err
	}
	if order.UserId != userID || order.Status != "REJECTED" {
		return nil, ErrAppealOrderNotEligible
	}

	open, err := s.repo.CountOpenByOrder(req.OrderID)
	if err != nil {
		return nil, err
	}
	if open > 0 {
		return nil, ErrAppealDuplicate
	}

	dueAt := time.Now().Add(appealDueDays * 24 * time.Hour)
	row := &model.Appeal{
		OrderID:     req.OrderID,
		UserID:      userID,
		ReasonCode:  req.ReasonCode,
		Description: req.Description,
		ImageURLs:   req.ImageURLs,
		Status:      model.AppealOpen,
		DueAt:       &dueAt,
	}
	if err := s.repo.Create(row); err != nil {
		return nil, err
	}
	return row, nil
}

func (s *appealService) ListMine(userID uint64, page, pageSize int) ([]model.Appeal, int64, error) {
	return s.repo.ListByUser(userID, page, pageSize)
}

func (s *appealService) GetMine(id, userID uint64) (*model.Appeal, error) {
	a, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	if a.UserID != userID {
		return nil, errcode.ErrForbiddenAccess
	}
	return a, nil
}

func (s *appealService) List(status string, page, pageSize int) ([]model.Appeal, int64, error) {
	return s.repo.ListAll(status, page, pageSize)
}

func (s *appealService) Resolve(id, handlerID uint64, status, resolution string) error {
	a, err := s.repo.FindByID(id)
	if err != nil {
		return err
	}
	if !model.AppealCanTransition(a.Status, status) {
		return ErrAppealTransition
	}
	if len(resolution) > 512 {
		return ErrAppealInvalid
	}
	resolvedAt := time.Now()
	if err := s.repo.Resolve(id, handlerID, status, resolution, resolvedAt); err != nil {
		return err
	}

	// 裁决回告用户：通知通道失败不阻断裁决落库（观测性旁路）。
	if s.notifier != nil {
		title := "申诉已裁决"
		body := resolution
		if body == "" {
			body = "您的申诉已处理完成，请到「我的申诉」查看结论。"
		}
		_ = s.notifier.Notify(a.UserID, "appeal_resolved", title, body, "appeal", id)
	}
	return nil
}

func (s *appealService) Overview() (map[string]int64, error) {
	return s.repo.CountByStatus()
}

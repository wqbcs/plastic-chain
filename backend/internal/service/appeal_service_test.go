package service

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAppealServiceDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.RecyclingOrder{}, &model.Appeal{}))
	return db
}

// fakeNotifier 只记录 Notify 调用，其余方法返回零值，满足 NotificationService 接口。
type fakeAppealNotifier struct {
	notifyCount int
	lastUser    uint64
	lastEvent   string
}

func (f *fakeAppealNotifier) Notify(userID uint64, eventType, title, body, refType string, refID uint64) error {
	f.notifyCount++
	f.lastUser = userID
	f.lastEvent = eventType
	return nil
}
func (f *fakeAppealNotifier) Broadcast(audience []uint64, eventType, title, body, refType string, refID uint64) (int64, error) {
	return int64(len(audience)), nil
}
func (f *fakeAppealNotifier) ListForUser(userID uint64, page, pageSize int) ([]model.Notification, int64, error) {
	return nil, 0, nil
}
func (f *fakeAppealNotifier) MarkRead(id, userID uint64) error        { return nil }
func (f *fakeAppealNotifier) MarkAllRead(userID uint64) (int64, error) { return 0, nil }
func (f *fakeAppealNotifier) UnreadCount(userID uint64) (int64, error) { return 0, nil }
func (f *fakeAppealNotifier) Stats(userID uint64) (NotificationStats, error) {
	return NotificationStats{}, nil
}
func (f *fakeAppealNotifier) GlobalStats() (NotificationGlobalStats, error) {
	return NotificationGlobalStats{}, nil
}
func (f *fakeAppealNotifier) Preferences(userID uint64) (map[string]bool, error) {
	return nil, nil
}
func (f *fakeAppealNotifier) SetPreference(userID uint64, eventType string, enabled bool) error {
	return nil
}

func newAppealSvc(t *testing.T, db *gorm.DB, notifier NotificationService) AppealService {
	t.Helper()
	return NewAppealService(
		repository.NewAppealRepository(db),
		repository.NewRecyclingOrderRepository(db),
		notifier,
	)
}

// TestAppealOverview_RepoErrorPropagates pins the appeal read failure contract:
// with a closed SQL handle the status-count and list queries must return the
// repo error, a nil map/slice and zero total, not an empty successful board.
func TestAppealOverview_RepoErrorPropagates(t *testing.T) {
	db := setupAppealServiceDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
	svc := newAppealSvc(t, db, nil)

	stats, err := svc.Overview()
	require.Error(t, err, "expected status count error to propagate")
	require.Nil(t, stats)

	rows, total, err := svc.List("", 1, 10)
	require.Error(t, err, "expected appeal list error to propagate")
	require.Nil(t, rows)
	require.Zero(t, total)
}

// seedRejectedOrder 直接落一笔被驳回的订单。
func seedRejectedOrder(t *testing.T, db *gorm.DB, userID uint64, status string) model.RecyclingOrder {
	o := model.RecyclingOrder{
		UserId:        userID,
		RecoveryPointID: 1,
		MaterialType:  "PET",
		WeightKg:      2.0,
		Status:        status,
		VerifyCode:   "VC" + time.Now().Format("150405"),
	}
	require.NoError(t, db.Create(&o).Error)
	return o
}

func TestAppealService_SubmitSuccess(t *testing.T) {
	db := setupAppealServiceDB(t)
	notifier := &fakeAppealNotifier{}
	svc := newAppealSvc(t, db, notifier)
	order := seedRejectedOrder(t, db, 1, "REJECTED")

	a, err := svc.Submit(1, AppealSubmitRequest{
		OrderID:     order.ID,
		ReasonCode:  model.AppealReasonWeightDiff,
		Description: "称重与现场不符",
	})
	require.NoError(t, err)
	require.Equal(t, model.AppealOpen, a.Status)
	require.NotNil(t, a.DueAt)
	require.False(t, a.DueAt.IsZero())
}

func TestAppealService_SubmitNotOwnOrder(t *testing.T) {
	db := setupAppealServiceDB(t)
	svc := newAppealSvc(t, db, nil)
	order := seedRejectedOrder(t, db, 2, "REJECTED")

	_, err := svc.Submit(1, AppealSubmitRequest{OrderID: order.ID, ReasonCode: model.AppealReasonOther})
	require.ErrorIs(t, err, ErrAppealOrderNotEligible)
}

func TestAppealService_SubmitNonRejected(t *testing.T) {
	db := setupAppealServiceDB(t)
	svc := newAppealSvc(t, db, nil)
	order := seedRejectedOrder(t, db, 1, "PENDING_VERIFY")

	_, err := svc.Submit(1, AppealSubmitRequest{OrderID: order.ID, ReasonCode: model.AppealReasonOther})
	require.ErrorIs(t, err, ErrAppealOrderNotEligible)
}

func TestAppealService_SubmitDuplicate(t *testing.T) {
	db := setupAppealServiceDB(t)
	svc := newAppealSvc(t, db, nil)
	order := seedRejectedOrder(t, db, 1, "REJECTED")

	_, err := svc.Submit(1, AppealSubmitRequest{OrderID: order.ID, ReasonCode: model.AppealReasonOther})
	require.NoError(t, err)

	_, err = svc.Submit(1, AppealSubmitRequest{OrderID: order.ID, ReasonCode: model.AppealReasonOther})
	require.ErrorIs(t, err, ErrAppealDuplicate)
}

func TestAppealService_SubmitInvalidReason(t *testing.T) {
	db := setupAppealServiceDB(t)
	svc := newAppealSvc(t, db, nil)
	order := seedRejectedOrder(t, db, 1, "REJECTED")

	_, err := svc.Submit(1, AppealSubmitRequest{OrderID: order.ID, ReasonCode: "NOT_A_CODE"})
	require.ErrorIs(t, err, ErrAppealInvalid)
}

func TestAppealService_GetMineForbidden(t *testing.T) {
	db := setupAppealServiceDB(t)
	svc := newAppealSvc(t, db, nil)
	order := seedRejectedOrder(t, db, 1, "REJECTED")
	a, err := svc.Submit(1, AppealSubmitRequest{OrderID: order.ID, ReasonCode: model.AppealReasonOther})
	require.NoError(t, err)

	_, err = svc.GetMine(a.ID, 999)
	require.ErrorIs(t, err, errcode.ErrForbiddenAccess)
}

func TestAppealService_ResolveHappyPathNotifies(t *testing.T) {
	db := setupAppealServiceDB(t)
	notifier := &fakeAppealNotifier{}
	svc := newAppealSvc(t, db, notifier)
	order := seedRejectedOrder(t, db, 1, "REJECTED")
	a, err := svc.Submit(1, AppealSubmitRequest{OrderID: order.ID, ReasonCode: model.AppealReasonOther})
	require.NoError(t, err)

	require.NoError(t, svc.Resolve(a.ID, 7, model.AppealResolved, "维持原判定"))
	require.Equal(t, 1, notifier.notifyCount)
	require.Equal(t, uint64(1), notifier.lastUser)
	require.Equal(t, "appeal_resolved", notifier.lastEvent)

	got, err := svc.GetMine(a.ID, 1)
	require.NoError(t, err)
	require.Equal(t, model.AppealResolved, got.Status)
	require.Equal(t, uint64(7), got.HandlerID)
}

func TestAppealService_ResolveIllegalTransition(t *testing.T) {
	db := setupAppealServiceDB(t)
	svc := newAppealSvc(t, db, nil)
	order := seedRejectedOrder(t, db, 1, "REJECTED")
	a, err := svc.Submit(1, AppealSubmitRequest{OrderID: order.ID, ReasonCode: model.AppealReasonOther})
	require.NoError(t, err)

	require.NoError(t, svc.Resolve(a.ID, 7, model.AppealClosed, "用户撤回"))
	// 终态 CLOSED 不可再迁出。
	require.ErrorIs(t, svc.Resolve(a.ID, 7, model.AppealResolved, "改判"), ErrAppealTransition)
}

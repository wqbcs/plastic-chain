package service

import (
	"errors"
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// 续期核销码 —— 测试意图
//
// 这句话必须成立：**续期是换码，不是续命**。
// 原码可能已经被截图发到群里，如果续期只是把过期时间往后推，等于让一串已经外流的
// 数字重新可用 10 分钟。所以这里所有断言都围绕「新码可用 / 老码立刻失效」写，
// 而不是只断言「返回了 200」。

func newRenewFixture(t *testing.T) (*recyclingService, *repository.RecyclingOrderRepository) {
	t.Helper()
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)

	svc := &recyclingService{
		recyclingRepo: recyclingRepo,
		userRepo:      userRepo,
		carbonRepo:    carbonRepo,
		pointsRepo:    pointsRepo,
		db:            db,
	}
	return svc, recyclingRepo
}

func seedPendingOrder(t *testing.T, repo *repository.RecyclingOrderRepository, userID uint64, code string, expiresAt time.Time) *model.RecyclingOrder {
	t.Helper()
	order := &model.RecyclingOrder{
		UserId:              userID,
		MaterialType:        "PET",
		WeightKg:            1.5,
		VerifyCode:          code,
		VerifyCodeExpiresAt: expiresAt,
		Status:              "PENDING_VERIFY",
		CarbonScore:         4.5,
		InfluencePoints:     11,
		CreatedAt:           time.Now(),
		UpdatedAt:           time.Now(),
	}
	if err := repo.Create(order); err != nil {
		t.Fatalf("seed order: %v", err)
	}
	return order
}

func TestRenewVerifyCode_RotatesCodeAndOldCodeDies(t *testing.T) {
	svc, repo := newRenewFixture(t)
	// 造一张「已经过期」的旧码，模拟用户走到点位时码已失效的真实情形。
	oldCode := "111111"
	order := seedPendingOrder(t, repo, 42, oldCode, time.Now().Add(-time.Minute))

	renewed, err := svc.RenewVerifyCode(42, order.ID)
	if err != nil {
		t.Fatalf("续期失败: %v", err)
	}

	if renewed.VerifyCode == oldCode {
		t.Fatal("续期必须换新码；沿用旧码等于让一张可能已外流的码继续有效")
	}
	if !renewed.VerifyCodeExpiresAt.After(time.Now()) {
		t.Fatalf("新码必须在未来有效，得到 %v", renewed.VerifyCodeExpiresAt)
	}

	// 落库校验：不能只改内存对象。
	var stored model.RecyclingOrder
	if err := svc.db.First(&stored, order.ID).Error; err != nil {
		t.Fatalf("查库失败: %v", err)
	}
	if stored.VerifyCode != renewed.VerifyCode {
		t.Fatalf("库里的码 %q 与返回值 %q 不一致", stored.VerifyCode, renewed.VerifyCode)
	}

	// 状态不能被顺手改掉：核销与否只由回收员决定。
	if stored.Status != "PENDING_VERIFY" {
		t.Fatalf("续期不该改状态，得到 %s", stored.Status)
	}

	// 老码必须查不到（FindByVerifyCode 是按码找单，这就是核销入口的查找路径）。
	if _, err := repo.FindByVerifyCode(oldCode); !errors.Is(err, errcode.ErrNotFound) {
		t.Fatalf("旧码仍然可查到订单，说明续期只是续命：err=%v", err)
	}
	if found, err := repo.FindByVerifyCode(renewed.VerifyCode); err != nil || found.ID != order.ID {
		t.Fatalf("新码查不到本订单: err=%v", err)
	}
}

func TestRenewVerifyCode_RejectsNonOwner(t *testing.T) {
	svc, repo := newRenewFixture(t)
	order := seedPendingOrder(t, repo, 42, "222222", time.Now().Add(time.Hour))

	if _, err := svc.RenewVerifyCode(7, order.ID); !errors.Is(err, errcode.ErrForbiddenAccess) {
		t.Fatalf("别人的订单必须 403 类错误，得到 %v", err)
	}

	// 拒绝之后码不能变：拒绝路径若顺手写了新码，攻击者仍能通过响应推断。
	var stored model.RecyclingOrder
	if err := svc.db.First(&stored, order.ID).Error; err != nil {
		t.Fatalf("查库失败: %v", err)
	}
	if stored.VerifyCode != "222222" {
		t.Fatalf("被拒绝的续期不得改动订单，库里的码变成 %q", stored.VerifyCode)
	}
}

func TestRenewVerifyCode_RejectsSettledOrders(t *testing.T) {
	for _, status := range []string{"VERIFIED", "REJECTED"} {
		t.Run(status, func(t *testing.T) {
			svc, repo := newRenewFixture(t)
			order := seedPendingOrder(t, repo, 42, "333333", time.Now().Add(time.Hour))
			if err := svc.db.Model(&model.RecyclingOrder{}).Where("id = ?", order.ID).
				Update("status", status).Error; err != nil {
				t.Fatalf("改状态失败: %v", err)
			}

			if _, err := svc.RenewVerifyCode(42, order.ID); !errors.Is(err, errcode.ErrOrderAlreadyVerified) {
				t.Fatalf("%s 的订单不应允许续期，得到 %v", status, err)
			}
		})
	}
}

func TestRenewVerifyCode_MissingOrder(t *testing.T) {
	svc, _ := newRenewFixture(t)
	if _, err := svc.RenewVerifyCode(42, 999999); !errors.Is(err, errcode.ErrNotFound) {
		t.Fatalf("不存在的订单应返回 ErrNotFound，得到 %v", err)
	}
}

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func setupExchangeOrderDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.ExchangeOrder{}))
	return db
}

func TestExchangeOrder_Create(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	order := &model.ExchangeOrder{UserID: 1, ItemID: 1, Quantity: 2, Status: "PENDING"}
	err := repo.Create(order)
	require.NoError(t, err)
	require.Greater(t, order.ID, uint64(0))
}

func TestExchangeOrder_FindByOrderNo(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	// Use repo.Create to get auto-generated order_no
	order := &model.ExchangeOrder{OrderNo: "ORD001", UserID: 1, ItemID: 1, Quantity: 1, Status: "PENDING"}
	err := repo.Create(order)
	require.NoError(t, err)

	got, err := repo.FindByOrderNo("ORD001")
	require.NoError(t, err)
	require.Equal(t, uint64(1), got.UserID)
}

func TestExchangeOrder_FindByOrderNo_NotFound(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	_, err := repo.FindByOrderNo("NOTEXIST")
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestExchangeOrder_ListByUserID(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	// Create orders using repo.Create to get auto-generated order_no
	db.Create(&model.ExchangeOrder{OrderNo: "ORD001", UserID: 1, Status: "PENDING"})
	db.Create(&model.ExchangeOrder{OrderNo: "ORD002", UserID: 1, Status: "COMPLETED"})
	db.Create(&model.ExchangeOrder{OrderNo: "ORD003", UserID: 2, Status: "PENDING"})

	orders, total, err := repo.ListByUserID(1, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, orders, 2)
}

func TestExchangeOrder_UpdateStatus(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	// Create order via repo.Create to get auto-generated order_no
	order := &model.ExchangeOrder{UserID: 1, ItemID: 1, Quantity: 1, Status: "PENDING"}
	err := repo.Create(order)
	require.NoError(t, err)

	err = repo.UpdateStatus(order.ID, "COMPLETED", nil)
	require.NoError(t, err)
}

func TestExchangeOrder_ListAll(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	for i := 0; i < 5; i++ {
		db.Create(&model.ExchangeOrder{OrderNo: "ALL00" + string(rune('1'+i)), UserID: 1, Status: "PENDING"})
	}

	orders, total, err := repo.ListAll(1, 3)
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
	require.Len(t, orders, 3)
}

func TestExchangeOrder_CountByStatus(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	db.Create(&model.ExchangeOrder{OrderNo: "P1", UserID: 1, Status: "PENDING"})
	db.Create(&model.ExchangeOrder{OrderNo: "P2", UserID: 1, Status: "PENDING"})
	db.Create(&model.ExchangeOrder{OrderNo: "C1", UserID: 1, Status: "COMPLETED"})

	count, err := repo.CountByStatus("PENDING")
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

func TestExchangeOrder_CountAll(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	db.Create(&model.ExchangeOrder{OrderNo: "CA1", UserID: 1, Status: "PENDING"})
	db.Create(&model.ExchangeOrder{OrderNo: "CA2", UserID: 1, Status: "COMPLETED"})

	count, err := repo.CountAll()
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

// ---------------------------------------------------------------------------
// CancelPendingForUser：状态闸门在 WHERE 里，0 行即失败（幂等与 IDOR 的唯一保证）
// ---------------------------------------------------------------------------

func TestExchangeOrder_CancelPendingForUser(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	order := &model.ExchangeOrder{UserID: 1, ItemID: 1, Quantity: 1, Status: "PENDING"}
	require.NoError(t, repo.Create(order))

	rows, err := repo.CancelPendingForUser(db, order.ID, 1)
	require.NoError(t, err)
	require.Equal(t, int64(1), rows)

	got, err := repo.FindByID(order.ID)
	require.NoError(t, err)
	require.Equal(t, "CANCELLED", got.Status)
}

// 归属不符：0 行，且订单状态不动 —— 这是跨账号 404 的底层事实。
func TestExchangeOrder_CancelPendingForUser_WrongUser(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	order := &model.ExchangeOrder{UserID: 1, ItemID: 1, Quantity: 1, Status: "PENDING"}
	require.NoError(t, repo.Create(order))

	rows, err := repo.CancelPendingForUser(db, order.ID, 2)
	require.NoError(t, err)
	require.Equal(t, int64(0), rows)

	got, err := repo.FindByID(order.ID)
	require.NoError(t, err)
	require.Equal(t, "PENDING", got.Status)
}

// 终态不符：重复取消 / 已 COMPLETED 都是 0 行 —— 这是 409 的底层事实。
func TestExchangeOrder_CancelPendingForUser_NotPending(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	order := &model.ExchangeOrder{UserID: 1, ItemID: 1, Quantity: 1, Status: "PENDING"}
	require.NoError(t, repo.Create(order))
	// repo.Create 会强制置为 PENDING（下单入口的唯一合法初始态），
	// 这里再直接改库模拟「已核销」的终态。
	require.NoError(t, db.Model(&model.ExchangeOrder{}).Where("id = ?", order.ID).
		Update("status", "COMPLETED").Error)

	rows, err := repo.CancelPendingForUser(db, order.ID, 1)
	require.NoError(t, err)
	require.Equal(t, int64(0), rows)
}

// queryCountLogger 只数 SQL 条数：每执行一条语句 Trace 调一次。
// 用它来证明「订单数增长不会导致查询数增长」，比断言日志文本来得稳。
type queryCountLogger struct{ count int }

func (l *queryCountLogger) LogMode(gormlogger.LogLevel) gormlogger.Interface { return l }
func (l *queryCountLogger) Info(context.Context, string, ...interface{})     {}
func (l *queryCountLogger) Warn(context.Context, string, ...interface{})     {}
func (l *queryCountLogger) Error(context.Context, string, ...interface{})    {}
func (l *queryCountLogger) Trace(context.Context, time.Time, func() (string, int64), error) {
	l.count++
}

func TestExchangeOrder_ListByUserIDEnriched_FixedTwoQueries(t *testing.T) {
	counter := &queryCountLogger{}
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: counter})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(
		&model.ExchangeOrder{}, &model.ExchangeItem{}, &model.RecoveryPoint{},
	))

	require.NoError(t, db.Create(&model.ExchangeItem{
		ID: 1, Name: "循环书立", ImageURL: "https://cdn.example.com/item.png",
		RequiredPoints: 50, StockQuantity: 10, SupplyType: model.SupplyTypePartnerPickup,
	}).Error)
	require.NoError(t, db.Create(&model.RecoveryPoint{
		ID: 1, Name: "一号自提点", Address: "测试路 1 号", Status: "ACTIVE",
	}).Error)

	// 同一用户 5 单，另一用户 2 单（后者不得出现在结果里）。
	for i := 0; i < 5; i++ {
		require.NoError(t, db.Create(&model.ExchangeOrder{
			OrderNo: fmt.Sprintf("ORD-U1-%d", i), UserID: 1, ItemID: 1, Quantity: 1,
			TotalPoints: 50, PickupPointID: 1, Status: "PENDING",
			SelfPickupCode: fmt.Sprintf("CODEU1%04d", i),
		}).Error)
	}
	for i := 0; i < 2; i++ {
		require.NoError(t, db.Create(&model.ExchangeOrder{
			OrderNo: fmt.Sprintf("ORD-U2-%d", i), UserID: 2, ItemID: 1, Quantity: 1,
			TotalPoints: 50, PickupPointID: 1, Status: "PENDING",
			SelfPickupCode: fmt.Sprintf("CODEU2%04d", i),
		}).Error)
	}

	repo := NewExchangeOrderRepository(db)

	counter.count = 0
	views, total, err := repo.ListByUserIDEnriched(1, 1, 2)
	require.NoError(t, err)
	require.Equal(t, 2, counter.count, "必须固定 2 条查询（count + join select），不得随订单数增长")
	require.Equal(t, int64(5), total)
	require.Len(t, views, 2)

	first := views[0]
	require.Equal(t, "循环书立", first.ItemName)
	require.Equal(t, "https://cdn.example.com/item.png", first.ItemImageURL)
	require.Equal(t, model.SupplyTypePartnerPickup, first.SupplyType)
	require.Equal(t, "一号自提点", first.PickupPointName)
	require.Equal(t, 50, first.TotalPoints)
	require.Equal(t, 1, first.Quantity)
	require.Equal(t, "PENDING", first.Status)
	require.NotEmpty(t, first.SelfPickupCode)

	// 第二页同样 2 条查询（查询数只与页数有关，与订单总数无关）。
	counter.count = 0
	_, _, err = repo.ListByUserIDEnriched(1, 3, 2)
	require.NoError(t, err)
	require.Equal(t, 2, counter.count)
}

// 商品/自提点被删后 LEFT JOIN 不应吞掉订单行，展示字段按 COALESCE 回空串。
func TestExchangeOrder_ListByUserIDEnriched_MissingRelations(t *testing.T) {
	db := setupExchangeOrderDB(t)
	require.NoError(t, db.AutoMigrate(&model.ExchangeItem{}, &model.RecoveryPoint{}))
	repo := NewExchangeOrderRepository(db)

	require.NoError(t, db.Create(&model.ExchangeOrder{
		OrderNo: "ORD-ORPHAN", UserID: 1, ItemID: 999, Quantity: 1, TotalPoints: 50,
		PickupPointID: 999, Status: "PENDING", SelfPickupCode: "ORPHANCODE01",
	}).Error)

	views, total, err := repo.ListByUserIDEnriched(1, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, views, 1)
	require.Equal(t, "", views[0].ItemName)
	require.Equal(t, "", views[0].ItemImageURL)
	require.Equal(t, "", views[0].SupplyType)
	require.Equal(t, "", views[0].PickupPointName)
	require.Equal(t, "ORD-ORPHAN", views[0].OrderNo)
}

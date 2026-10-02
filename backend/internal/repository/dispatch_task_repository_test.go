package repository

import (
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupDispatchTaskDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	err = db.AutoMigrate(&model.DispatchTask{})
	require.NoError(t, err)
	return db
}

func TestDispatchTask_Create(t *testing.T) {
	db := setupDispatchTaskDB(t)
	repo := NewDispatchTaskRepository(db)
	tk := &model.DispatchTask{
		SourceOrderID:   1,
		AssignedPointID: 10,
		Status:          "PENDING",
		SavedCarbonKg:   2.5,
	}
	err := repo.Create(tk)
	require.NoError(t, err)
	require.Greater(t, tk.ID, uint64(0))
}

func TestDispatchTask_FindByID_NotFound(t *testing.T) {
	db := setupDispatchTaskDB(t)
	repo := NewDispatchTaskRepository(db)
	_, err := repo.FindByID(999)
	require.Error(t, err)
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestDispatchTask_FindByID_Found(t *testing.T) {
	db := setupDispatchTaskDB(t)
	repo := NewDispatchTaskRepository(db)
	tk := &model.DispatchTask{SourceOrderID: 1, Status: "PENDING", SavedCarbonKg: 1.0}
	repo.Create(tk)
	found, err := repo.FindByID(tk.ID)
	require.NoError(t, err)
	require.Equal(t, tk.SourceOrderID, found.SourceOrderID)
}

func TestDispatchTask_FindByOrder(t *testing.T) {
	db := setupDispatchTaskDB(t)
	repo := NewDispatchTaskRepository(db)
	tk1 := &model.DispatchTask{SourceOrderID: 100, Status: "PENDING"}
	tk2 := &model.DispatchTask{SourceOrderID: 100, Status: "COMPLETED"}
	repo.Create(tk1)
	repo.Create(tk2)
	found, err := repo.FindByOrder(100)
	require.NoError(t, err)
	require.Equal(t, tk2.ID, found.ID)
}

func TestDispatchTask_FindByOrder_None(t *testing.T) {
	db := setupDispatchTaskDB(t)
	repo := NewDispatchTaskRepository(db)
	_, err := repo.FindByOrder(999)
	require.Error(t, err)
}

func TestDispatchTask_List(t *testing.T) {
	db := setupDispatchTaskDB(t)
	repo := NewDispatchTaskRepository(db)
	for i := 0; i < 5; i++ {
		tk := &model.DispatchTask{SourceOrderID: uint64(i), Status: "PENDING"}
		repo.Create(tk)
	}
	list, total, err := repo.List(1, 10, "")
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
	require.Len(t, list, 5)
}

func TestDispatchTask_List_FilterByStatus(t *testing.T) {
	db := setupDispatchTaskDB(t)
	repo := NewDispatchTaskRepository(db)
	repo.Create(&model.DispatchTask{Status: "PENDING"})
	repo.Create(&model.DispatchTask{Status: "COMPLETED"})
	list, total, err := repo.List(1, 10, "PENDING")
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, list, 1)
	require.Equal(t, "PENDING", list[0].Status)
}

func TestDispatchTask_UpdateColumns(t *testing.T) {
	db := setupDispatchTaskDB(t)
	repo := NewDispatchTaskRepository(db)
	tk := &model.DispatchTask{SourceOrderID: 1, Status: "PENDING"}
	repo.Create(tk)
	err := repo.UpdateColumns(tk.ID, map[string]interface{}{"status": "ASSIGNED"})
	require.NoError(t, err)
	found, _ := repo.FindByID(tk.ID)
	require.Equal(t, "ASSIGNED", found.Status)
}

func TestDispatchTask_CountAssignedTodayByPoint(t *testing.T) {
	db := setupDispatchTaskDB(t)
	repo := NewDispatchTaskRepository(db)
	now := time.Now()
	tk := &model.DispatchTask{SourceOrderID: 1, AssignedPointID: 10, Status: "ASSIGNED", CreatedAt: now}
	repo.Create(tk)
	count, err := repo.CountAssignedTodayByPoint(10)
	require.NoError(t, err)
	require.Greater(t, count, int64(0))
}

func TestDispatchTask_ListSavedCarbonRows(t *testing.T) {
	db := setupDispatchTaskDB(t)
	repo := NewDispatchTaskRepository(db)
	now := time.Now()
	tk := &model.DispatchTask{SourceOrderID: 1, Status: "COMPLETED", SavedCarbonKg: 3.0, CreatedAt: now}
	repo.Create(tk)
	from := now.Add(-24 * time.Hour).Format(time.RFC3339)
	to := now.Add(24 * time.Hour).Format(time.RFC3339)
	list, err := repo.ListSavedCarbonRows(from, to)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.InDelta(t, 3.0, list[0].SavedCarbonKg, 0.01)
}

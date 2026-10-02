package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSysConfigDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.SysConfig{}))
	return db
}

func TestSysConfig_GetByKey_Success(t *testing.T) {
	db := setupSysConfigDB(t)
	repo := NewSysConfigRepository(db)

	db.Create(&model.SysConfig{ConfigKey: "site_name", ConfigValue: "塑链平台", ConfigType: "STRING"})

	got, err := repo.GetByKey("site_name")
	require.NoError(t, err)
	require.Equal(t, "塑链平台", got.ConfigValue)
}

func TestSysConfig_GetByKey_NotFound(t *testing.T) {
	db := setupSysConfigDB(t)
	repo := NewSysConfigRepository(db)

	_, err := repo.GetByKey("nonexistent_key")
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestSysConfig_UpdateByKey(t *testing.T) {
	db := setupSysConfigDB(t)
	repo := NewSysConfigRepository(db)

	db.Create(&model.SysConfig{ConfigKey: "max_upload", ConfigValue: "10MB", ConfigType: "STRING"})

	err := repo.UpdateByKey("max_upload", "50MB")
	require.NoError(t, err)

	got, _ := repo.GetByKey("max_upload")
	require.Equal(t, "50MB", got.ConfigValue)
}

func TestSysConfig_ListAll(t *testing.T) {
	db := setupSysConfigDB(t)
	repo := NewSysConfigRepository(db)

	db.Create(&model.SysConfig{ConfigKey: "beta_feature", ConfigValue: "true", ConfigType: "BOOL"})
	db.Create(&model.SysConfig{ConfigKey: "max_upload", ConfigValue: "50MB", ConfigType: "STRING"})
	db.Create(&model.SysConfig{ConfigKey: "site_name", ConfigValue: "塑链平台", ConfigType: "STRING"})

	configs, err := repo.ListAll()
	require.NoError(t, err)
	require.Len(t, configs, 3)
	// Verify sorted by config_key ASC
	require.Equal(t, "beta_feature", configs[0].ConfigKey)
	require.Equal(t, "max_upload", configs[1].ConfigKey)
	require.Equal(t, "site_name", configs[2].ConfigKey)
}

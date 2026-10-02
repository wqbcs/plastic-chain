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

func setupUserDBForExtended(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	err = db.AutoMigrate(&model.User{})
	require.NoError(t, err)
	return db
}

func TestUser_FindByOpenID(t *testing.T) {
	db := setupUserDBForExtended(t)
	repo := NewUserRepository(db)
	user := &model.User{OpenID: "openid123", Nickname: "测试"}
	db.Create(user)
	found, err := repo.FindByOpenID("openid123")
	require.NoError(t, err)
	require.Equal(t, user.ID, found.ID)
}

func TestUser_FindByOpenID_NotFound(t *testing.T) {
	db := setupUserDBForExtended(t)
	repo := NewUserRepository(db)
	_, err := repo.FindByOpenID("nonexist")
	require.Error(t, err)
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestUser_FindByUserName(t *testing.T) {
	db := setupUserDBForExtended(t)
	repo := NewUserRepository(db)
	user := &model.User{OpenID: "openid123", Nickname: "测试用户名"}
	db.Create(user)
	found, err := repo.FindByUserName("openid123")
	require.NoError(t, err)
	require.Equal(t, user.ID, found.ID)
}

func TestUser_FindByInviteCode(t *testing.T) {
	db := setupUserDBForExtended(t)
	repo := NewUserRepository(db)
	user := &model.User{OpenID: "openid123", InviteCode: "INVITE123"}
	db.Create(user)
	found, err := repo.FindByInviteCode("INVITE123")
	require.NoError(t, err)
	require.Equal(t, user.ID, found.ID)
}

func TestUser_Update(t *testing.T) {
	db := setupUserDBForExtended(t)
	repo := NewUserRepository(db)
	user := &model.User{OpenID: "openid123", Nickname: "原昵称"}
	db.Create(user)
	err := repo.Update(user.ID, map[string]interface{}{"nickname": "新昵称"})
	require.NoError(t, err)
	found, _ := repo.FindByID(user.ID)
	require.Equal(t, "新昵称", found.Nickname)
}

func TestUser_CountAll(t *testing.T) {
	db := setupUserDBForExtended(t)
	repo := NewUserRepository(db)
	db.Create(&model.User{OpenID: "u1", InviteCode: "code1"})
	db.Create(&model.User{OpenID: "u2", InviteCode: "code2"})
	count, err := repo.CountAll()
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

func TestUser_RegistrationTimestamps(t *testing.T) {
	db := setupUserDBForExtended(t)
	repo := NewUserRepository(db)
	now := time.Now()
	db.Create(&model.User{OpenID: "u1", InviteCode: "code1", CreatedAt: now})
	db.Create(&model.User{OpenID: "u2", InviteCode: "code2", CreatedAt: now.Add(24 * time.Hour)})
	start := now.Add(-24 * time.Hour)
	end := now.Add(48 * time.Hour)
	timestamps, err := repo.RegistrationTimestamps(start, end)
	require.NoError(t, err)
	require.Len(t, timestamps, 2)
}

func TestUser_ListByRole(t *testing.T) {
	db := setupUserDBForExtended(t)
	repo := NewUserRepository(db)
	db.Create(&model.User{OpenID: "u1", InviteCode: "code1", Role: "ADMIN"})
	db.Create(&model.User{OpenID: "u2", InviteCode: "code2", Role: "USER"})
	db.Create(&model.User{OpenID: "u3", InviteCode: "code3", Role: "ADMIN"})
	users, err := repo.ListByRole("ADMIN")
	require.NoError(t, err)
	require.Len(t, users, 2)
}

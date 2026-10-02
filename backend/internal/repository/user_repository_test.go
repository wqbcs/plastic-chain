package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupUserDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}))
	return db
}

func TestUser_Create(t *testing.T) {
	db := setupUserDB(t)
	repo := NewUserRepository(db)

	user := &model.User{OpenID: "test_openid", Nickname: "Test User", PointsBalance: 100}
	require.NoError(t, repo.Create(user))
	require.NotZero(t, user.ID)
	require.NotEmpty(t, user.InviteCode)
}

func TestUser_FindByID_Success(t *testing.T) {
	db := setupUserDB(t)
	repo := NewUserRepository(db)

	user := &model.User{OpenID: "test_openid2", Nickname: "User2", PointsBalance: 50}
	require.NoError(t, repo.Create(user))

	got, err := repo.FindByID(user.ID)
	require.NoError(t, err)
	require.Equal(t, user.ID, got.ID)
	require.Equal(t, "User2", got.Nickname)
}

func TestUser_FindByID_NotFound(t *testing.T) {
	db := setupUserDB(t)
	repo := NewUserRepository(db)

	_, err := repo.FindByID(99999)
	require.Error(t, err)
}

func TestUser_ListPaginated(t *testing.T) {
	db := setupUserDB(t)
	repo := NewUserRepository(db)

	for i := 0; i < 5; i++ {
		repo.Create(&model.User{OpenID: "openid_test_" + string(rune('0'+i)), Nickname: "User", PointsBalance: 10})
	}

	users, total, err := repo.List(dto.ListQuery{Page: 1, PageSize: 3})
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, int64(5))
	require.Len(t, users, 3)
}

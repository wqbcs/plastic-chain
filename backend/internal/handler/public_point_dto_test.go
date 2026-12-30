package handler

import (
	"encoding/json"
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPublicPoints_Empty 空入参返回长度 0 的切片（非 nil 也不 panic）。
func TestPublicPoints_Empty(t *testing.T) {
	assert.Len(t, publicPoints(nil), 0)
	assert.Len(t, publicPoints([]model.RecoveryPoint{}), 0)
}

// TestPublicPoints_MapsAndDropsSensitive 映射公开字段；运营侧负责人账号/手机号
// 在 DTO 类型上不存在，JSON 序列化不得穿透到 C 端。
func TestPublicPoints_MapsAndDropsSensitive(t *testing.T) {
	point := model.RecoveryPoint{
		ID:            7,
		Name:          "兰工坪东门",
		Address:       "兰工坪路 287 号",
		ContactPhone:  "13800000000",
		ManagerUserID: 42,
		Status:        "ACTIVE",
	}

	out := publicPoints([]model.RecoveryPoint{point})
	require.Len(t, out, 1)
	assert.Equal(t, uint64(7), out[0].ID)
	assert.Equal(t, "兰工坪东门", out[0].Name)
	assert.Equal(t, "兰工坪路 287 号", out[0].Address)
	// 手机号 + 账号同时配齐 → HasVerifier 派生 VerifierReady=true。
	assert.True(t, out[0].VerifierReady)

	raw, err := json.Marshal(out[0])
	require.NoError(t, err)
	var keys map[string]any
	require.NoError(t, json.Unmarshal(raw, &keys))
	_, hasPhone := keys["contact_phone"]
	_, hasManager := keys["manager_user_id"]
	assert.False(t, hasPhone, "contact_phone 不得序列化到 C 端 DTO")
	assert.False(t, hasManager, "manager_user_id 不得序列化到 C 端 DTO")
}

// TestPublicPointsWithDist_PreservesDistanceNil 无坐标入参时距离必须是 null 指针，
// 不能退化成 0——0 会被前端排到第一位，变成「就在你脚下」的假信息。
func TestPublicPointsWithDist_PreservesDistanceNil(t *testing.T) {
	in := []service.RecoveryPointWithDist{
		{RecoveryPoint: model.RecoveryPoint{ID: 1, Name: "无坐标点位"}, DistanceM: nil},
	}

	out := publicPointsWithDist(in)
	require.Len(t, out, 1)
	assert.Nil(t, out[0].DistanceM)

	raw, err := json.Marshal(out[0])
	require.NoError(t, err)
	var keys map[string]any
	require.NoError(t, json.Unmarshal(raw, &keys))
	assert.Nil(t, keys["distance_m"], "无坐标时 distance_m 必须为 null")
}

// TestPublicPointsWithDist_PreservesDistanceValue 有坐标算出的距离指针原样保留。
func TestPublicPointsWithDist_PreservesDistanceValue(t *testing.T) {
	dist := 1234.5
	in := []service.RecoveryPointWithDist{
		{RecoveryPoint: model.RecoveryPoint{ID: 2, Name: "有坐标点位"}, DistanceM: &dist},
	}

	out := publicPointsWithDist(in)
	require.Len(t, out, 1)
	require.NotNil(t, out[0].DistanceM)
	assert.Equal(t, 1234.5, *out[0].DistanceM)
	assert.Equal(t, uint64(2), out[0].ID)
}

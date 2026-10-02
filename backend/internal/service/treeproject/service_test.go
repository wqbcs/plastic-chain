package treeproject

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
)

func TestNewService(t *testing.T) {
	svc := NewService()
	require.NotNil(t, svc)
}

func TestListProjects(t *testing.T) {
	svc := NewService()
	projects, err := svc.ListProjects()
	require.NoError(t, err)
	require.Greater(t, len(projects), 0)
	require.Equal(t, "NM-ALASHAN-001", projects[0].ProjectCode)
	require.Equal(t, model.TreeProjectActive, projects[0].Status)
}

func TestGetProject_Found(t *testing.T) {
	svc := NewService()
	project, err := svc.GetProject(1)
	require.NoError(t, err)
	require.Equal(t, "NM-ALASHAN-001", project.ProjectCode)
	require.Equal(t, "阿拉善梭梭树种植项目", project.Name)
}

func TestGetProject_NotFound(t *testing.T) {
	svc := NewService()
	_, err := svc.GetProject(999)
	require.Error(t, err)
	require.Contains(t, err.Error(), "not found")
}

func TestPlantTree_Success(t *testing.T) {
	svc := NewService()
	planting, err := svc.PlantTree(1, 1, 5, 25.0)
	require.NoError(t, err)
	require.NotNil(t, planting)
	require.Equal(t, uint64(1), planting.UserID)
	require.Equal(t, 5, planting.TreesPlanted)
	require.Equal(t, 25.0, planting.CostYuan)
}

func TestPlantTree_InvalidTrees(t *testing.T) {
	svc := NewService()
	_, err := svc.PlantTree(1, 1, 0, 25.0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "positive")
}

func TestPlantTree_InvalidCost(t *testing.T) {
	svc := NewService()
	_, err := svc.PlantTree(1, 1, 5, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "positive")
}

func TestGetUserPlantings(t *testing.T) {
	svc := NewService()
	plantings, err := svc.GetUserPlantings(1)
	require.NoError(t, err)
	require.Empty(t, plantings)
}

func TestGetUserImpactStats(t *testing.T) {
	svc := NewService()
	stats, err := svc.GetUserImpactStats(1)
	require.NoError(t, err)
	require.NotNil(t, stats)
	require.Equal(t, uint64(1), stats.UserID)
	require.Greater(t, stats.TotalTreesPlanted, int64(0))
}

func TestRecordCreditTransaction_Nil(t *testing.T) {
	svc := NewService()
	err := svc.RecordCreditTransaction(nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "nil")
}

func TestRecordCreditTransaction_Success(t *testing.T) {
	svc := NewService()
	tx := &model.CarbonCreditTransaction{
		UserID:          1,
		TransactionType: model.TransactionPlanetUnlock,
		CreditsUsed:     10.0,
		CreditsBefore:   100.0,
		CreditsAfter:    90.0,
		RewardType:      model.RewardTypeTreePlanting,
		RewardID:        1,
		Amount:          5.0,
		Currency:        "CNY",
	}
	err := svc.RecordCreditTransaction(tx)
	require.NoError(t, err)
}

func TestGetUserCreditTransactions(t *testing.T) {
	svc := NewService()
	txns, err := svc.GetUserCreditTransactions(1)
	require.NoError(t, err)
	require.Empty(t, txns)
}

func TestUpdateProjectProgress(t *testing.T) {
	svc := NewService()
	err := svc.UpdateProjectProgress(1, 100, 75.0)
	require.NoError(t, err)
}

func TestUpdateProjectProgress_EmptyID(t *testing.T) {
	svc := NewService()
	err := svc.UpdateProjectProgress(0, 100, 75.0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "required")
}

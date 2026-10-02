package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newCarbonService(t *testing.T, db *gorm.DB) CarbonService {
	t.Helper()
	return NewCarbonService(repository.NewCarbonRepository(db))
}

func TestCarbonService_Export(t *testing.T) {
	db := setupTestDB(t)
	svc := newCarbonService(t, db)
	// Insert some coefficients
	coeffs := []model.CarbonCoefficient{
		{MaterialType: "PET", RecycleReductionFactor: 3.06, Source: "TIANGONG", FactorUnit: "kgCO2e/kg", StandardVersion: "v1.0"},
		{MaterialType: "HDPE", RecycleReductionFactor: 2.67, Source: "BUILTIN", FactorUnit: "kgCO2e/kg", StandardVersion: "v1.0"},
	}
	for _, c := range coeffs {
		require.NoError(t, svc.Upsert(&c))
	}
	exported, err := svc.Export()
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(exported), 2)
}

func TestCarbonService_ListMethodology(t *testing.T) {
	db := setupTestDB(t)
	svc := newCarbonService(t, db)
	// Insert active coefficients
	coeffs := []model.CarbonCoefficient{
		{MaterialType: "PET", RecycleReductionFactor: 3.06, Source: "TIANGONG", FactorUnit: "kgCO2e/kg", StandardVersion: "v2.0", IsActive: true},
		{MaterialType: "HDPE", RecycleReductionFactor: 2.67, Source: "BUILTIN", FactorUnit: "kgCO2e/kg", StandardVersion: "v1.0", IsActive: true},
		{MaterialType: "PVC", RecycleReductionFactor: 2.71, Source: "CUSTOM", FactorUnit: "kgCO2e/kg", StandardVersion: "v1.0", IsActive: false},
	}
	for _, c := range coeffs {
		require.NoError(t, svc.Upsert(&c))
	}
	methods, err := svc.ListMethodology()
	require.NoError(t, err)
	// Should only return active ones
	require.GreaterOrEqual(t, len(methods), 2)
	for _, m := range methods {
		require.True(t, m.IsActive)
	}
}

func TestCarbonService_Export_Empty(t *testing.T) {
	db := setupTestDB(t)
	svc := newCarbonService(t, db)
	exported, err := svc.Export()
	require.NoError(t, err)
	require.Len(t, exported, 0)
}

func TestCarbonService_ListMethodology_Empty(t *testing.T) {
	db := setupTestDB(t)
	svc := newCarbonService(t, db)
	methods, err := svc.ListMethodology()
	require.NoError(t, err)
	require.Len(t, methods, 0)
}

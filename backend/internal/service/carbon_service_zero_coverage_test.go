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
	coeffs := []model.CarbonCoefficient{
		{MaterialType: "PET", RecycleReductionFactor: 3.06, Source: "TIANGONG", FactorUnit: "kgCO2e/kg", StandardVersion: "v1.0"},
		{MaterialType: "HDPE", RecycleReductionFactor: 2.67, Source: "BUILTIN", FactorUnit: "kgCO2e/kg", StandardVersion: "v1.0"},
	}
	for _, c := range coeffs {
		require.NoError(t, svc.Upsert(&c))
	}
	exported, err := svc.Export()
	require.NoError(t, err)
	require.Len(t, exported, 2, "fresh DB: Export returns exactly the 2 upserted coefficients")
}

func TestCarbonService_ListMethodology(t *testing.T) {
	db := setupTestDB(t)
	svc := newCarbonService(t, db)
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
	// Only the 2 active coefficients are returned; the inactive PVC is excluded.
	require.Len(t, methods, 2)
	got := make(map[string]bool)
	for _, m := range methods {
		require.True(t, m.IsActive, "ListMethodology must return only active coefficients")
		got[m.MaterialType] = true
	}
	require.True(t, got["PET"], "active PET must be present")
	require.True(t, got["HDPE"], "active HDPE must be present")
	require.False(t, got["PVC"], "inactive PVC must be excluded")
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

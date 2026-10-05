package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/domain/dpp"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// seedProductBOM writes a valid BOM for a product code so the 履历 material
// block has something to surface.
func seedProductBOM(t *testing.T, db *gorm.DB, code, name string) {
	t.Helper()
	bom := &model.ProductBOM{ProductCode: code, ProductName: name}
	require.NoError(t, bom.SetItems([]model.BOMItemRow{
		{
			MaterialClass:      string(dpp.MatPP),
			MaterialName:       "再生聚丙烯",
			MassGrams:          400,
			RecycledContentPct: 100,
			Recyclability:      string(dpp.GradeA),
			Substances:         []string{string(dpp.SubHeavyMetals)},
			Origin:             "RECYCLED",
		},
		{
			MaterialClass:      string(dpp.MatPET),
			MaterialName:       "再生聚对苯二甲酸乙二醇酯",
			MassGrams:          600,
			RecycledContentPct: 50,
			Recyclability:      string(dpp.GradeE),
			Origin:             "RECYCLED",
		},
	}))
	require.NoError(t, repository.NewProductBOMRepository(db).Upsert(bom))
}

// TestSourceProduct_MaterialSurfacesOnLiumi verifies F6: the 履历 page surfaces
// the verifiable material-truth block (composition, recycled content, worst
// recyclability, substance union) derived from the product's own BOM.
func TestSourceProduct_MaterialSurfacesOnLiumi(t *testing.T) {
	db, productRepo, sourceRepo, carbonRepo := newSourceServiceTestDB(t)

	product := &model.Product{
		UniqueCode:   "TRACE-BOM",
		MaterialType: "PP/PET",
		ProductName:  "循环单元板",
		Status:       "AVAILABLE",
	}
	require.NoError(t, db.Create(product).Error)
	seedProductBOM(t, db, "TRACE-BOM", "循环单元板")

	svc := NewSourceProductService(
		productRepo,
		repository.NewProductionBatchRepository(db),
		repository.NewOrganizationRepository(db),
		sourceRepo,
		&mockOrgCertForSource{},
		carbonRepo,
		repository.NewProductBOMRepository(db),
	)

	view, err := svc.GetSourceProduct("TRACE-BOM")
	require.NoError(t, err)
	require.NotNil(t, view)

	mat := view.Material
	require.NotNil(t, mat, "material block must surface on the 履历 page")
	assert.True(t, mat.Available)
	assert.Equal(t, "循环单元板", mat.ProductName)

	// Deterministic mass-weighted composition (kills any rounding mutant).
	assert.Equal(t, 1000.0, mat.TotalMassGrams)
	assert.InDelta(t, 40.0, mat.MaterialPcts["PP"], 1e-6)
	assert.InDelta(t, 60.0, mat.MaterialPcts["PET"], 1e-6)
	assert.InDelta(t, 70.0, mat.RecycledContentPct, 1e-6)

	// Worst component binds recyclability → not recyclable under ESPR bar.
	assert.Equal(t, string(dpp.GradeE), mat.WorstRecyclability)
	assert.False(t, mat.IsRecyclable)

	// Substance union across items.
	assert.Equal(t, []string{string(dpp.SubHeavyMetals)}, mat.Substances)

	// EN 18219 / ESPR baseline validation passes on a valid BOM.
	assert.Empty(t, mat.ValidationIssues)

	// Per-item breakdown is surfaced under the composition summary.
	require.Len(t, mat.Items, 2)
	assert.Equal(t, "PP", mat.Items[0].MaterialClass)
	assert.Equal(t, 400.0, mat.Items[0].MassGrams)
}

// TestSourceProduct_MaterialAbsentWhenNoBOM confirms the 履历 page degrades
// gracefully: when no BOM has been declared, Material is nil (not an error, not
// an empty block). This is the honest "no material declaration" state.
func TestSourceProduct_MaterialAbsentWhenNoBOM(t *testing.T) {
	db, productRepo, sourceRepo, carbonRepo := newSourceServiceTestDB(t)

	product := &model.Product{UniqueCode: "TRACE-NOBOM", ProductName: "无BOM", Status: "AVAILABLE"}
	require.NoError(t, db.Create(product).Error)

	svc := NewSourceProductService(
		productRepo,
		repository.NewProductionBatchRepository(db),
		repository.NewOrganizationRepository(db),
		sourceRepo,
		&mockOrgCertForSource{},
		carbonRepo,
		repository.NewProductBOMRepository(db),
	)

	view, err := svc.GetSourceProduct("TRACE-NOBOM")
	require.NoError(t, err)
	assert.Nil(t, view.Material, "no BOM declared → Material must be nil, not a fake block")
}

// TestSourceProduct_MaterialNilRepoSafe confirms nil-safe wiring: a service
// built without a BOM repository (legacy callers) still builds a full view.
func TestSourceProduct_MaterialNilRepoSafe(t *testing.T) {
	db, productRepo, sourceRepo, carbonRepo := newSourceServiceTestDB(t)

	product := &model.Product{UniqueCode: "TRACE-NILREPO", ProductName: "nil", Status: "AVAILABLE"}
	require.NoError(t, db.Create(product).Error)

	// bomRepo = nil → buildMaterial returns nil without a panic.
	svc := NewSourceProductService(
		productRepo,
		repository.NewProductionBatchRepository(db),
		repository.NewOrganizationRepository(db),
		sourceRepo,
		&mockOrgCertForSource{},
		carbonRepo,
		nil,
	)

	view, err := svc.GetSourceProduct("TRACE-NILREPO")
	require.NoError(t, err)
	assert.Nil(t, view.Material)
}

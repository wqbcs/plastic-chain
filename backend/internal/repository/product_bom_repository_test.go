package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/domain/dpp"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupProductBOMDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ProductBOM{}))
	return db
}

// upsertBOM fixture: two-item BOM that yields a deterministic, non-trivial
// composition (mass-weighted percentages, worst-recyclability binding to E,
// substance union).
func upsertBOM(t *testing.T, db *gorm.DB, code, name string) *model.ProductBOM {
	t.Helper()
	bom := &model.ProductBOM{
		ProductCode: code,
		ProductName: name,
	}
	items := []model.BOMItemRow{
		{MaterialClass: string(dpp.MatPP), MaterialName: "再生聚丙烯", MassGrams: 400, RecycledContentPct: 100, Recyclability: string(dpp.GradeA), Substances: []string{string(dpp.SubHeavyMetals)}, Origin: "RECYCLED"},
		{MaterialClass: string(dpp.MatPET), MaterialName: "再生聚对苯二甲酸乙二醇酯", MassGrams: 600, RecycledContentPct: 50, Recyclability: string(dpp.GradeE), Origin: "RECYCLED"},
	}
	require.NoError(t, bom.SetItems(items))
	require.NoError(t, NewProductBOMRepository(db).Upsert(bom))
	return bom
}

func TestProductBOM_UpsertAndFind(t *testing.T) {
	db := setupProductBOMDB(t)
	repo := NewProductBOMRepository(db)
	created := upsertBOM(t, db, "P-1", "循环单元板")
	require.NotZero(t, created.ID)

	got, err := repo.FindByProductCode("P-1")
	require.NoError(t, err)
	require.Equal(t, "P-1", got.ProductCode)

	// Round-trip the serialized items.
	rows, err := got.Items()
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Equal(t, string(dpp.MatPP), rows[0].MaterialClass)
	require.Equal(t, 400.0, rows[0].MassGrams)
	require.Equal(t, []string{string(dpp.SubHeavyMetals)}, rows[0].Substances)
}

func TestProductBOM_UpsertIsIdempotent(t *testing.T) {
	db := setupProductBOMDB(t)
	repo := NewProductBOMRepository(db)

	upsertBOM(t, db, "P-1", "v1")
	upsertBOM(t, db, "P-1", "v2")

	// product_code is uniqueIndex; a second upsert must update, not duplicate.
	var n int64
	require.NoError(t, db.Model(&model.ProductBOM{}).Where("product_code = ?", "P-1").Count(&n).Error)
	require.Equal(t, int64(1), n)
	got, err := repo.FindByProductCode("P-1")
	require.NoError(t, err)
	require.Equal(t, "v2", got.ProductName)
}

func TestProductBOM_GetForProduct_Composition(t *testing.T) {
	db := setupProductBOMDB(t)
	repo := NewProductBOMRepository(db)
	upsertBOM(t, db, "P-1", "循环单元板")

	bom, err := repo.GetForProduct("P-1")
	require.NoError(t, err)
	require.NotNil(t, bom)

	comp, err := bom.ComputeComposition()
	require.NoError(t, err)
	// 400g PP + 600g PET = 1000g total; PP is 40%, PET is 60%.
	require.Equal(t, 1000.0, comp.TotalMassGrams)
	require.InDelta(t, 40.0, comp.MaterialPcts[dpp.MatPP], 1e-6)
	require.InDelta(t, 60.0, comp.MaterialPcts[dpp.MatPET], 1e-6)
	// Recycled content: (400*100% + 600*50%) / 1000 = (400+300)/1000 = 70%.
	require.InDelta(t, 70.0, comp.RecycledContentPct, 1e-6)
	// Worst component binds recyclability: PET is grade E.
	require.Equal(t, dpp.GradeE, comp.WorstRecyclability)
	// Union of substances: only the PP item declares HEAVY_METALS.
	require.Equal(t, []dpp.Substance{dpp.SubHeavyMetals}, comp.Substances)
	// E is not recyclable, so the whole product fails the ESPR bar.
	require.False(t, comp.IsRecyclable())
}

func TestProductBOM_GetForProduct_NotDeclared(t *testing.T) {
	db := setupProductBOMDB(t)
	repo := NewProductBOMRepository(db)

	// No BOM row exists for P-9: GetForProduct must return (nil, nil) so the
	// 履历 page degrades to "no material declaration" instead of erroring.
	bom, err := repo.GetForProduct("P-9")
	require.NoError(t, err)
	require.Nil(t, bom)
}

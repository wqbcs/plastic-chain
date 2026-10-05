package repository

import (
	"github.com/plastic-chain/backend/internal/domain/dpp"
	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ProductBOMRepository persists and resolves the structured BOM for each
// product. The mass-weighted composition math lives in the pure domain/dpp
// package; this repository only handles persistence and the row→domain mapping.
type ProductBOMRepository struct {
	*BaseRepository
}

func NewProductBOMRepository(db *gorm.DB) *ProductBOMRepository {
	return &ProductBOMRepository{NewBaseRepository(db)}
}

// Upsert writes a product BOM, replacing any existing row for the same
// product_code (the BOM is keyed 1:1 to a product). OnConflict targets
// product_code so a resubmission updates rather than duplicates.
func (r *ProductBOMRepository) Upsert(bom *model.ProductBOM) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "product_code"}},
		DoUpdates: clause.AssignmentColumns([]string{"product_name", "items_json", "updated_at"}),
	}).Create(bom).Error
}

// FindByProductCode returns the BOM for a product code, or gorm.ErrRecordNotFound.
func (r *ProductBOMRepository) FindByProductCode(code string) (*model.ProductBOM, error) {
	var bom model.ProductBOM
	if err := r.db.Where("product_code = ?", code).First(&bom).Error; err != nil {
		return nil, err
	}
	return &bom, nil
}

// toDomainBOM maps a persisted ProductBOM into the pure domain model so the
// composition math (mass-weighted, worst-recyclability binding) lives in one
// testable place. Field mapping is explicit; the domain model independently
// enforces invariants (known material class, positive mass, A–E grade) via
// Validate / ComputeComposition.
func toDomainBOM(bom *model.ProductBOM) (*dpp.ProductBOM, error) {
	rows, err := bom.Items()
	if err != nil {
		return nil, err
	}
	items := make([]dpp.BOMItem, 0, len(rows))
	for _, row := range rows {
		subs := make([]dpp.Substance, 0, len(row.Substances))
		for _, s := range row.Substances {
			subs = append(subs, dpp.Substance(s))
		}
		items = append(items, dpp.BOMItem{
			MaterialClass:      dpp.MaterialClass(row.MaterialClass),
			MaterialName:       row.MaterialName,
			MassGrams:          row.MassGrams,
			RecycledContentPct: row.RecycledContentPct,
			Recyclability:      dpp.RecyclabilityGrade(row.Recyclability),
			Substances:         subs,
			Origin:             row.Origin,
		})
	}
	return &dpp.ProductBOM{
		UPI:         dpp.UPI{Value: bom.ProductCode},
		ProductName: bom.ProductName,
		Items:       items,
	}, nil
}

// GetForProduct returns the full domain BOM (items included) for a product code,
// or (nil, nil) when no BOM has been declared. The caller renders "no material
// declaration" rather than erroring — the 履历 page must stay available even for
// products whose BOM has not been entered yet. A non-nil error is reserved for
// DB / parse failures.
func (r *ProductBOMRepository) GetForProduct(code string) (*dpp.ProductBOM, error) {
	bom, err := r.FindByProductCode(code)
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toDomainBOM(bom)
}

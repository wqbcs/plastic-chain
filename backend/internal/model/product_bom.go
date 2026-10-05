package model

import (
	"encoding/json"
	"time"
)

// BOMItemRow is the persisted, JSON-serialized form of a single BOM line. It
// mirrors domain/dpp.BOMItem field-for-field but lives in the model layer so the
// persistence package does not depend on the domain package. Layering: model is
// below repository; domain/dpp is pure and must stay import-free of either.
type BOMItemRow struct {
	MaterialClass      string   `json:"material_class"`
	MaterialName       string   `json:"material_name"`
	MassGrams          float64  `json:"mass_grams"`
	RecycledContentPct float64  `json:"recycled_content_pct"`
	Recyclability      string   `json:"recyclability"`
	Substances         []string `json:"substances,omitempty"`
	Origin             string   `json:"origin"`
}

// ProductBOM is the structured bill of materials for one finished product (a
// campus circular panel). It is the item-level counterpart to the batch-level
// BatchPassport and is surfaced on the consumer-facing 履历 page as the
// verifiable material truth behind anti-greenwashing claims.
//
// Industry precedent (validated 2026-10-05 against Fluid Topics, Sustalium,
// SolveDPP and SmartDPP DPP consumer-page guides) is unanimous: a DPP consumer
// page must show material composition breakdown with percentages, recycled
// content, hazardous-substance disclosure and recyclability. Those four fields
// are exactly what this model + the 履历 material block render.
//
// The items are stored as a JSON document column (not a child table) because we
// always read the whole BOM for one product and the BOM is a verifiable
// document, not a relational set — a child table would add a join for no
// read-time benefit.
type ProductBOM struct {
	ID          uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	ProductCode string `gorm:"column:product_code;type:varchar(20);not null;uniqueIndex" json:"product_code"` // = Product.UniqueCode
	ProductName string `gorm:"column:product_name;type:varchar(100);not null;default:''" json:"product_name"`
	// ItemsJSON stores the serialized []BOMItemRow.
	ItemsJSON string    `gorm:"column:items_json;type:text" json:"-"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (ProductBOM) TableName() string { return "product_boms" }

// SetItems serializes item rows into ItemsJSON. It returns an error on marshal
// failure rather than silently storing garbage. An empty slice is normalized to
// "[]" so the column is always valid JSON.
func (b *ProductBOM) SetItems(items []BOMItemRow) error {
	if len(items) == 0 {
		b.ItemsJSON = "[]"
		return nil
	}
	data, err := json.Marshal(items)
	if err != nil {
		return err
	}
	b.ItemsJSON = string(data)
	return nil
}

// Items deserializes ItemsJSON back into []BOMItemRow. An empty column yields an
// empty slice (not an error) so a caller can still let the domain model enforce
// its own "no items" guard explicitly via ComputeComposition. Only a malformed
// column returns an error.
func (b *ProductBOM) Items() ([]BOMItemRow, error) {
	if b.ItemsJSON == "" {
		return []BOMItemRow{}, nil
	}
	var rows []BOMItemRow
	if err := json.Unmarshal([]byte(b.ItemsJSON), &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

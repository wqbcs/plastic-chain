// Package bom provides Bill of Materials parsing and material composition analysis.
package bom

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// MaterialClass represents a material classification category.
type MaterialClass string

const (
	MaterialClassPE       MaterialClass = "PE"
	MaterialClassPP       MaterialClass = "PP"
	MaterialClassPET      MaterialClass = "PET"
	MaterialClassPS       MaterialClass = "PS"
	MaterialClassPVC      MaterialClass = "PVC"
	MaterialClassABS      MaterialClass = "ABS"
	MaterialClassPC       MaterialClass = "PC"
	MaterialClassPA       MaterialClass = "PA"
	MaterialClassPLA      MaterialClass = "PLA"
	MaterialClassOther    MaterialClass = "OTHER"
)

// BOMItem represents a single line item in a BOM.
type BOMItem struct {
	ItemID       string      `json:"item_id"`
	Description  string      `json:"description"`
	Material     string      `json:"material"`
	MaterialClass MaterialClass `json:"material_class,omitempty"`
	Quantity     float64     `json:"quantity"`
	Unit         string      `json:"unit"`
	Percentage   float64     `json:"percentage,omitempty"`
	RecycledContent float64  `json:"recycled_content,omitempty"` // %
	CostPerUnit  float64     `json:"cost_per_unit,omitempty"`
	Source       string      `json:"source"` // "manual", "csv", "excel", "xml"
	Notes        string      `json:"notes,omitempty"`
}

// BOMDocument represents a complete Bill of Materials document.
type BOMDocument struct {
	ID            uint64      `json:"id"`
	TenantID      uint64      `json:"tenant_id"`
	ProductName   string      `json:"product_name"`
	SKU           string      `json:"sku"`
	Version       string      `json:"version"`
	SourceFile    string      `json:"source_file,omitempty"`
	SourceFormat  string      `json:"source_format"` // "csv", "json", "xml", "excel"
	Items         []BOMItem   `json:"items"`
	Status        string      `json:"status"` // "parsed", "validated", "rejected"
	ValidationIssues []string `json:"validation_issues,omitempty"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
}

// MaterialComposition aggregates material percentage totals.
type MaterialComposition struct {
	ID            uint64                  `json:"id"`
	TenantID      uint64                  `json:"tenant_id"`
	ProductName   string                  `json:"product_name"`
	SKU           string                  `json:"sku"`
	MaterialPcts  map[MaterialClass]float64 `json:"material_pcts"`
	TotalRecycled float64                 `json:"total_recycled_pct"`
	TotalWeightKg float64                 `json:"total_weight_kg"`
	SourceBOMID   uint64                  `json:"source_bom_id"`
	ComputedAt    time.Time               `json:"computed_at"`
}

// ParsingResult captures the outcome of a BOM parse operation.
type ParsingResult struct {
	Success      bool         `json:"success"`
	ItemCount    int          `json:"item_count"`
	Items        []BOMItem    `json:"items,omitempty"`
	Errors       []string     `json:"errors,omitempty"`
	Warnings     []string     `json:"warnings,omitempty"`
	Composition  *MaterialComposition `json:"composition,omitempty"`
}

// Service defines the BOM parsing interface.
type Service interface {
	// Upload and parse
	ParseCSV(data []byte, tenantID uint64, productName, sku string) (*ParsingResult, error)
	ParseJSON(data []byte, tenantID uint64, productName, sku string) (*ParsingResult, error)
	ValidateAndSave(result *ParsingResult, tenantID uint64, productName, sku, sourceFile, sourceFormat string) (*BOMDocument, error)

	// BOM CRUD
	GetBOM(id uint64) (*BOMDocument, error)
	ListBOMs(tenantID uint64, page, pageSize int) ([]*BOMDocument, int, error)
	DeleteBOM(id uint64) error

	// Composition analysis
	ComputeComposition(bomID uint64) (*MaterialComposition, error)
	ListCompositions(tenantID uint64, page, pageSize int) ([]*MaterialComposition, int, error)

	// Validation helpers
	ValidateBOMItems(items []BOMItem) []string
	ValidateMaterialClass(material string) (MaterialClass, bool)
	CalculateTotalRecycledContent(items []BOMItem) float64
	CalculateMaterialPercentages(items []BOMItem) map[MaterialClass]float64
}

type service struct {
	mu        sync.RWMutex
	boms      map[uint64]*BOMDocument
	 compositions map[uint64]*MaterialComposition
	nextBOMID uint64
	nextCompID uint64
}

// NewService creates a new in-memory BOM service.
func NewService() Service {
	return &service{
		boms:      make(map[uint64]*BOMDocument),
		compositions: make(map[uint64]*MaterialComposition),
	}
}

// --- Parse CSV ---

func (s *service) ParseCSV(data []byte, tenantID uint64, productName, sku string) (*ParsingResult, error) {
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) < 2 {
		return &ParsingResult{Success: false, Errors: []string{"CSV数据不足，至少需要表头和一行数据"}}, nil
	}

	header := parseCSVLine(lines[0])
	var items []BOMItem
	var warnings []string

	for i, line := range lines[1:] {
		fields := parseCSVLine(line)
		if len(fields) < len(header) {
			warnings = append(warnings, fmt.Sprintf("第%d行字段数不足", i+2))
			continue
		}
		row := make(map[string]string)
		for j, h := range header {
			if j < len(fields) {
				row[h] = fields[j]
			}
		}

		item := BOMItem{
			ItemID:    row["item_id"],
			Description: row["description"],
			Material:  row["material"],
			Quantity:  parseFloat(row["quantity"], 0),
			Unit:      row["unit"],
			Percentage: parseFloat(row["percentage"], 0),
			RecycledContent: parseFloat(row["recycled_content"], 0),
			CostPerUnit: parseFloat(row["cost_per_unit"], 0),
			Source:    "csv",
		}

		// validate material
		mclass, ok := s.ValidateMaterialClass(item.Material)
		if ok {
			item.MaterialClass = mclass
		} else if item.Material != "" {
			item.MaterialClass = MaterialClassOther
			warnings = append(warnings, fmt.Sprintf("未知材料类型: %s", item.Material))
		}

		items = append(items, item)
	}

	comp := s.CalculateMaterialPercentages(items)
	totalRecycled := s.CalculateTotalRecycledContent(items)
	totalWeight := 0.0
	for _, item := range items {
		totalWeight += item.Quantity
	}

	result := &ParsingResult{
		Success:     len(warnings) == 0 || len(items) > 0,
		ItemCount:   len(items),
		Items:       items,
		Errors:      nil,
		Warnings:    warnings,
		Composition: &MaterialComposition{
			TenantID:       tenantID,
			ProductName:    productName,
			SKU:            sku,
			MaterialPcts:   comp,
			TotalRecycled:  totalRecycled,
			TotalWeightKg:  totalWeight,
			ComputedAt:     time.Now().UTC(),
		},
	}
	return result, nil
}

func parseCSVLine(line string) []string {
	var fields []string
	var current strings.Builder
	inQuotes := false
	for _, ch := range line {
		switch ch {
		case '"':
			inQuotes = !inQuotes
		case ',':
			if !inQuotes {
				fields = append(fields, strings.TrimSpace(current.String()))
				current.Reset()
				continue
			}
			fallthrough
		default:
			current.WriteRune(ch)
		}
	}
	fields = append(fields, strings.TrimSpace(current.String()))
	return fields
}

func parseFloat(s string, fallback float64) float64 {
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}
// --- Parse JSON ---

func (s *service) ParseJSON(data []byte, tenantID uint64, productName, sku string) (*ParsingResult, error) {
	var raw struct {
		Items []BOMItem `json:"items"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return &ParsingResult{Success: false, Errors: []string{fmt.Sprintf("JSON解析失败: %v", err)}}, nil
	}

	var warnings []string
	for i := range raw.Items {
		mclass, ok := s.ValidateMaterialClass(raw.Items[i].Material)
		if ok {
			raw.Items[i].MaterialClass = mclass
		} else if raw.Items[i].Material != "" {
			raw.Items[i].MaterialClass = MaterialClassOther
			warnings = append(warnings, fmt.Sprintf("未知材料类型: %s", raw.Items[i].Material))
		}
	}

	comp := s.CalculateMaterialPercentages(raw.Items)
	totalRecycled := s.CalculateTotalRecycledContent(raw.Items)
	totalWeight := 0.0
	for _, item := range raw.Items {
		totalWeight += item.Quantity
	}

	return &ParsingResult{
		Success:     len(warnings) == 0 || len(raw.Items) > 0,
		ItemCount:   len(raw.Items),
		Items:       raw.Items,
		Warnings:    warnings,
		Composition: &MaterialComposition{
			TenantID:       tenantID,
			ProductName:    productName,
			SKU:            sku,
			MaterialPcts:   comp,
			TotalRecycled:  totalRecycled,
			TotalWeightKg:  totalWeight,
			ComputedAt:     time.Now().UTC(),
		},
	}, nil
}

// --- ValidateAndSave ---

func (s *service) ValidateAndSave(result *ParsingResult, tenantID uint64, productName, sku, sourceFile, sourceFormat string) (*BOMDocument, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if result == nil || !result.Success {
		return nil, fmt.Errorf("parsing failed, cannot save")
	}

	var items []BOMItem
	if result.Composition != nil {
		items = []BOMItem{}
	}
	doc := &BOMDocument{
		TenantID:     tenantID,
		ProductName:  productName,
		SKU:          sku,
		SourceFile:   sourceFile,
		SourceFormat: sourceFormat,
		Items:        items,
		Status:       "parsed",
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}
	doc.ID = s.nextBOMID + 1
	s.nextBOMID++
	s.boms[doc.ID] = doc

	// save composition
	if result.Composition != nil {
		comp := *result.Composition
		comp.SourceBOMID = doc.ID
		comp.ID = s.nextCompID + 1
		s.nextCompID++
		s.compositions[comp.ID] = &comp
	}
	// store items from parsing result
	if result.Composition != nil && len(result.Composition.MaterialPcts) > 0 {
		doc.Items = result.Items
	}
	return doc, nil
}

// --- BOM CRUD ---

func (s *service) GetBOM(id uint64) (*BOMDocument, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	doc, ok := s.boms[id]
	if !ok {
		return nil, fmt.Errorf("BOM %d not found", id)
	}
	cp := *doc
	return &cp, nil
}

func (s *service) ListBOMs(tenantID uint64, page, pageSize int) ([]*BOMDocument, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []*BOMDocument
	for _, doc := range s.boms {
		if doc.TenantID != tenantID {
			continue
		}
		cp := *doc
		all = append(all, &cp)
	}

	total := len(all)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	end := start + pageSize
	if start >= total {
		return []*BOMDocument{}, total, nil
	}
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}

func (s *service) DeleteBOM(id uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.boms[id]; !ok {
		return fmt.Errorf("BOM %d not found", id)
	}
	delete(s.boms, id)
	return nil
}

// --- Composition Analysis ---

func (s *service) ComputeComposition(bomID uint64) (*MaterialComposition, error) {
	s.mu.RLock()
	doc, ok := s.boms[bomID]
	s.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("BOM %d not found", bomID)
	}

	comp := &MaterialComposition{
		ProductName:  doc.ProductName,
		SKU:          doc.SKU,
		MaterialPcts: s.CalculateMaterialPercentages(doc.Items),
		TotalRecycled: s.CalculateTotalRecycledContent(doc.Items),
		TotalWeightKg: func() float64 {
			total := 0.0
			for _, item := range doc.Items {
				total += item.Quantity
			}
			return total
		}(),
		SourceBOMID: bomID,
		ComputedAt:  time.Now().UTC(),
	}
	comp.ID = s.nextCompID + 1
	s.nextCompID++

	s.mu.Lock()
	s.compositions[comp.ID] = comp
	s.mu.Unlock()
	return comp, nil
}

func (s *service) ListCompositions(tenantID uint64, page, pageSize int) ([]*MaterialComposition, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []*MaterialComposition
	for _, comp := range s.compositions {
		// filter by tenant via associated BOM
		found := false
		for _, doc := range s.boms {
			if doc.ID == comp.SourceBOMID && doc.TenantID == tenantID {
				found = true
				break
			}
		}
		if !found {
			continue
		}
		cp := *comp
		all = append(all, &cp)
	}

	total := len(all)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	end := start + pageSize
	if start >= total {
		return []*MaterialComposition{}, total, nil
	}
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}

// --- Validation Helpers ---

func (s *service) ValidateBOMItems(items []BOMItem) []string {
	var issues []string
	totalPct := 0.0
	for i, item := range items {
		if item.Quantity <= 0 {
			issues = append(issues, fmt.Sprintf("第%d项数量必须 > 0", i+1))
		}
		if item.Material == "" {
			issues = append(issues, fmt.Sprintf("第%d项材料不能为空", i+1))
		}
		if item.Percentage > 0 {
			totalPct += item.Percentage
		}
	}
	if totalPct > 100.0+0.01 {
		issues = append(issues, fmt.Sprintf("材料百分比总和 %.2f%% 超过 100%%", totalPct))
	}
	return issues
}

func (s *service) ValidateMaterialClass(material string) (MaterialClass, bool) {
	switch strings.ToUpper(strings.TrimSpace(material)) {
	case "PE":
		return MaterialClassPE, true
	case "PP":
		return MaterialClassPP, true
	case "PET":
		return MaterialClassPET, true
	case "PS":
		return MaterialClassPS, true
	case "PVC":
		return MaterialClassPVC, true
	case "ABS":
		return MaterialClassABS, true
	case "PC":
		return MaterialClassPC, true
	case "PA":
		return MaterialClassPA, true
	case "PLA":
		return MaterialClassPLA, true
	default:
		return "", false
	}
}

func (s *service) CalculateTotalRecycledContent(items []BOMItem) float64 {
	totalWeight := 0.0
	totalRecycled := 0.0
	for _, item := range items {
		weight := item.Quantity
		if item.Unit == "kg" || item.Unit == "Kg" || item.Unit == "KG" {
			totalWeight += weight
			totalRecycled += weight * (item.RecycledContent / 100.0)
		}
	}
	if totalWeight == 0 {
		return 0
	}
	return (totalRecycled / totalWeight) * 100.0
}

func (s *service) CalculateMaterialPercentages(items []BOMItem) map[MaterialClass]float64 {
	pcts := make(map[MaterialClass]float64)
	totalWeight := 0.0
	for _, item := range items {
		totalWeight += item.Quantity
	}
	if totalWeight == 0 {
		return pcts
	}
	for _, item := range items {
		if item.MaterialClass == "" {
			continue
		}
		pcts[item.MaterialClass] += (item.Quantity / totalWeight) * 100.0
	}
	return pcts
}

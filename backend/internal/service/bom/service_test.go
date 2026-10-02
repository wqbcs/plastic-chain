// Package bom test suite.
package bom_test

import (
	"testing"

	"github.com/plastic-chain/backend/internal/service/bom"
	"github.com/stretchr/testify/require"
)

func TestParseCSV(t *testing.T) {
	svc := bom.NewService()
	data := []byte(`item_id,description,material,quantity,unit,percentage,recycled_content
ITEM001,基体树脂,PE,500,kg,50,30
ITEM002,增强纤维,PP,300,kg,30,10
ITEM003,添加剂,PET,200,kg,20,0`)

	result, err := svc.ParseCSV(data, 1, "测试产品", "SKU001")
	require.NoError(t, err)
	require.True(t, result.Success)
	require.Equal(t, 3, result.ItemCount)
	require.Empty(t, result.Errors)

	// composition check
	require.NotNil(t, result.Composition)
	// total weight = 500 + 300 + 200 = 1000kg
	require.Equal(t, 1000.0, result.Composition.TotalWeightKg)
	// weighted recycled content: (500*30 + 300*10 + 200*0) / 1000 = 1800/1000 = 18%
	require.InDelta(t, 18.0, result.Composition.TotalRecycled, 0.1)
}

func TestParseCSVWithWarnings(t *testing.T) {
	svc := bom.NewService()
	data := []byte(`item_id,description,material,quantity,unit
ITEM001,未知材料,UNKNOWN_MAT,100,kg`)

	result, err := svc.ParseCSV(data, 1, "产品", "SKU")
	require.NoError(t, err)
	require.True(t, result.Success)
	require.NotEmpty(t, result.Warnings)
	// UNKNOWN_MAT maps to OTHER class
	require.Equal(t, 100.0, result.Composition.MaterialPcts[bom.MaterialClassOther])
}

func TestParseJSON(t *testing.T) {
	svc := bom.NewService()
	data := []byte(`{"items":[{"item_id":"A1","material":"PE","quantity":200,"unit":"kg","recycled_content":25},{"item_id":"A2","material":"PP","quantity":100,"unit":"kg","recycled_content":10}]}`)

	result, err := svc.ParseJSON(data, 1, "JSON产品", "SKU2")
	require.NoError(t, err)
	require.True(t, result.Success)
	require.Equal(t, 2, result.ItemCount)
	// PE: 200/(200+100) = 66.67%
	require.InDelta(t, 66.67, result.Composition.MaterialPcts[bom.MaterialClassPE], 0.1)
	// weighted recycled: (200*25 + 100*10) / 300 = 6000/300 = 20%
	require.InDelta(t, 20.0, result.Composition.TotalRecycled, 0.1)
}

func TestParseJSONInvalid(t *testing.T) {
	svc := bom.NewService()
	result, err := svc.ParseJSON([]byte(`{invalid json}`), 1, "X", "Y")
	require.NoError(t, err) // ParseJSON returns nil error, just a failed result
	require.False(t, result.Success)
	require.NotEmpty(t, result.Errors)
}

func TestValidateAndSave(t *testing.T) {
	svc := bom.NewService()
	result := &bom.ParsingResult{
		Success: true,
		Composition: &bom.MaterialComposition{
			TenantID:    1,
			ProductName: "保存产品",
			SKU:         "SAVE001",
		},
	}
	doc, err := svc.ValidateAndSave(result, 1, "保存产品", "SAVE001", "test.csv", "csv")
	require.NoError(t, err)
	require.NotEmpty(t, doc.ID)

	got, err := svc.GetBOM(doc.ID)
	require.NoError(t, err)
	require.Equal(t, "保存产品", got.ProductName)
}

func TestListBOMs(t *testing.T) {
	svc := bom.NewService()
	svc.ValidateAndSave(&bom.ParsingResult{Success: true, Composition: &bom.MaterialComposition{TenantID: 1, ProductName: "P1", SKU: "S1"}}, 1, "P1", "S1", "", "")
	svc.ValidateAndSave(&bom.ParsingResult{Success: true, Composition: &bom.MaterialComposition{TenantID: 1, ProductName: "P2", SKU: "S2"}}, 1, "P2", "S2", "", "")
	svc.ValidateAndSave(&bom.ParsingResult{Success: true, Composition: &bom.MaterialComposition{TenantID: 2, ProductName: "P3", SKU: "S3"}}, 2, "P3", "S3", "", "")

	list, total, _ := svc.ListBOMs(1, 1, 10)
	require.Equal(t, 2, total)
	require.Len(t, list, 2)
}

func TestComputeComposition(t *testing.T) {
	svc := bom.NewService()
	// Create a BOM by parsing JSON
	data := []byte(`{"items":[{"item_id":"I1","material":"PE","quantity":600,"unit":"kg","recycled_content":40},{"item_id":"I2","material":"PP","quantity":400,"unit":"kg","recycled_content":20}]}`)
	result, err := svc.ParseJSON(data, 1, "CompTest", "COMP1")
	require.NoError(t, err)
	require.True(t, result.Success)

	// Save the BOM
	doc, err := svc.ValidateAndSave(result, 1, "CompTest", "COMP1", "test.json", "json")
	require.NoError(t, err)
	require.NotEmpty(t, doc.ID)

	comp, err := svc.ComputeComposition(doc.ID)
	require.NoError(t, err)
	require.Equal(t, 60.0, comp.MaterialPcts[bom.MaterialClassPE])
	require.Equal(t, 40.0, comp.MaterialPcts[bom.MaterialClassPP])
	// weighted recycled: (600*40 + 400*20) / 1000 = 32%
	require.InDelta(t, 32.0, comp.TotalRecycled, 0.1)
}

func TestValidateBOMItems(t *testing.T) {
	svc := bom.NewService()
	issues := svc.ValidateBOMItems([]bom.BOMItem{
		{Material: "", Quantity: 0},
		{Material: "PE", Quantity: 100},
	})
	require.NotEmpty(t, issues)
	require.Len(t, issues, 2)
}

func TestDeleteBOM(t *testing.T) {
	svc := bom.NewService()

	// 先保存一个 BOM
	data := []byte(`{"items":[{"item_id":"I1","material":"PE","quantity":100,"unit":"kg","recycled_content":30}]}`)
	result, err := svc.ParseJSON(data, 1, "删除测试产品", "DEL001")
	require.NoError(t, err)
	require.True(t, result.Success)

	doc, err := svc.ValidateAndSave(result, 1, "删除测试产品", "DEL001", "test.json", "json")
	require.NoError(t, err)
	require.NotEmpty(t, doc.ID)

	// 验证 BOM 存在
	got, err := svc.GetBOM(doc.ID)
	require.NoError(t, err)
	require.Equal(t, "删除测试产品", got.ProductName)

	// 删除成功
	err = svc.DeleteBOM(doc.ID)
	require.NoError(t, err)

	// 删除后查询应返回错误
	_, err = svc.GetBOM(doc.ID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "not found")
}

func TestDeleteBOMNotFound(t *testing.T) {
	svc := bom.NewService()
	// 删除一个不存在的 BOM
	err := svc.DeleteBOM(99999)
	require.Error(t, err)
	require.Contains(t, err.Error(), "not found")
}

func TestListCompositions(t *testing.T) {
	svc := bom.NewService()

	// 保存两个 BOM 并计算 composition
	data1 := []byte(`{"items":[{"item_id":"I1","material":"PE","quantity":600,"unit":"kg","recycled_content":40}]}`)
	data2 := []byte(`{"items":[{"item_id":"I2","material":"PP","quantity":400,"unit":"kg","recycled_content":20}]}`)

	result1, _ := svc.ParseJSON(data1, 1, "组合产品A", "COMP_A")
	result2, _ := svc.ParseJSON(data2, 2, "组合产品B", "COMP_B")

	doc1, _ := svc.ValidateAndSave(result1, 1, "组合产品A", "COMP_A", "test.json", "json")
	doc2, _ := svc.ValidateAndSave(result2, 2, "组合产品B", "COMP_B", "test.json", "json")

	// 计算 composition
	_, _ = svc.ComputeComposition(doc1.ID)
	_, _ = svc.ComputeComposition(doc2.ID)

	// 查询租户 1 的 compositions（ValidateAndSave + ComputeComposition 各存一个）
	list, total, err := svc.ListCompositions(1, 1, 10)
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.Len(t, list, 2)

	// 查询租户 2 的 compositions
	list2, total2, _ := svc.ListCompositions(2, 1, 10)
	require.Equal(t, 2, total2)
	require.Len(t, list2, 2)

	// 分页测试：page=1, pageSize=1
	listPaged, totalPaged, _ := svc.ListCompositions(1, 1, 1)
	require.Equal(t, 2, totalPaged)
	require.Len(t, listPaged, 1)

	// 越界分页
	listEmpty, totalEmpty, _ := svc.ListCompositions(1, 99, 1)
	require.Equal(t, 2, totalEmpty)
	require.Empty(t, listEmpty)
}

func TestListCompositionsEmpty(t *testing.T) {
	svc := bom.NewService()
	list, total, err := svc.ListCompositions(1, 1, 10)
	require.NoError(t, err)
	require.Equal(t, 0, total)
	require.Empty(t, list)
}

func TestValidateMaterialClass(t *testing.T) {
	svc := bom.NewService()
	c, ok := svc.ValidateMaterialClass("PE")
	require.True(t, ok)
	require.Equal(t, bom.MaterialClassPE, c)

	_, ok = svc.ValidateMaterialClass("UNKNOWN")
	require.False(t, ok)
}

// 补充 ValidateMaterialClass 的各材料类覆盖测试
func TestValidateMaterialClass_AllClasses(t *testing.T) {
	svc := bom.NewService()
	tests := []struct {
		input    string
		expected bom.MaterialClass
		ok       bool
	}{
		{"PE", bom.MaterialClassPE, true},
		{"PP", bom.MaterialClassPP, true},
		{"PET", bom.MaterialClassPET, true},
		{"PS", bom.MaterialClassPS, true},
		{"PVC", bom.MaterialClassPVC, true},
		{"ABS", bom.MaterialClassABS, true},
		{"PC", bom.MaterialClassPC, true},
		{"PA", bom.MaterialClassPA, true},
		{"PLA", bom.MaterialClassPLA, true},
		{"", "", false},
		{"UNKNOWN", "", false},
		{"  pe  ", bom.MaterialClassPE, true},  // 测试去空格和大小写
		{"  polyethylene  ", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			c, ok := svc.ValidateMaterialClass(tt.input)
			require.Equal(t, tt.ok, ok)
			if ok {
				require.Equal(t, tt.expected, c)
			}
		})
	}
}

func TestCalculateTotalRecycledContent(t *testing.T) {
	svc := bom.NewService()
	items := []bom.BOMItem{
		{Quantity: 100, Unit: "kg", RecycledContent: 50},
		{Quantity: 100, Unit: "kg", RecycledContent: 0},
	}
	pct := svc.CalculateTotalRecycledContent(items)
	require.InDelta(t, 25.0, pct, 0.1)
}

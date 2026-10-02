// Package ai internal unit tests for private methods.
package ai

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// --- simulateClassification: cover all 5 branches (tenantID % 5) ---

func TestSimulateClassificationAllBranches(t *testing.T) {
	svc := NewService()
	// tenantID % 5 == 0 → ClassPolyolefin
	require.Equal(t, ClassPolyolefin, svc.(*service).simulateClassification(0))
	require.Equal(t, ClassPolyolefin, svc.(*service).simulateClassification(5))
	// tenantID % 5 == 1 → ClassPET
	require.Equal(t, ClassPET, svc.(*service).simulateClassification(1))
	require.Equal(t, ClassPET, svc.(*service).simulateClassification(6))
	// tenantID % 5 == 2 → ClassPS
	require.Equal(t, ClassPS, svc.(*service).simulateClassification(2))
	// tenantID % 5 == 3 → ClassEngineering
	require.Equal(t, ClassEngineering, svc.(*service).simulateClassification(3))
	// tenantID % 5 == 4 → ClassBiopolymer (default)
	require.Equal(t, ClassBiopolymer, svc.(*service).simulateClassification(4))
	require.Equal(t, ClassBiopolymer, svc.(*service).simulateClassification(9))
}

// --- simulateCategory: cover all 6 branches (tenantID % 6) ---

func TestSimulateCategoryAllBranches(t *testing.T) {
	svc := NewService()
	// tenantID % 6 == 0 → MaterialPE
	require.Equal(t, MaterialPE, svc.(*service).simulateCategory(0))
	require.Equal(t, MaterialPE, svc.(*service).simulateCategory(6))
	// tenantID % 6 == 1 → MaterialPP
	require.Equal(t, MaterialPP, svc.(*service).simulateCategory(1))
	// tenantID % 6 == 2 → MaterialPET
	require.Equal(t, MaterialPET, svc.(*service).simulateCategory(2))
	// tenantID % 6 == 3 → MaterialPS
	require.Equal(t, MaterialPS, svc.(*service).simulateCategory(3))
	// tenantID % 6 == 4 → MaterialABS
	require.Equal(t, MaterialABS, svc.(*service).simulateCategory(4))
	// tenantID % 6 == 5 → MaterialPC (default)
	require.Equal(t, MaterialPC, svc.(*service).simulateCategory(5))
	require.Equal(t, MaterialPC, svc.(*service).simulateCategory(11))
}

// --- generateSubCategories: cover all 4 branches (tenantID % 4) ---

func TestGenerateSubCategoriesAllBranches(t *testing.T) {
	svc := NewService()
	// tenantID % 4 == 0
	result0 := svc.(*service).generateSubCategories(0)
	require.Len(t, result0, 3)
	require.Equal(t, MaterialPE, result0[0].Category)
	require.Equal(t, 60.0, result0[0].Percentage)

	// tenantID % 4 == 1
	result1 := svc.(*service).generateSubCategories(1)
	require.Len(t, result1, 3)
	require.Equal(t, MaterialPET, result1[0].Category)
	require.Equal(t, 80.0, result1[0].Percentage)

	// tenantID % 4 == 2
	result2 := svc.(*service).generateSubCategories(2)
	require.Len(t, result2, 3)
	require.Equal(t, MaterialPS, result2[0].Category)
	require.Equal(t, 70.0, result2[0].Percentage)

	// tenantID % 4 == 3 (default)
	result3 := svc.(*service).generateSubCategories(3)
	require.Len(t, result3, 3)
	require.Equal(t, MaterialABS, result3[0].Category)
	require.Equal(t, 55.0, result3[0].Percentage)
}

// --- ClassifyMaterial: cover all branches ---

func TestClassifyMaterialAllBranches(t *testing.T) {
	svc := NewService()

	// ClassPolyolefin: PE, PP
	c, ok := svc.ClassifyMaterial(MaterialPE)
	require.True(t, ok)
	require.Equal(t, ClassPolyolefin, c)
	c, ok = svc.ClassifyMaterial(MaterialPP)
	require.True(t, ok)
	require.Equal(t, ClassPolyolefin, c)

	// ClassPET: PET
	c, ok = svc.ClassifyMaterial(MaterialPET)
	require.True(t, ok)
	require.Equal(t, ClassPET, c)

	// ClassPS: PS, PVC
	c, ok = svc.ClassifyMaterial(MaterialPS)
	require.True(t, ok)
	require.Equal(t, ClassPS, c)
	c, ok = svc.ClassifyMaterial(MaterialPVC)
	require.True(t, ok)
	require.Equal(t, ClassPS, c)

	// ClassEngineering: ABS, PC, PA
	c, ok = svc.ClassifyMaterial(MaterialABS)
	require.True(t, ok)
	require.Equal(t, ClassEngineering, c)
	c, ok = svc.ClassifyMaterial(MaterialPC)
	require.True(t, ok)
	require.Equal(t, ClassEngineering, c)
	c, ok = svc.ClassifyMaterial(MaterialPA)
	require.True(t, ok)
	require.Equal(t, ClassEngineering, c)

	// ClassBiopolymer: PLA
	c, ok = svc.ClassifyMaterial(MaterialPLA)
	require.True(t, ok)
	require.Equal(t, ClassBiopolymer, c)

	// ClassOther (fallback): PVD, Mixed, Unknown
	c, ok = svc.ClassifyMaterial(MaterialPVD)
	require.False(t, ok)
	require.Equal(t, ClassOther, c)
	c, ok = svc.ClassifyMaterial(MaterialMixed)
	require.False(t, ok)
	require.Equal(t, ClassOther, c)
	c, ok = svc.ClassifyMaterial(MaterialUnknown)
	require.False(t, ok)
	require.Equal(t, ClassOther, c)
}

// --- GetMaterialConfidenceThreshold: cover custom threshold branch ---

func TestGetMaterialConfidenceThresholdCustom(t *testing.T) {
	svc := NewService()
	// Default threshold
	require.InDelta(t, 0.75, svc.GetMaterialConfidenceThreshold(999), 0.01)

	// Set custom threshold via internal field
	svc.(*service).mu.Lock()
	svc.(*service).confidenceThreshold[42] = 0.9
	svc.(*service).mu.Unlock()

	require.InDelta(t, 0.9, svc.GetMaterialConfidenceThreshold(42), 0.01)
}

// --- marshalJSON / unmarshalJSON ---

func TestMarshalJSON(t *testing.T) {
	data, err := marshalJSON(RecognitionResult{ID: 1, ImageURL: "test.jpg", PrimaryClass: ClassPolyolefin, Confidence: 0.95})
	require.NoError(t, err)
	require.NotEmpty(t, data)

	var decoded RecognitionResult
	err = unmarshalJSON(data, &decoded)
	require.NoError(t, err)
	require.Equal(t, uint64(1), decoded.ID)
	require.Equal(t, "test.jpg", decoded.ImageURL)
	require.Equal(t, ClassPolyolefin, decoded.PrimaryClass)
	require.InDelta(t, 0.95, decoded.Confidence, 0.001)
}

func TestMarshalUnmarshalFullObject(t *testing.T) {
	original := &RecognitionResult{
		ID:              42,
		ImageURL:        "https://example.com/img.jpg",
		PrimaryClass:    ClassEngineering,
		PrimaryCategory: MaterialABS,
		Confidence:      0.88,
		SubCategories: []SubCategoryResult{
			{Category: MaterialABS, Percentage: 55, Confidence: 0.90},
			{Category: MaterialPC, Percentage: 30, Confidence: 0.85},
		},
		RecycledContent: 45.5,
		Color:           "black",
		Texture:         "rough",
		Contaminants:    []string{"dust", "oil"},
		ProcessingNotes: "recheck needed",
		ModelVersion:    "v2.1.0",
		TenantID:        7,
	}

	data, err := marshalJSON(original)
	require.NoError(t, err)

	var decoded RecognitionResult
	err = unmarshalJSON(data, &decoded)
	require.NoError(t, err)
	require.Equal(t, original.ID, decoded.ID)
	require.Equal(t, original.ImageURL, decoded.ImageURL)
	require.Equal(t, original.PrimaryClass, decoded.PrimaryClass)
	require.Equal(t, original.PrimaryCategory, decoded.PrimaryCategory)
	require.InDelta(t, original.Confidence, decoded.Confidence, 0.001)
	require.Len(t, decoded.SubCategories, len(original.SubCategories))
	require.Equal(t, original.Color, decoded.Color)
	require.Equal(t, original.Texture, decoded.Texture)
	require.Equal(t, original.TenantID, decoded.TenantID)
}

func TestMarshalUnmarshalSlice(t *testing.T) {
	data, err := marshalJSON([]SubCategoryResult{
		{Category: MaterialPE, Percentage: 60, Confidence: 0.92},
		{Category: MaterialPP, Percentage: 25, Confidence: 0.85},
	})
	require.NoError(t, err)
	require.NotEmpty(t, data)

	var decoded []SubCategoryResult
	err = unmarshalJSON(data, &decoded)
	require.NoError(t, err)
	require.Len(t, decoded, 2)
	require.Equal(t, MaterialPE, decoded[0].Category)
	require.Equal(t, 60.0, decoded[0].Percentage)
}

func TestMarshalUnmarshalMap(t *testing.T) {
	m := map[string]ClassMetric{
		"POLYOLEFIN": {TP: 10, TN: 5, FP: 2, FN: 1},
		"PET":        {TP: 8, TN: 6, FP: 0, FN: 2},
	}
	data, err := marshalJSON(m)
	require.NoError(t, err)

	var decoded map[string]ClassMetric
	err = unmarshalJSON(data, &decoded)
	require.NoError(t, err)
	require.Len(t, decoded, 2)
	require.Equal(t, 10, decoded["POLYOLEFIN"].TP)
	require.Equal(t, 8, decoded["PET"].TP)
}

// --- Integration: RecognizeMaterial with various tenant IDs to exercise simulation branches ---

func TestRecognizeMaterialBranchCoverage(t *testing.T) {
	svc := NewService()

	// tenantID=0: simulateClassification→Polyolefin, simulateCategory→PE, generateSubCategories→case 0
	r0, err := svc.RecognizeMaterial("https://example.com/img0.jpg", 0)
	require.NoError(t, err)
	require.Equal(t, ClassPolyolefin, r0.PrimaryClass)
	require.Equal(t, MaterialPE, r0.PrimaryCategory)
	require.Len(t, r0.SubCategories, 3)

	// tenantID=1: simulateClassification→PET, simulateCategory→PP, generateSubCategories→case 1
	r1, err := svc.RecognizeMaterial("https://example.com/img1.jpg", 1)
	require.NoError(t, err)
	require.Equal(t, ClassPET, r1.PrimaryClass)
	require.Equal(t, MaterialPP, r1.PrimaryCategory)
	require.Len(t, r1.SubCategories, 3)

	// tenantID=2: simulateClassification→PS, simulateCategory→PET, generateSubCategories→case 2
	r2, err := svc.RecognizeMaterial("https://example.com/img2.jpg", 2)
	require.NoError(t, err)
	require.Equal(t, ClassPS, r2.PrimaryClass)
	require.Equal(t, MaterialPET, r2.PrimaryCategory)

	// tenantID=3: simulateClassification→Engineering, simulateCategory→PS, generateSubCategories→case 3 (default)
	r3, err := svc.RecognizeMaterial("https://example.com/img3.jpg", 3)
	require.NoError(t, err)
	require.Equal(t, ClassEngineering, r3.PrimaryClass)
	require.Equal(t, MaterialPS, r3.PrimaryCategory)
	require.Len(t, r3.SubCategories, 3)

	// tenantID=4: simulateClassification→Biopolymer (default), simulateCategory→ABS, generateSubCategories→case 0
	r4, err := svc.RecognizeMaterial("https://example.com/img4.jpg", 4)
	require.NoError(t, err)
	require.Equal(t, ClassBiopolymer, r4.PrimaryClass)
	require.Equal(t, MaterialABS, r4.PrimaryCategory)
}

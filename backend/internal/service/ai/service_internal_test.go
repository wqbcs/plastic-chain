// Package ai internal unit tests for private methods.
package ai

// 历史说明：本文件原先测的是 simulateClassification / simulateCategory /
// generateSubCategories —— 那三个方法用 tenantID 做算术编造识别结果，
// 已在 2026-10-02 的诚实化重构中删除。它们被删后，为它们写的分支覆盖测试
// 也一并作废（保留即为"给不存在的代码测覆盖率"）。现改为测真实存在的内部逻辑。

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// --- classifyMaterial: cover all branches ---

func TestClassifyMaterialAllBranches(t *testing.T) {
	svc := NewService().(*service)

	require.Equal(t, ClassPolyolefin, mustClassify(t, svc, MaterialPE))
	require.Equal(t, ClassPolyolefin, mustClassify(t, svc, MaterialPP))
	require.Equal(t, ClassPET, mustClassify(t, svc, MaterialPET))
	require.Equal(t, ClassPS, mustClassify(t, svc, MaterialPS))
	require.Equal(t, ClassPS, mustClassify(t, svc, MaterialPVC))
	require.Equal(t, ClassEngineering, mustClassify(t, svc, MaterialABS))
	require.Equal(t, ClassEngineering, mustClassify(t, svc, MaterialPC))
	require.Equal(t, ClassEngineering, mustClassify(t, svc, MaterialPA))
	require.Equal(t, ClassBiopolymer, mustClassify(t, svc, MaterialPLA))

	c, ok := svc.classifyMaterial(MaterialMixed)
	require.False(t, ok)
	require.Equal(t, ClassOther, c)

	c, ok = svc.classifyMaterial(MaterialUnknown)
	require.False(t, ok)
	require.Equal(t, ClassOther, c)

	c, ok = svc.classifyMaterial(MaterialCategory("NOT_A_MATERIAL"))
	require.False(t, ok)
	require.Equal(t, ClassOther, c)
}

func mustClassify(t *testing.T, svc *service, cat MaterialCategory) MaterialClass {
	t.Helper()
	c, ok := svc.classifyMaterial(cat)
	require.True(t, ok, "category %q should be classifiable", cat)
	return c
}

// --- 派生主类别：识别器未给 PrimaryClass 时由 PrimaryCategory 推导 ---

func TestPrimaryClassDerivedFromCategoryWhenRecognizerOmitsIt(t *testing.T) {
	svc := NewService()
	svc.RegisterRecognizer(&inlineRecognizer{
		engine:       EngineYOLOv8,
		modelVersion: "yolov8n@ul8.1.0-sha256:0f3a9c",
		raw:          RawRecognition{PrimaryCategory: MaterialPET, Confidence: 0.9},
	})
	r, err := svc.RecognizeMaterial("img", 1)
	require.NoError(t, err)
	require.Equal(t, ClassPET, r.PrimaryClass)
}

func TestPrimaryClassFallsBackToOtherWhenUnclassifiable(t *testing.T) {
	svc := NewService()
	svc.RegisterRecognizer(&inlineRecognizer{
		engine:       EngineYOLOv8,
		modelVersion: "yolov8n@ul8.1.0-sha256:0f3a9c",
		raw:          RawRecognition{PrimaryCategory: MaterialUnknown, Confidence: 0.9},
	})
	r, err := svc.RecognizeMaterial("img", 1)
	require.NoError(t, err)
	require.Equal(t, ClassOther, r.PrimaryClass)
}

// --- 置信度越界必须被拒（不能把 1.7 这种值写进证据链）---

func TestOutOfRangeConfidenceIsRejected(t *testing.T) {
	for _, bad := range []float64{-0.01, 1.01, 7.0} {
		svc := NewService()
		svc.RegisterRecognizer(&inlineRecognizer{
			engine:       EngineYOLOv8,
			modelVersion: "yolov8n@ul8.1.0-sha256:0f3a9c",
			raw:          RawRecognition{PrimaryCategory: MaterialPET, Confidence: bad},
		})
		_, err := svc.RecognizeMaterial("img", 1)
		require.Error(t, err, "confidence %v must be rejected", bad)
	}
}

// --- 识别器报错必须原样上抛，不得兜底 ---

func TestRecognizerErrorIsPropagated(t *testing.T) {
	svc := NewService()
	svc.RegisterRecognizer(&inlineRecognizer{
		engine:       EngineYOLOv8,
		modelVersion: "yolov8n@ul8.1.0-sha256:0f3a9c",
		err:          context.Canceled,
	})
	_, err := svc.RecognizeMaterial("img", 1)
	require.ErrorIs(t, err, context.Canceled)
}

// --- 注册 nil 等同于注销能力（fail-closed）---

func TestRegisterNilRecognizerDisablesCapability(t *testing.T) {
	svc := NewService()
	svc.RegisterRecognizer(&inlineRecognizer{engine: EngineYOLOv8, modelVersion: "v@sha"})
	require.True(t, svc.EngineStatus().Loaded)

	svc.RegisterRecognizer(nil)
	require.False(t, svc.EngineStatus().Loaded)
	_, err := svc.RecognizeMaterial("img", 1)
	require.ErrorIs(t, err, ErrNoRecognizer)
}

// --- LedgerEligible 的边界 ---

func TestLedgerEligibleConfidenceBoundary(t *testing.T) {
	svc := NewService().(*service)
	// 默认阈值 0.75
	require.False(t, svc.LedgerEligible(&RecognitionResult{Engine: EngineYOLOv8, ModelVersion: "v", Confidence: 0.7499}))
	require.True(t, svc.LedgerEligible(&RecognitionResult{Engine: EngineYOLOv8, ModelVersion: "v", Confidence: 0.75}))
	require.False(t, svc.LedgerEligible(nil))
}

// --- 测试替身 ---

type inlineRecognizer struct {
	engine       Engine
	modelVersion string
	raw          RawRecognition
	err          error
}

func (r *inlineRecognizer) Engine() Engine      { return r.engine }
func (r *inlineRecognizer) ModelVersion() string { return r.modelVersion }
func (r *inlineRecognizer) Recognize(ctx context.Context, imageRef string, tenantID uint64) (RawRecognition, error) {
	return r.raw, r.err
}

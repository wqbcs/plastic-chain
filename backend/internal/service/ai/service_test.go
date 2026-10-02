// Package ai test suite.
package ai_test

import (
	"context"
	"testing"

	"github.com/plastic-chain/backend/internal/service/ai"
	"github.com/stretchr/testify/require"
)

// fakeRecognizer 是外部测试包里的诚实替身：它声明自己的引擎身份与模型版本，
// 并按输入计算置信度（不做与输入无关的兜底），用于验证门面层的传递行为。
type fakeRecognizer struct {
	engine       ai.Engine
	modelVersion string
	confidence   float64
	subs         []ai.SubCategoryResult
}

func (f *fakeRecognizer) Engine() ai.Engine       { return f.engine }
func (f *fakeRecognizer) ModelVersion() string    { return f.modelVersion }
func (f *fakeRecognizer) Recognize(ctx context.Context, imageRef string, tenantID uint64) (ai.RawRecognition, error) {
	return ai.RawRecognition{
		PrimaryClass:    ai.ClassPET,
		PrimaryCategory: ai.MaterialPET,
		Confidence:      f.confidence,
		SubCategories:   f.subs,
	}, nil
}

// newReadyService 返回一个已注册真实（替身）识别能力的服务。
func newReadyService() ai.Service {
	svc := ai.NewService()
	svc.RegisterRecognizer(&fakeRecognizer{
		engine:       ai.EngineYOLOv8,
		modelVersion: "yolov8n@ul8.1.0-sha256:0f3a9c",
		confidence:   0.93,
	})
	return svc
}

func TestRecognizeMaterial(t *testing.T) {
	svc := newReadyService()
	result, err := svc.RecognizeMaterial("https://example.com/image.jpg", 1)
	require.NoError(t, err)
	require.NotEmpty(t, result.ID)
	require.Equal(t, "https://example.com/image.jpg", result.ImageURL)
	require.Greater(t, result.Confidence, 0.0)
	require.Less(t, result.Confidence, 1.0)
	require.NotEmpty(t, result.ModelVersion)
	require.NotEmpty(t, result.PrimaryClass)
	require.Equal(t, ai.EngineYOLOv8, result.Engine)
}

// TestRecognizeMaterialWithoutRecognizerFailsClosed 未注册识别能力时必须失败。
func TestRecognizeMaterialWithoutRecognizerFailsClosed(t *testing.T) {
	svc := ai.NewService()
	_, err := svc.RecognizeMaterial("https://example.com/image.jpg", 1)
	require.ErrorIs(t, err, ai.ErrNoRecognizer)
}

func TestGetRecognition(t *testing.T) {
	svc := newReadyService()
	result, err := svc.RecognizeMaterial("https://example.com/img1.jpg", 1)
	require.NoError(t, err)

	got, err := svc.GetRecognition(result.ID)
	require.NoError(t, err)
	require.Equal(t, result.ID, got.ID)
	require.Equal(t, result.PrimaryCategory, got.PrimaryCategory)
}

func TestListRecognitions(t *testing.T) {
	svc := newReadyService()
	_, err := svc.RecognizeMaterial("https://example.com/img1.jpg", 1)
	require.NoError(t, err)
	_, err = svc.RecognizeMaterial("https://example.com/img2.jpg", 1)
	require.NoError(t, err)
	_, err = svc.RecognizeMaterial("https://example.com/img3.jpg", 2)
	require.NoError(t, err)

	list, total, _ := svc.ListRecognitions(1, 1, 10)
	require.Equal(t, 2, total)
	require.Len(t, list, 2)

	list2, total2, _ := svc.ListRecognitions(2, 1, 10)
	require.Equal(t, 1, total2)
	require.Len(t, list2, 1)
}

func TestGetRecognitionNotFound(t *testing.T) {
	svc := ai.NewService()
	_, err := svc.GetRecognition(9999)
	require.Error(t, err)
}

func TestSetAndGetPreprocessor(t *testing.T) {
	svc := ai.NewService()
	pre := &ai.ImagePreprocessor{
		Enabled:        true,
		ResizeWidth:    512,
		ResizeHeight:   512,
		Normalize:      true,
		ContrastLimit:  1.5,
		NoiseReduction: false,
	}
	svc.SetPreprocessor(pre)

	got := svc.GetPreprocessor()
	require.True(t, got.Enabled)
	require.Equal(t, 512, got.ResizeWidth)
	require.Equal(t, 512, got.ResizeHeight)
	require.Equal(t, 1.5, got.ContrastLimit)
	require.False(t, got.NoiseReduction)
}

func TestPreprocessImage(t *testing.T) {
	svc := ai.NewService()
	// 未实现的能力必须报错，不得返回占位字节（历史实现返回写死的
	// "mock_preprocessed_image_data"，会把占位数据固化进批次证据链）。
	data, err := svc.PreprocessImage("https://example.com/img.jpg")
	require.ErrorIs(t, err, ai.ErrPreprocessUnavailable)
	require.Empty(t, data)
}

func TestAddAndGetTrainingSample(t *testing.T) {
	svc := ai.NewService()
	sample := &ai.TrainingSample{
		TenantID:    1,
		ImageURL:    "https://example.com/train1.jpg",
		GroundTruth: ai.ClassPolyolefin,
		LabeledBy:   "tester",
	}
	created, err := svc.AddTrainingSample(sample)
	require.NoError(t, err)
	require.NotEmpty(t, created.ID)
	require.Equal(t, ai.ClassPolyolefin, created.GroundTruth)

	got, err := svc.GetTrainingSample(created.ID)
	require.NoError(t, err)
	require.Equal(t, created.ID, got.ID)
}

func TestListTrainingSamples(t *testing.T) {
	svc := ai.NewService()
	svc.AddTrainingSample(&ai.TrainingSample{TenantID: 1, ImageURL: "img1.jpg", GroundTruth: ai.ClassPolyolefin})
	svc.AddTrainingSample(&ai.TrainingSample{TenantID: 1, ImageURL: "img2.jpg", GroundTruth: ai.ClassPET})
	svc.AddTrainingSample(&ai.TrainingSample{TenantID: 2, ImageURL: "img3.jpg", GroundTruth: ai.ClassPS})

	list, total, _ := svc.ListTrainingSamples(1, 1, 10)
	require.Equal(t, 2, total)
	require.Len(t, list, 2)
}

func TestSubmitGroundTruth(t *testing.T) {
	svc := ai.NewService()
	sample, _ := svc.AddTrainingSample(&ai.TrainingSample{TenantID: 1, ImageURL: "img1.jpg"})

	err := svc.SubmitGroundTruth(sample.ID, ai.ClassPET, 0.95)
	require.NoError(t, err)

	got, _ := svc.GetTrainingSample(sample.ID)
	require.Equal(t, ai.ClassPET, got.GroundTruth)
	require.InDelta(t, 0.95, got.Accuracy, 0.01)
}

func TestGetModelPerformance(t *testing.T) {
	svc := ai.NewService()
	// Initially no performance data
	_, err := svc.GetModelPerformance(1)
	require.Error(t, err)

	// Add some predictions
	predictions := []ai.PredictionRecord{
		{PredictedClass: ai.ClassPolyolefin, ActualClass: ai.ClassPolyolefin, Confidence: 0.9, IsCorrect: true},
		{PredictedClass: ai.ClassPolyolefin, ActualClass: ai.ClassPET, Confidence: 0.7, IsCorrect: false},
		{PredictedClass: ai.ClassPET, ActualClass: ai.ClassPET, Confidence: 0.95, IsCorrect: true},
	}
	err = svc.UpdateModelMetrics(1, "v1.0", predictions)
	require.NoError(t, err)

	perf, err := svc.GetModelPerformance(1)
	require.NoError(t, err)
	require.Equal(t, 3, perf.TotalPredictions)
	require.Equal(t, 2, perf.CorrectPredictions)
	require.InDelta(t, 2.0/3.0, perf.Accuracy, 0.01)
	require.Equal(t, "v1.0", perf.ModelVersion)
}

func TestClassifyMaterial(t *testing.T) {
	svc := ai.NewService()

	class, ok := svc.ClassifyMaterial(ai.MaterialPE)
	require.True(t, ok)
	require.Equal(t, ai.ClassPolyolefin, class)

	class, ok = svc.ClassifyMaterial(ai.MaterialPET)
	require.True(t, ok)
	require.Equal(t, ai.ClassPET, class)

	class, ok = svc.ClassifyMaterial(ai.MaterialPLA)
	require.True(t, ok)
	require.Equal(t, ai.ClassBiopolymer, class)

	_, ok = svc.ClassifyMaterial(ai.MaterialMixed)
	require.False(t, ok)
}

func TestCalculateRecycledContent(t *testing.T) {
	svc := ai.NewService()
	subCats := []ai.SubCategoryResult{
		{Category: ai.MaterialPE, Percentage: 60, Confidence: 0.9},
		{Category: ai.MaterialPP, Percentage: 25, Confidence: 0.8},
		{Category: ai.MaterialPET, Percentage: 15, Confidence: 0.7},
	}
	// weighted: (60*0.9 + 25*0.8 + 15*0.7) / 100 = (54 + 20 + 10.5) / 100 = 0.845
	result := svc.CalculateRecycledContent(ai.MaterialPE, subCats)
	require.InDelta(t, 0.845, result, 0.01)
}

func TestGetConfidenceThreshold(t *testing.T) {
	svc := ai.NewService()
	// Default threshold
	threshold := svc.GetMaterialConfidenceThreshold(1)
	require.InDelta(t, 0.75, threshold, 0.01)
}

// TestSubCategoriesArePassedThroughVerbatim 子类别必须原样透传，
// 不得由服务层"补一份默认子类别"——那等于替真实模型编造细节。
func TestSubCategoriesArePassedThroughVerbatim(t *testing.T) {
	svc := ai.NewService()
	svc.RegisterRecognizer(&fakeRecognizer{
		engine:       ai.EngineYOLOv8,
		modelVersion: "yolov8n@ul8.1.0-sha256:0f3a9c",
		confidence:   0.9,
		subs: []ai.SubCategoryResult{
			{Category: ai.MaterialPE, Percentage: 60, Confidence: 0.92},
			{Category: ai.MaterialPP, Percentage: 25, Confidence: 0.85},
		},
	})
	result, err := svc.RecognizeMaterial("https://example.com/test.jpg", 1)
	require.NoError(t, err)
	require.Len(t, result.SubCategories, 2)

	// 未提供的子类别不得被凭空造出来
	svc2 := ai.NewService()
	svc2.RegisterRecognizer(&fakeRecognizer{
		engine:       ai.EngineYOLOv8,
		modelVersion: "yolov8n@ul8.1.0-sha256:0f3a9c",
		confidence:   0.9,
	})
	r2, err := svc2.RecognizeMaterial("https://example.com/test.jpg", 1)
	require.NoError(t, err)
	require.Empty(t, r2.SubCategories, "识别器未给出子类别时，服务层不得自行补默认值")
}

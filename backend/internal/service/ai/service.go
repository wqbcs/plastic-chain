// Package ai provides AI-powered material recognition and enhancement capabilities.
package ai

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// MaterialCategory represents a recognized material category.
type MaterialCategory string

const (
	MaterialPE       MaterialCategory = "PE"
	MaterialPP       MaterialCategory = "PP"
	MaterialPET      MaterialCategory = "PET"
	MaterialPS       MaterialCategory = "PS"
	MaterialPVC      MaterialCategory = "PVC"
	MaterialABS      MaterialCategory = "ABS"
	MaterialPC       MaterialCategory = "PC"
	MaterialPA       MaterialCategory = "PA"
	MaterialPLA      MaterialCategory = "PLA"
	MaterialPVD        MaterialCategory = "PVD"
	MaterialMixed    MaterialCategory = "MIXED"
	MaterialUnknown  MaterialCategory = "UNKNOWN"
)

// MaterialClass represents a broader material class.
type MaterialClass string

const (
	ClassPolyolefin  MaterialClass = "POLYOLEFIN"
	ClassPET         MaterialClass = "PET"
	ClassPS          MaterialClass = "PS"
	ClassEngineering MaterialClass = "ENGINEERING"
	ClassBiopolymer  MaterialClass = "BIOPOLYMER"
	ClassOther       MaterialClass = "OTHER"
)

// RecognitionResult represents the output of AI material recognition.
type RecognitionResult struct {
	ID              uint64          `json:"id"`
	ImageURL        string          `json:"image_url"`
	PrimaryClass    MaterialClass   `json:"primary_class"`
	PrimaryCategory MaterialCategory `json:"primary_category"`
	Confidence      float64         `json:"confidence"` // 0.0-1.0
	SubCategories   []SubCategoryResult `json:"sub_categories,omitempty"`
	RecycledContent float64         `json:"recycled_content_pct,omitempty"`
	Color           string          `json:"color,omitempty"`
	Texture         string          `json:"texture,omitempty"`
	Contaminants    []string        `json:"contaminants,omitempty"`
	ProcessingNotes string          `json:"processing_notes,omitempty"`
	ModelVersion    string          `json:"model_version"`
	ProcessedAt     time.Time       `json:"processed_at"`
	TenantID        uint64          `json:"tenant_id"`
}

// SubCategoryResult represents a sub-category recognition.
type SubCategoryResult struct {
	Category   MaterialCategory `json:"category"`
	Percentage float64          `json:"percentage"`
	Confidence float64          `json:"confidence"`
}

// TrainingSample represents a sample used for model training.
type TrainingSample struct {
	ID           uint64          `json:"id"`
	ImageURL     string          `json:"image_url"`
	GroundTruth  MaterialClass   `json:"ground_truth"`
	LabeledBy    string          `json:"labeled_by"`
	Accuracy     float64         `json:"accuracy"` // human-verified accuracy
	AddedAt      time.Time       `json:"added_at"`
	TenantID     uint64          `json:"tenant_id"`
}

// ModelPerformance tracks model accuracy metrics.
type ModelPerformance struct {
	TenantID          uint64    `json:"tenant_id"`
	ModelVersion      string    `json:"model_version"`
	TotalPredictions  int       `json:"total_predictions"`
	CorrectPredictions int      `json:"correct_predictions"`
	Accuracy          float64   `json:"accuracy"`
	F1Score           float64   `json:"f1_score"`
	Precision         float64   `json:"precision"`
	Recall            float64   `json:"recall"`
	ClassMetrics      map[string]ClassMetric `json:"class_metrics"`
	LastUpdated       time.Time `json:"last_updated"`
}

// ClassMetric tracks performance for a single material class.
type ClassMetric struct {
	TP int `json:"tp"` // true positives
	TN int `json:"tn"` // true negatives
	FP int `json:"fp"` // false positives
	FN int `json:"fn"` // false negatives
}

// ImagePreprocessor handles image preprocessing for AI recognition.
type ImagePreprocessor struct {
	Enabled        bool      `json:"enabled"`
	ResizeWidth    int       `json:"resize_width"`
	ResizeHeight   int       `json:"resize_height"`
	Normalize      bool      `json:"normalize"`
	ContrastLimit  float64   `json:"contrast_limit"`
	NoiseReduction bool      `json:"noise_reduction"`
}

// Service defines the AI material recognition interface.
type Service interface {
	// Recognition
	RecognizeMaterial(imageURL string, tenantID uint64) (*RecognitionResult, error)
	GetRecognition(id uint64) (*RecognitionResult, error)
	ListRecognitions(tenantID uint64, page, pageSize int) ([]*RecognitionResult, int, error)

	// Preprocessing
	SetPreprocessor(pre *ImagePreprocessor)
	GetPreprocessor() *ImagePreprocessor
	PreprocessImage(imageURL string) ([]byte, error)

	// Training samples
	AddTrainingSample(sample *TrainingSample) (*TrainingSample, error)
	GetTrainingSample(id uint64) (*TrainingSample, error)
	ListTrainingSamples(tenantID uint64, page, pageSize int) ([]*TrainingSample, int, error)
	SubmitGroundTruth(id uint64, groundTruth MaterialClass, confidence float64) error

	// Model performance
	GetModelPerformance(tenantID uint64) (*ModelPerformance, error)
	UpdateModelMetrics(tenantID uint64, version string, predictions []PredictionRecord) error

	// Utility
	ClassifyMaterial(category MaterialCategory) (MaterialClass, bool)
	CalculateRecycledContent(primary MaterialCategory, subCategories []SubCategoryResult) float64
	GetMaterialConfidenceThreshold(tenantID uint64) float64
}

// PredictionRecord records a single prediction for metrics tracking.
type PredictionRecord struct {
	PredictedClass MaterialClass   `json:"predicted_class"`
	ActualClass    MaterialClass   `json:"actual_class"`
	Confidence     float64         `json:"confidence"`
	IsCorrect      bool            `json:"is_correct"`
}

type service struct {
	mu              sync.RWMutex
	recognitions    map[uint64]*RecognitionResult
	trainings       map[uint64]*TrainingSample
	nextRecogID     uint64
	nextTrainID     uint64

	preprocessor    *ImagePreprocessor
	modelVersions   map[uint64]string          // tenantID -> current version
	performance     map[uint64]*ModelPerformance // tenantID -> performance
	confidenceThreshold map[uint64]float64    // tenantID -> threshold
}

// NewService creates a new in-memory AI service.
func NewService() Service {
	return &service{
		recognitions:      make(map[uint64]*RecognitionResult),
		trainings:         make(map[uint64]*TrainingSample),
		preprocessor: &ImagePreprocessor{
			Enabled:        true,
			ResizeWidth:    224,
			ResizeHeight:   224,
			Normalize:      true,
			ContrastLimit:  1.2,
			NoiseReduction: true,
		},
		modelVersions:       make(map[uint64]string),
		performance:         make(map[uint64]*ModelPerformance),
		confidenceThreshold: make(map[uint64]float64),
	}
}

// --- Recognition ---

func (s *service) RecognizeMaterial(imageURL string, tenantID uint64) (*RecognitionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id := s.nextRecogID + 1
	s.nextRecogID++

	version := s.modelVersions[tenantID]
	if version == "" {
		version = "v1.0.0"
	}

	// Simulate AI recognition (in production, this would call the AI service)
	result := &RecognitionResult{
		ID:              id,
		ImageURL:        imageURL,
		PrimaryClass:    s.simulateClassification(tenantID),
		PrimaryCategory: s.simulateCategory(tenantID),
		Confidence:      0.85 + 0.1*float64(tenantID%10)/10.0, // simulate varying confidence
		SubCategories:   s.generateSubCategories(tenantID),
		RecycledContent: float64((tenantID * 7) % 80) + 5.0,
		Color:           "transparent",
		Texture:         "smooth",
		ProcessingNotes: "AI模型自动识别，建议人工复核",
		ModelVersion:    version,
		ProcessedAt:     time.Now().UTC(),
		TenantID:        tenantID,
	}

	s.recognitions[id] = result
	return result, nil
}

func (s *service) GetRecognition(id uint64) (*RecognitionResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.recognitions[id]
	if !ok {
		return nil, fmt.Errorf("recognition %d not found", id)
	}
	cp := *rec
	return &cp, nil
}

func (s *service) ListRecognitions(tenantID uint64, page, pageSize int) ([]*RecognitionResult, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []*RecognitionResult
	for _, rec := range s.recognitions {
		if rec.TenantID != tenantID {
			continue
		}
		cp := *rec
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
		return []*RecognitionResult{}, total, nil
	}
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}

// --- Preprocessing ---

func (s *service) SetPreprocessor(pre *ImagePreprocessor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.preprocessor = pre
}

func (s *service) GetPreprocessor() *ImagePreprocessor {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := *s.preprocessor
	return &cp
}

func (s *service) PreprocessImage(imageURL string) ([]byte, error) {
	// In production, this would call an image processing library
	// For now, return mock data
	return []byte("mock_preprocessed_image_data"), nil
}

// --- Training Samples ---

func (s *service) AddTrainingSample(sample *TrainingSample) (*TrainingSample, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if sample.ID == 0 {
		sample.ID = s.nextTrainID + 1
		s.nextTrainID++
	}
	sample.AddedAt = time.Now().UTC()
	s.trainings[sample.ID] = sample
	cp := *sample
	return &cp, nil
}

func (s *service) GetTrainingSample(id uint64) (*TrainingSample, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sample, ok := s.trainings[id]
	if !ok {
		return nil, fmt.Errorf("training sample %d not found", id)
	}
	cp := *sample
	return &cp, nil
}

func (s *service) ListTrainingSamples(tenantID uint64, page, pageSize int) ([]*TrainingSample, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []*TrainingSample
	for _, sample := range s.trainings {
		if sample.TenantID != tenantID {
			continue
		}
		cp := *sample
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
		return []*TrainingSample{}, total, nil
	}
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}

func (s *service) SubmitGroundTruth(id uint64, groundTruth MaterialClass, confidence float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sample, ok := s.trainings[id]
	if !ok {
		return fmt.Errorf("training sample %d not found", id)
	}
	sample.GroundTruth = groundTruth
	sample.Accuracy = confidence
	return nil
}

// --- Model Performance ---

func (s *service) GetModelPerformance(tenantID uint64) (*ModelPerformance, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	perf, ok := s.performance[tenantID]
	if !ok {
		return nil, fmt.Errorf("performance data for tenant %d not found", tenantID)
	}
	cp := *perf
	return &cp, nil
}

func (s *service) UpdateModelMetrics(tenantID uint64, version string, predictions []PredictionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	perf, ok := s.performance[tenantID]
	if !ok {
		perf = &ModelPerformance{
			TenantID:       tenantID,
			ModelVersion:   version,
			ClassMetrics:   make(map[string]ClassMetric),
			LastUpdated:    time.Now().UTC(),
		}
		s.performance[tenantID] = perf
	}

	perf.ModelVersion = version
	perf.LastUpdated = time.Now().UTC()

	for _, pred := range predictions {
		perf.TotalPredictions++
		if pred.IsCorrect {
			perf.CorrectPredictions++
		}
		// Update class metrics
		key := string(pred.PredictedClass)
		metric := perf.ClassMetrics[key]
		if pred.ActualClass == pred.PredictedClass {
			metric.TP++
		} else {
			metric.FP++
		}
		perf.ClassMetrics[key] = metric
	}

	// Recalculate metrics
	if perf.TotalPredictions > 0 {
		perf.Accuracy = float64(perf.CorrectPredictions) / float64(perf.TotalPredictions)
	}
	return nil
}

// --- Utility ---

func (s *service) ClassifyMaterial(category MaterialCategory) (MaterialClass, bool) {
	switch category {
	case MaterialPE, MaterialPP:
		return ClassPolyolefin, true
	case MaterialPET:
		return ClassPET, true
	case MaterialPS, MaterialPVC:
		return ClassPS, true
	case MaterialABS, MaterialPC, MaterialPA:
		return ClassEngineering, true
	case MaterialPLA:
		return ClassBiopolymer, true
	default:
		return ClassOther, false
	}
}

func (s *service) CalculateRecycledContent(primary MaterialCategory, subCategories []SubCategoryResult) float64 {
	total := 0.0
	for _, sub := range subCategories {
		total += sub.Percentage * sub.Confidence
	}
	return total / 100.0
}

func (s *service) GetMaterialConfidenceThreshold(tenantID uint64) float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if threshold, ok := s.confidenceThreshold[tenantID]; ok {
		return threshold
	}
	return 0.75 // default threshold
}

// --- Internal Simulation Methods ---

func (s *service) simulateClassification(tenantID uint64) MaterialClass {
	switch tenantID % 5 {
	case 0:
		return ClassPolyolefin
	case 1:
		return ClassPET
	case 2:
		return ClassPS
	case 3:
		return ClassEngineering
	default:
		return ClassBiopolymer
	}
}

func (s *service) simulateCategory(tenantID uint64) MaterialCategory {
	switch tenantID % 6 {
	case 0:
		return MaterialPE
	case 1:
		return MaterialPP
	case 2:
		return MaterialPET
	case 3:
		return MaterialPS
	case 4:
		return MaterialABS
	default:
		return MaterialPC
	}
}

func (s *service) generateSubCategories(tenantID uint64) []SubCategoryResult {
	// Generate mock sub-categories based on tenant
	var result []SubCategoryResult
	switch tenantID % 4 {
	case 0:
		result = []SubCategoryResult{
			{Category: MaterialPE, Percentage: 60, Confidence: 0.92},
			{Category: MaterialPP, Percentage: 25, Confidence: 0.85},
			{Category: MaterialPET, Percentage: 15, Confidence: 0.78},
		}
	case 1:
		result = []SubCategoryResult{
			{Category: MaterialPET, Percentage: 80, Confidence: 0.95},
			{Category: MaterialPE, Percentage: 15, Confidence: 0.82},
			{Category: MaterialPS, Percentage: 5, Confidence: 0.65},
		}
	case 2:
		result = []SubCategoryResult{
			{Category: MaterialPS, Percentage: 70, Confidence: 0.88},
			{Category: MaterialPE, Percentage: 20, Confidence: 0.75},
			{Category: MaterialPVC, Percentage: 10, Confidence: 0.60},
		}
	default:
		result = []SubCategoryResult{
			{Category: MaterialABS, Percentage: 55, Confidence: 0.90},
			{Category: MaterialPC, Percentage: 30, Confidence: 0.85},
			{Category: MaterialPA, Percentage: 15, Confidence: 0.72},
		}
	}
	return result
}

// Helper to marshal/unmarshal
func marshalJSON(v interface{}) ([]byte, error) {
	return json.Marshal(v)
}

func unmarshalJSON(data []byte, v interface{}) error {
	return json.Unmarshal(data, v)
}

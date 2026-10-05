package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// mockOrgCertForSource implements OrganizationCertService with no-op behavior
// so the producer-derivation path is exercised without cert infrastructure.
type mockOrgCertForSource struct{}

func (m *mockOrgCertForSource) UpdateCert(orgID, operatorID uint64, fields OrgCertUpdateFields) error {
	return nil
}
func (m *mockOrgCertForSource) GetProducerCert(orgID uint64) (*ProducerView, error) {
	return nil, nil
}
func (m *mockOrgCertForSource) VerifyOrgCert(orgID uint64) (*OrgCertVerifyResp, error) {
	return nil, nil
}
func (m *mockOrgCertForSource) VerifyOrgChain() (*ProducerChainVerifyResult, error) {
	return nil, nil
}
func (m *mockOrgCertForSource) ProducerCheckpoint() (*ProducerCheckpointResult, error) {
	return nil, nil
}

func newSourceServiceTestDB(t *testing.T) (*gorm.DB, *repository.ProductRepository, *repository.SourceRecordRepository, *repository.CarbonRepository) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.Product{}, &model.SourceRecord{}, &model.CarbonEquivalence{}, &model.ProductBOM{}))
	return db, repository.NewProductRepository(db), repository.NewSourceRecordRepository(db), repository.NewCarbonRepository(db)
}

// TestSourceProduct_GetSourceProduct_Summary verifies the P1-1 flywheel impact
// block: cycle count + verifiable carbon reduction + relatable, cited
// equivalences, plus the EPCIS-aligned lifecycle kind on each timeline node.
func TestSourceProduct_GetSourceProduct_Summary(t *testing.T) {
	db, productRepo, sourceRepo, carbonRepo := newSourceServiceTestDB(t)

	product := &model.Product{
		UniqueCode:        "TRACE-XYZ",
		MaterialType:      "HDPE",
		ProductName:       "循环单元板",
		CarbonReductionKg: 12.5,
		CyclesCompleted:   3,
		Status:            "AVAILABLE",
	}
	require.NoError(t, db.Create(product).Error)

	eqs := []model.CarbonEquivalence{
		{Name: "树木固碳", Unit: "棵", Factor: 18.3, SourceName: "EPA", SourceURL: "https://example.com/epa", Version: "v1"},
		{Name: "燃油车里程", Unit: "km", Factor: 0.12, SourceName: "EPA", SourceURL: "https://example.com/epa", Version: "v1"},
	}
	for i := range eqs {
		require.NoError(t, db.Create(&eqs[i]).Error)
	}

	require.NoError(t, db.Create(&model.SourceRecord{ProductID: product.ID, Stage: "RAW", StageData: `{}`, Operator: "SYSTEM"}).Error)
	require.NoError(t, db.Create(&model.SourceRecord{ProductID: product.ID, Stage: "PRODUCTION", StageData: `{}`, Operator: "SYSTEM"}).Error)
	require.NoError(t, db.Create(&model.SourceRecord{ProductID: product.ID, Stage: "RECYCLING", StageData: `{}`, Operator: "USER1"}).Error)

	svc := NewSourceProductService(productRepo, repository.NewProductionBatchRepository(db), repository.NewOrganizationRepository(db), sourceRepo, &mockOrgCertForSource{}, carbonRepo, repository.NewProductBOMRepository(db))

	view, err := svc.GetSourceProduct("TRACE-XYZ")
	require.NoError(t, err)
	require.NotNil(t, view)
	require.NotNil(t, view.Summary)

	// Verifiable impact block — strict, no invented numbers.
	assert.Equal(t, 3, view.Summary.CyclesCompleted)
	assert.InDelta(t, 12.5, view.Summary.CarbonReductionKg, 1e-9)
	require.Len(t, view.Summary.Equivalences, 2)
	assert.InDelta(t, 12.5/18.3, view.Summary.Equivalences[0].Amount, 1e-6)
	assert.InDelta(t, 12.5/0.12, view.Summary.Equivalences[1].Amount, 1e-6)
	assert.Equal(t, "EPA", view.Summary.Equivalences[0].SourceName)
	assert.Equal(t, "https://example.com/epa", view.Summary.Equivalences[0].SourceURL)

	// EPCIS-aligned lifecycle kind on each timeline node.
	require.Len(t, view.Timeline, 3)
	kinds := map[string]string{}
	for _, it := range view.Timeline {
		kinds[it.Stage] = it.Kind
	}
	assert.Equal(t, "RAW_MATERIAL", kinds["RAW"])
	assert.Equal(t, "MANUFACTURED", kinds["PRODUCTION"])
	assert.Equal(t, "RECYCLED", kinds["RECYCLING"])
}

// TestSourceProduct_GetSourceProduct_NotFound confirms a missing code surfaces
// a real error (never a fake 200 with empty data).
func TestSourceProduct_GetSourceProduct_NotFound(t *testing.T) {
	db, productRepo, sourceRepo, carbonRepo := newSourceServiceTestDB(t)
	svc := NewSourceProductService(productRepo, repository.NewProductionBatchRepository(db), repository.NewOrganizationRepository(db), sourceRepo, &mockOrgCertForSource{}, carbonRepo, repository.NewProductBOMRepository(db))
	_, err := svc.GetSourceProduct("MISSING")
	assert.Error(t, err)
}

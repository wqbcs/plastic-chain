package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/certseal"
	"github.com/plastic-chain/backend/pkg/eidas"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestBatchPassportOnBatchDoneWiresEidasSeal is the regression test for the
// audit's "eIDAS is a dead module" finding (S23/S25 code was written but
// app.go injected a nil manager, so the layered-seal branch was unreachable).
//
// Now that BuildApp wires a real eIDAS manager when cfg.Eidas is populated,
// OnBatchDone must layer the Qualified Electronic Seal on top of the HMAC
// seal: EidasSealHash is written and Algo records both layers.
func TestBatchPassportOnBatchDoneWiresEidasSeal(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.BatchPassport{},
		&model.ProductionBatch{},
		&model.Organization{},
		&model.CarbonCoefficient{},
	))

	db.Create(&model.Organization{
		Name:      "RecycleShop-A",
		Type:      model.OrgTypeProcessingShop,
		Status:    "ACTIVE",
		Certified: true,
		CertNo:    "RCS-2025-001",
		CertType:  "RCS",
	})
	db.Create(&model.CarbonCoefficient{
		MaterialType:             "PET",
		RecycleReductionFactor:   1.5,
		ProcessingEnergyFactor:   0.05,
		IsActive:                 true,
	})
	db.Create(&model.BatchPassport{
		BatchNo:            "PB-20250811-EIDAS",
		OrgID:              1,
		MaterialType:       "PET",
		ProductName:        "Recycled PET",
		RecycledContentPct: 100.0,
		Status:             model.PassportPending,
	})

	repo := repository.NewBatchPassportRepository(db)
	// HMAC sealer is required first: the eIDAS branch only layers on top when
	// p.SealHash != "" (same precondition app.go's real path satisfies).
	sealer := certseal.New("test-seal-key-32-chars-min-required!!!")
	eidasMgr, eerr := eidas.NewTestManager("key1")
	require.NoError(t, eerr)
	require.True(t, eidasMgr.Enabled(), "test manager must report Enabled() for the branch to fire")

	svc := NewBatchPassportService(repo, repository.NewCarbonRepository(db), sealer, eidasMgr, repository.NewOrganizationRepository(db), nil)

	batch := &model.ProductionBatch{
		BatchNo:      "PB-20250811-EIDAS",
		OrgID:        1,
		MaterialType: "PET",
	}
	err = svc.OnBatchDone(batch, 10.0, 12.0, "Recycled PET Pellets")
	require.NoError(t, err)

	p, err := repo.FindByBatchNo("PB-20250811-EIDAS")
	require.NoError(t, err)
	require.Equal(t, model.PassportDone, p.Status)
	require.NotEmpty(t, p.SealHash, "HMAC seal must be present for eIDAS to layer on top")
	require.NotEmpty(t, p.EidasSealHash, "eIDAS seal must be written when a manager is wired in")
	require.Contains(t, p.Algo, "+", "Algo must encode both HMAC and eIDAS layers (e.g. HMAC_SHA256+eIDAS_RSA_SHA256)")
}

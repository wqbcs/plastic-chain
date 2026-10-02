package main

import (
    "fmt"
    "github.com/glebarez/sqlite"
    "github.com/plastic-chain/backend/internal/model"
    "github.com/plastic-chain/backend/internal/repository"
    "github.com/plastic-chain/backend/internal/service"
    "github.com/plastic-chain/backend/pkg/certseal"
    "github.com/plastic-chain/backend/pkg/eidas"
    "gorm.io/gorm"
    "gorm.io/gorm/logger"
)

func newDB() *gorm.DB {
    db, _ := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
    db.AutoMigrate(&model.BatchPassport{}, &model.ProductionBatch{}, &model.Organization{}, &model.CarbonCoefficient{})
    return db
}

func main() {
    db := newDB()
    db.Create(&model.Organization{Name: "A", Type: "PROCESSING_SHOP", Status: "ACTIVE", Certified: true, CertNo: "RCS", CertType: "RCS"})
    db.Create(&model.CarbonCoefficient{MaterialType: "PET", ProcessingEnergyFactor: 0.05, IsActive: true})
    
    sealer := certseal.New("test-seal-key-for-s25-testing!!")
    eidasMgr, _ := eidas.NewTestManager("test-key-s25")
    
    repo := repository.NewBatchPassportRepository(db)
    carbonRepo := repository.NewCarbonRepository(db)
    orgRepo := repository.NewOrganizationRepository(db)
    svc := service.NewBatchPassportService(repo, carbonRepo, sealer, eidasMgr, orgRepo, nil)
    
    db.Create(&model.BatchPassport{
        BatchNo: "BATCH-CONF-PASS", OrgID: 1, MaterialType: "PET",
        ProductName: "Recycled PET Pellets", ProductID: "95021000000012",
        RecycledContentPct: 100.0, StandardVersion: "GB/T 24067-2024",
        Status: model.PassportPending,
    })
    
    batch := &model.ProductionBatch{BatchNo: "BATCH-CONF-PASS", OrgID: 1, MaterialType: "PET"}
    svc.OnBatchDone(batch, 10.0, 8.0, "Recycled PET")
    
    p, _ := repo.FindByBatchNo("BATCH-CONF-PASS")
    fmt.Printf("SealHash: %s, Algo: %s, EidasSealHash: %s\n", p.SealHash, p.Algo, p.EidasSealHash)
    fmt.Printf("Sealer enabled: %v\n", sealer.Enabled())
    fmt.Printf("EidasMgr enabled: %v\n", eidasMgr.Enabled())
    
    result, _ := svc.VerifyDPP("BATCH-CONF-PASS")
    fmt.Printf("SealValid: %v, EIDASValid: %v, ContentValid: %v\n", result.SealValid, result.EIDASValid, result.ContentValid)
    fmt.Printf("Conformance: %s, Errors: %v\n", result.ConformanceStatus, result.ConformanceErrors)
}

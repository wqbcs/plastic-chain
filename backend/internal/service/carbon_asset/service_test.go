package carbon_asset

import (
	"testing"
	"time"
)

func TestNewCarbonAssetService(t *testing.T) {
	svc := NewCarbonAssetService()
	if svc == nil {
		t.Fatal("expected non-nil service")
	}
}

func TestGetOrCreateAccount(t *testing.T) {
	svc := NewCarbonAssetService()
	acc, err := svc.GetOrCreateAccount(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if acc.OrgID != 1 {
		t.Errorf("expected org_id 1, got %d", acc.OrgID)
	}
	if acc.Status != "ACTIVE" {
		t.Errorf("expected ACTIVE, got %s", acc.Status)
	}
}

func TestAllocateQuota(t *testing.T) {
	svc := NewCarbonAssetService()
	periodStart := time.Now()
	periodEnd := periodStart.AddDate(1, 0, 0)

	err := svc.AllocateQuota(1, 1000, periodStart, periodEnd, "年度配额分配")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	acc, err := svc.GetOrCreateAccount(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if acc.TotalQuotaKg != 1000 {
		t.Errorf("expected 1000 kg quota, got %f", acc.TotalQuotaKg)
	}
	if acc.RemainingQuotaKg != 1000 {
		t.Errorf("expected 1000 kg remaining, got %f", acc.RemainingQuotaKg)
	}
}

func TestUseQuota(t *testing.T) {
	svc := NewCarbonAssetService()
	periodStart := time.Now()
	periodEnd := periodStart.AddDate(1, 0, 0)

	// Allocate quota first
	err := svc.AllocateQuota(1, 1000, periodStart, periodEnd, "年度配额")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Use quota
	err = svc.UseQuota(1, 300, "订单-001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	acc, err := svc.GetOrCreateAccount(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if acc.UsedQuotaKg != 300 {
		t.Errorf("expected 300 kg used, got %f", acc.UsedQuotaKg)
	}
	if acc.RemainingQuotaKg != 700 {
		t.Errorf("expected 700 kg remaining, got %f", acc.RemainingQuotaKg)
	}
}

func TestUseQuota_Insufficient(t *testing.T) {
	svc := NewCarbonAssetService()
	periodStart := time.Now()
	periodEnd := periodStart.AddDate(1, 0, 0)

	err := svc.AllocateQuota(1, 100, periodStart, periodEnd, "配额")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	err = svc.UseQuota(1, 200, "订单-002")
	if err == nil {
		t.Fatal("expected error for insufficient quota")
	}
}

func TestListTransactions(t *testing.T) {
	svc := NewCarbonAssetService()
	periodStart := time.Now()
	periodEnd := periodStart.AddDate(1, 0, 0)

	err := svc.AllocateQuota(1, 1000, periodStart, periodEnd, "配额")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	err = svc.UseQuota(1, 300, "订单-001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	txs, err := svc.ListTransactions(1, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(txs) != 2 {
		t.Errorf("expected 2 transactions, got %d", len(txs))
	}
}

func TestCreateCredit(t *testing.T) {
	svc := NewCarbonAssetService()
	credit, err := svc.CreateCredit(1, 100, 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if credit.QuantityKg != 100 {
		t.Errorf("expected 100 kg, got %f", credit.QuantityKg)
	}
	if credit.PricePerKg != 50 {
		t.Errorf("expected 50 CNY/kg, got %f", credit.PricePerKg)
	}
	if credit.TotalPrice != 5000 {
		t.Errorf("expected 5000 CNY total, got %f", credit.TotalPrice)
	}
	if credit.Status != "LISTED" {
		t.Errorf("expected LISTED, got %s", credit.Status)
	}
}

func TestPurchaseCredit(t *testing.T) {
	svc := NewCarbonAssetService()

	// Create credit
	credit, err := svc.CreateCredit(1, 100, 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Purchase credit
	trade, err := svc.PurchaseCredit(2, credit.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if trade.QuantityKg != 100 {
		t.Errorf("expected 100 kg, got %f", trade.QuantityKg)
	}
	if trade.TotalAmount != 5000 {
		t.Errorf("expected 5000 CNY, got %f", trade.TotalAmount)
	}
	if trade.Status != "COMPLETED" {
		t.Errorf("expected COMPLETED, got %s", trade.Status)
	}
}

func TestPurchaseCredit_NotFound(t *testing.T) {
	svc := NewCarbonAssetService()
	_, err := svc.PurchaseCredit(1, 999)
	if err == nil {
		t.Fatal("expected error for nonexistent credit")
	}
}

func TestGenerateReport(t *testing.T) {
	svc := NewCarbonAssetService()
	report, err := svc.GenerateReport(1, "2024-01")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if report.OrgID != 1 {
		t.Errorf("expected org_id 1, got %d", report.OrgID)
	}
	if report.ReportPeriod != "2024-01" {
		t.Errorf("expected 2024-01, got %s", report.ReportPeriod)
	}
	if report.Status != "DRAFT" {
		t.Errorf("expected DRAFT, got %s", report.Status)
	}
}

func TestListReports(t *testing.T) {
	svc := NewCarbonAssetService()

	// Generate multiple reports
	_, err := svc.GenerateReport(1, "2024-01")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, err = svc.GenerateReport(1, "2024-02")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	reports, err := svc.ListReports(1, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(reports) != 2 {
		t.Errorf("expected 2 reports, got %d", len(reports))
	}
}

func TestGetStats(t *testing.T) {
	svc := NewCarbonAssetService()
	periodStart := time.Now()
	periodEnd := periodStart.AddDate(1, 0, 0)

	// Allocate quota and use some
	err := svc.AllocateQuota(1, 1000, periodStart, periodEnd, "配额")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	err = svc.UseQuota(1, 300, "订单-001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	stats, err := svc.GetStats(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stats.TotalQuotaKg != 1000 {
		t.Errorf("expected 1000 kg total quota, got %f", stats.TotalQuotaKg)
	}
	if stats.UsedQuotaKg != 300 {
		t.Errorf("expected 300 kg used, got %f", stats.UsedQuotaKg)
	}
	if stats.RemainingQuotaKg != 700 {
		t.Errorf("expected 700 kg remaining, got %f", stats.RemainingQuotaKg)
	}
	if stats.QuotaUtilizationRate != 30 {
		t.Errorf("expected 30%% utilization, got %f", stats.QuotaUtilizationRate)
	}
	if stats.QuotaStatus != "NORMAL" {
		t.Errorf("expected NORMAL status, got %s", stats.QuotaStatus)
	}
}

func TestQuotaWarning(t *testing.T) {
	svc := NewCarbonAssetService()
	periodStart := time.Now()
	periodEnd := periodStart.AddDate(1, 0, 0)

	err := svc.AllocateQuota(1, 1000, periodStart, periodEnd, "配额")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	err = svc.UseQuota(1, 950, "大额订单")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	stats, err := svc.GetStats(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stats.QuotaStatus != "WARNING" {
		t.Errorf("expected WARNING status at 95%%, got %s", stats.QuotaStatus)
	}
}

func TestQuotaExceeded(t *testing.T) {
	svc := NewCarbonAssetService()
	periodStart := time.Now()
	periodEnd := periodStart.AddDate(1, 0, 0)

	err := svc.AllocateQuota(1, 1000, periodStart, periodEnd, "配额")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	err = svc.UseQuota(1, 1000, "满额使用")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	stats, err := svc.GetStats(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stats.QuotaStatus != "EXCEEDED" {
		t.Errorf("expected EXCEEDED status at 100%%, got %s", stats.QuotaStatus)
	}
}

func TestListCredits_Empty(t *testing.T) {
	svc := NewCarbonAssetService()
	credits, err := svc.ListCredits("", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(credits) != 0 {
		t.Errorf("expected 0 credits, got %d", len(credits))
	}
}

func TestListCredits_Filtered(t *testing.T) {
	svc := NewCarbonAssetService()
	svc.CreateCredit(1, 100, 50)
	svc.CreateCredit(2, 200, 60)

	listed, err := svc.ListCredits("LISTED", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(listed) != 2 {
		t.Errorf("expected 2 listed credits, got %d", len(listed))
	}
}

func TestTradeStatistics(t *testing.T) {
	svc := NewCarbonAssetService()

	// Create and trade credits
	credit1, _ := svc.CreateCredit(1, 100, 50)
	credit2, _ := svc.CreateCredit(1, 50, 60)

	svc.PurchaseCredit(2, credit1.ID)
	svc.PurchaseCredit(3, credit2.ID)

	stats, err := svc.GetStats(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stats.TotalTrades != 2 {
		t.Errorf("expected 2 trades, got %d", stats.TotalTrades)
	}
	if stats.TotalTradeVolumeKg != 150 {
		t.Errorf("expected 150 kg trade volume, got %f", stats.TotalTradeVolumeKg)
	}
	if stats.TotalTradeAmount != 8000 { // 100*50 + 50*60 = 8000
		t.Errorf("expected 8000 CNY trade amount, got %f", stats.TotalTradeAmount)
	}
}

func BenchmarkAllocateQuota(b *testing.B) {
	svc := NewCarbonAssetService()
	periodStart := time.Now()
	periodEnd := periodStart.AddDate(1, 0, 0)
	for i := 0; i < b.N; i++ {
		svc.AllocateQuota(1, 1000, periodStart, periodEnd, "测试配额")
	}
}

func BenchmarkGenerateReport(b *testing.B) {
	svc := NewCarbonAssetService()
	for i := 0; i < b.N; i++ {
		svc.GenerateReport(1, "2024-01")
	}
}

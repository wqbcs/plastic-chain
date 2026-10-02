// Package contract_r12 benchmarks the core DPP pipeline endpoints.
//
// Benchmarks cover:
//   - DPP create → advance → product → verify (full lifecycle)
//   - JSON-LD content negotiation
//   - Multi-language localization (Accept-Language)
//   - Three-view context filtering
//   - QR code generation
//   - Subscription plan listing (B-01)
//
// Open-source references:
//   - Go testing.B: https://pkg.go.dev/testing#B
//   - net/http/httptest: Benchmark HTTP handlers
package contract_r12

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/jwt"
	"gorm.io/gorm"
)

// benchFixture holds the benchmark fixture state.
type benchFixture struct {
	srv   *http.Server
	token string
	db    *gorm.DB
}

// setupBenchmarkFixture builds the minimal fixture for benchmarking.
func setupBenchmarkFixture(t testing.TB) *benchFixture {
	t.Helper()
	os.Setenv("JWT_SECRET", "test-secret")
	os.Setenv("CERT_SEAL_KEY", "test-cert-seal-key-for-benchmark!!")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.Organization{},
		&model.SysConfig{},
		&model.ProductionBatch{},
		&model.BatchPassport{},
		&model.RecyclingOrder{},
		&model.CarbonCoefficient{},
		&model.CertRecord{},
		&model.CarbonAccount{},
		&model.SourceRecord{},
		&model.Plan{},
		&model.Subscription{},
		&model.MeteringEvent{},
		&model.Partnership{},
		&model.Commission{},
		&model.BillingSnapshot{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	users := []model.User{
		{OpenID: "bench_admin", InviteCode: "BENCH", Nickname: "Benchmark", Status: "ACTIVE"},
	}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatalf("seed user: %v", err)
		}
	}

	shop := &model.Organization{Name: "Benchmark Shop", Type: model.OrgTypeProcessingShop, Status: "ACTIVE"}
	if err := db.Create(shop).Error; err != nil {
		t.Fatalf("seed shop: %v", err)
	}
	if err := db.Create(&model.SysConfig{
		ConfigKey:   "shop.operator.1",
		ConfigValue: uint64ToDigits(shop.ID),
	}).Error; err != nil {
		t.Fatalf("seed shop operator: %v", err)
	}

	for _, mt := range []string{"PET", "PE", "HDPE", "PP"} {
		if err := db.Create(&model.CarbonCoefficient{
			MaterialType:             mt,
			ProcessingEnergyFactor:   0.05,
			TransportEmissionFactor:  0.1,
			RecycleReductionFactor:   3.0,
			IsActive:                 true,
		}).Error; err != nil {
			t.Fatalf("seed coeff %s: %v", mt, err)
		}
	}

	if err := db.Create(&model.SysConfig{
		ConfigKey:   "carbon.wellbeing.api_key",
		ConfigValue: "bench-secret-key",
	}).Error; err != nil {
		t.Fatalf("seed api key: %v", err)
	}

	// Seed a plan for B-01 subscription benchmarks.
	if err := db.Create(&model.Plan{
		Name:              "Starter",
		Code:              "STARTER",
		Status:            model.PlanStatusActive,
		BasePrice:         99.00,
		IncludedPassports: 100,
		IncludedAPICalls:  1000,
		OveragePricePerPassport: 0.50,
		OveragePricePerAPICall:  0.01,
	}).Error; err != nil {
		t.Fatalf("seed plan: %v", err)
	}

	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init: %v", err)
	}
	token, err := jwt.GenerateAccessToken(1, "admin")
	if err != nil {
		t.Fatalf("token: %v", err)
	}

	// Build engine and create a test server.
	r := app.BuildApp(db)
	srv := &http.Server{Handler: r}
	return &benchFixture{srv: srv, token: token, db: db}
}

// batchNo is a helper to generate a consistent batch number for benchmarks.
func benchmarkBatchNo() string {
	return "PB-BENCH-000001"
}

// BenchmarkDPPLifecycle runs the full DPP lifecycle: create → advance → product → verify.
func BenchmarkDPPLifecycle(b *testing.B) {
	fx := setupBenchmarkFixture(b)
	defer fx.srv.Close()

	for i := 0; i < b.N; i++ {
		// Create batch.
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/processing-batches", nil)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+fx.token)
		w := httptest.NewRecorder()
		fx.srv.Handler.ServeHTTP(w, req)
		if w.Code != http.StatusCreated {
			b.Fatalf("create: %d", w.Code)
		}

		// Advance to PRODUCING.
		req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/processing-batches/1/advance", nil)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+fx.token)
		w = httptest.NewRecorder()
		fx.srv.Handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatalf("advance: %d", w.Code)
		}

		// Record product.
		req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/processing-batches/1/product", nil)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+fx.token)
		w = httptest.NewRecorder()
		fx.srv.Handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatalf("product: %d", w.Code)
		}

		// Verify DPP.
		req = httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/"+benchmarkBatchNo(), nil)
		req.Header.Set("X-Api-Key", "bench-secret-key")
		w = httptest.NewRecorder()
		fx.srv.Handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatalf("verify: %d", w.Code)
		}
	}
}

// BenchmarkDPPMultiLang benchmarks localization with different Accept-Language headers.
func BenchmarkDPPMultiLang(b *testing.B) {
	fx := setupBenchmarkFixture(b)
	defer fx.srv.Close()

	languages := []string{"en", "zh", "es", "de", "fr"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		lang := languages[i%len(languages)]
		req := httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/"+benchmarkBatchNo()+"?lang="+lang, nil)
		req.Header.Set("Accept-Language", lang)
		w := httptest.NewRecorder()
		fx.srv.Handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatalf("dpp %s: %d", lang, w.Code)
		}
	}
}

// BenchmarkDPPThreeView benchmarks the three-view context filtering.
func BenchmarkDPPThreeView(b *testing.B) {
	fx := setupBenchmarkFixture(b)
	defer fx.srv.Close()

	views := []string{"regulator", "recycler", "consumer"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		view := views[i%len(views)]
		req := httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/"+benchmarkBatchNo()+"?view="+view, nil)
		w := httptest.NewRecorder()
		fx.srv.Handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatalf("view %s: %d", view, w.Code)
		}
	}
}

// BenchmarkJSONLD benchmarks JSON-LD content negotiation.
func BenchmarkJSONLD(b *testing.B) {
	fx := setupBenchmarkFixture(b)
	defer fx.srv.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/"+benchmarkBatchNo()+"/jsonld", nil)
		req.Header.Set("Accept", "application/ld+json")
		req.Header.Set("X-Api-Key", "bench-secret-key")
		w := httptest.NewRecorder()
		fx.srv.Handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatalf("jsonld: %d", w.Code)
		}
	}
}

// BenchmarkQRGeneration benchmarks QR code generation.
func BenchmarkQRGeneration(b *testing.B) {
	fx := setupBenchmarkFixture(b)
	defer fx.srv.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/"+benchmarkBatchNo()+"/qr", nil)
		req.Header.Set("X-Api-Key", "bench-secret-key")
		w := httptest.NewRecorder()
		fx.srv.Handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatalf("qr: %d", w.Code)
		}
	}
}

// BenchmarkSubscriptionPlanListing benchmarks B-01 plan listing.
func BenchmarkSubscriptionPlanListing(b *testing.B) {
	fx := setupBenchmarkFixture(b)
	defer fx.srv.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/subscriptions/plans", nil)
		req.Header.Set("Authorization", "Bearer "+fx.token)
		w := httptest.NewRecorder()
		fx.srv.Handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatalf("plans: %d", w.Code)
		}
	}
}

// BenchmarkConcurrentDPPAccess benchmarks concurrent DPP access.
func BenchmarkConcurrentDPPAccess(b *testing.B) {
	fx := setupBenchmarkFixture(b)
	defer fx.srv.Close()

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/"+benchmarkBatchNo(), nil)
			req.Header.Set("X-Api-Key", "bench-secret-key")
			w := httptest.NewRecorder()
			fx.srv.Handler.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				b.Fatalf("concurrent dpp: %d", w.Code)
			}
		}
	})
}

// BenchmarkMeteringEvent measures the overhead of subscription metering.
func BenchmarkMeteringEvent(b *testing.B) {
	fx := setupBenchmarkFixture(b)
	defer fx.srv.Close()

	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/subscriptions/meter", nil)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+fx.token)
		w := httptest.NewRecorder()
		fx.srv.Handler.ServeHTTP(w, req)
		// Expected to fail with invalid body, but we measure the middleware overhead.
		_ = w.Code
	}
}

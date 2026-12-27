// Package metrics collects Prometheus-compatible observability signals for the
// plastic-chain backend. Two metric families live here:
//
//  1. HTTP — request counters (method, path, status) and latency histograms
//     (latency buckets by status-class). Registered on prometheus.MustRegister
//     at init time so BuildApp only needs to call CollectHTTP() and
//     MountMetricsHandler().
//
//  2. Business — material throughput, batch passport counts, recycling order
//     status gauges, carbon accounting aggregates. These require repository
//     handles and are only populated on each /metrics scrape.
//
// All metric names follow the prometheus convention: lowercase with underscores,
// prefixed with the domain when there is ambiguity (e.g.
// plastic_chain_dpp_passports_done). The old hand-rolled /metrics endpoint in
// app.go is replaced by this package.
package metrics

import (
	"fmt"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/internal/repository"
)

// ---------------------------------------------------------------------------
// HTTP request metrics
// ---------------------------------------------------------------------------

var (
	httpRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "plastic_chain_http_requests_total",
			Help: "Total number of HTTP requests, grouped by method, route path, and status class.",
		},
		[]string{"method", "path", "status_class"},
	)
	httpRequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "plastic_chain_http_request_duration_seconds",
			Help:    "HTTP request latency in seconds, grouped by method and route path.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path"},
	)
	httpRequestsInFlight = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "plastic_chain_http_requests_in_flight",
			Help: "Number of HTTP requests currently being processed.",
		},
		[]string{"method"},
	)
)

func init() {
	prometheus.MustRegister(httpRequestsTotal)
	prometheus.MustRegister(httpRequestDuration)
	prometheus.MustRegister(httpRequestsInFlight)
}

// HTTPMiddleware installs the standard request-count/latency instrumentation.
// It MUST be added to the engine before any business middleware so every
// request is captured regardless of auth or audit outcome.
func HTTPMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.FullPath()
		if path == "" {
			path = "/unknown"
		}

		// In-flight counter.
		httpRequestsInFlight.WithLabelValues(c.Request.Method).Inc()
		defer httpRequestsInFlight.WithLabelValues(c.Request.Method).Dec()

		c.Next()

		duration := time.Since(start).Seconds()
		statusClass := statusClassOf(c.Writer.Status())
		httpRequestsTotal.WithLabelValues(c.Request.Method, path, statusClass).Inc()
		httpRequestDuration.WithLabelValues(c.Request.Method, path).Observe(duration)
	}
}

func statusClassOf(code int) string {
	switch {
	case code < 200:
		return "1xx"
	case code < 300:
		return "2xx"
	case code < 400:
		return "3xx"
	case code < 500:
		return "4xx"
	default:
		return "5xx"
	}
}

// MountMetricsHandler exposes /metrics in Prometheus exposition format.
// Call this from BuildApp alongside the existing route registration.
func MountMetricsHandler(r *gin.Engine) {
	r.Handle("GET", "/metrics", gin.WrapH(promhttp.Handler()))
}

// ---------------------------------------------------------------------------
// Business metrics
// ---------------------------------------------------------------------------

// BusinessMetrics collects material-throughput and DPP-governance gauges on
// demand. Zero-copy: read counts at scrape time, not at build time.
type BusinessMetrics struct {
	recyclingRepo     *repository.RecyclingOrderRepository
	exchangeOrderRepo *repository.ExchangeOrderRepository
	batchPassportRepo *repository.BatchPassportRepository
	recoveryRepo      *repository.RecoveryPointRepository
	notificationRepo  *repository.NotificationRepository
	userRepo          *repository.UserRepository
	mu                sync.RWMutex
}

// NewBusinessMetrics builds the business-metric collector. Pass nil for any
// repo that is unavailable (e.g. in tests that only migrate a subset of tables).
func NewBusinessMetrics(
	recyclingRepo *repository.RecyclingOrderRepository,
	exchangeOrderRepo *repository.ExchangeOrderRepository,
	batchPassportRepo *repository.BatchPassportRepository,
	recoveryRepo *repository.RecoveryPointRepository,
	notificationRepo *repository.NotificationRepository,
	userRepo *repository.UserRepository,
) *BusinessMetrics {
	return &BusinessMetrics{
		recyclingRepo:     recyclingRepo,
		exchangeOrderRepo: exchangeOrderRepo,
		batchPassportRepo: batchPassportRepo,
		recoveryRepo:      recoveryRepo,
		notificationRepo:  notificationRepo,
		userRepo:          userRepo,
	}
}

// ---------------------------------------------------------------------------
// Business gauges (registered at init time, populated at scrape time)
// ---------------------------------------------------------------------------

var (
	recyclingPending = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "plastic_chain_recycling_pending",
		Help: "Number of recycling orders awaiting verification.",
	})
	recyclingToday = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "plastic_chain_recycling_orders_today",
		Help: "Number of recycling orders created today.",
	})
	dppPassportsPending = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "plastic_chain_dpp_passports_pending",
		Help: "Number of batch passports in PENDING state.",
	})
	dppPassportsDone = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "plastic_chain_dpp_passports_done",
		Help: "Number of batch passports in DONE state.",
	})
	dppPassportsShipped = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "plastic_chain_dpp_passports_shipped",
		Help: "Number of batch passports in SHIPPED state.",
	})
	dppPassportsRegistered = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "plastic_chain_dpp_passports_registered",
		Help: "Number of batch passports successfully registered in the EU DPP registry.",
	})
	exchangeOrdersTotal = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "plastic_chain_exchange_orders_total",
		Help: "Total number of exchange orders.",
	})
	recoveryPointsActive = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "plastic_chain_recovery_points_active",
		Help: "Number of currently active recovery points.",
	})
	notificationsTotal = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "plastic_chain_notifications_total",
		Help: "Total number of notification rows.",
	})
	notificationsRead = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "plastic_chain_notifications_read",
		Help: "Number of read notification rows.",
	})
	// 北极星：月度循环塑料总重量（kg）。用 gauge 而不是 counter，因为它在月初
	// 会回落 —— 这不是 bug，是「按月重算」的定义。抓到这个回落就知道跨月了。
	northStarMonthlyKg = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "plastic_chain_north_star_monthly_kg",
		Help: "Recycled plastic weight (kg) of VERIFIED orders created within the current calendar month (server local time). Resets at month boundary by design.",
	})
	usersTotal = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "plastic_chain_users_total",
		Help: "Total number of registered users.",
	})
)

func init() {
	prometheus.MustRegister(recyclingPending)
	prometheus.MustRegister(recyclingToday)
	prometheus.MustRegister(dppPassportsPending)
	prometheus.MustRegister(dppPassportsDone)
	prometheus.MustRegister(dppPassportsShipped)
	prometheus.MustRegister(dppPassportsRegistered)
	prometheus.MustRegister(exchangeOrdersTotal)
	prometheus.MustRegister(recoveryPointsActive)
	prometheus.MustRegister(notificationsTotal)
	prometheus.MustRegister(notificationsRead)
	prometheus.MustRegister(northStarMonthlyKg)
	prometheus.MustRegister(usersTotal)
}

// ---------------------------------------------------------------------------
// DPP consumer observability (F-06 / S-03)
// ---------------------------------------------------------------------------
//
// These counters power both abuse detection (S-03: enumerate-style crawling of
// /open DPP verify endpoints) and the commercialization data loop (§3.6: how
// many consumers actually scan & verify, and the distribution of seal/eidas/
// content trust outcomes). They are incremented directly by the DPP handlers,
// independent of the per-route HTTP counter, so they survive route-path
// changes and can be sliced by verification state.

var (
	dppScanTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "plastic_chain_dpp_scan_total",
		Help: "Total number of consumer-facing DPP scan/resolve attempts (GetDPP / GS1 resolve / resolver).",
	})
	dppVerifyStateTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "plastic_chain_dpp_verify_state_total",
			Help: "DPP combined-verification outcomes, labeled by state (seal/eidas/content) and result (valid/invalid).",
		},
		[]string{"state", "result"},
	)
	// dppNotFoundTotal tracks 404 responses from public DPP endpoints.
	// High ratios of not-found to total scans indicate enumeration/crawling attacks.
	dppNotFoundTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "plastic_chain_dpp_not_found_total",
		Help: "Number of 404 responses from public DPP endpoints (batch not found).",
	})
)

func init() {
	prometheus.MustRegister(dppScanTotal)
	prometheus.MustRegister(dppVerifyStateTotal)
	prometheus.MustRegister(dppNotFoundTotal)
}

// RecordDPPScan increments the consumer DPP scan counter. Call it from any
// consumer-facing DPP read/resolve entry point.
func RecordDPPScan() { dppScanTotal.Inc() }

// RecordDPPVerifyState records one verification state outcome for a combined
// DPP verify call (S29). Call once per state (seal/eidas/content).
func RecordDPPVerifyState(state string, result string) {
	dppVerifyStateTotal.WithLabelValues(state, result).Inc()
}

// RecordDPPNotFound increments the not-found counter for public DPP endpoints.
// Call this when a batch passport is not found (404 response).
func RecordDPPNotFound() { dppNotFoundTotal.Inc() }

// BoolToResult maps a boolean verification outcome to a stable metric label.
func BoolToResult(valid bool) string {
	if valid {
		return "valid"
	}
	return "invalid"
}

// Collect refreshes all business gauges from the DB at scrape time.
func (bm *BusinessMetrics) Collect() {
	bm.mu.RLock()
	defer bm.mu.RUnlock()

	if bm.recyclingRepo != nil {
		if v, err := bm.recyclingRepo.CountPending(); err == nil {
			recyclingPending.Set(float64(v))
		}
		if v, err := bm.recyclingRepo.CountToday(); err == nil {
			recyclingToday.Set(float64(v))
		}
		// 北极星用与看板同一个窗口函数（period.Month），避免「接口显示的本月」
		// 和「监控图上的本月」在跨月那几秒钟打架。
		monthStart, monthEnd, _ := period.Month(time.Now())
		if v, err := bm.recyclingRepo.SumVerifiedInWindow(monthStart, monthEnd); err == nil {
			northStarMonthlyKg.Set(v)
		}
	}
	if bm.batchPassportRepo != nil {
		if v, err := bm.batchPassportRepo.CountByStatus(model.PassportPending); err == nil {
			dppPassportsPending.Set(float64(v))
		}
		if v, err := bm.batchPassportRepo.CountByStatus(model.PassportDone); err == nil {
			dppPassportsDone.Set(float64(v))
		}
		if v, err := bm.batchPassportRepo.CountByStatus(model.PassportShipped); err == nil {
			dppPassportsShipped.Set(float64(v))
		}
		if v, err := bm.batchPassportRepo.CountRegistered(); err == nil {
			dppPassportsRegistered.Set(float64(v))
		}
	}
	if bm.exchangeOrderRepo != nil {
		if v, err := bm.exchangeOrderRepo.CountAll(); err == nil {
			exchangeOrdersTotal.Set(float64(v))
		}
	}
	if bm.recoveryRepo != nil {
		if v, err := bm.recoveryRepo.CountActive(); err == nil {
			recoveryPointsActive.Set(float64(v))
		}
	}
	if bm.notificationRepo != nil {
		if v, err := bm.notificationRepo.CountAll(); err == nil {
			notificationsTotal.Set(float64(v))
		}
		if v, err := bm.notificationRepo.CountRead(); err == nil {
			notificationsRead.Set(float64(v))
		}
	}
	if bm.userRepo != nil {
		if v, err := bm.userRepo.CountAll(); err == nil {
			usersTotal.Set(float64(v))
		}
	}
}

// ---------------------------------------------------------------------------
// Go runtime metrics
// ---------------------------------------------------------------------------

var goGoroutines = prometheus.NewGaugeFunc(prometheus.GaugeOpts{
	Name: "plastic_chain_go_goroutines",
	Help: "Number of goroutines in this process.",
}, func() float64 {
	return float64(runtime.NumGoroutine())
})

func init() {
	prometheus.MustRegister(goGoroutines)
}

// ---------------------------------------------------------------------------
// Diagnostic
// ---------------------------------------------------------------------------
func _() { _ = fmt.Sprintf; _ = strconv.Itoa; _ = time.Now() }

// Package app wires the gin engine: repositories, services, handlers and all
// route registrations. It is intentionally separated from cmd/server/main.go
// so the exact same engine can be constructed against an in-memory sqlite
// database in tests (see docs/R9-integration-ARCHITECTURE.md §2.6) without a
// real MySQL connection.
package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	// SEC-5: pprof 处理函数只注册到 registerObservability 内的私有 mux，且该 mux 仅监听
	// 127.0.0.1；gin 引擎 r 与 http.DefaultServeMux 均未对外暴露 /debug/pprof。
	"net/http/pprof" // #nosec G108 -- pprof 隔离在 loopback 私有 mux，未挂到公开引擎
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/client"
	"github.com/plastic-chain/backend/internal/config"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/metrics"
	"github.com/plastic-chain/backend/internal/middleware"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/internal/service/bom"
	"github.com/plastic-chain/backend/internal/service/erp"
	"github.com/plastic-chain/backend/internal/service/gamification"
	"github.com/plastic-chain/backend/internal/service/saas"
	"github.com/plastic-chain/backend/internal/service/supplier"
	"github.com/plastic-chain/backend/internal/ws"
	"github.com/plastic-chain/backend/pkg/carbonhub"
	"github.com/plastic-chain/backend/pkg/certseal"
	"github.com/plastic-chain/backend/pkg/dppsig"
	"github.com/plastic-chain/backend/pkg/eidas"
	"github.com/plastic-chain/backend/pkg/jwt"
	wechatlogin "github.com/plastic-chain/backend/pkg/wechat"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"gorm.io/gorm"
)

// BuildApp constructs the gin engine, wires all dependencies and registers
// every route exactly as the previous inline implementation in cmd/server/main.go
// did. It loads configuration for the JWT secret and the AI service client,
// falling back to safe defaults when the environment is not fully populated
// (e.g. when built against an in-memory sqlite DB in tests).
func BuildApp(db *gorm.DB) *gin.Engine {
	cfg, err := config.Load()
	if err != nil {
		// No full environment (e.g. unit/contract tests against sqlite): use
		// deterministic defaults so the engine can still be built. The dev
		// secret is only used in this fallback path.
		cfg = &config.Config{
			Server:    config.ServerConfig{Port: "8080", Env: "test"},
			JWT:       config.JWTConfig{Secret: "test-secret"},
			AIService: config.AIServiceConfig{URL: "http://localhost:8000", TimeoutSec: 3},
			// S10: 测试兜底也给一把确定性的印章密钥。给空值看似"更安全"，
			// 实则会让所有契约测试都跑在 seal_algo=NONE 的降级分支上——
			// 防篡改链就此永远处于"已实现但从未被集成测试覆盖"的状态。
			// 这条兜底路径只在 config.Load() 失败时生效，而 cmd/server/main.go
			// 会先行 log.Fatalf，生产环境到不了这里。
			// S11-②: 与 handler/open_handler_test.go 的 setupOpen 共用同一把 key，
			// 确保 BuildApp 的 legacy 路径与直接构造 sealer 的路径产生相同印章。
			CertSeal: config.CertSealConfig{
				Key:         "test-cert-seal-key-32-chars-min!!",
				ActiveKeyID: "k1",
			},
		}
	}

	if err := jwt.Init(cfg.JWT.Secret); err != nil {
		log.Printf("warning: jwt init failed: %v (using test secret)", err)
		_ = jwt.Init("test-secret-default-32-chars!!")
	}

	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	refreshRepo := repository.NewRefreshTokenRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	appealRepo := repository.NewAppealRepository(db)
	verifyEffectRepo := repository.NewVerifyEffectRepository(db)
	productRepo := repository.NewProductRepository(db)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	// R12 FE-4 智能派单仓储。
	dispatchRepo := repository.NewDispatchTaskRepository(db)
	sysConfigRepo := repository.NewSysConfigRepository(db)
	inviteRepo := repository.NewInviteRelationRepository(db)
	challengeRepo := repository.NewChallengeRepository(db)
	teamRepo := repository.NewTeamRepository(db)
	orgRepo := repository.NewOrganizationRepository(db)
	contestRepo := repository.NewContestTemplateRepository(db)
	// R12 第三波 FE-2 / FE-5 repositories.
	batchRepo := repository.NewProductionBatchRepository(db)
	certRepo := repository.NewCertRecordRepository(db)
	sourceRecordRepo := repository.NewSourceRecordRepository(db)
	// R12 CO-3 生产者认证审计仓储。
	orgCertAuditLogRepo := repository.NewOrgCertAuditLogRepository(db)
	auditRepo := repository.NewAuditLogRepository(db)
	idemRepo := repository.NewIdempotencyRecordRepository(db)
	// S6 参赛核心团队花名册（与 R11 的 C 端游戏化 Team 是两张独立的表）。
	projectMemberRepo := repository.NewProjectMemberRepository(db)

	// Seed example challenges the first time the table is empty.
	if serr := challengeRepo.SeedIfEmpty(); serr != nil {
		// Non-fatal: logging is skipped here to keep BuildApp side-effect free
		// for tests; the main server logs this warning via log.Printf.
		_ = serr
	}

	// Social / gamification services.
	inviteService := service.NewInviteService(inviteRepo, userRepo, pointsRepo)
	leaderboardService := service.NewLeaderboardService(userRepo, pointsRepo, carbonRepo)

	// WeChat login: 配置了真实凭证就走官方 code2session；否则只有非生产环境
	// 才允许演示身份。生产环境的凭证缺失会在 config.Load 阶段直接启动失败。
	var wechatExchanger service.WechatCodeExchanger
	if cfg.Wechat.AppID != "" && cfg.Wechat.AppSecret != "" {
		wechatExchanger = wechatlogin.NewClient(cfg.Wechat.AppID, cfg.Wechat.AppSecret)
	}
	allowDemoLogin := cfg.Server.Env != "production"
	authService := service.NewAuthService(userRepo, carbonRepo, pointsRepo, refreshRepo, inviteService, wechatExchanger, allowDemoLogin)
	userService := service.NewUserService(userRepo, carbonRepo, pointsRepo, inviteService)
	teamService := service.NewTeamService(teamRepo, userRepo, carbonRepo, pointsRepo)
	// AI material-recognition client (R7). Only contacted at runtime.
	aiClient := client.New(cfg.AIService.URL, cfg.AIService.TimeoutSec)

	// ===== R12 realtime hub + notification/carbon/bigscreen services (Q2/FE-3/SP-1/CO-4) =====
	notificationRepo := repository.NewNotificationRepository(db)
	bigscreenSvc := service.NewBigScreenService(teamService, leaderboardService, userRepo, sysConfigRepo)
	leaderboardProvider := service.NewLeaderboardProvider(bigscreenSvc, "all", "carbon")
	// realtimeHub owns the "board:live" periodic tick (defaultRoom) and the
	// per-user "user:{id}" rooms used for notification pushes.
	realtimeHub := ws.NewHub(leaderboardProvider, 3*time.Second, "board:live")
	go realtimeHub.Run()
	notificationService := service.NewNotificationService(notificationRepo, repository.NewNotificationPreferenceRepository(db), realtimeHub)
	carbonService := service.NewCarbonService(carbonRepo)

	challengeService := service.NewChallengeService(challengeRepo, pointsRepo, carbonRepo, repository.NewChallengeClaimRepository(db), db)
	badgeService := service.NewBadgeService(recyclingRepo, userRepo, leaderboardService, inviteService)
	socialHandler := handler.NewSocialHandler(leaderboardService, challengeService, badgeService)
	inviteHandler := handler.NewInviteHandler(inviteService)

	// ===== R12 第二波（FE-8/UX-3/CO-1/UX-2/SP-3/SP-5/CO-2）services + handlers =====
	// GamificationService 依赖 badgeService/noti/carbon/points/user/sysConfig，
	// 并反向被 recyclingService 在 VerifyOrder 落库后挂接（不破坏既有基础分发放）。
	// planetSvc 同时供星球页查询与「跨越阈值发奖」使用（R19 P0-2）。
	planetSvc := gamification.NewPlanetService()
	gamificationService := service.NewGamificationService(
		userRepo, carbonRepo, pointsRepo, badgeService, notificationService,
		realtimeHub, sysConfigRepo, planetSvc,
	)
	locationService := service.NewLocationService(recoveryRepo)
	leagueHandler := handler.NewLeagueHandler(teamService)
	gamificationHandler := handler.NewGamificationHandler(gamificationService)
	mapHandler := handler.NewMapHandler(locationService)
	contestHandler := handler.NewContestHandler(contestRepo)
	// R12 第三波 FE-2 / FE-5 services + handlers.
	processingShopSvc := service.NewProcessingShopService(batchRepo, orgRepo, sourceRecordRepo, sysConfigRepo, nil)
	// S10 防篡改印章：密钥缺失时 sealer 自动降级为 NONE，服务照常启动，
	// 但降级状态会写进每一行数据、并在校验接口里如实上报（不假装安全）。
	// S11-②: 支持 key rotation，通过 KeyManager 管理多版本密钥。
	certKeyMgr, mgrErr := certseal.NewKeyManager(cfg.JWT.Secret)
	if mgrErr != nil {
		log.Printf("warning: cert key manager failed: %v (certificates will be issued without tamper-evidence)", mgrErr)
		certKeyMgr = nil
	}
	var certSealer *certseal.Sealer
	if certKeyMgr != nil {
		certSealer = certseal.New("")
		certSealer.SetKeyManager(certKeyMgr)
		if cfg.CertSeal.ActiveKeyID != "" {
			// Explicit active key ID overrides the default (first key).
			// Note: KeyManager doesn't have a SetActiveID method; the active
			// key is determined by CERT_SEAL_ACTIVE_KEY_ID env var at build time.
		}
	} else {
		certSealer = certseal.New(cfg.CertSeal.Key)
	}
	if !certSealer.Enabled() {
		log.Printf("warning: CERT_SEAL_KEY not configured - certificates will be issued WITHOUT tamper-evidence seals (seal_algo=NONE)")
	}
	// S25/eIDAS wiring: build a live eIDAS seal manager from the configured
	// cert/key PEMs. Active only when cfg.Eidas.Enabled AND both file paths
	// are set. Any read/parse failure degrades gracefully to nil — the
	// passport service then skips the eIDAS layer (HMAC-only) and
	// /verify-eidas returns 503. This closes the audit's "eIDAS is a dead
	// module" finding: the S23/S25 code was written but never wired in.
	var eidasMgr *eidas.Manager
	if cfg.Eidas.Enabled && cfg.Eidas.CertPath != "" && cfg.Eidas.KeyPath != "" {
		certPEM, rerr := os.ReadFile(cfg.Eidas.CertPath)
		keyPEM, kerr := os.ReadFile(cfg.Eidas.KeyPath)
		if rerr != nil || kerr != nil {
			log.Printf("warning: eidas cert/key read failed (cert=%v key=%v) — eIDAS seal disabled", rerr, kerr)
		} else if m, merr := eidas.NewManager(string(certPEM), string(keyPEM), cfg.Eidas.KeyID); merr != nil {
			log.Printf("warning: eidas manager init failed: %v — eIDAS seal disabled", merr)
		} else {
			eidasMgr = m
		}
	} else if cfg.Eidas.Enabled {
		log.Printf("warning: eidas enabled but CertPath/KeyPath missing — eIDAS seal disabled")
	}
	if eidasMgr != nil {
		log.Printf("info: eIDAS Qualified Electronic Seal manager active (key=%s)", cfg.Eidas.KeyID)
	}

	// F-A: DPP batch passport service — seals each production batch with an
	// HMAC when all fields are final (DONE). nil-safe: tests without a seal
	// key still pass (certSealer is nil when key is missing).
		// ADR-032 对外可离线验证签名：密钥环在这里构造一次，JWKS 端点与护照签发共用。
	//
	// 配置的合法性已在 config.Load 里校验过（半开配置直接启动失败），所以这里
	// 的 err 只会在「配置合法但密钥环构造仍有问题」时出现。此时**不签**也比
	// 签一个别人验不过的东西好：ring=nil 会让 JWKS 端点老实返回「未启用」。
	dppRing, dppRingErr := dppsig.NewKeyRing(dppsig.KeyRingConfig{
		PrivateKey:  cfg.DPPSign.PrivateKey,
		Kid:         cfg.DPPSign.Kid,
		NotBefore:   cfg.DPPSign.NotBefore,
		NotAfter:    cfg.DPPSign.NotAfter,
		RetiredKeys: cfg.DPPSign.RetiredKeys,
	})
	if dppRingErr != nil {
		log.Printf("warning: DPP signing key ring failed: %v (passports will be issued without offline-verifiable signature)", dppRingErr)
		dppRing = nil
	}
	dppKeysHandler := handler.NewDPKeysHandler(dppRing)
	batchPassportRepo := repository.NewBatchPassportRepository(db)
	batchPassportSvc := service.NewBatchPassportService(batchPassportRepo, carbonRepo, certSealer, eidasMgr, orgRepo, sysConfigRepo, service.WithDPPSigner(dppRing))
	// Wire the passport service into the processing shop lifecycle hooks.
	processingShopSvc = service.NewProcessingShopService(batchRepo, orgRepo, sourceRecordRepo, sysConfigRepo, batchPassportSvc)
	certSvc := service.NewCertService(certRepo, carbonRepo, teamRepo, userRepo, certSealer)
	processingShopHandler := handler.NewProcessingShopHandler(processingShopSvc)
	batchPassportHandler := handler.NewBatchPassportHandler(batchPassportSvc, eidasMgr)
	// audit#2：接入此前未引用的 GS1 Digital Link 解析器（batch 优先 + 紧凑段 + X-Resolver-Domain）。
	dppResolverHandler := handler.NewDPPResolverHandler(batchPassportSvc)
	// D-01: QR code generation for DPP GS1 Digital Link URIs.
	qrHandler := handler.NewQRHandler(batchPassportSvc)
	certHandler := handler.NewCertHandler(certSvc)
	// R12 CO-3 溯源生产者认证：认证服务 + 溯源聚合服务（依赖认证服务做 producer 推导）。
	// 声明置于 handler 装配之前，供 organizationHandler / sourceHandler 引用。
	orgCertSvc := service.NewOrganizationCertService(orgRepo, orgCertAuditLogRepo, certRepo, certSealer)
	bomRepo := repository.NewProductBOMRepository(db)
	sourceProductSvc := service.NewSourceProductService(productRepo, batchRepo, orgRepo, sourceRecordRepo, orgCertSvc, carbonRepo, bomRepo)
	organizationHandler := handler.NewOrganizationHandler(orgRepo, orgCertSvc)

	// R12 FE-4 智能派单服务（复用既有 locationService / carbonRepo / repos）。
	dispatchSvc := service.NewDispatchService(locationService, carbonRepo, dispatchRepo, recoveryRepo, recyclingRepo)

	credentialRepo := repository.NewCredentialEventRepository(db)
	recyclingService := service.NewRecyclingService(recyclingRepo, userRepo, carbonRepo, recoveryRepo, pointsRepo, notificationService, teamService, inviteService, gamificationService, aiClient, dispatchSvc, verifyEffectRepo, credentialRepo, db) // P0-B: thread db for VerifyOrder atomic transaction

	dashboardService := service.NewDashboardService(recyclingRepo, recoveryRepo, userRepo, pointsRepo)
	dashboardWSHandler := handler.NewDashboardWSHandler(dashboardService)

	// R12 handlers (FE-3 / SP-1 / CO-4 / FE-1).
	notificationHandler := handler.NewNotificationHandler(notificationService)
	leaderboardWSHandler := handler.NewLeaderboardWSHandler(realtimeHub, leaderboardProvider)
	notifyWSHandler := handler.NewNotifyWSHandler(realtimeHub)
	carbonHandler := handler.NewCarbonHandler(carbonService, carbonRepo)
	bigscreenHandler := handler.NewBigScreenHandler(bigscreenSvc)

	// S-04: Share token service for consumer-facing carbon endpoints.
	shareTokenRepo := repository.NewShareTokenRepository(db)
	shareTokenSvc := service.NewShareTokenService(shareTokenRepo)
	shareTokenHandler := handler.NewShareTokenHandler(shareTokenSvc, carbonRepo.CarbonForUser)

	// R13 P1 UX-4 NPS·CSI 满意度调研（后端服务 + 处理器）。
	satisfactionRepo := repository.NewSatisfactionRepository(db)
	satisfactionService := service.NewSatisfactionService(satisfactionRepo)
	satisfactionHandler := handler.NewSatisfactionHandler(satisfactionService)

	// FE-10 争议申诉工单（C 端提交 / 后台裁决）。
	appealSvc := service.NewAppealService(appealRepo, recyclingRepo, notificationService)
	appealHandler := handler.NewAppealHandler(appealSvc)

	authHandler := handler.NewAuthHandler(authService, userService, recoveryRepo)
	userHandler := handler.NewUserHandler(userService)
	recyclingHandler := handler.NewRecyclingHandler(recyclingService)
	sourceHandler := handler.NewSourceHandler(productRepo, sourceProductSvc, cfg.Sharing.TraceBaseURL)
	mallHandler := handler.NewMallHandler(db, itemRepo, orderRepo, userRepo, pointsRepo, recoveryRepo, locationService)
	adminHandler := handler.NewAdminHandler(recyclingRepo, itemRepo, orderRepo, recoveryRepo, sysConfigRepo, dashboardService)
	verifierAdminHandler := handler.NewVerifierAdminHandler(recoveryRepo, userRepo)
	verifierPointHandler := handler.NewVerifierPointHandler(recoveryRepo)
	teamHandler := handler.NewTeamHandler(teamService)

	// B-01: SaaS 订阅计费模块（三级合作模型 + 阶梯定价 + 计量审计）。
	planService := service.NewPlanService(db)
	subscriptionService := service.NewSubscriptionService(db)
	billingService := service.NewBillingService(db)
	partnershipService := service.NewPartnershipService(db)
	subscriptionHandler := handler.NewSubscriptionHandler(planService, subscriptionService, billingService, partnershipService)

	// S43-S47: 碳普惠平台互通、游戏化激励
	carbonHubSvc := carbonhub.NewCarbonHubService()
	// R18 任务中心：进度从核销/邀请等权威事件实时派生，领取与积分流水同事务。
	taskClaimRepo := repository.NewTaskClaimRepository(db)
	taskShareRepo := repository.NewTaskShareRepository(db)
	taskSvc := service.NewTaskService(
		gamification.NewTaskCatalog(),
		recyclingRepo,
		inviteRepo,
		carbonRepo,
		pointsRepo,
		taskClaimRepo,
		taskShareRepo,
		planetSvc,
	)

	// ADR-025 §3 C 通道：scenario / carbon_asset / marketplace / treeproject
	// 四域为 v3 已砍扩展面（零调用方、纯攻击面），路由与 handler 一并移除；
	// service 包暂存未删（最终处置另立裁定）。
	carbonHubHandler := handler.NewCarbonHubHandler(carbonHubSvc)
	planetHandler := handler.NewPlanetHandler(planetSvc, carbonRepo.CarbonForUser)
	taskHandler := handler.NewTaskHandler(taskSvc)
	saasHandler := handler.NewSaaSHandler(saas.NewSaaSService())

	// S55: 供应链数据采集 — 供应商管理、BOM解析、ERP集成
	supplierHandler := handler.NewSupplierHandler(supplier.NewService())
	bomHandler := handler.NewBOMHandler(bom.NewService())
	erpHandler := handler.NewERPHandler(erp.NewService())

	// R14 SP-6: 赛事举证数据包一键导出（挑战杯 / 互联网+ 佐证材料包）。
	// S2: 区域覆盖矩阵（红旅·实效性的下沉证明）。数据包第六页与
	// /competition/coverage-matrix 走同一个 CoverageService，保证看板与
	// 导出物的数字永远一致 —— 两处对不上是致命扣分项。
	evidenceSvc := service.NewEvidenceService(recyclingRepo, certRepo, pointsRepo, recoveryRepo, userRepo, carbonRepo)
	coverageSvc := service.NewCoverageService(recoveryRepo)
	// S1 申报书数据页：与举证数据包共用同一批仓储与同一个 CoverageService，
	// 因此两份材料的数字必然同源；ApplicationService 内部还会做一次跨页勾稽
	// 自检，一旦两条计算路径漂移就在导出物里直接报警。
	applicationSvc := service.NewApplicationService(recyclingRepo, userRepo, pointsRepo, certRepo, recoveryRepo, coverageSvc)
	// S6 育人成效与团队效能：把一直躺着没用的 audit_logs 变成「团队投入真实性」
	// 的物证。教育维度(~30分)+团队维度(15-25分)接近总分一半，而这两块此前
	// 系统侧零支撑，只能靠 PPT 自说自话。
	talentSvc := service.NewTalentService(projectMemberRepo, auditRepo, recyclingRepo, userRepo)
	// S3 知识产权佐证台账：不是又一个专利管理系统（phpIP / fastadmin-ipr 早
	// 已把存储与年费提醒做透），而是「参赛资格及形式审查」体检器 —— 已授权
	// 无证书、已受理无申请号、已转让、指导教师挂第一作者，这四类是形式审查
	// 直接刷掉的硬伤。共用 projectMemberRepo，署名以花名册为准，杜绝把老师
	// 自报成学生。
	ipRepo := repository.NewIntellectualPropertyRepository(db)
	ipSvc := service.NewIPService(ipRepo, projectMemberRepo)

	// S4 外部佐证核对：把盖章文件上印的数字，拿平台按同一口径重算一遍。
	// 点位级声称走 coverageSvc（与第六页同源），全平台声称走 recyclingRepo
	// （与第一页同源）—— 刻意不引入第三套聚合，否则本页与它要核对的两页
	// 之间反而会先打起来。
	evRepo := repository.NewExternalEvidenceRepository(db)
	evSvc := service.NewExternalEvidenceService(evRepo, coverageSvc, recyclingRepo)

	// S5 路演数据页。Takes the application service rather than the repositories
	// on purpose: the pitch slide must be a view over the submitted figures,
	// never a second computation that could drift away from them.
	pitchSvc := service.NewPitchService(applicationSvc)

	// S7 跨页对账闸门。故意同时拿 coverageSvc 和两个仓储：对账的全部意义在于
	// 两侧必须走**互相独立**的算路（左侧经回收点分组，右侧直查订单表）。若让
	// 它复用同一条聚合，两边永远相等，闸门就退化成了一句自我恭维。
	reconSvc := service.NewReconciliationService(coverageSvc, recyclingRepo, recoveryRepo)

	evidenceSvc.WithCoverage(coverageSvc).WithApplication(applicationSvc).
		WithTalent(talentSvc).WithIP(ipSvc).WithEvidence(evSvc)
	competitionHandler := handler.NewCompetitionHandler(
		evidenceSvc, coverageSvc, applicationSvc, talentSvc, ipSvc, evSvc, pitchSvc, reconSvc)

	r := gin.New()
	if err := r.SetTrustedProxies([]string{"127.0.0.1", "::1"}); err != nil {
		log.Printf("warning: SetTrustedProxies failed: %v (XFF spoofing protection disabled)", err)
	}
	r.Use(middleware.CORS())
	// S22/observability: instrument every HTTP request (count + latency +
	// in-flight) on the default Prometheus registry, exposed at /metrics.
	// Previously defined-and-unit-tested but never mounted — request metrics
	// stayed at 0. Mounted first so it wraps the full request lifecycle.
	r.Use(metrics.HTTPMiddleware())
	// OWASP A03:2021 (XSS) defense-in-depth: security headers + CSP on every
	// response. Complements the SPA's <meta> CSP (which can't express
	// frame-ancestors / report-uri) and the nginx-delivered document CSP.
	r.Use(middleware.SecurityHeaders())
	r.Use(middleware.StructuredLogger())
	r.Use(middleware.TraceID())
	r.Use(middleware.AuditLog())
	r.Use(middleware.AuditLogDB(auditRepo))
	r.Use(middleware.Idempotency())
	r.Use(middleware.IdempotencyDB(idemRepo))

	r.GET("/health", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })

	// Realtime dashboard stream (anonymous demo allowed; optional ?token= for auth).
	r.GET("/ws/dashboard", dashboardWSHandler.Handle)

	// R12 realtime streams: leaderboard (board:live) + per-user notifications (user:{id}).
	r.GET("/ws/leaderboard", leaderboardWSHandler.Handle)
	r.GET("/ws/notify", notifyWSHandler.Handle)

	// Rate limiter applied ONLY to the authentication endpoints (~5 req/min per
	// IP, burst 2) to blunt credential-stuffing / brute-force attempts.
	authLimiter := middleware.RateLimit(5.0/60.0, 2, func(c *gin.Context) string {
		return c.ClientIP()
	})

	// AUTHZ-6 (P3): /api/v1/auth/refresh 限流。
	// 关键：按用户(refresh token 的 user_id)计数，而非按 IP。本项目是校园场景，
	// 大量学生共用同一 NAT 出口，直接套 authLimiter(per-IP) 会让整栋宿舍楼互相
	// 挤占配额 → token 刷新失败即掉线，大面积误伤真实用户。
	// token 缺失/伪造/过期导致解析失败时回落到 ClientIP，确保"解析失败"不会成为绕过口。
	//
	// 额度 60/min burst 10：access token 只在内存，**每次整页加载都要换发一次**
	// （H5 强刷、从微信返回、直达链接都会整页加载）。10/min 那种额度会把正常用户
	// 直接打成 429，而 429 在前端看起来和「登录过期」没区别 —— 实测在 11 个页面
	// 连续整页访问时就复现了「被踢回登录页」。换发本身是有 HttpOnly 刷新令牌的
	// 低风险操作（令牌高熵、服务端校验），按用户放宽到 60/min 既够正常浏览，
	// 也仍能挡住拿单个账号刷爆的脚本。
	refreshLimiter := middleware.RateLimit(60.0/60.0, 10, refreshRateKey)

	// AUTHZ-1: /api/v1/m/login 限流。登录端点无 token 可 key，只能按 IP 计数；
	// 但登录是人触发、频率低，给 10/min 比 C 端 authLimiter 的 5/min 略宽松，
	// 降低商户/校园共享 NAT 在集中登录时段的误伤，同时仍对撞库做基本节流。
	mLoginLimiter := middleware.RateLimit(10.0/60.0, 5, func(c *gin.Context) string {
		return "ip:" + c.ClientIP()
	})

	// AUTHZ-2: /api/v1/csp-report 限流。该端点按 CSP report-uri 协议必须匿名
	// （浏览器上报不携带凭据），因此不能用鉴权中间件收敛；补偿控制是按 IP 限流
	// + 日志净化（见 middleware.sanitizeForLog）。否则任意匿名客户端可用 64KB
	// 请求体持续灌日志，构成低成本日志洪水与磁盘放大面。
	cspReportLimiter := middleware.RateLimit(30.0/60.0, 10, func(c *gin.Context) string {
		return "ip:" + c.ClientIP()
	})

	v1 := r.Group("/api/v1")
	{
		// CSP violation collector (OWASP A03:2021). Public + unauthenticated by
		// design: browsers POST violation reports here from any page origin.
		v1.POST("/csp-report", cspReportLimiter, middleware.CSPReportHandler())

		auth := v1.Group("/auth")
		{
			// rejectAnonymousRefresh 先挡「没带任何令牌」的请求：匿名访客每次刷新页面
			// 都会打一枪 /auth/refresh，不挡就会把 IP 配额耗光、把真实用户挤掉线。
			auth.POST("/refresh", rejectAnonymousRefresh(), refreshLimiter, authHandler.RefreshToken)
			auth.POST("/logout", authHandler.Logout)
			auth.POST("/wechat-login", authLimiter, authHandler.WechatLogin)
		}

		v1.GET("/recovery-points", mallHandler.GetRecoveryPoints)
		v1.GET("/feed/recent", mallHandler.GetRecentFeed)
		v1.GET("/source/:code", sourceHandler.GetSource)

		// Admin login must be unauthenticated (you cannot require a token to
		// obtain one) — register it on the public v1 group and rate-limit it.
		v1.POST("/admin/login", authLimiter, authHandler.AdminLogin)

		c := v1.Group("")
		c.Use(middleware.AuthRequired())
		{
			c.GET("/users/me", userHandler.GetMe)
			c.POST("/users/me/onboarded", userHandler.MarkOnboarded)
			c.PUT("/users/me", userHandler.UpdateMe)
			// FE-11: 积分流水明细（C 端用户查看自己的积分账本）
			c.GET("/points/ledger", userHandler.ListPointsTransactions)
			c.POST("/ai/recognize", recyclingHandler.Recognize)
			c.POST("/ai/upload-image", recyclingHandler.UploadImage)
			c.POST("/recycling-orders/preview", recyclingHandler.PreviewOrder)
			c.POST("/recycling-orders/submit", recyclingHandler.SubmitOrder)
			c.GET("/recycling-orders", recyclingHandler.ListOrders)
			c.POST("/recycling-orders/:id/renew-code", recyclingHandler.RenewVerifyCode)
			c.GET("/carbon-accounts/me", recyclingHandler.GetCarbonAccount)
			// F5 个人影响面板（可分享 / 可审计 / 抗漂绿）
			c.GET("/carbon-accounts/me/impact", recyclingHandler.PersonalImpact)
			// S-04 碳分享：用户自助签发只读分享链接（扫码即可看到同一数字）。
			// 按用户限流 5 次/分钟：签发是低频动作，但被刷会写满 share_tokens 表。
			shareMintLimiter := middleware.RateLimit(5.0/60.0, 2, func(c *gin.Context) string {
				if uid, ok := c.Get("user_id"); ok {
					if v, ok := uid.(uint64); ok && v > 0 {
						return "share-mint:" + strconv.FormatUint(v, 10)
					}
				}
				return "share-mint:" + c.ClientIP()
			})
			c.POST("/carbon-accounts/me/share-token", shareMintLimiter, shareTokenHandler.MintSelf)
			c.POST("/return-orders", recyclingHandler.SubmitReturn)
			c.POST("/source/:code/share-poster", sourceHandler.GeneratePoster)

			// P2 社交传播 + 排行榜 + 挑战 + 徽章
			c.POST("/invite/bind", inviteHandler.BindInvite)
			c.GET("/invite/stats", inviteHandler.GetStats)
			c.GET("/leaderboard", socialHandler.Leaderboard)
			c.GET("/challenges", socialHandler.Challenges)
			c.GET("/challenges/:id/progress", socialHandler.ChallengeProgress)
			c.GET("/profile/badges", socialHandler.Badges)

			// R11 团队碳减排排行榜（C 端）
			c.GET("/leaderboard/team", teamHandler.TeamLeaderboard)
			c.GET("/teams/mine", teamHandler.MyTeam)
			c.POST("/teams/join", teamHandler.JoinTeam)
			c.GET("/teams/:id/members", teamHandler.TeamMembers)
			// F4 团队集体目标（协作成就 / 里程碑解锁）
			c.GET("/teams/:id/goal", teamHandler.TeamGoal)

			// R12 第二波 C 端：FE-8 游戏化中心 / SP-3 联赛 / CO-1 就近 / SP-5 活跃赛事
			c.GET("/gamification/center", gamificationHandler.GetCenter)
			c.GET("/gamification/achievements", gamificationHandler.GetAchievements)
			// S44-S47: 星球解锁、任务中心、多场景碳普惠
			c.GET("/planets", planetHandler.ListPlanets)
			c.GET("/planets/next", planetHandler.GetNextPlanet)
			c.GET("/planets/progress", planetHandler.CalculateProgress)
			c.GET("/tasks", taskHandler.ListActive)
			// ADR-025 §3 C 通道：trees/scenarios 两组路由已移除（零调用方，v3 裁定砍掉）。
			// 批量进度必须注册在 /tasks/:id/... 之前（静态段优先，避免被参数路由吞掉）。
			c.GET("/tasks/progress", taskHandler.ListProgress)
			c.GET("/tasks/daily", taskHandler.GetDailyTasks)
			c.GET("/tasks/weekly", taskHandler.GetWeeklyTasks)
			c.POST("/tasks/share", taskHandler.RecordShare)
			c.GET("/tasks/:id/progress", taskHandler.GetTaskProgress)
			c.POST("/tasks/:id/progress", taskHandler.UpdateTaskProgress)
			c.POST("/tasks/:id/claim", taskHandler.ClaimReward)

			c.GET("/leaderboard/league", leagueHandler.GetLeague)
			c.GET("/recovery-points/near", mapHandler.GetNearby)
			c.GET("/contest-templates", contestHandler.ListActive)
			c.GET("/organizations", organizationHandler.ListActive)

			// R12 第三波 FE-5 链上存证 / 碳普惠（C 端）
			c.GET("/certificates/me", certHandler.MyCertificates)
			c.POST("/certificates/issue", certHandler.Issue)
			c.GET("/certificates/:cert_no", certHandler.View)

			c.GET("/exchange-items", mallHandler.ListItems)
			c.GET("/exchange-items/:id", mallHandler.GetItemDetail)
			c.POST("/exchange-orders/create", mallHandler.CreateOrder)
			c.GET("/exchange-orders", mallHandler.ListOrders)
			c.POST("/exchange-orders/:id/confirm-pickup", mallHandler.ConfirmPickup)
			// 取消（v1 无时间窗）：PENDING → CANCELLED，同事务回补积分与库存。
			c.POST("/exchange-orders/:id/cancel", mallHandler.CancelOrder)

			// FE-3 notification center (C-end): list / stats / settings / read.
			c.GET("/notifications", notificationHandler.List)
			c.GET("/notifications/stats", notificationHandler.Stats)
			c.GET("/notifications/settings", notificationHandler.Settings)
			c.GET("/notifications/preferences", notificationHandler.Preferences)
			c.PUT("/notifications/preferences", notificationHandler.SetPreference)
			c.POST("/notifications/:id/read", notificationHandler.Read)
			c.POST("/notifications/read-all", notificationHandler.ReadAll)

			// R13 P1 UX-4 NPS·CSI 满意度调研（C 端提交 + 节流检查）。
			c.POST("/satisfaction/submit", satisfactionHandler.Submit)
			c.GET("/satisfaction/can-submit", satisfactionHandler.CanSubmit)

			// FE-10 争议申诉工单（C 端）。
			c.POST("/appeals", appealHandler.Submit)
			c.GET("/appeals", appealHandler.ListMine)
			c.GET("/appeals/:id", appealHandler.GetMine)
		}

		admin := v1.Group("/admin")
		admin.Use(middleware.AdminAuth())
		{
			admin.GET("/dashboard", adminHandler.GetDashboard)
			admin.GET("/users", userHandler.ListUsers)
			admin.POST("/users/:id/adjust-points", userHandler.AdjustPoints)
			admin.GET("/recovery-points", adminHandler.ListRecoveryPoints)
			admin.POST("/recovery-points", adminHandler.CreateRecoveryPoint)
			// 给点位配核验员账号（造账号 + 绑点位 + 一次性交回初始口令）。
			// 没有它，真实点位永远停在「有点位、没核验员」，M 端核销进不来。
			admin.POST("/recovery-points/:id/verifier", verifierAdminHandler.BindVerifier)
			// 解除核验员绑定：此前只能靠「改绑」覆盖，想「先撤下来」没有入口。
			admin.DELETE("/recovery-points/:id/verifier", verifierAdminHandler.UnbindVerifier)
			// 停用 / 恢复点位：停用后 C 端不再把它当可投递的目的地，恢复是零成本反向操作。
			admin.PUT("/recovery-points/:id/status", adminHandler.UpdateRecoveryPointStatus)
			admin.GET("/exchange-items", adminHandler.ListAdminItems)
			admin.POST("/exchange-items", adminHandler.CreateItem)
			admin.PUT("/exchange-items/:id", adminHandler.UpdateItem)
			admin.DELETE("/exchange-items/:id", adminHandler.DeleteItem)
			admin.GET("/orders", adminHandler.ListOrders)
			admin.GET("/recycling-orders", adminHandler.ListRecyclingOrders)
			admin.GET("/recycling-orders/risk", adminHandler.ListRiskOrders)
			admin.GET("/recycling-orders/risk/overview", adminHandler.RiskOverview)
			admin.GET("/configs", adminHandler.ListConfigs)
			admin.PUT("/configs/:key", adminHandler.UpdateConfig)

			// R11 团队碳减排排行榜（后台团队管理）
			admin.GET("/teams", teamHandler.ListTeams)
			admin.POST("/teams", teamHandler.CreateTeam)
			admin.PUT("/teams/:id", teamHandler.UpdateTeam)
			admin.POST("/teams/:id/deactivate", teamHandler.DeactivateTeam)
			admin.GET("/teams/:id/members", teamHandler.AdminTeamMembers)

			// R12 第二波后台：SP-3 组织管理 / SP-5 赛事配置
			admin.GET("/organizations", organizationHandler.ListAdmin)
			admin.POST("/organizations", organizationHandler.Create)
			admin.PUT("/organizations/:id", organizationHandler.Update)
			admin.DELETE("/organizations/:id", organizationHandler.Delete)
			admin.GET("/contest-templates", contestHandler.ListAdmin)
			admin.POST("/contest-templates", contestHandler.Create)
			admin.PUT("/contest-templates/:id", contestHandler.Update)
			admin.DELETE("/contest-templates/:id", contestHandler.Delete)
			admin.POST("/contest-templates/:id/organizations", contestHandler.BindOrgs)
			admin.POST("/contest-templates/:id/generate-bigscreen", contestHandler.GenerateBigScreen)
			admin.POST("/contest-templates/:id/clone", contestHandler.Clone)

			// CO-4 carbon coefficient management (list / upsert / import / export).
			admin.GET("/carbon-coefficients", carbonHandler.List)
			admin.POST("/carbon-coefficients", carbonHandler.Upsert)
			admin.PUT("/carbon-coefficients/:material", carbonHandler.Upsert)
			admin.POST("/carbon-coefficients/import", carbonHandler.Import)
			admin.GET("/carbon-coefficients/export", carbonHandler.Export)
			// S43: 碳普惠平台互通管理端点
			admin.GET("/carbon-hub/platforms", carbonHubHandler.ListPlatforms)
			admin.GET("/carbon-hub/methodology", carbonHubHandler.GetMethodology)
			// ADR-025 §3 C 通道：carbon-assets(企业碳资产)/marketplace(碳交易)
			// 两组路由已移除（v3 裁定砍掉，零调用方、纯攻击面）。

			// S54: 企业SaaS管理看板
			admin.POST("/saas/tenants", saasHandler.CreateTenant)
			admin.GET("/saas/tenants", saasHandler.ListTenants)
			admin.GET("/saas/tenants/:tenant_id", saasHandler.GetTenant)
			admin.PUT("/saas/tenants/:tenant_id", saasHandler.UpdateTenant)
			admin.POST("/saas/tenants/:tenant_id/suspend", saasHandler.SuspendTenant)
			admin.POST("/saas/tenants/:tenant_id/reactivate", saasHandler.ReactivateTenant)
			admin.GET("/saas/tenants/:tenant_id/dashboard", saasHandler.GetDashboard)
			admin.GET("/saas/tenants/:tenant_id/widgets", saasHandler.ListWidgets)
			admin.POST("/saas/tenants/:tenant_id/api-keys", saasHandler.CreateAPIKey)
			admin.GET("/saas/tenants/:tenant_id/api-keys", saasHandler.ListAPIKeys)
			admin.DELETE("/saas/tenants/:tenant_id/api-keys/:key_id", saasHandler.RevokeAPIKey)
			admin.GET("/saas/tenants/:tenant_id/usage", saasHandler.GetUsageQuota)
			admin.POST("/saas/tenants/:tenant_id/reports", saasHandler.GenerateComplianceReport)
			admin.GET("/saas/tenants/:tenant_id/reports", saasHandler.ListComplianceReports)
			admin.POST("/saas/tenants/:tenant_id/reports/:report_id/publish", saasHandler.PublishReport)
			admin.GET("/saas/tenants/:tenant_id/analytics", saasHandler.GetTenantAnalytics)
			c.POST("/saas/validate-key", saasHandler.ValidateAPIKey)

			// S55: 供应链数据采集 — 供应商、BOM解析、ERP集成
			// 供应商管理
			admin.POST("/suppliers", supplierHandler.CreateSupplier)
			admin.GET("/suppliers", supplierHandler.ListSuppliers)
			admin.GET("/suppliers/:id", supplierHandler.GetSupplier)
			admin.PUT("/suppliers/:id", supplierHandler.UpdateSupplier)
			admin.DELETE("/suppliers/:id", supplierHandler.DeleteSupplier)
			admin.GET("/suppliers/:id/quality-score", supplierHandler.GetSupplierDataQualityScore)
			// 数据请求模板
			admin.POST("/templates", supplierHandler.CreateTemplate)
			admin.GET("/templates", supplierHandler.ListTemplates)
			admin.POST("/templates/:id/default", supplierHandler.SetDefaultTemplate)
			// 数据请求
			admin.POST("/data-requests", supplierHandler.CreateDataRequest)
			admin.GET("/data-requests", supplierHandler.ListDataRequests)
			admin.GET("/data-requests/:id", supplierHandler.GetDataRequest)
			admin.POST("/data-requests/expire-old", supplierHandler.ExpireOldDataRequests)
			// 数据提交
			admin.POST("/data-submissions", supplierHandler.SubmitData)
			admin.GET("/data-submissions", supplierHandler.ListSubmissions)
			admin.GET("/data-submissions/request/:request_id", supplierHandler.GetSubmission)
			admin.POST("/data-submissions/:id/validate", supplierHandler.ValidateSubmission)
			admin.POST("/data-submissions/:id/reject", supplierHandler.RejectSubmission)
			// 验证规则
			admin.POST("/validation-rules", supplierHandler.CreateValidationRule)
			admin.GET("/validation-rules", supplierHandler.ListValidationRules)
			// 提交统计
			admin.GET("/supplier-stats", supplierHandler.GetSubmissionStats)
			// BOM解析
			admin.POST("/bom/parse/csv", bomHandler.ParseCSV)
			admin.POST("/bom/parse/json", bomHandler.ParseJSON)
			admin.POST("/bom/save", bomHandler.ValidateAndSaveBOM)
			admin.POST("/bom/validate-items", bomHandler.ValidateBOMItems)
			admin.GET("/boms", bomHandler.ListBOMs)
			admin.GET("/boms/:id", bomHandler.GetBOM)
			admin.DELETE("/boms/:id", bomHandler.DeleteBOM)
			admin.POST("/boms/:id/compose", bomHandler.ComputeComposition)
			admin.GET("/compositions", bomHandler.ListCompositions)
			// ERP集成
			admin.POST("/erp/configs", erpHandler.CreateConfig)
			admin.GET("/erp/configs", erpHandler.ListConfigs)
			admin.GET("/erp/configs/:id", erpHandler.GetConfig)
			admin.PUT("/erp/configs/:id", erpHandler.UpdateConfig)
			admin.DELETE("/erp/configs/:id", erpHandler.DeleteConfig)
			admin.POST("/erp/configs/:id/test", erpHandler.TestConnection)
			admin.POST("/erp/configs/:id/sync/suppliers", erpHandler.SyncSuppliers)
			admin.POST("/erp/configs/:id/sync/boms", erpHandler.SyncBOMs)
			admin.POST("/erp/configs/:id/sync/certifications", erpHandler.SyncCertifications)
			admin.GET("/erp/sync-results", erpHandler.ListSyncResults)
			admin.GET("/erp/sync-results/:id", erpHandler.GetSyncResult)
			admin.GET("/erp/configs/:id/sync-history", erpHandler.GetSyncHistory)
			admin.GET("/erp/configs/:id/fetch/suppliers", erpHandler.FetchSuppliersFromERP)
			admin.GET("/erp/configs/:id/fetch/boms", erpHandler.FetchBOMsFromERP)

			// FE-3 admin broadcast + delivered/read stats.
			admin.POST("/notifications/broadcast", notificationHandler.Broadcast)
			admin.GET("/bigscreen/snapshot", bigscreenHandler.Snapshot)
			admin.GET("/notifications/stats", notificationHandler.AdminStats)

			// R13 P1 UX-4 NPS·CSI 满意度调研（后台聚合指标）。
			admin.GET("/satisfaction/aggregate", satisfactionHandler.Aggregate)

			// FE-10 争议申诉工单（后台受理 / 裁决）。
			admin.GET("/appeals", appealHandler.List)
			admin.GET("/appeals/overview", appealHandler.Overview)
			admin.POST("/appeals/:id/resolve", appealHandler.Resolve)

			// R12 第三波 FE-2 加工坊协作端（后台）
			admin.GET("/processing-shops", processingShopHandler.ListShops)
			admin.POST("/processing-batches", processingShopHandler.CreateBatch)
			admin.GET("/processing-batches", processingShopHandler.ListBatches)
			admin.GET("/processing-batches/:id", processingShopHandler.BatchDetail)
			admin.POST("/processing-batches/:id/advance", processingShopHandler.Advance)
			admin.POST("/processing-batches/:id/product", processingShopHandler.RecordProduct)

			// F-A: 批次数字产品护照 (EU DPP)
			admin.GET("/batch-passports", batchPassportHandler.ListByOrg)
			admin.GET("/batch-passports/:batch_no", batchPassportHandler.Get)
			admin.POST("/batch-passports/:batch_no/compliance", batchPassportHandler.UpdateCompliance) // S-A GB/T 24067-2024

			// R12 FE-4 智能派单 / 分布式微循环调度（后台）
			dispatchHandler := handler.NewDispatchHandler(dispatchSvc, certSvc)
			admin.GET("/dispatch/board", dispatchHandler.Board)
			admin.GET("/dispatch/tasks", dispatchHandler.ListTasks)
			admin.POST("/dispatch/tasks/:id/reassign", dispatchHandler.Reassign)
			admin.GET("/dispatch/carbon-summary", dispatchHandler.CarbonSummary)
			admin.POST("/dispatch/certificates/team", dispatchHandler.IssueTeamCert)

			// OP-5: 审计日志查询接口
			admin.GET("/audit-logs", middleware.AuditLogQuery(auditRepo))

			// R14 SP-6: 赛事举证数据包一键导出（ZIP：8 表 Excel + 方法学 + 清单）。
			admin.GET("/competition/evidence-package", competitionHandler.EvidencePackage)
			// S2: 区域覆盖矩阵 JSON（省/市广度 + 校园·社区·乡镇下沉度）。
			admin.GET("/competition/coverage-matrix", competitionHandler.CoverageMatrix)
			// S1: 申报书数据页 JSON（可回溯指标 + 月度趋势 + 数据可信度体检）。
			admin.GET("/competition/application-sheet", competitionHandler.ApplicationSheet)
			// S6: 育人成效与团队效能 JSON（成员投入证据 + 团队结构 + 跨学科指数）。
			admin.GET("/competition/talent-report", competitionHandler.TalentReport)
			// S3: 知识产权佐证台账 JSON（形式审查体检 + 分阶段口径，不合并总数）。
			admin.GET("/competition/ip-ledger", competitionHandler.IPLedger)
			// S4: 外部佐证核对台账 JSON（材料数字 vs 平台同口径重算 + 快照留痕）。
			admin.GET("/competition/evidence-ledger", competitionHandler.EvidenceLedger)
			// S5: 路演数据页 JSON（上台可辩护性闸门，不重算，只筛能不能上大屏）。
			admin.GET("/competition/pitch-sheet", competitionHandler.PitchSheet)
			// S7: 跨页对账表 JSON（同一数字两条独立算路互轧，残差必须具名）。
			admin.GET("/competition/reconciliation", competitionHandler.Reconciliation)

			// B-01: SaaS 订阅计费管理端点
			admin.GET("/saas/plans", subscriptionHandler.ListPlans)
			admin.POST("/saas/plans", subscriptionHandler.CreatePlan)
			admin.GET("/saas/plans/:id", subscriptionHandler.GetPlan)
			admin.PUT("/saas/plans/:id", subscriptionHandler.UpdatePlan)
			admin.DELETE("/saas/plans/:id", subscriptionHandler.ArchivePlan)
			admin.GET("/saas/subscription", subscriptionHandler.GetSubscription)
			admin.POST("/saas/subscription/subscribe", subscriptionHandler.Subscribe)
			admin.POST("/saas/subscription/cancel", subscriptionHandler.CancelSubscription)
			admin.POST("/saas/subscription/upgrade", subscriptionHandler.UpgradeSubscription)
			admin.GET("/saas/subscription/quota", subscriptionHandler.CheckQuota)
			admin.POST("/saas/billing/snapshot", subscriptionHandler.GenerateBillingSnapshot)
			admin.GET("/saas/billing/snapshots", subscriptionHandler.GetBillingSnapshots)
			admin.GET("/saas/partnerships", subscriptionHandler.ListPartnerships)
			admin.POST("/saas/partnerships", subscriptionHandler.CreatePartnership)
			admin.GET("/saas/partnerships/:id", subscriptionHandler.GetPartnership)
			admin.PUT("/saas/partnerships/:id", subscriptionHandler.UpdatePartnership)
			admin.POST("/saas/partnerships/:id/referrals", subscriptionHandler.RecordReferral)
		}

		// R12 第三波 FE-5 碳普惠只读接口（API Key 鉴权，独立于 JWT/Admin；
		// 叠加按 X-Api-Key/IP 限流防刷，见 §7.2）。carbonLimiter 由 /carbon 与
		// /open 两组共享，保证两类开放只读接口走统一限流（FE-6 / SP-4）。
		carbonLimiter := middleware.RateLimit(10.0/60.0, 5, func(c *gin.Context) string {
			if k := c.GetHeader("X-Api-Key"); k != "" {
				return "carbon:" + k
			}
			return "carbon:" + c.ClientIP()
		})
		carbon := v1.Group("/carbon")
		carbon.Use(middleware.APIKeyAuth(sysConfigRepo), carbonLimiter)
		{
			carbon.GET("/public", certHandler.PublicCarbon)
			// CO-5: 碳普惠方法学披露 — 公开可读，展示因子溯源与边界
			carbon.GET("/methodology", carbonHandler.Methodology)
			// CO-6: 碳减排等价物换算 — 公开可读
			carbon.GET("/equivalents", carbonHandler.Equivalents)
		}


		// R12 第三波后续 FE-6 / SP-4 开放 API 平台：只读开放端点，全部 GET，
		// 复用既有 APIKeyAuth + 共享 carbonLimiter。零新增 Go 依赖、前端零改动。
		open := v1.Group("/open")
		open.Use(middleware.APIKeyAuth(sysConfigRepo), carbonLimiter)
		openHandler := handler.NewOpenHandler(teamService, certSvc)
		{
			open.GET("/leaderboard/team", openHandler.TeamLeaderboard)
			open.GET("/carbon/:user_id", openHandler.UserCarbon)
			open.GET("/cert/verify/:cert_no", openHandler.VerifyCert)
			// S10 防篡改哈希链：全链校验 + 可公示链头。
			// 放在 open 组而非 admin：只有内部人能查的完整性报告等于自证清白，
			// 对外可核验才是防篡改的意义所在。
			open.GET("/cert/chain/verify", openHandler.VerifyChain)
			open.GET("/cert/chain/checkpoint", openHandler.Checkpoint)
			// S11-③: Merkle 根 — O(log n) 包含性证明的锚点。
			open.GET("/cert/chain/merkle", openHandler.MerkleRoot)
			// T2 兼容别名：与既有 /carbon/public 契约等同。
			open.GET("/carbon", certHandler.PublicCarbon)
			// R12 CO-3 溯源生产者认证只读核验端点（APIKeyAuth + carbonLimiter，不登录可读）。
			// S11-①：在认证核验之外，额外暴露生产者证书的防篡改链核验与链头检查点，
			// 与 carbon 证书的 /cert/chain/* 端点对称。
			orgCertOpenHandler := handler.NewOrgCertOpenHandler(orgCertSvc)
			open.GET("/org-cert/:org_id", orgCertOpenHandler.Verify)
			open.GET("/org-cert/chain/verify", orgCertOpenHandler.VerifyChain)
			open.GET("/org-cert/chain/checkpoint", orgCertOpenHandler.Checkpoint)
			// EN 18222:2026 §5.7 PostNewDPPToRegistry — 写操作，保留在 APIKey 鉴权组
			// （注册是企业/系统集成行为，非消费者验证行为，需密钥防滥用）。
			open.POST("/cert/chain/dpp/register/:batch_no", batchPassportHandler.RegisterDPP)
			// D-01 逐件级 QR 生成 — 写操作，必须带 X-Api-Key。
			// 迁移说明：此路由原先挂在免密钥的消费者组（dppPublic）下，任何匿名
			// 请求都能触发逐件二维码生成。ESPR 只要求「读」免费开放，不要求
			// 「写」匿名；故迁回本组。URL 保持不变，仅增加密钥要求。
			open.POST("/cert/chain/dpp/:batch_no/qr/item", qrHandler.GenerateItemQR)
		}

		// S-04: Consumer carbon endpoint with share token auth (JWT-based).
		// Allows third parties (e.g. consumers scanning QR codes) to access
		// a user's carbon data without exposing the integrator's API key.
		// 按 IP 限流：32 字节随机令牌本身不可枚举，但公开端点仍要挡住无脑刷。
		shareLimiter := middleware.RateLimit(30.0/60.0, 10, func(c *gin.Context) string {
			return "share-read:" + c.ClientIP()
		})
		share := v1.Group("/share")
		share.Use(shareLimiter, middleware.ShareTokenAuth(shareTokenSvc))
		{
			// GET /share/carbon/:token — access user's carbon data via share token.
			share.GET("/carbon/:token", shareTokenHandler.UserCarbon)
		}

		// S-04: Admin share token management (no auth middleware - uses admin auth).
		adminShare := v1.Group("/admin/share-tokens")
		adminShare.Use(middleware.AdminAuth())
		{
			adminShare.POST("", shareTokenHandler.Create)
			adminShare.DELETE("/:token", shareTokenHandler.Revoke)
		}

		// R18 / 对抗性审查：消费者 DPP 验证端点必须「免费且公众可访问」，符合
		// EU ESPR 2024/1781 对 DPP「free of charge, accessible to any user」的强制要求。
		// 原实现将 DPP 验证挂在需 X-Api-Key 的 /open 组，导致 C 端小程序（无密钥）
		// 调用即 401，旗舰 R17 扫码功能形同虚设。此处拆分为独立 keyless 组，仅叠加
		// 更宽松的按 IP 限流（扫描突发配额），不要求任何密钥。URL 与 R17 PRD 完全一致，
		// 前端零改动。写操作（register）仍留在上方密钥组。
		dppLimiter := middleware.RateLimit(20.0/60.0, 10, func(c *gin.Context) string {
			return c.ClientIP()
		})
		dppPublic := v1.Group("/open")
		dppPublic.Use(dppLimiter)
		{
			// ADR-032 公钥公示：**故意放在免密钥组**。
			// 「第三方不必信任平台」的前提是他能自己取到公钥；若这个地址要 API Key，
			// 承诺就退化成「想验先签合同」。返回裸 JWKS（不是本站信封），
			// 未启用对外签名时返回 404 明说「本部署未启用」。
			dppPublic.GET("/.well-known/dpp-keys.json", dppKeysHandler.JWKS)
			// S-A: GB/T 24067-2024 产品碳足迹公开验证端点（DPP）
			dppPublic.GET("/cert/chain/dpp/:batch_no", batchPassportHandler.GetDPP)
			// CO-5 碳核算口径对消费者公开：C 端「碳减排怎么算的」页要读它。
			// 与 /api/v1/carbon/methodology（API Key 组，面向第三方集成）返回同一份数据，
			// 差别只在鉴权：消费者手机上没有 X-Api-Key，把口径锁在密钥后面等于不披露。
			// 内容只含因子、来源、边界、不确定度，无任何用户隐私。
			dppPublic.GET("/carbon/methodology", carbonHandler.Methodology)
			// EN 18222:2026 §5.2 ReadDPPByProductId
			dppPublic.GET("/cert/chain/dpp/product/:product_id", batchPassportHandler.ReadDPPByProductID)
			// EN 18222:2026 §5.3 SearchDPPs (cursor-based searchability)
			dppPublic.GET("/cert/chain/dpp/search", batchPassportHandler.SearchDPPs)
			// EN 18222 §4.1 / GS1 Digital Link resolver — scan a QR and get the DPP.
			dppPublic.GET("/cert/chain/dpp/gs1", batchPassportHandler.ResolveGS1DPP)
			// audit#2：通用 GS1 Digital Link 解析器（路径参数，兼容紧凑 QR 段与完整 URI）。
			dppPublic.GET("/cert/chain/dpp/resolve/*uri", dppResolverHandler.Resolve)
			// S25 eIDAS seal verification — 改为 GET：
			// (1) 本组是免密钥消费者组，只允许读方法，写方法一律迁走；
			// (2) 校验所需数据全部由服务端按 batch_no 读取，不再由请求体提供
			//     （原实现让调用方自带 seal_hash/payload_hash，等于让被校验方
			//     自己选择被校验的内容）。迁移成本：调用方由 POST 改 GET。
			dppPublic.GET("/cert/chain/dpp/:batch_no/verify-eidas", batchPassportHandler.VerifyEIDASSeal)
			dppPublic.GET("/cert/chain/dpp/:batch_no/jsonld", batchPassportHandler.GetDPPJSONLD) // S26 JSON-LD serialization
			dppPublic.GET("/cert/chain/dpp/:batch_no/verify", batchPassportHandler.VerifyDPP)    // S29 combined verification
			// D-01: QR code generation for batch GS1 Digital Link URI.
			dppPublic.GET("/cert/chain/dpp/:batch_no/qr", qrHandler.GenerateBatchQR)
			// 分享链接出码：海报上要能扫，否则「分享卡」与「可验证链接」还是两张皮。
			// 内容限 /share/ 前缀，避免这个公开端点变成开放二维码生成器。
			dppPublic.GET("/qr/share-link", qrHandler.GenerateLinkQR)
			// 逐件级 QR（写操作）已迁至上方 APIKey 鉴权组 open，见该处注释。
		}

		m := v1.Group("/m")
		{
			m.POST("/login", mLoginLimiter, authHandler.MLogin)
			mAuth := m.Group("")
			mAuth.Use(middleware.MAdminAuth())
			// 旧令牌兜底：JWT 只证明「曾经是核验员」。解绑 / 改绑之后，
			// 这个账号必须立刻不能再核销，否则运营以为撤干净了而货还在进账。
			mAuth.Use(middleware.RequireVerifierBinding(recoveryRepo))
			{
				mAuth.POST("/verify-delivery", recyclingHandler.VerifyDelivery)
				mAuth.GET("/pending-orders", recyclingHandler.GetPendingOrders)
				mAuth.POST("/reject", recyclingHandler.RejectOrder)
				mAuth.POST("/stock", recyclingHandler.RegisterStock)
				mAuth.POST("/report-issue", recyclingHandler.ReportIssue)
				// 「我值班的这个点现在什么情况」：库存 / 日容量 / 上次清运。
				// 走 M 组而不是 C 端 GET /recovery-points —— 后者只返回 REAL 数据源的点位，
				// 演示点会被过滤掉，而演示环境里核验员绑的恰好是演示点。
				mAuth.GET("/point", verifierPointHandler.GetMyPoint)
		mAuth.GET("/points", verifierPointHandler.ListMyPoints)
			}
		}
	}

	// ===== SEC-5 observability: /metrics (hand-rolled, prometheus-text) stays on
	// the main engine because Prometheus scrapes backend:8080/metrics over the
	// compose network — it MUST NOT be gated or moved. pprof is moved OFF the
	// public engine: when enabled it runs on a loopback-only diagnostic port
	// (see registerObservability). pass config so the switch is honoured. =====
	registerObservability(r, cfg.Observability, recyclingRepo, notificationRepo, recoveryRepo, userRepo, batchPassportRepo)

	return r
}

// registerObservability mounts the Prometheus-text /metrics endpoint on the
// main gin engine and, when enabled, starts a pprof diagnostic server.
//
// Security model (SEC-5, docs/R13-deployment-hardening.md):
//   - /metrics MUST stay on the main engine because Prometheus scrapes
//     backend:8080/metrics over the compose network. It is intentionally NOT
//     gated by any switch and NOT bound to loopback, so the scrape keeps working.
//   - pprof is NOT mounted on the public engine. When obs.EnablePprof is true it
//     runs on its own http.Server bound to 127.0.0.1:<port> (default 6060).
//     Binding to loopback means it is unreachable from any network even if the
//     container publishes 8080 — you must `docker exec` / `kubectl exec` into the
//     container to reach it. This is defense-by-network-isolation, not by secret,
//     so there is no auth surface (no JWT/API-key) to brute-force or leak.
//   - It is OFF by default (ENABLE_PPROF unset/false), so a fresh deploy exposes
//     zero debug surface with no opt-in required.
func registerObservability(
	r *gin.Engine,
	obs config.ObservabilityConfig,
	recyclingRepo *repository.RecyclingOrderRepository,
	notificationRepo *repository.NotificationRepository,
	recoveryRepo *repository.RecoveryPointRepository,
	userRepo *repository.UserRepository,
	batchPassportRepo *repository.BatchPassportRepository,
) {
	bizMetrics := metrics.NewBusinessMetrics(
		recyclingRepo, nil, batchPassportRepo, recoveryRepo, notificationRepo, userRepo,
	)

	// Collect business gauges on each scrape by calling Collect before
	// delegating to promhttp.Handler().
	r.GET("/metrics", func(c *gin.Context) {
		bizMetrics.Collect()
		promhttp.Handler().ServeHTTP(c.Writer, c.Request)
	})

	if !obs.EnablePprof {
		return
	}

	addr := "127.0.0.1:" + obs.PprofPort
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	go func() {
		srv := &http.Server{
			Addr:              addr,
			Handler:           mux,
			ReadHeaderTimeout: 5 * time.Second,
		}
		log.Printf("[pprof] diagnostic server listening on %s (loopback only; reach via docker/kubectl exec)", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("[pprof] diagnostic server exited: %v", err)
		}
	}()
}

// refreshRateKey 以 refresh token 中的 user_id 作为限流 key(按用户而非按 IP)，// 解决校园 NAT 共享出口下整栋楼互相挤占配额导致掉线的问题(AUTHZ-6)。
// 任何解析失败(缺失 refresh_token / 伪造 / 过期)都回落到 ClientIP，
// 确保限流永不被"故意传坏 token"绕过。
//
// P0-4 之后 refresh token 已经搬进 HttpOnly Cookie（`pc_rt`），JS 读不到也发不出，
// 所以**必须**先看 Cookie：只看请求体的话，真实用户的 Cookie 换发会全部落到
// `ip:` 这一档，等于把 AUTHZ-6 的按用户限流整条作废（宿舍共用一个出口 = 共用 3 个爆发额度）。
// 请求体这条路保留给仍按旧协议传 refresh_token 的小程序端。
//
// 注意: keyFunc 读取并还原 c.Request.Body，供后续 RefreshToken handler 的
// ShouldBindJSON 再次解析 —— 不影响正常请求处理。
func refreshRateKey(c *gin.Context) string {
	if token := middleware.RefreshTokenFromCookie(c); token != "" {
		if claims, err := jwt.ParseRefreshToken(token); err == nil {
			return fmt.Sprintf("uid:%d", claims.UserID)
		}
		return "ip:" + c.ClientIP()
	}
	if token := refreshTokenFromBody(c); token != "" {
		if claims, err := jwt.ParseRefreshToken(token); err == nil {
			return fmt.Sprintf("uid:%d", claims.UserID)
		}
	}
	return "ip:" + c.ClientIP()
}

// refreshTokenFromBody 读一次请求体里的 refresh_token（有上限），并把 body 还原。
// 上限取 4KiB：真实 refresh token 约 300 字节，4KiB 给未来加字段留余量，
// 同时保证匿名请求没法用超大 body 让服务端先分配内存（见 refreshratekey_bodylimit_poc_test.go）。
func refreshTokenFromBody(c *gin.Context) string {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	if err != nil {
		return ""
	}
	// 还原 body，使 handler 能再次读取(ShouldBindJSON 依赖完整 body)。
	c.Request.Body = io.NopCloser(bytes.NewReader(body))

	var payload struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ""
	}
	return payload.RefreshToken
}

// rejectAnonymousRefresh 在限流**之前**把「压根没带令牌」的刷新请求挡掉。
//
// 为什么必须在限流之前：限流 key 拿不到令牌时只能回落 `ip:`，而匿名访客每次刷新
// 页面都会打一枪 /auth/refresh（内存里的 access token 一刷新就没了，前端只能试换发）。
// 一栋楼几个人多开几次页面就能把这个 IP 的 3 个爆发额度耗光，紧接着真实用户的
// 换发拿到 429 → 被判掉线 → 重新登录。匿名请求本来就 100% 会失败（没有令牌可校验），
// 提前拒掉既不改语义，也不给限流器记账。
func rejectAnonymousRefresh() gin.HandlerFunc {
	return func(c *gin.Context) {
		if middleware.RefreshTokenFromCookie(c) != "" || refreshTokenFromBody(c) != "" {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"code":    40101,
			"message": "未登录或登录已过期，请重新登录",
			"data":    nil,
		})
	}
}

// ===== 超时未核销自动关单（后台循环） =====
//
// 参数刻意写死成常量而不是塞进 config：这两个数（宽限期、扫描周期）是「多久算
// 放弃」的业务口径，调它等于改业务承诺，应该走一次明确的代码变更，而不是某个
// 环境变量在线上被悄悄改成 1 分钟。
const (
	orderExpiryGrace    = 2 * time.Hour
	orderExpiryInterval = 10 * time.Minute
	orderExpiryFirstRun = 30 * time.Second
)

// StartOrderExpirySweep 启动超时关单循环，返回停止函数。
//
// 放在 app 包而不是 BuildApp 里：BuildApp 会被大量测试对着 sqlite 反复调用，
// 在那里顺手起一个后台 goroutine 会让每个测试都多一个在后台写库的东西。
// 只有 cmd/server 才该显式启动它。
func StartOrderExpirySweep(db *gorm.DB) (stop func()) {
	repo := repository.NewRecyclingOrderRepository(db)
	notifier := service.NewNotificationService(
		repository.NewNotificationRepository(db),
		repository.NewNotificationPreferenceRepository(db),
		nil, // 无实时推送：这是后台清理，用户下次打开就能看到站内信
	)
	done := make(chan struct{})
	sweep := func() {
		n, err := service.ExpireStalePendingOrders(repo, notifier, time.Now().Add(-orderExpiryGrace))
		if err != nil {
			log.Printf("[order-expiry] sweep failed: %v", err)
			return
		}
		if n > 0 {
			log.Printf("[order-expiry] closed %d stale PENDING_VERIFY order(s)", n)
		}
	}
	go func() {
		select {
		case <-time.After(orderExpiryFirstRun):
			sweep()
		case <-done:
			return
		}
		ticker := time.NewTicker(orderExpiryInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				sweep()
			}
		}
	}()
	return func() { close(done) }
}
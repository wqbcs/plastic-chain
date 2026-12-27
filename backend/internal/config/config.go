package config

import (
	"errors"
	"os"
	"strconv"

	"github.com/joho/godotenv"
	"github.com/plastic-chain/backend/pkg/dppsig"
)

type Config struct {
	Server        ServerConfig
	Database      DatabaseConfig
	JWT           JWTConfig
	AIService     AIServiceConfig
	Observability ObservabilityConfig
	CertSeal      CertSealConfig
	Eidas         EidasConfig
	Sharing       SharingConfig
	Wechat        WechatConfig
	DPPSign       DPPSignConfig
}

// DPPSignConfig 是对外可离线验证签名（ADR-032）的密钥配置。
//
// # 为什么它必须是 Ed25519，而不是复用 CERT_SEAL_KEY 的 HMAC
//
// HMAC 的验证必须持有同一把密钥 —— 要验就得把密钥交出去，第三方一旦拿到密钥
// 就能自己造一份「合格的」护照。所以 HMAC 只能证明「平台自己说这是它签的」，
// 天生做不了对外验证。Ed25519 是非对称的：私钥不出机器，公钥随便公开，
// 第三方拿到公钥只能验、不能签。两套密钥分工明确，互不复用。
//
// # 三档语义（与 CertSealConfig 同风格：允许缺失，但缺失必须诚实）
//
//	全空                     → 本部署未启用对外签名；JWKS 端点返回 404 明确说未启用
//	配了私钥和 kid           → 正常签，JWKS 公示当前公钥 + 退役公钥
//	只配了其中一个           → 启动失败，不允许半开
type DPPSignConfig struct {
	// PrivateKey 当前签名私钥（base64url 或 hex；32 字节 seed 或 64 字节完整私钥）。
	PrivateKey string
	// Kid 当前密钥标识，随签名一起外露。轮换时换 kid、保留旧公钥。
	Kid string
	// NotBefore / NotAfter 当前公钥的有效期（RFC3339，可留空）。
	NotBefore string
	NotAfter  string
	// RetiredKeys 已退役公钥的 JSON（[]JWK）。轮换后**必须**保留，
	// 否则历史护照会被一律判为无法验证，用户体感等同被篡改。
	RetiredKeys string
}

// WechatConfig holds the mini-program credentials used to exchange a
// wx.login() code for an openid via the official code2session API.
//
// 生产环境两者都必须存在：没有它们就无法完成真实登录，而"静默降级为演示
// 身份"意味着任何人都能创建账号。开发/测试环境允许为空，此时登录走显式
// 标注的演示通道（见 service/auth_service.go）。
type WechatConfig struct {
	AppID     string
	AppSecret string
}

// CertSealConfig holds the server-side key that makes certificate
// tamper-evidence real rather than decorative (S10).
//
// # 为什么这个 key 必须存在，且必须与 JWT_SECRET 不同
//
// payload_hash 是无密钥 sha256：任何人都能复现，**因此任何人也都能在改完数据后
// 重算一遍**。它证明"内容与公示摘要自洽"，不证明"内容没被改过"。真正堵住这条路
// 的是带密钥的 HMAC 印章——攻击者即便拿到数据库写权限，没有 key 也伪造不出印章。
//
// key 与 JWT_SECRET 分离是密钥用途隔离的基本要求：JWT 密钥的泄露面（每个签发过
// token 的服务、每次密钥轮换的窗口）远大于存证密钥，两者共用等于把存证的安全性
// 拉低到 JWT 的水平。
type CertSealConfig struct {
	// Key is the HMAC secret. Empty means the seal is DISABLED — the service
	// still runs, still issues certificates, but says so honestly
	// (seal_algo=NONE) instead of pretending to protect them.
	Key string
	// ActiveKeyID is the key id that Seal() will use for new certificates.
	// Defaults to the first key (k1) when unset.
	ActiveKeyID string
}

// minCertSealKeyLen is the shortest key we will accept.
//
// 32 字节不是拍脑袋：HMAC-SHA256 的安全强度上限就是密钥熵，短密钥可离线暴力
// 破解，而一个能被破解的印章比没有印章更糟——它会让人相信一个假的保证。
// 这正是 S10 要修的那类错误（过度承诺），所以这里选择启动失败而不是打印警告。
const minCertSealKeyLen = 32

// minJWTSecretLen 对应 OWASP JWT Cheat Sheet 对 HS256 的 256-bit 下限。
const minJWTSecretLen = 32

// ObservabilityConfig controls the runtime diagnostics surface (SEC-5).
//   - EnablePprof: when true, a pprof diagnostic server is started bound to
//     127.0.0.1 only (see app.registerObservability). Defaults to false so the
//     debug surface is OFF unless explicitly opted in.
//   - PprofPort: loopback port for the pprof diagnostic server (default 6060).
type ObservabilityConfig struct {
	EnablePprof bool
	PprofPort   string
}

// EidasConfig holds the configuration for eIDAS Qualified Electronic Seal.
// When enabled, BatchPassport records are sealed with an eIDAS-compliant
// advanced electronic seal that binds the seal to a specific legal entity.
type EidasConfig struct {
	Enabled bool
	// KeyID identifies the current signing key for rotation support.
	KeyID string
	// CertPath is the path to the PEM-encoded X.509 certificate.
	CertPath string
	// KeyPath is the path to the PEM-encoded private key.
	KeyPath string
}

// SharingConfig holds public-facing URLs used to build consumer share artifacts
// (traceability poster QR, etc.). TraceBaseURL is operator-configured via
// TRACE_BASE_URL and must point at the host serving the public trace page.
type SharingConfig struct {
	TraceBaseURL string
}

type ServerConfig struct {
	Port string
	Env  string
}

type DatabaseConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	Name     string
}

type JWTConfig struct {
	Secret    string
	ExpireSec int
}

type AIServiceConfig struct {
	URL        string
	TimeoutSec int
}

func Load() (*Config, error) {
	// Try to load .env file
	_ = godotenv.Load()

	port := getEnv("SERVER_PORT", "8080")
	dbPort, _ := strconv.Atoi(getEnv("DB_PORT", "3306"))
	timeout, _ := strconv.Atoi(getEnv("AI_TIMEOUT", "3"))
	// SEC-5: diagnostics surface is OFF by default; opt in with ENABLE_PPROF=true.
	enablePprof := getEnvBool("ENABLE_PPROF", false)
	pprofPort := getEnv("PPROF_PORT", "6060")

	env := getEnv("APP_ENV", "development")

	// Critical: JWT_SECRET must be set in production - no fallback allowed.
	// HS256 的签名强度上限就是密钥熵：OWASP 要求密钥至少与哈希输出等长
	// （256 bit / 32 字节）。短密钥可离线爆破，等同于没有鉴权。开发环境保留
	// 短密钥以免阻塞本地调试，但生产必须 fail-closed。
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return nil, errors.New("JWT_SECRET environment variable is required for security")
	}
	if env == "production" && len(jwtSecret) < minJWTSecretLen {
		return nil, errors.New("JWT_SECRET must be at least 32 characters in production: " +
			"HS256 strength is bounded by key entropy, and a brute-forceable secret is equivalent to no authentication")
	}

	// Check database credentials too
	dbUser := os.Getenv("DB_USER")
	dbPass := os.Getenv("DB_PASSWORD")
	if dbUser == "" || dbPass == "" {
		return nil, errors.New("DB_USER and DB_PASSWORD environment variables are required")
	}

	// S10 存证印章密钥。三档处理，理由见 CertSealConfig 注释：
	//   未设置 + 生产 → 启动失败（生产环境签发不可验证的证书，等于对外说谎）
	//   未设置 + 非生产 → 允许，印章降级为 NONE 且随数据落盘，降级永远可见
	//   已设置但太短/与 JWT 复用 → 启动失败（弱保证比无保证更危险）
	certSealKey := os.Getenv("CERT_SEAL_KEY")
	switch {
	case certSealKey == "" && env == "production":
		return nil, errors.New("CERT_SEAL_KEY is required in production: " +
			"without it certificates carry only a keyless digest that anyone can recompute, " +
			"so the platform would be claiming tamper-evidence it does not have")
	case certSealKey != "" && len(certSealKey) < minCertSealKeyLen:
		return nil, errors.New("CERT_SEAL_KEY must be at least 32 characters: " +
			"a brute-forceable seal is worse than no seal, because it invites false confidence")
	case certSealKey != "" && certSealKey == jwtSecret:
		return nil, errors.New("CERT_SEAL_KEY must differ from JWT_SECRET: " +
			"reusing the JWT key drags certificate integrity down to the exposure surface of every issued token")
	}

	// 对外可离线验证签名（ADR-032）：要么全空（本部署不签，JWKS 端点 404 明说未启用），
	// 要么私钥与 kid 都配齐。配了一半比不配更坏：运维以为签名开着，实际一直没签，
	// 而「以为有保护」正是本项目一路在剿的那类静默坏。
	//
	// 私钥与退役公钥在这里就解析一次，坏配置在启动时炸，而不是等到第一份护照
	// 要签发时才炸（那时用户已经看到页面了）。
	dppSignKey := os.Getenv("DPP_SIGN_KEY")
	dppSignKid := os.Getenv("DPP_SIGN_KID")
	dppSignRetired := os.Getenv("DPP_SIGN_RETIRED_KEYS")
	if (dppSignKey == "") != (dppSignKid == "") {
		return nil, errors.New("DPP_SIGN_KEY and DPP_SIGN_KID must be configured together: " +
			"a half-configured signer would silently issue passports with no offline-verifiable signature")
	}
	if dppSignKey != "" {
		if _, err := dppsig.DecodePrivateKey(dppSignKey); err != nil {
			return nil, errors.New("DPP_SIGN_KEY is not a usable Ed25519 key: " + err.Error())
		}
		if _, err := dppsig.NewKeyRing(dppsig.KeyRingConfig{
			PrivateKey:  dppSignKey,
			Kid:         dppSignKid,
			NotBefore:   os.Getenv("DPP_SIGN_NOT_BEFORE"),
			NotAfter:    os.Getenv("DPP_SIGN_NOT_AFTER"),
			RetiredKeys: dppSignRetired,
		}); err != nil {
			return nil, errors.New("DPP signing keys are invalid: " + err.Error())
		}
	}

	// 微信小程序登录凭证。只配一半必然跑不通（code2session 需要 appid+secret），
	// 因此按"要么都配、要么都不配"处理；生产环境缺凭证时启动失败，而不是
	// 悄悄退化成"任意 code 都能创建账号"的演示模式。
	wechatAppID := os.Getenv("WECHAT_APPID")
	wechatSecret := os.Getenv("WECHAT_SECRET")
	if (wechatAppID == "") != (wechatSecret == "") {
		return nil, errors.New("WECHAT_APPID and WECHAT_SECRET must be configured together: " +
			"code2session needs both, and a half-configured login would fail only at request time")
	}
	if env == "production" && wechatAppID == "" {
		return nil, errors.New("WECHAT_APPID and WECHAT_SECRET are required in production: " +
			"without real code2session the API cannot distinguish WeChat users, and a demo fallback would let anyone create accounts")
	}

	// S25: eIDAS Qualified Electronic Seal configuration. When Eidas.Enabled is
	// true AND both CertPath/KeyPath are present, app.go wires a live eIDAS
	// manager so OnBatchDone layers an AdES seal on every passport. Missing
	// cert/key degrades gracefully to nil (manager stays nil → /verify-eidas
	// 503), never a startup crash — a broken compliance feature must not take
	// down the whole server.
	eidasEnabled := getEnvBool("EIDAS_ENABLED", false)
	eidasConfig := EidasConfig{
		Enabled:  eidasEnabled,
		KeyID:    getEnv("EIDAS_KEY_ID", "key1"),
		CertPath: getEnv("EIDAS_CERT_PATH", ""),
		KeyPath:  getEnv("EIDAS_KEY_PATH", ""),
	}

	return &Config{
		Server: ServerConfig{
			Port: port,
			Env:  env,
		},
		Database: DatabaseConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     dbPort,
			User:     dbUser,
			Password: dbPass,
			Name:     getEnv("DB_NAME", "plastic_chain"),
		},
		JWT: JWTConfig{
			Secret:    jwtSecret,
			ExpireSec: 7200,
		},
		AIService: AIServiceConfig{
			URL:        getEnv("AI_SERVICE_URL", "http://localhost:8000"),
			TimeoutSec: timeout,
		},
		Observability: ObservabilityConfig{
			EnablePprof: enablePprof,
			PprofPort:   pprofPort,
		},
		CertSeal: CertSealConfig{
			Key:         certSealKey,
			ActiveKeyID: getEnv("CERT_SEAL_ACTIVE_KEY_ID", ""),
		},
		Eidas: eidasConfig,
		Sharing: SharingConfig{
			TraceBaseURL: getEnv("TRACE_BASE_URL", "https://trace.sulian.app"),
		},
		Wechat: WechatConfig{
			AppID:     wechatAppID,
			AppSecret: wechatSecret,
		},
		DPPSign: DPPSignConfig{
			PrivateKey:  os.Getenv("DPP_SIGN_KEY"),
			Kid:         os.Getenv("DPP_SIGN_KID"),
			NotBefore:   os.Getenv("DPP_SIGN_NOT_BEFORE"),
			NotAfter:    os.Getenv("DPP_SIGN_NOT_AFTER"),
			RetiredKeys: os.Getenv("DPP_SIGN_RETIRED_KEYS"),
		},
	}, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

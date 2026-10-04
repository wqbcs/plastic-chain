package config

import (
	"errors"
	"os"
	"strconv"

	"github.com/joho/godotenv"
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

	// Critical: JWT_SECRET must be set in production - no fallback allowed
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return nil, errors.New("JWT_SECRET environment variable is required for security")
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
	env := getEnv("APP_ENV", "development")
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

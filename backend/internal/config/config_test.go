package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_Success(t *testing.T) {
	// Set required env vars
	os.Setenv("JWT_SECRET", "test-secret-key-for-jwt-signing-at-least-32-chars!!")
	os.Setenv("DB_USER", "testuser")
	os.Setenv("DB_PASSWORD", "testpass")
	defer func() {
		os.Unsetenv("JWT_SECRET")
		os.Unsetenv("DB_USER")
		os.Unsetenv("DB_PASSWORD")
	}()

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, "8080", cfg.Server.Port)
	assert.Equal(t, "development", cfg.Server.Env)
	assert.Equal(t, "localhost", cfg.Database.Host)
	assert.Equal(t, 3306, cfg.Database.Port)
	assert.Equal(t, "testuser", cfg.Database.User)
	assert.Equal(t, "testpass", cfg.Database.Password)
	assert.Equal(t, "plastic_chain", cfg.Database.Name)
	assert.Equal(t, "test-secret-key-for-jwt-signing-at-least-32-chars!!", cfg.JWT.Secret)
	assert.Equal(t, 7200, cfg.JWT.ExpireSec)
	assert.Equal(t, "http://localhost:8000", cfg.AIService.URL)
	assert.Equal(t, 3, cfg.AIService.TimeoutSec)
	assert.False(t, cfg.Observability.EnablePprof)
	assert.Equal(t, "6060", cfg.Observability.PprofPort)
}

func TestLoad_MissingJWTSecret(t *testing.T) {
	os.Unsetenv("JWT_SECRET")
	os.Unsetenv("DB_USER")
	os.Unsetenv("DB_PASSWORD")

	_, err := Load()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "JWT_SECRET")
}

func TestLoad_MissingDBCredentials(t *testing.T) {
	os.Setenv("JWT_SECRET", "test-secret-key-for-jwt-signing-at-least-32-chars!!")
	os.Unsetenv("DB_USER")
	os.Unsetenv("DB_PASSWORD")
	defer os.Unsetenv("JWT_SECRET")

	_, err := Load()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "DB_USER")
}

func TestLoad_Overrides(t *testing.T) {
	os.Setenv("JWT_SECRET", "test-secret-key-for-jwt-signing-at-least-32-chars!!")
	os.Setenv("DB_USER", "user")
	os.Setenv("DB_PASSWORD", "pass")
	os.Setenv("SERVER_PORT", "9090")
	os.Setenv("DB_HOST", "db.example.com")
	os.Setenv("DB_PORT", "5432")
	os.Setenv("APP_ENV", "production")
	os.Setenv("ENABLE_PPROF", "true")
	os.Setenv("PPROF_PORT", "6061")
	// S10: production 下 CERT_SEAL_KEY 是硬性要求（见 TestLoad_CertSealKeyRequiredInProduction）。
	os.Setenv("CERT_SEAL_KEY", "prod-cert-seal-key-32-characters!!")
	// 生产环境必须配置真实微信登录凭证，否则无法区分用户。
	os.Setenv("WECHAT_APPID", "wx-appid-test")
	os.Setenv("WECHAT_SECRET", "wx-secret-test")
	defer func() {
		os.Unsetenv("SERVER_PORT")
		os.Unsetenv("DB_HOST")
		os.Unsetenv("DB_PORT")
		os.Unsetenv("APP_ENV")
		os.Unsetenv("ENABLE_PPROF")
		os.Unsetenv("PPROF_PORT")
		os.Unsetenv("CERT_SEAL_KEY")
		os.Unsetenv("WECHAT_APPID")
		os.Unsetenv("WECHAT_SECRET")
	}()

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, "9090", cfg.Server.Port)
	assert.Equal(t, "production", cfg.Server.Env)
	assert.Equal(t, "db.example.com", cfg.Database.Host)
	assert.Equal(t, 5432, cfg.Database.Port)
	assert.True(t, cfg.Observability.EnablePprof)
	assert.Equal(t, "6061", cfg.Observability.PprofPort)
	assert.Equal(t, "prod-cert-seal-key-32-characters!!", cfg.CertSeal.Key)
}

// ===== S10 存证印章密钥：fail-closed 契约 =====
//
// 这一组测试守的是一条产品原则：**宁可不启动，也不要签发一批"看起来受保护、
// 实际上谁都能改"的证书**。S10 修的正是这类过度承诺，配置层不能重蹈覆辙。

// setBaseEnv sets the always-required env vars and returns a cleanup func.
func setBaseEnv(t *testing.T) func() {
	t.Helper()
	os.Setenv("JWT_SECRET", "test-secret-key-for-jwt-signing-at-least-32-chars!!")
	os.Setenv("DB_USER", "user")
	os.Setenv("DB_PASSWORD", "pass")
	return func() {
		os.Unsetenv("JWT_SECRET")
		os.Unsetenv("DB_USER")
		os.Unsetenv("DB_PASSWORD")
		os.Unsetenv("APP_ENV")
		os.Unsetenv("CERT_SEAL_KEY")
		os.Unsetenv("WECHAT_APPID")
		os.Unsetenv("WECHAT_SECRET")
	}
}

func TestLoad_CertSealKeyRequiredInProduction(t *testing.T) {
	defer setBaseEnv(t)()
	os.Setenv("APP_ENV", "production")
	os.Setenv("WECHAT_APPID", "wx-appid-test")
	os.Setenv("WECHAT_SECRET", "wx-secret-test")
	os.Unsetenv("CERT_SEAL_KEY")

	_, err := Load()
	require.Error(t, err, "生产环境缺少印章密钥必须启动失败，而不是静默签发无保护证书")
	assert.Contains(t, err.Error(), "CERT_SEAL_KEY")
}

func TestLoad_CertSealKeyOptionalOutsideProduction(t *testing.T) {
	defer setBaseEnv(t)()
	os.Setenv("APP_ENV", "development")
	os.Unsetenv("CERT_SEAL_KEY")

	cfg, err := Load()
	require.NoError(t, err, "开发环境允许无密钥：降级会随数据落盘并在接口上如实上报")
	assert.Empty(t, cfg.CertSeal.Key)
}

func TestLoad_CertSealKeyRejectsShortKey(t *testing.T) {
	defer setBaseEnv(t)()
	os.Setenv("APP_ENV", "development")
	os.Setenv("CERT_SEAL_KEY", "tooshort")

	_, err := Load()
	require.Error(t, err, "可暴力破解的印章比没有印章更危险——它会带来虚假的信心")
	assert.Contains(t, err.Error(), "32")
}

func TestLoad_CertSealKeyRejectsJWTSecretReuse(t *testing.T) {
	defer setBaseEnv(t)()
	os.Setenv("APP_ENV", "development")
	os.Setenv("CERT_SEAL_KEY", "test-secret-key-for-jwt-signing-at-least-32-chars!!")

	_, err := Load()
	require.Error(t, err, "复用 JWT 密钥会把存证安全性拉低到每一张已签发 token 的暴露面")
	assert.Contains(t, err.Error(), "JWT_SECRET")
}

func TestLoad_CertSealKeyAcceptedWhenStrong(t *testing.T) {
	defer setBaseEnv(t)()
	os.Setenv("APP_ENV", "development")
	os.Setenv("CERT_SEAL_KEY", "a-perfectly-fine-seal-key-with-enough-entropy")

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, "a-perfectly-fine-seal-key-with-enough-entropy", cfg.CertSeal.Key)
}

// ===== 微信登录：生产 fail-closed 契约 =====
//
// 没有真实凭证时，服务端无法区分微信用户；此时若"默默降级为演示身份"，
// 任何人传任意 code 都能创建账号并领取登录积分。因此生产环境必须启动失败。

func TestLoad_WechatCredentialsRequiredInProduction(t *testing.T) {
	defer setBaseEnv(t)()
	os.Setenv("APP_ENV", "production")
	os.Setenv("CERT_SEAL_KEY", "prod-cert-seal-key-32-characters!!")
	os.Unsetenv("WECHAT_APPID")
	os.Unsetenv("WECHAT_SECRET")

	_, err := Load()
	require.Error(t, err, "生产环境缺少微信登录凭证必须启动失败，而不是退化成任意 code 可登录")
	assert.Contains(t, err.Error(), "WECHAT_APPID")
}

func TestLoad_WechatPartialConfigRejected(t *testing.T) {
	defer setBaseEnv(t)()
	os.Setenv("APP_ENV", "development")
	os.Setenv("WECHAT_APPID", "only-appid")
	os.Unsetenv("WECHAT_SECRET")

	_, err := Load()
	require.Error(t, err, "只配一半凭证会在运行期才失败，配置层应提前拒绝")
	assert.Contains(t, err.Error(), "WECHAT_SECRET")
}

func TestLoad_WechatParsedWhenConfigured(t *testing.T) {
	defer setBaseEnv(t)()
	os.Setenv("APP_ENV", "development")
	os.Setenv("WECHAT_APPID", "wx-appid-123")
	os.Setenv("WECHAT_SECRET", "wx-secret-456")

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, "wx-appid-123", cfg.Wechat.AppID)
	assert.Equal(t, "wx-secret-456", cfg.Wechat.AppSecret)
}

func TestLoad_RejectsShortJWTSecretInProduction(t *testing.T) {
	defer setBaseEnv(t)()
	os.Setenv("APP_ENV", "production")
	os.Setenv("JWT_SECRET", "short-secret")
	os.Setenv("CERT_SEAL_KEY", "prod-cert-seal-key-32-characters!!")
	os.Setenv("WECHAT_APPID", "wx-appid-123")
	os.Setenv("WECHAT_SECRET", "wx-secret-456")

	_, err := Load()
	require.Error(t, err, "HS256 密钥短于 256 bit 时可被离线爆破，生产环境必须拒绝启动")
	assert.Contains(t, err.Error(), "32")
}

func TestGetEnv(t *testing.T) {
	os.Setenv("TEST_KEY", "test_value")
	defer os.Unsetenv("TEST_KEY")

	assert.Equal(t, "test_value", getEnv("TEST_KEY", "fallback"))
	assert.Equal(t, "fallback", getEnv("NONEXISTENT_KEY", "fallback"))
}

func TestGetEnvBool(t *testing.T) {
	os.Setenv("BOOL_TRUE", "true")
	os.Setenv("BOOL_FALSE", "false")
	os.Setenv("BOOL_RANDOM", "maybe")
	defer func() {
		os.Unsetenv("BOOL_TRUE")
		os.Unsetenv("BOOL_FALSE")
		os.Unsetenv("BOOL_RANDOM")
	}()

	assert.True(t, getEnvBool("BOOL_TRUE", false))
	assert.False(t, getEnvBool("BOOL_FALSE", true))
	assert.True(t, getEnvBool("BOOL_RANDOM", true))   // invalid -> fallback (true)
	assert.False(t, getEnvBool("NONEXISTENT", false)) // unset -> fallback
}

package service

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

var verificationCodeRe = regexp.MustCompile(`^\d{6}$`)

// 验证码必须是定长 6 位、零填充的数字串，取值落在 [0, 999999]；
// 不能冒出非数字字符或长度漂移（前端扫码/自提码靠定长匹配）。
func TestGenerateVerificationCode_Shape(t *testing.T) {
	for i := 0; i < 100; i++ {
		code := generateVerificationCode()
		require.Regexp(t, verificationCodeRe, code)
		n, err := strconv.Atoi(code)
		require.NoError(t, err)
		require.GreaterOrEqual(t, n, 0)
		require.Less(t, n, 1_000_000)
	}
}

// 生成结果不应恒为同一个固定值（crypto/rand 路径被走到，而非降级占位串）。
func TestGenerateVerificationCode_Varies(t *testing.T) {
	seen := map[string]struct{}{}
	for i := 0; i < 20; i++ {
		seen[generateVerificationCode()] = struct{}{}
	}
	require.Greater(t, len(seen), 1, "连续 20 个验证码不应全部相同")
}

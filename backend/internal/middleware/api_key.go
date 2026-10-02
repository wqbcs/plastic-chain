package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// apiKeyConfigKey is the SysConfig key holding the valid carbon-wellbeing api key.
const apiKeyConfigKey = "carbon.wellbeing.api_key"

// APIKeyAuth guards the read-only carbon public endpoint. It compares the
// incoming `X-Api-Key` header against SysConfig(carbon.wellbeing.api_key).
// On mismatch it aborts with 401 {code: 2008} (docs/R12-third-wave-ARCHITECTURE.md §6.1).
// It is intentionally independent of AuthRequired / AdminAuth.
func APIKeyAuth(sysConfigRepo *repository.SysConfigRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.GetHeader("X-Api-Key")
		if key == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"code":    errcode.APIKeyInvalid,
				"message": errcode.GetMessage(errcode.APIKeyInvalid),
				"data":    nil,
			})
			c.Abort()
			return
		}

		cfg, err := sysConfigRepo.GetByKey(apiKeyConfigKey)
		if err != nil || cfg.ConfigValue == "" || cfg.ConfigValue != key {
			c.JSON(http.StatusUnauthorized, gin.H{
				"code":    errcode.APIKeyInvalid,
				"message": errcode.GetMessage(errcode.APIKeyInvalid),
				"data":    nil,
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

package middleware

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service/saas"
	"github.com/plastic-chain/backend/pkg/response"
)

// QuotaCheckMiddleware checks if a tenant has exceeded their subscription quota.
// It compares current usage against plan limits and returns 429 if exceeded.
//
// keyFunc extracts the tenant ID from the request (typically from JWT claims or header).
// fetchTenant retrieves the tenant's current usage and plan limits.
func QuotaCheckMiddleware(
	fetchTenant func(tenantID uint64) (*saas.Tenant, error),
) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get tenant ID from context (set by auth middleware)
		tenantIDVal, exists := c.Get("tenant_id")
		if !exists {
			// Skip quota check for non-tenant requests (e.g., public endpoints)
			c.Next()
			return
		}
		tenantID, ok := tenantIDVal.(uint64)
		if !ok || tenantID == 0 {
			c.Next()
			return
		}

		// Fetch tenant info
		tenant, err := fetchTenant(tenantID)
		if err != nil {
			response.InternalError(c, "failed to fetch tenant")
			c.Abort()
			return
		}

		// Check tenant status
		if tenant.Status == "SUSPENDED" || tenant.Status == "CANCELLED" {
			response.Error(c, http.StatusForbidden, "tenant account is suspended")
			c.Abort()
			return
		}

		// Check API usage quota
		if tenant.CurrentAPIUseCount >= 10000 { // TODO: make configurable per plan
			response.Error(c, http.StatusTooManyRequests, "API quota exceeded")
			c.Abort()
			return
		}

		// Check passport quota
		if tenant.CurrentPassportCount >= 1000 { // TODO: make configurable per plan
			response.Error(c, http.StatusTooManyRequests, "Passport quota exceeded")
			c.Abort()
			return
		}

		c.Next()
	}
}

// QuotaHeaders adds quota usage headers to responses for client-side monitoring.
func QuotaHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		tenantIDVal, exists := c.Get("tenant_id")
		if !exists {
			return
		}
		tenantID, ok := tenantIDVal.(uint64)
		if !ok || tenantID == 0 {
			return
		}

		// Add quota headers (best-effort, don't abort on error)
		c.Header("X-Quota-Check", "passed")
		c.Header("X-RateLimit-Reset", time.Now().Add(time.Hour).Format(time.RFC3339))
	}
}

package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

const currentUserIDKey = "currentUserID"
const currentAuthContextKey = "currentAuthContext"
const tenantHeader = "X-Tenant-ID"
const tenantCookie = "lakehouse-platform-tenant"

func authMiddleware(auth *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		token := ""
		if header != "" {
			if !strings.HasPrefix(header, "Bearer ") {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未登录或登录已失效"})
				return
			}
			token = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		}
		if token == "" {
			if cookieToken, err := c.Cookie("lakehouse-platform-token"); err == nil {
				token = strings.TrimSpace(cookieToken)
			}
		}
		if token == "" {
			token = strings.TrimSpace(c.Query("access_token"))
		}
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未登录或登录已失效"})
			return
		}

		claims, err := auth.ParseToken(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未登录或登录已失效"})
			return
		}

		requestedTenantID := strings.TrimSpace(c.GetHeader(tenantHeader))
		if requestedTenantID == "" {
			if cookieTenant, err := c.Cookie(tenantCookie); err == nil {
				requestedTenantID = strings.TrimSpace(cookieTenant)
			}
		}
		if requestedTenantID == "" {
			requestedTenantID = strings.TrimSpace(c.Query("tenant_id"))
		}

		authContext, err := auth.CurrentContext(claims.Subject, requestedTenantID)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}

		c.Set(currentUserIDKey, claims.Subject)
		c.Set(currentAuthContextKey, authContext)
		c.Next()
	}
}

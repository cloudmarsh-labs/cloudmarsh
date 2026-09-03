package api

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/service"
	"lakehouse-platform/backend/internal/store"
)

func auditMiddleware(audit *service.AuditService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if audit == nil || !shouldAuditRequest(c.Request.Method, c.Request.URL.Path) {
			c.Next()
			return
		}

		authContext, err := mustAuthContext(c)
		if err != nil {
			c.Next()
			return
		}

		requestJSON, restoredBody := captureAuditRequestJSON(
			c.GetHeader("Content-Type"),
			c.Request.ContentLength,
			c.Request.Body,
		)
		c.Request.Body = restoredBody

		startedAt := time.Now()
		writer := &auditResponseWriter{ResponseWriter: c.Writer}
		c.Writer = writer
		c.Next()

		status := c.Writer.Status()
		if status == 0 {
			status = http.StatusOK
		}

		route := c.FullPath()
		resourceType, resourceID, action := inferAuditResource(c.Request.Method, route, c.Request.URL.Path, c.Params)
		tenantID, scope := authContext.TenantScope()
		record := domain.OperationAudit{
			ID:            store.NewID("aud"),
			TenantID:      tenantID,
			TenantCode:    authContext.CurrentTenantCode,
			TenantName:    authContext.CurrentTenantName,
			ResourceScope: scope,
			UserID:        authContext.User.ID,
			Username:      authContext.User.Username,
			DisplayName:   authContext.User.DisplayName,
			GlobalRole:    authContext.GlobalRole,
			Method:        strings.ToUpper(c.Request.Method),
			Path:          c.Request.URL.Path,
			Route:         route,
			Action:        action,
			ResourceType:  resourceType,
			ResourceID:    resourceID,
			QueryJSON:     auditQueryJSON(c.Request.URL.Query()),
			RequestJSON:   requestJSON,
			StatusCode:    status,
			Success:       status < http.StatusBadRequest,
			Error:         extractAuditError(status, writer.capturedBody()),
			ClientIP:      c.ClientIP(),
			UserAgent:     c.Request.UserAgent(),
			LatencyMs:     time.Since(startedAt).Milliseconds(),
			CreatedAt:     startedAt,
		}

		if err := audit.Record(record); err != nil {
			slog.Error("write operation audit failed", "error", err)
		}
	}
}

func shouldAuditRequest(method string, path string) bool {
	switch strings.ToUpper(method) {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return false
	}

	for _, skip := range []string{
		"/api/v1/auth/login",
		"/api/v1/ai/task-console/messages",
		"/ai-diagnosis",
		"/ai-analysis",
		"/stream",
	} {
		if strings.Contains(path, skip) {
			return false
		}
	}
	return true
}

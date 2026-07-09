package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) listOperationAudits(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	page := queryInt(c, "page", 1)
	pageSize := queryInt(c, "pageSize", 20)
	result, err := h.audit.List(authContext, page, pageSize, service.OperationAuditQuery{
		Query:        c.Query("q"),
		Method:       c.Query("method"),
		TenantID:     c.Query("tenantId"),
		UserID:       c.Query("userId"),
		ResourceType: c.Query("resourceType"),
		Success:      queryOptionalBool(c, "success"),
		StartAt:      queryOptionalTime(c, "startAt"),
		EndAt:        queryOptionalTime(c, "endAt"),
	})
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) getOperationAudit(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	audit, err := h.audit.Get(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, audit)
}

func queryOptionalBool(c *gin.Context, key string) *bool {
	value := strings.TrimSpace(c.Query(key))
	if value == "" {
		return nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return nil
	}
	return &parsed
}

func queryOptionalTime(c *gin.Context, key string) time.Time {
	value := strings.TrimSpace(c.Query(key))
	if value == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

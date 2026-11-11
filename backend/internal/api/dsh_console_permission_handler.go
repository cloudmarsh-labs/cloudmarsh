package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) resolveDSHConsolePermission(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	var input struct {
		PermissionID   string `json:"permissionId"`
		ConversationID string `json:"conversationId"`
		Decision       string `json:"decision"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	conversation, err := h.repo.GetAIConversation(authContext.CurrentTenantID, input.ConversationID)
	if err != nil || conversation.UserID != authContext.User.ID {
		writeError(c, http.StatusForbidden, errors.New("会话不存在"))
		return
	}
	if err := h.flinkSQLAgent.ResolveTaskConsolePermission(c.Request.Context(), service.DSHConsolePermissionInput{
		PermissionID: input.PermissionID,
		Decision:     input.Decision,
	}); err != nil {
		writeError(c, http.StatusBadGateway, err)
		return
	}
	c.Status(http.StatusNoContent)
}

package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) cancelDSHConsoleChat(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	var input struct {
		ConversationID string `json:"conversationId"`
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
	if err := h.flinkSQLAgent.CancelTaskConsole(c.Request.Context(), input.ConversationID); err != nil {
		writeError(c, http.StatusBadGateway, err)
		return
	}
	c.Status(http.StatusNoContent)
}

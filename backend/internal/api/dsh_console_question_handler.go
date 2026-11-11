package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) answerDSHConsoleQuestion(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	var input struct {
		QuestionID     string           `json:"questionId"`
		ConversationID string           `json:"conversationId"`
		Answers        []map[string]any `json:"answers"`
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
	if err := h.flinkSQLAgent.AnswerTaskConsoleQuestion(c.Request.Context(), service.DSHConsoleQuestionInput{
		QuestionID: input.QuestionID,
		Answers:    input.Answers,
	}); err != nil {
		writeError(c, http.StatusBadGateway, err)
		return
	}
	c.Status(http.StatusNoContent)
}

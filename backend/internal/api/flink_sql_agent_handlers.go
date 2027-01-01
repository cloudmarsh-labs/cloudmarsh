package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

type flinkSQLAgentChatInput struct {
	Message        string `json:"message"`
	CurrentSQL     string `json:"currentSql"`
	ConversationID string `json:"conversationId"`
	Schema         string `json:"schema"`
	Logs           string `json:"logs"`
}

func (h *Handler) flinkSQLAgentChat(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	var input flinkSQLAgentChatInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	job, err := h.jobs.Get(authContext, c.Param("id"))
	if err != nil {
		writeError(c, http.StatusNotFound, err)
		return
	}
	result, err := h.flinkSQLAgent.Chat(c.Request.Context(), authContext, job, service.FlinkSQLAgentInput{
		Message:        input.Message,
		CurrentSQL:     input.CurrentSQL,
		ConversationID: input.ConversationID,
		Schema:         input.Schema,
		Logs:           input.Logs,
	})
	if err != nil {
		writeError(c, http.StatusBadGateway, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

type flinkSQLPublishInput struct {
	SQL               string `json:"sql"`
	ExpectedUpdatedAt string `json:"expectedUpdatedAt"`
}

func (h *Handler) publishFlinkSQL(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	var input flinkSQLPublishInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(input.SQL) == "" {
		writeError(c, http.StatusBadRequest, errors.New("SQL 不能为空"))
		return
	}
	release, err := h.jobs.PublishFlinkSQL(authContext, c.Param("id"), input.SQL, input.ExpectedUpdatedAt)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, release)
}

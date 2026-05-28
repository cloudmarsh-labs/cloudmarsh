package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) listAIConversations(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	conversations, err := h.aiTaskConsole.ListConversations(authContext)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, conversations)
}

func (h *Handler) listAIMessages(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	messages, err := h.aiTaskConsole.ListMessages(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, messages)
}

func (h *Handler) deleteAIConversation(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	if err := h.aiTaskConsole.DeleteConversation(authContext, c.Param("id")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) listAIToolCalls(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	calls, err := h.aiTaskConsole.ListToolCalls(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, calls)
}

func (h *Handler) sendAITaskConsoleMessage(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.AITaskConsoleMessageInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	response, err := h.aiTaskConsole.SendMessage(authContext, input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, response)
}

func (h *Handler) streamAITaskConsoleMessage(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.AITaskConsoleMessageInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		writeError(c, http.StatusInternalServerError, errors.New("streaming not supported"))
		return
	}

	session, turn, err := h.aiTaskConsole.BeginStreamMessage(authContext, input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}

	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Header("X-AI-Conversation-ID", session.Conversation.ID)
	c.Header("X-AI-User-Message-ID", session.UserMessage.ID)
	c.Header("X-AI-Intent", session.Intent)
	c.Header("Access-Control-Expose-Headers", "X-AI-Conversation-ID, X-AI-User-Message-ID, X-AI-Intent")
	c.Writer.WriteHeaderNow()
	flusher.Flush()

	_, err = h.aiTaskConsole.CompleteStreamMessage(c.Request.Context(), authContext, turn, c.Writer, flusher.Flush)
	if err == nil {
		return
	}

	if !c.Writer.Written() {
		writeError(c, statusForError(err), err)
		return
	}
	_, _ = c.Writer.Write([]byte("\n\n[AI 任务控制台中断]\n" + strings.TrimSpace(err.Error())))
	flusher.Flush()
}

func (h *Handler) confirmAIToolCall(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.AITaskConsoleConfirmInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	response, err := h.aiTaskConsole.ConfirmToolCall(authContext, input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, response)
}

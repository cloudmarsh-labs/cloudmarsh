package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) streamDSHConsole(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	var input service.DSHConsoleInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(input.Message) == "" {
		writeError(c, http.StatusBadRequest, errors.New("message 不能为空"))
		return
	}
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	c.Writer.Flush()
	err = h.flinkSQLAgent.StreamTaskConsole(c.Request.Context(), authContext, input, c.Writer, c.Writer.Flush)
	if err != nil && c.Request.Context().Err() == nil {
		_, _ = c.Writer.WriteString("event: error\ndata: {\"error\":\"" + strings.ReplaceAll(err.Error(), "\"", "'") + "\"}\n\n")
		c.Writer.Flush()
	}
}

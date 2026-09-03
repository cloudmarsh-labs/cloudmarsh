package api

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func structuredRequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		startedAt := time.Now()
		c.Next()

		status := c.Writer.Status()
		if status == 0 {
			status = http.StatusOK
		}
		attrs := []any{
			"request_id", requestID(c),
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"latency_ms", time.Since(startedAt).Milliseconds(),
			"client_ip", c.ClientIP(),
			"response_bytes", c.Writer.Size(),
		}
		if c.Request.URL.RawQuery != "" {
			attrs = append(attrs, "query", c.Request.URL.RawQuery)
		}
		if message := c.Errors.ByType(gin.ErrorTypePrivate).String(); message != "" {
			attrs = append(attrs, "error", message)
		}

		switch {
		case status >= http.StatusInternalServerError:
			slog.Error("HTTP request completed", attrs...)
		case status >= http.StatusBadRequest:
			slog.Warn("HTTP request completed", attrs...)
		default:
			slog.Info("HTTP request completed", attrs...)
		}
	}
}

func structuredRecovery() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, recovered any) {
		slog.Error(
			"HTTP panic recovered",
			"request_id", requestID(c),
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"client_ip", c.ClientIP(),
			"error", fmt.Sprint(recovered),
			"stack", string(debug.Stack()),
		)
		if isBrokenConnection(recovered) {
			if recoveredErr, ok := recovered.(error); ok {
				_ = c.Error(recoveredErr)
			}
			c.Abort()
			return
		}
		c.AbortWithStatus(http.StatusInternalServerError)
	})
}

func isBrokenConnection(recovered any) bool {
	operationError, ok := recovered.(*net.OpError)
	if !ok {
		return false
	}
	var syscallError *os.SyscallError
	if !errors.As(operationError, &syscallError) {
		return false
	}
	errorText := strings.ToLower(syscallError.Error())
	return strings.Contains(errorText, "broken pipe") || strings.Contains(errorText, "connection reset by peer")
}

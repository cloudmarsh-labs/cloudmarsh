package api

import (
	"bytes"

	"github.com/gin-gonic/gin"
)

type auditResponseWriter struct {
	gin.ResponseWriter
	body bytes.Buffer
}

func (w *auditResponseWriter) Write(data []byte) (int, error) {
	if w.body.Len() < maxAuditResponseBytes {
		remaining := maxAuditResponseBytes - w.body.Len()
		if len(data) < remaining {
			remaining = len(data)
		}
		_, _ = w.body.Write(data[:remaining])
	}
	return w.ResponseWriter.Write(data)
}

func (w *auditResponseWriter) capturedBody() string {
	return w.body.String()
}

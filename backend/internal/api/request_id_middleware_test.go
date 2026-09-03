package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestIDMiddlewarePreservesIncomingID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(requestIDMiddleware())
	router.GET("/health", func(c *gin.Context) {
		if got := requestID(c); got != "incoming-request" {
			t.Fatalf("requestID() = %q, want incoming-request", got)
		}
		c.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	request.Header.Set(requestIDHeader, "incoming-request")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if got := response.Header().Get(requestIDHeader); got != "incoming-request" {
		t.Fatalf("response request ID = %q, want incoming-request", got)
	}
}

func TestRequestIDMiddlewareGeneratesID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(requestIDMiddleware())
	router.GET("/health", func(c *gin.Context) {
		if requestID(c) == "" {
			t.Fatal("requestID() is empty")
		}
		c.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	value := response.Header().Get(requestIDHeader)
	if len(value) != 32 {
		t.Fatalf("generated request ID length = %d, want 32", len(value))
	}
}

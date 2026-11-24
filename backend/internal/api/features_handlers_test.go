package api

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/service"
)

func TestFeaturesReportsDSHConfiguration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for name, cfg := range map[string]config.Config{
		"disabled": {},
		"enabled": {
			DSHAgentURL:          "http://dsh-agent:8080",
			DSHAgentServiceToken: "token",
		},
	} {
		t.Run(name, func(t *testing.T) {
			router := gin.New()
			h := &Handler{flinkSQLAgent: service.NewFlinkSQLAgentService(cfg)}
			router.GET("/features", h.features)
			req := httptest.NewRequest("GET", "/features", nil)
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)
			if resp.Code != 200 {
				t.Fatalf("status = %d, want 200", resp.Code)
			}
			want := `{"ai":{"enabled":false},"dsh":{"enabled":false}}`
			if name == "enabled" {
				want = `{"ai":{"enabled":false},"dsh":{"enabled":true}}`
			}
			if got := resp.Body.String(); got != want {
				t.Fatalf("body = %q, want %q", got, want)
			}
		})
	}
}

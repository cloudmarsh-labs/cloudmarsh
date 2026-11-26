package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSwaggerEndpointsServeUISpecAndHealth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	admin := gin.New()
	admin.GET("/api/v1/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	admin.GET("/api/v1/jobs/:id", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"id": c.Param("id")})
	})
	router := gin.New()
	router.GET(openAPISpecPath, serveOpenAPISpec)
	router.GET(swaggerUIPath, serveSwaggerUI)
	router.Any("/api/v1/*path", func(c *gin.Context) {
		admin.ServeHTTP(c.Writer, c.Request)
	})

	page := httptest.NewRecorder()
	router.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/docs/", nil))
	if page.Code != http.StatusOK {
		t.Fatalf("GET /docs/ status = %d, want 200: %s", page.Code, page.Body.String())
	}
	if !strings.Contains(page.Body.String(), "SwaggerUIBundle") || !strings.Contains(page.Body.String(), "/docs/openapi.json") {
		t.Fatalf("GET /docs/ did not return Swagger UI: %s", page.Body.String())
	}

	specResponse := httptest.NewRecorder()
	router.ServeHTTP(specResponse, httptest.NewRequest(http.MethodGet, "/docs/openapi.json", nil))
	if specResponse.Code != http.StatusOK {
		t.Fatalf("GET /docs/openapi.json status = %d, want 200", specResponse.Code)
	}
	var spec struct {
		OpenAPI    string                     `json:"openapi"`
		Paths      map[string]map[string]any  `json:"paths"`
		Components map[string]json.RawMessage `json:"components"`
	}
	if err := json.Unmarshal(specResponse.Body.Bytes(), &spec); err != nil {
		t.Fatalf("decode OpenAPI spec: %v", err)
	}
	if spec.OpenAPI != "3.0.3" {
		t.Fatalf("openapi version = %q, want 3.0.3", spec.OpenAPI)
	}
	if spec.Paths["/api/v1/health"]["get"] == nil {
		t.Fatal("OpenAPI spec does not document GET /api/v1/health")
	}
	if spec.Paths["/api/v1/jobs/{id}"]["get"] == nil {
		t.Fatal("OpenAPI spec does not document GET /api/v1/jobs/{id}")
	}
	if spec.Components["securitySchemes"] == nil {
		t.Fatal("OpenAPI spec has no Bearer authentication scheme")
	}

	for _, route := range routerRoutes {
		path := strings.ReplaceAll(route.pattern, ":", "{")
		operation := spec.Paths[path][strings.ToLower(route.method)]
		if operation == nil {
			t.Errorf("OpenAPI spec does not document %s %s", route.method, route.pattern)
		}
	}
	for path, override := range map[string]string{
		"/api/v1/sources":            "/api/v1/sources",
		"/api/v1/sources/:id/tables": "/api/v1/sources/{id}/tables",
	} {
		if len(admin.Routes()) == 0 || spec.Paths[override] == nil {
			t.Errorf("OpenAPI path %s is missing", path)
		}
	}
	health := httptest.NewRecorder()
	router.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if health.Code != http.StatusOK || health.Body.String() != "{\"status\":\"ok\"}" {
		t.Fatalf("existing health route after docs fallback = %d %s", health.Code, health.Body.String())
	}
}

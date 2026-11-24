package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/service"
)

func TestAmoroReadOnlyRoutes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/ams/v1/catalogs":
			_, _ = w.Write([]byte(`{"code":0,"result":[{"name":"catalog"}]}`))
		case "/api/ams/v1/optimize/resourceGroups":
			_, _ = w.Write([]byte(`{"code":0,"result":[{"name":"default"}]}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces":
			_, _ = w.Write([]byte(`{"namespaces":[["analytics"]]}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces/analytics/tables":
			_, _ = w.Write([]byte(`{"identifiers":["orders"]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := &Handler{amoro: service.NewAmoroService(config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog",
	})}
	router.GET("/api/v1/amoro/catalogs", h.amoroCatalogs)
	router.GET("/api/v1/amoro/catalogs/:catalog/databases", h.amoroDatabases)
	router.GET("/api/v1/amoro/catalogs/:catalog/databases/:db/tables", h.amoroTables)
	router.GET("/api/v1/amoro/optimizer-groups", h.amoroOptimizerGroups)

	cases := []struct {
		path string
		want int
	}{
		{path: "/api/v1/amoro/catalogs", want: http.StatusOK},
		{path: "/api/v1/amoro/catalogs/catalog/databases", want: http.StatusOK},
		{path: "/api/v1/amoro/catalogs/catalog/databases/analytics/tables", want: http.StatusOK},
		{path: "/api/v1/amoro/optimizer-groups", want: http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, tc.path, nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, tc.want, response.Body.String())
			}
		})
	}
}

func TestAmoroReadOnlyRoutesReturn501WithoutService(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := &Handler{}
	router.GET("/api/v1/amoro/catalogs", h.amoroCatalogs)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/amoro/catalogs", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusNotImplemented, response.Body.String())
	}
}

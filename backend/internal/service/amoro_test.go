package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"lakehouse-platform/backend/internal/config"
)

func TestAmoroServiceReadsAMSAndIcebergRESTEndpoints(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if username, password, ok := r.BasicAuth(); !ok || username != "admin" || password != "secret" {
			t.Fatalf("BasicAuth = %q/%q/%v, want admin/secret/true", username, password, ok)
		}
		requests = append(requests, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/ams/v1/catalogs":
			_, _ = w.Write([]byte(`{"code":0,"result":[{"name":"catalog","tableFormatList":["ICEBERG"]}]}`))
		case "/api/ams/v1/catalogs/catalog":
			_, _ = w.Write([]byte(`{"code":0,"result":{"name":"catalog","optimizerGroup":"default","tableFormatList":["ICEBERG"],"properties":{"warehouse":"s3://warehouse"}}}`))
		case "/api/ams/v1/optimize/resourceGroups":
			_, _ = w.Write([]byte(`{"code":0,"result":[{"resourceGroup":{"name":"default","container":"local","properties":{"memory":"1024"}}}]}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces":
			_, _ = w.Write([]byte(`{"namespaces":[["analytics"],["ods"]]}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces/analytics/tables":
			_, _ = w.Write([]byte(`{"identifiers":[{"namespace":["analytics"],"name":"orders"},"events"]}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces/ods/tables":
			_, _ = w.Write([]byte(`{"identifiers":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := NewAmoroService(config.Config{
		AmoroRestURI:   server.URL + "/api/iceberg/rest",
		AmoroWarehouse: "catalog",
		AmoroUsername:  "admin",
		AmoroPassword:  "secret",
	})

	catalogs, err := svc.Catalogs(t.Context())
	if err != nil {
		t.Fatalf("Catalogs() error = %v", err)
	}
	if len(catalogs) != 1 || catalogs[0].Name != "catalog" || catalogs[0].Format != "ICEBERG" {
		t.Fatalf("Catalogs() = %#v", catalogs)
	}

	catalog, err := svc.Catalog(t.Context())
	if err != nil {
		t.Fatalf("Catalog() error = %v", err)
	}
	if catalog.Name != "catalog" || catalog.OptimizerGroup != "default" {
		t.Fatalf("Catalog() = %#v", catalog)
	}

	databases, err := svc.Databases(t.Context(), "catalog")
	if err != nil {
		t.Fatalf("Databases() error = %v", err)
	}
	if got, want := databases, []string{"analytics", "ods"}; !equalStrings(got, want) {
		t.Fatalf("Databases() = %#v, want %#v", got, want)
	}

	tables, err := svc.Tables(t.Context(), "catalog", "analytics")
	if err != nil {
		t.Fatalf("Tables() error = %v", err)
	}
	if len(tables) != 2 || tables[0].Table != "events" || tables[1].Table != "orders" {
		t.Fatalf("Tables() = %#v", tables)
	}

	groups, err := svc.OptimizerGroups(t.Context())
	if err != nil {
		t.Fatalf("OptimizerGroups() error = %v", err)
	}
	if len(groups) != 1 || groups[0].Name != "default" || groups[0].ID != "amoro-group-default" {
		t.Fatalf("OptimizerGroups() = %#v", groups)
	}

	wantRequests := []string{
		"/api/ams/v1/catalogs",
		"/api/ams/v1/catalogs/catalog",
		"/api/iceberg/rest/v1/catalogs/catalog/namespaces",
		"/api/iceberg/rest/v1/catalogs/catalog/namespaces/analytics/tables",
		"/api/ams/v1/optimize/resourceGroups",
	}
	for _, want := range wantRequests {
		if !containsRequest(requests, want) {
			t.Fatalf("requests = %#v, missing %q", requests, want)
		}
	}
}

func TestAmoroServiceOptimizerContainersParsesAMSResultShapes(t *testing.T) {
	cases := []struct {
		name   string
		result string
		want   []string
	}{
		{name: "array", result: `["local","kubernetes"]`, want: []string{"kubernetes", "local"}},
		{name: "containers object", result: `{"containers":["local","kubernetes"]}`, want: []string{"kubernetes", "local"}},
		{name: "items object", result: `{"items":[{"name":"local"},{"container":"kubernetes"}]}`, want: []string{"kubernetes", "local"}},
		{name: "data object", result: `{"data":["local","kubernetes"]}`, want: []string{"kubernetes", "local"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/ams/v1/optimize/containers/get" {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"message":"success","code":200,"result":` + tc.result + `}`))
			}))
			defer server.Close()

			svc := NewAmoroService(config.Config{AmoroRestURI: server.URL})
			got, err := svc.OptimizerContainers(t.Context())
			if err != nil {
				t.Fatalf("OptimizerContainers() error = %v", err)
			}
			if !equalStrings(got, tc.want) {
				t.Fatalf("OptimizerContainers() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestAmoroServiceRequiresConfiguredCatalog(t *testing.T) {
	svc := NewAmoroService(config.Config{AmoroRestURI: "http://127.0.0.1:1"})
	if _, err := svc.Catalog(t.Context()); err == nil {
		t.Fatal("Catalog() error = nil, want missing AMORO_WAREHOUSE error")
	}
}

func equalStrings(left, right []string) bool {
	leftBytes, _ := json.Marshal(left)
	rightBytes, _ := json.Marshal(right)
	return string(leftBytes) == string(rightBytes)
}

func containsRequest(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

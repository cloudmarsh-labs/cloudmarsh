package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
)

func TestParseIcebergCatalogResponses(t *testing.T) {
	namespaces := parseIcebergNamespaces(map[string]any{
		"namespaces": []any{
			[]any{"business_data_agg"},
			[]any{"ods", "traffic"},
			"ads.report",
		},
	})
	if len(namespaces) != 3 {
		t.Fatalf("parseIcebergNamespaces() returned %d rows, want 3: %#v", len(namespaces), namespaces)
	}
	if strings.Join(namespaces[1], ".") != "ods.traffic" {
		t.Fatalf("unexpected nested namespace: %#v", namespaces[1])
	}

	tables := parseIcebergTables(map[string]any{
		"identifiers": []any{
			map[string]any{"namespace": []any{"business_data_agg"}, "name": "dwd_traffic"},
			map[string]any{"namespace": "ads.report", "name": "ads_traffic"},
			"manual_table",
		},
	}, []string{"fallback_db"})
	if len(tables) != 3 {
		t.Fatalf("parseIcebergTables() returned %d rows, want 3: %#v", len(tables), tables)
	}
	if tables[0].Database != "business_data_agg" || tables[0].Table != "dwd_traffic" {
		t.Fatalf("unexpected first table: %#v", tables[0])
	}
	if tables[1].Database != "ads.report" || tables[1].Table != "ads_traffic" {
		t.Fatalf("unexpected second table: %#v", tables[1])
	}
	if tables[2].Database != "fallback_db" || tables[2].Table != "manual_table" {
		t.Fatalf("unexpected fallback table: %#v", tables[2])
	}
}

func TestPageTokenIgnoresNilToken(t *testing.T) {
	token := pageToken(map[string]any{
		"next-page-token": nil,
	})
	if token != "" {
		t.Fatalf("pageToken() = %q, want empty", token)
	}
}

func TestListLakehouseCatalogTablesUsesIcebergREST(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/config" {
			writeJSON(t, w, map[string]any{
				"overrides": map[string]any{"prefix": "catalog-amoro"},
			})
			return
		}
		if r.URL.Path == "/v1/catalog-amoro/namespaces" {
			if r.URL.Query().Get("parent") != "" {
				writeJSON(t, w, map[string]any{"namespaces": []any{}})
				return
			}
			writeJSON(t, w, map[string]any{
				"namespaces": []any{
					[]any{"business_data_agg"},
					[]any{"ads"},
				},
			})
			return
		}
		switch r.URL.Path {
		case "/v1/catalog-amoro/namespaces/business_data_agg/tables":
			writeJSON(t, w, map[string]any{
				"identifiers": []any{
					map[string]any{"namespace": []any{"business_data_agg"}, "name": "dwd_traffic_data_business_kw1_mf"},
				},
			})
		case "/v1/catalog-amoro/namespaces/ads/tables":
			writeJSON(t, w, map[string]any{
				"identifiers": []any{
					map[string]any{"namespace": []any{"ads"}, "name": "ads_traffic_data_ninght_high_mf"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := &SourceService{
		cfg: config.Config{
			AmoroRestURI:   server.URL,
			AmoroWarehouse: "catalog-amoro",
			AmoroUsername:  "admin",
			AmoroPassword:  "secret",
		},
	}

	tables, err := svc.ListLakehouseCatalogTables(AuthContext{})
	if err != nil {
		t.Fatalf("ListLakehouseCatalogTables() error = %v", err)
	}
	if len(tables) != 2 {
		t.Fatalf("ListLakehouseCatalogTables() returned %d rows, want 2: %#v", len(tables), tables)
	}
	if tables[0].Catalog != "lakehouse" || tables[0].Database != "ads" || tables[0].Table != "ads_traffic_data_ninght_high_mf" {
		t.Fatalf("unexpected first table: %#v", tables[0])
	}
	if tables[1].Catalog != "lakehouse" || tables[1].Database != "business_data_agg" || tables[1].Table != "dwd_traffic_data_business_kw1_mf" {
		t.Fatalf("unexpected second table: %#v", tables[1])
	}
}

func TestListLakehouseCatalogTablesUsesConfiguredCatalogPrefix(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/config":
			writeJSON(t, w, map[string]any{"overrides": map[string]any{"prefix": "catalogs/catalog"}})
		case "/v1/catalogs/catalog/namespaces":
			if r.URL.Query().Get("parent") != "" {
				writeJSON(t, w, map[string]any{"namespaces": []any{}})
				return
			}
			writeJSON(t, w, map[string]any{"namespaces": []any{[]any{"ods"}}})
		case "/v1/catalogs/catalog/namespaces/ods/tables":
			writeJSON(t, w, map[string]any{"identifiers": []any{map[string]any{"name": "orders"}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := &SourceService{cfg: config.Config{AmoroRestURI: server.URL, AmoroWarehouse: "catalog"}}
	tables, err := svc.ListLakehouseCatalogTables(AuthContext{})
	if err != nil {
		t.Fatalf("ListLakehouseCatalogTables() error = %v", err)
	}
	if len(tables) != 1 || tables[0].Database != "ods" || tables[0].Table != "orders" {
		t.Fatalf("tables = %#v", tables)
	}
}

func TestListLakehouseCatalogTablesFallsBackToNoPrefix(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/config" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/v1/catalog-amoro/namespaces" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/v1/namespaces" {
			writeJSON(t, w, map[string]any{
				"namespaces": []any{[]any{"ods"}},
			})
			return
		}
		if r.URL.Path == "/v1/namespaces/ods/tables" {
			writeJSON(t, w, map[string]any{
				"identifiers": []any{
					map[string]any{"namespace": []any{"ods"}, "name": "ods_users"},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	svc := &SourceService{
		cfg: config.Config{
			AmoroRestURI:   server.URL,
			AmoroWarehouse: "catalog-amoro",
		},
	}

	tables, err := svc.ListLakehouseCatalogTables(AuthContext{})
	if err != nil {
		t.Fatalf("ListLakehouseCatalogTables() error = %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("ListLakehouseCatalogTables() returned %d rows, want 1: %#v", len(tables), tables)
	}
	if tables[0].Catalog != "lakehouse" || tables[0].Database != "ods" || tables[0].Table != "ods_users" {
		t.Fatalf("unexpected table: %#v", tables[0])
	}
}

func TestListLakehouseCatalogTablesFallsBackToCatalogsPrefix(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/config", "/v1/catalog/namespaces":
			http.NotFound(w, r)
		case "/v1/catalogs/catalog/namespaces":
			writeJSON(t, w, map[string]any{"namespaces": []any{[]any{"ods"}}})
		case "/v1/catalogs/catalog/namespaces/ods/tables":
			writeJSON(t, w, map[string]any{"identifiers": []any{map[string]any{"name": "orders"}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := &SourceService{cfg: config.Config{AmoroRestURI: server.URL, AmoroWarehouse: "catalog"}}
	tables, err := svc.ListLakehouseCatalogTables(AuthContext{})
	if err != nil {
		t.Fatalf("ListLakehouseCatalogTables() error = %v", err)
	}
	if len(tables) != 1 || tables[0].Database != "ods" || tables[0].Table != "orders" {
		t.Fatalf("tables = %#v", tables)
	}
}

func TestGetLakehouseCatalogGroupsTablesByDatabase(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/config":
			writeJSON(t, w, map[string]any{"overrides": map[string]any{"prefix": "catalog-amoro"}})
		case "/v1/catalog-amoro/namespaces":
			if r.URL.Query().Get("parent") != "" {
				writeJSON(t, w, map[string]any{"namespaces": []any{}})
				return
			}
			writeJSON(t, w, map[string]any{"namespaces": []any{[]any{"ods"}, []any{"ads"}}})
		case "/v1/catalog-amoro/namespaces/ods/tables":
			writeJSON(t, w, map[string]any{"identifiers": []any{"orders", "customers", "orders"}})
		case "/v1/catalog-amoro/namespaces/ads/tables":
			writeJSON(t, w, map[string]any{"identifiers": []any{map[string]any{"name": "daily"}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := &SourceService{cfg: config.Config{AmoroRestURI: server.URL, AmoroWarehouse: "catalog-amoro"}}
	catalog, err := svc.GetLakehouseCatalog(AuthContext{})
	if err != nil {
		t.Fatalf("GetLakehouseCatalog() error = %v", err)
	}
	if catalog.Catalog != "lakehouse" || len(catalog.Databases) != 2 {
		t.Fatalf("catalog = %#v", catalog)
	}
	if catalog.Databases[0].Name != "ads" || strings.Join(catalog.Databases[0].Tables, ",") != "daily" {
		t.Fatalf("first database = %#v", catalog.Databases[0])
	}
	if catalog.Databases[1].Name != "ods" || strings.Join(catalog.Databases[1].Tables, ",") != "customers,orders" {
		t.Fatalf("second database = %#v", catalog.Databases[1])
	}
}

func TestGetLakehouseTableStructureReturnsInheritedKeysAndPartitions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/config":
			writeJSON(t, w, map[string]any{
				"overrides": map[string]any{"prefix": "catalog-amoro"},
			})
		case "/v1/catalog-amoro/namespaces/analytics/tables/orders":
			writeJSON(t, w, map[string]any{"metadata": map[string]any{
				"current-schema-id": 1,
				"default-spec-id":   1,
				"schemas": []any{map[string]any{
					"schema-id":            1,
					"identifier-field-ids": []any{1},
					"fields": []any{
						map[string]any{"id": 1, "name": "id", "type": "long", "required": true},
						map[string]any{"id": 2, "name": "created_at", "type": "timestamp", "required": true},
						map[string]any{"id": 3, "name": "note", "type": "string", "required": false},
					},
				}},
				"partition-specs": []any{map[string]any{
					"spec-id": 1,
					"fields": []any{
						map[string]any{"name": "created_day", "source-id": 2, "transform": "day"},
					},
				}},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := &SourceService{cfg: config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog-amoro",
	}}
	detail, err := svc.GetLakehouseTableStructure(AuthContext{}, "lakehouse", "analytics", "orders")
	if err != nil {
		t.Fatalf("GetLakehouseTableStructure() error = %v", err)
	}
	if strings.Join(detail.IdentifierKeys, ",") != "id" {
		t.Fatalf("identifier keys = %#v", detail.IdentifierKeys)
	}
	if strings.Join(detail.PartitionFields, ",") != "created_day (day)" {
		t.Fatalf("partition fields = %#v", detail.PartitionFields)
	}
	if len(detail.Fields) != 3 || !detail.Fields[0].IsPrimaryKey || !detail.Fields[1].IsPartitionKey || detail.Fields[1].PartitionSpec != "day" {
		t.Fatalf("fields = %#v", detail.Fields)
	}
}

func writeJSON(t *testing.T, w http.ResponseWriter, body any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Fatalf("write response: %v", err)
	}
}

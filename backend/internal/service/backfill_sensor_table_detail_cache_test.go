package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/config"
)

func TestBackfillSensorGetTableDetailCachesByTableID(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/config":
			writeBackfillTableJSON(t, w, map[string]any{
				"overrides": map[string]any{"prefix": "catalog-amoro"},
			})
		case "/v1/catalog-amoro/namespaces/mysql_sync_sample/tables/collector":
			writeBackfillTableJSON(t, w, map[string]any{
				"metadata": map[string]any{
					"current-schema-id": 1,
					"default-spec-id":   1,
					"schemas": []any{
						map[string]any{
							"schema-id": 1,
							"fields": []any{
								map[string]any{"id": 1, "name": "timestmp", "type": "timestamp", "required": false},
							},
						},
					},
					"partition-specs": []any{
						map[string]any{
							"spec-id": 1,
							"fields": []any{
								map[string]any{"source-id": 1, "name": "dt", "transform": "day"},
							},
						},
					},
					"properties": map[string]any{
						"write.format.default": "parquet",
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := NewBackfillSensorService(nil, config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog-amoro",
	})
	tableID := encodeBackfillTableID("lakehouse", "mysql_sync_sample", "collector")

	first, err := svc.GetTableDetail(AuthContext{}, tableID)
	if err != nil {
		t.Fatalf("first GetTableDetail() error = %v", err)
	}
	first.TimeFields[0].Name = "mutated"

	second, err := svc.GetTableDetail(AuthContext{}, tableID)
	if err != nil {
		t.Fatalf("second GetTableDetail() error = %v", err)
	}

	if second.TimeFields[0].Name != "timestmp" {
		t.Fatalf("cached detail was mutated = %#v", second.TimeFields[0])
	}
	if requestCount != 2 {
		t.Fatalf("requestCount = %d, want 2 (config + first detail fetch only)", requestCount)
	}
}

func TestBackfillSensorGetTableDetailRefreshesExpiredCache(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/config":
			writeBackfillTableJSON(t, w, map[string]any{
				"overrides": map[string]any{"prefix": "catalog-amoro"},
			})
		case "/v1/catalog-amoro/namespaces/mysql_sync_sample/tables/collector":
			writeBackfillTableJSON(t, w, map[string]any{
				"metadata": map[string]any{
					"current-schema-id": 1,
					"default-spec-id":   1,
					"schemas": []any{
						map[string]any{
							"schema-id": 1,
							"fields": []any{
								map[string]any{"id": 1, "name": "timestmp", "type": "timestamp", "required": false},
							},
						},
					},
					"partition-specs": []any{},
					"properties": map[string]any{
						"write.format.default": "parquet",
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	tableID := encodeBackfillTableID("lakehouse", "mysql_sync_sample", "collector")
	svc := NewBackfillSensorService(nil, config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog-amoro",
	})
	svc.tableDetailCache = map[string]backfillSensorTableDetailCache{
		tableID: {
			LoadedAt: time.Now().Add(-backfillSensorTableCacheTTL - time.Second),
			Detail: BackfillSensorTableDetail{
				ID:         tableID,
				Catalog:    "lakehouse",
				Database:   "mysql_sync_sample",
				Table:      "collector",
				TimeFields: []BackfillSensorTableFieldOption{{Name: "stale"}},
			},
		},
	}

	detail, err := svc.GetTableDetail(AuthContext{}, tableID)
	if err != nil {
		t.Fatalf("GetTableDetail() error = %v", err)
	}
	if detail.TimeFields[0].Name != "timestmp" {
		t.Fatalf("detail.TimeFields[0].Name = %q, want timestmp", detail.TimeFields[0].Name)
	}
	if requestCount != 2 {
		t.Fatalf("requestCount = %d, want 2 (config + refreshed detail fetch)", requestCount)
	}
}

package service

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestEncodeDecodeBackfillTableIDRoundTrip(t *testing.T) {
	id := encodeBackfillTableID(" lakehouse ", " analytics ", " orders ")

	catalog, database, table, err := decodeBackfillTableID(id)
	if err != nil {
		t.Fatalf("decodeBackfillTableID() error = %v", err)
	}
	if catalog != "lakehouse" || database != "analytics" || table != "orders" {
		t.Fatalf("decoded table = (%q, %q, %q), want (lakehouse, analytics, orders)", catalog, database, table)
	}
}

func TestDecodeBackfillTableIDRejectsInvalidPayload(t *testing.T) {
	testCases := []string{
		"not-base64",
		base64.RawURLEncoding.EncodeToString([]byte("lakehouse\x00analytics")),
	}

	for _, input := range testCases {
		if _, _, _, err := decodeBackfillTableID(input); err == nil || err.Error() != "无效的湖仓表标识" {
			t.Fatalf("decodeBackfillTableID(%q) error = %v, want 无效的湖仓表标识", input, err)
		}
	}
}

func TestBackfillPartitionLabelsSkipsBlankNames(t *testing.T) {
	got := backfillPartitionLabels([]lakehousePartitionField{
		{Name: "dt", Transform: "day"},
		{Name: "  "},
		{Name: "region"},
	})

	if !slices.Equal(got, []string{"dt", "region"}) {
		t.Fatalf("backfillPartitionLabels() = %#v, want [dt region]", got)
	}
}

func TestSupportedBackfillGranularities(t *testing.T) {
	testCases := []struct {
		name     string
		dataType string
		want     []domain.BackfillSensorGranularity
	}{
		{
			name:     "timestamp supports month day hour",
			dataType: "timestamp(3)",
			want: []domain.BackfillSensorGranularity{
				domain.BackfillSensorGranularityMonth,
				domain.BackfillSensorGranularityDay,
				domain.BackfillSensorGranularityHour,
			},
		},
		{
			name:     "datetime supports month day hour",
			dataType: "DATETIME",
			want: []domain.BackfillSensorGranularity{
				domain.BackfillSensorGranularityMonth,
				domain.BackfillSensorGranularityDay,
				domain.BackfillSensorGranularityHour,
			},
		},
		{
			name:     "date supports month day",
			dataType: "nullable DATE",
			want: []domain.BackfillSensorGranularity{
				domain.BackfillSensorGranularityMonth,
				domain.BackfillSensorGranularityDay,
			},
		},
		{
			name:     "non-time type is ignored",
			dataType: "STRING",
			want:     nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := supportedBackfillGranularities(tc.dataType)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("supportedBackfillGranularities(%q) = %#v, want %#v", tc.dataType, got, tc.want)
			}
		})
	}
}

func TestPartitionStrategyGranularities(t *testing.T) {
	testCases := []struct {
		name           string
		dataType       string
		transform      string
		isPartitionKey bool
		want           []domain.BackfillSensorGranularity
	}{
		{
			name:           "month transform stays month",
			dataType:       "timestamp",
			transform:      "month",
			isPartitionKey: true,
			want:           []domain.BackfillSensorGranularity{domain.BackfillSensorGranularityMonth},
		},
		{
			name:           "day transform supports month and day",
			dataType:       "timestamp",
			transform:      "day",
			isPartitionKey: true,
			want: []domain.BackfillSensorGranularity{
				domain.BackfillSensorGranularityMonth,
				domain.BackfillSensorGranularityDay,
			},
		},
		{
			name:           "hour transform supports all time buckets",
			dataType:       "timestamp",
			transform:      "hour",
			isPartitionKey: true,
			want: []domain.BackfillSensorGranularity{
				domain.BackfillSensorGranularityMonth,
				domain.BackfillSensorGranularityDay,
				domain.BackfillSensorGranularityHour,
			},
		},
		{
			name:           "identity falls back to source type support",
			dataType:       "date",
			transform:      "identity",
			isPartitionKey: true,
			want: []domain.BackfillSensorGranularity{
				domain.BackfillSensorGranularityMonth,
				domain.BackfillSensorGranularityDay,
			},
		},
		{
			name:           "non partition field cannot use partition strategy",
			dataType:       "timestamp",
			transform:      "hour",
			isPartitionKey: false,
			want:           nil,
		},
		{
			name:           "unknown transform is not supported",
			dataType:       "timestamp",
			transform:      "bucket[16]",
			isPartitionKey: true,
			want:           nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := partitionStrategyGranularities(tc.dataType, tc.transform, tc.isPartitionKey)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("partitionStrategyGranularities(%q, %q, %t) = %#v, want %#v", tc.dataType, tc.transform, tc.isPartitionKey, got, tc.want)
			}
		})
	}
}

func TestDataFileStrategyGranularities(t *testing.T) {
	structure := LakehouseTableStructure{DefaultDataFileFormat: "parquet"}
	got := dataFileStrategyGranularities(structure, "timestamp")
	want := []domain.BackfillSensorGranularity{
		domain.BackfillSensorGranularityMonth,
		domain.BackfillSensorGranularityDay,
		domain.BackfillSensorGranularityHour,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("dataFileStrategyGranularities() = %#v, want %#v", got, want)
	}

	unsupported := dataFileStrategyGranularities(LakehouseTableStructure{DefaultDataFileFormat: "orc"}, "timestamp")
	if unsupported != nil {
		t.Fatalf("dataFileStrategyGranularities() with ORC = %#v, want nil", unsupported)
	}
}

func TestBackfillTableDataFileStrategyReason(t *testing.T) {
	if got := backfillTableDataFileStrategyReason(LakehouseTableStructure{DefaultDataFileFormat: "parquet"}); got != "" {
		t.Fatalf("backfillTableDataFileStrategyReason(parquet) = %q, want empty", got)
	}
	got := backfillTableDataFileStrategyReason(LakehouseTableStructure{DefaultDataFileFormat: "orc"})
	want := "当前表默认数据文件格式为 ORC，暂不支持按增量 data file 精确读取业务时间字段"
	if got != want {
		t.Fatalf("backfillTableDataFileStrategyReason(orc) = %q, want %q", got, want)
	}
}

func TestBackfillTimeFieldOptions(t *testing.T) {
	options := backfillTimeFieldOptions(LakehouseTableStructure{
		DefaultDataFileFormat: "parquet",
		Columns: []domain.SourceColumn{
			{Name: "biz_time", DataType: "timestamp"},
			{Name: "biz_date", DataType: "date"},
			{Name: "payload", DataType: "string"},
			{Name: "updated_at", DataType: "datetime"},
		},
		PartitionFields: []lakehousePartitionField{
			{Name: "biz_time", Transform: "hour"},
			{Name: "biz_date", Transform: "date"},
		},
	})

	if len(options) != 3 {
		t.Fatalf("len(backfillTimeFieldOptions()) = %d, want 3", len(options))
	}
	if options[0].Name != "biz_date" || !options[0].IsPartitionKey {
		t.Fatalf("options[0] = %#v, want partition field sorted first", options[0])
	}
	if options[1].Name != "biz_time" || !options[1].IsPartitionKey {
		t.Fatalf("options[1] = %#v, want partition field sorted second", options[1])
	}

	byName := make(map[string]BackfillSensorTableFieldOption, len(options))
	for _, option := range options {
		byName[option.Name] = option
	}

	bizTime := byName["biz_time"]
	if !bizTime.IsPartitionKey || bizTime.PartitionTransform != "hour" {
		t.Fatalf("biz_time option = %#v, want partition key with hour transform", bizTime)
	}
	if !slices.Equal(bizTime.SupportedGranularities, []domain.BackfillSensorGranularity{
		domain.BackfillSensorGranularityMonth,
		domain.BackfillSensorGranularityDay,
		domain.BackfillSensorGranularityHour,
	}) {
		t.Fatalf("biz_time supported granularities = %#v", bizTime.SupportedGranularities)
	}
	if !slices.Equal(bizTime.PartitionStrategyGranularities, []domain.BackfillSensorGranularity{
		domain.BackfillSensorGranularityMonth,
		domain.BackfillSensorGranularityDay,
		domain.BackfillSensorGranularityHour,
	}) {
		t.Fatalf("biz_time partition granularities = %#v", bizTime.PartitionStrategyGranularities)
	}
	if !slices.Equal(bizTime.DataFileStrategyGranularities, []domain.BackfillSensorGranularity{
		domain.BackfillSensorGranularityMonth,
		domain.BackfillSensorGranularityDay,
		domain.BackfillSensorGranularityHour,
	}) {
		t.Fatalf("biz_time data file granularities = %#v", bizTime.DataFileStrategyGranularities)
	}

	bizDate := byName["biz_date"]
	if !bizDate.IsPartitionKey || bizDate.PartitionTransform != "date" {
		t.Fatalf("biz_date option = %#v, want partition key with date transform", bizDate)
	}
	if !slices.Equal(bizDate.SupportedGranularities, []domain.BackfillSensorGranularity{
		domain.BackfillSensorGranularityMonth,
		domain.BackfillSensorGranularityDay,
	}) {
		t.Fatalf("biz_date supported granularities = %#v", bizDate.SupportedGranularities)
	}
	if !slices.Equal(bizDate.PartitionStrategyGranularities, []domain.BackfillSensorGranularity{
		domain.BackfillSensorGranularityMonth,
		domain.BackfillSensorGranularityDay,
	}) {
		t.Fatalf("biz_date partition granularities = %#v", bizDate.PartitionStrategyGranularities)
	}
	if !slices.Equal(bizDate.DataFileStrategyGranularities, []domain.BackfillSensorGranularity{
		domain.BackfillSensorGranularityMonth,
		domain.BackfillSensorGranularityDay,
	}) {
		t.Fatalf("biz_date data file granularities = %#v", bizDate.DataFileStrategyGranularities)
	}

	updatedAt := byName["updated_at"]
	if updatedAt.IsPartitionKey {
		t.Fatalf("updated_at option = %#v, want non-partition field", updatedAt)
	}
	if updatedAt.PartitionTransform != "" {
		t.Fatalf("updated_at PartitionTransform = %q, want empty", updatedAt.PartitionTransform)
	}
	if !slices.Equal(updatedAt.SupportedGranularities, []domain.BackfillSensorGranularity{
		domain.BackfillSensorGranularityMonth,
		domain.BackfillSensorGranularityDay,
		domain.BackfillSensorGranularityHour,
	}) {
		t.Fatalf("updated_at supported granularities = %#v", updatedAt.SupportedGranularities)
	}
	if updatedAt.PartitionStrategyGranularities != nil {
		t.Fatalf("updated_at partition granularities = %#v, want nil", updatedAt.PartitionStrategyGranularities)
	}
	if !slices.Equal(updatedAt.DataFileStrategyGranularities, []domain.BackfillSensorGranularity{
		domain.BackfillSensorGranularityMonth,
		domain.BackfillSensorGranularityDay,
		domain.BackfillSensorGranularityHour,
	}) {
		t.Fatalf("updated_at data file granularities = %#v", updatedAt.DataFileStrategyGranularities)
	}

	if _, exists := byName["payload"]; exists {
		t.Fatalf("payload should not be included in backfill time field options")
	}
}

func TestBackfillSensorListTablesUsesLakehouseCatalog(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/config" {
			writeBackfillTableJSON(t, w, map[string]any{
				"overrides": map[string]any{"prefix": "catalog-amoro"},
			})
			return
		}
		if r.URL.Path == "/v1/catalog-amoro/namespaces" {
			if r.URL.Query().Get("parent") != "" {
				writeBackfillTableJSON(t, w, map[string]any{"namespaces": []any{}})
				return
			}
			writeBackfillTableJSON(t, w, map[string]any{
				"namespaces": []any{
					[]any{"ods"},
					[]any{"analytics"},
				},
			})
			return
		}
		switch r.URL.Path {
		case "/v1/catalog-amoro/namespaces/analytics/tables":
			writeBackfillTableJSON(t, w, map[string]any{
				"identifiers": []any{
					map[string]any{"namespace": []any{"analytics"}, "name": "orders"},
					map[string]any{"namespace": []any{"analytics"}, "name": "orders"},
				},
			})
		case "/v1/catalog-amoro/namespaces/ods/tables":
			writeBackfillTableJSON(t, w, map[string]any{
				"identifiers": []any{
					map[string]any{"namespace": []any{"ods"}, "name": "collector"},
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

	page, err := svc.ListTables(AuthContext{}, 1, 20, BackfillSensorTableFilter{})
	if err != nil {
		t.Fatalf("ListTables() error = %v", err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("len(ListTables().Items) = %d, want 2", len(page.Items))
	}
	if page.Total != 2 {
		t.Fatalf("ListTables().Total = %d, want 2", page.Total)
	}
	if page.Items[0].Catalog != "lakehouse" || page.Items[0].Database != "analytics" || page.Items[0].Table != "orders" {
		t.Fatalf("unexpected first table: %#v", page.Items[0])
	}
	if page.Items[1].Catalog != "lakehouse" || page.Items[1].Database != "ods" || page.Items[1].Table != "collector" {
		t.Fatalf("unexpected second table: %#v", page.Items[1])
	}
	if page.Items[0].ID != encodeBackfillTableID("lakehouse", "analytics", "orders") {
		t.Fatalf("tables[0].ID = %q, want encoded analytics.orders table ID", page.Items[0].ID)
	}
	if page.Items[1].ID != encodeBackfillTableID("lakehouse", "ods", "collector") {
		t.Fatalf("tables[1].ID = %q, want encoded ods.collector table ID", page.Items[1].ID)
	}
}

func TestBackfillSensorListTablesFallsBackToNoPrefix(t *testing.T) {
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
			writeBackfillTableJSON(t, w, map[string]any{
				"namespaces": []any{[]any{"ods"}},
			})
			return
		}
		if r.URL.Path == "/v1/namespaces/ods/tables" {
			writeBackfillTableJSON(t, w, map[string]any{
				"identifiers": []any{
					map[string]any{"namespace": []any{"ods"}, "name": "users"},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	svc := NewBackfillSensorService(nil, config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog-amoro",
	})

	page, err := svc.ListTables(AuthContext{}, 1, 20, BackfillSensorTableFilter{})
	if err != nil {
		t.Fatalf("ListTables() error = %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("len(ListTables().Items) = %d, want 1", len(page.Items))
	}
	if page.Total != 1 {
		t.Fatalf("ListTables().Total = %d, want 1", page.Total)
	}
	if page.Items[0].ID != encodeBackfillTableID("lakehouse", "ods", "users") {
		t.Fatalf("tables[0].ID = %q, want encoded ods.users table ID", page.Items[0].ID)
	}
	if page.Items[0].Catalog != "lakehouse" || page.Items[0].Database != "ods" || page.Items[0].Table != "users" {
		t.Fatalf("unexpected table: %#v", page.Items[0])
	}
}

func TestBackfillSensorListTablesAppliesFilterAndPagination(t *testing.T) {
	svc := NewBackfillSensorService(nil, config.Config{})
	svc.tableListCache = backfillSensorTableCatalogCache{
		LoadedAt: time.Now(),
		Items: []BackfillSensorTableSummary{
			{ID: "t1", Catalog: "lakehouse", Database: "analytics", Table: "orders"},
			{ID: "t2", Catalog: "lakehouse", Database: "ods", Table: "users"},
			{ID: "t3", Catalog: "warehouse", Database: "mart", Table: "daily_metrics"},
		},
	}

	filtered, err := svc.ListTables(AuthContext{}, 1, 20, BackfillSensorTableFilter{Query: "lakehouse"})
	if err != nil {
		t.Fatalf("ListTables() with filter error = %v", err)
	}
	if filtered.Total != 2 {
		t.Fatalf("filtered.Total = %d, want 2", filtered.Total)
	}
	if len(filtered.Items) != 2 {
		t.Fatalf("len(filtered.Items) = %d, want 2", len(filtered.Items))
	}

	paged, err := svc.ListTables(AuthContext{}, 2, 1, BackfillSensorTableFilter{})
	if err != nil {
		t.Fatalf("ListTables() with pagination error = %v", err)
	}
	if paged.Total != 3 {
		t.Fatalf("paged.Total = %d, want 3", paged.Total)
	}
	if len(paged.Items) != 1 {
		t.Fatalf("len(paged.Items) = %d, want 1", len(paged.Items))
	}
	if paged.Items[0].ID != "t2" {
		t.Fatalf("paged.Items[0].ID = %q, want t2", paged.Items[0].ID)
	}
}

func TestBackfillSensorListTablesCachesEmptyCatalogResults(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/config" {
			writeBackfillTableJSON(t, w, map[string]any{
				"overrides": map[string]any{"prefix": "catalog-amoro"},
			})
			return
		}
		if r.URL.Path == "/v1/catalog-amoro/namespaces" || r.URL.Path == "/v1/namespaces" {
			writeBackfillTableJSON(t, w, map[string]any{"namespaces": []any{}})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	svc := NewBackfillSensorService(nil, config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog-amoro",
	})

	first, err := svc.ListTables(AuthContext{}, 1, 20, BackfillSensorTableFilter{})
	if err != nil {
		t.Fatalf("first ListTables() error = %v", err)
	}
	if first.Total != 0 || len(first.Items) != 0 {
		t.Fatalf("first ListTables() = %#v, want empty page", first)
	}
	firstRequestCount := requestCount

	second, err := svc.ListTables(AuthContext{}, 1, 20, BackfillSensorTableFilter{})
	if err != nil {
		t.Fatalf("second ListTables() error = %v", err)
	}
	if second.Total != 0 || len(second.Items) != 0 {
		t.Fatalf("second ListTables() = %#v, want empty page", second)
	}
	if requestCount != firstRequestCount {
		t.Fatalf("requestCount = %d after cached read, want %d", requestCount, firstRequestCount)
	}
}

func writeBackfillTableJSON(t *testing.T, w http.ResponseWriter, body any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Fatalf("write response: %v", err)
	}
}

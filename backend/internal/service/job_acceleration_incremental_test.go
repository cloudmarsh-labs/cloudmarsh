package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestBuildAccelerationIncrementalWhereUsesOrderedTuple(t *testing.T) {
	job := domain.SyncJob{
		SyncMode: domain.SyncModeIncremental,
		Incremental: domain.IncrementalConfig{
			Enabled: true,
			Conditions: []domain.IncrementalCondition{
				{Field: "updated_at"},
				{Field: "id"},
			},
			Cursor: []string{"2026-08-12 09:30:00.000", "42"},
		},
	}
	columns := []domain.SourceColumn{
		{Name: "id", DataType: "long", IsPrimaryKey: true},
		{Name: "updated_at", DataType: "timestamp"},
	}

	got, err := buildAccelerationIncrementalWhere(job, columns)
	if err != nil {
		t.Fatalf("buildAccelerationIncrementalWhere() error = %v", err)
	}
	want := "WHERE\n  (`updated_at` > TIMESTAMP '2026-08-12 09:30:00.000')\n  OR (`updated_at` = TIMESTAMP '2026-08-12 09:30:00.000' AND `id` >= 42)"
	if got != want {
		t.Fatalf("buildAccelerationIncrementalWhere() =\n%s\nwant\n%s", got, want)
	}
}

func TestAccelerationFlinkLiteralUsesLocalTimeZoneForTimestamptz(t *testing.T) {
	got, err := accelerationFlinkLiteral(
		domain.SourceColumn{Name: "updated_at", DataType: "timestamptz"},
		"2026-08-12 09:30:00.123456",
	)
	if err != nil {
		t.Fatalf("accelerationFlinkLiteral() error = %v", err)
	}
	want := "TO_TIMESTAMP_LTZ('2026-08-12 09:30:00.123456', 'yyyy-MM-dd HH:mm:ss.SSSSSS')"
	if got != want {
		t.Fatalf("accelerationFlinkLiteral() = %q, want %q", got, want)
	}
}

func TestReconcileAccelerationRunEventIgnoresOrdinaryJob(t *testing.T) {
	service := &JobService{}
	if err := service.ReconcileAccelerationRunEvent(context.Background(), domain.SyncJob{JobType: domain.JobTypeSQLSync}); err != nil {
		t.Fatalf("ordinary job must not enter acceleration cursor reconciliation: %v", err)
	}
}

func TestBuildGeneratedAccelerationInsertSQLUsesCursorOnlyAfterBaseline(t *testing.T) {
	columns := []domain.SourceColumn{
		{Name: "id", DataType: "long", IsPrimaryKey: true},
		{Name: "updated_at", DataType: "timestamp"},
	}
	job := domain.SyncJob{
		SourceCatalog:  "lakehouse",
		SourceDatabase: "analytics",
		SourceTable:    "orders",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		Incremental: domain.IncrementalConfig{
			Enabled:    true,
			Conditions: []domain.IncrementalCondition{{Field: "updated_at"}, {Field: "id"}},
		},
	}

	baseline, err := buildGeneratedAccelerationInsertSQL(job, columns)
	if err != nil {
		t.Fatalf("baseline SQL error = %v", err)
	}
	if strings.Contains(baseline, "WHERE") {
		t.Fatalf("initial incremental baseline should read the full table:\n%s", baseline)
	}
	if !strings.Contains(baseline, managedAccelerationIncrementalMarker) {
		t.Fatalf("initial incremental baseline should carry the managed mode marker:\n%s", baseline)
	}

	job.Incremental.Cursor = []string{"2026-08-12 09:30:00.000", "42"}
	incremental, err := buildGeneratedAccelerationInsertSQL(job, columns)
	if err != nil {
		t.Fatalf("incremental SQL error = %v", err)
	}
	if !strings.Contains(incremental, "OR (`updated_at` = TIMESTAMP '2026-08-12 09:30:00.000' AND `id` >= 42)") {
		t.Fatalf("incremental SQL missing ordered cursor predicate:\n%s", incremental)
	}
}

func TestGeneratedAccelerationSQLUsesJDBCSupportedTimestampSinkType(t *testing.T) {
	columns := []domain.SourceColumn{
		{Name: "id", DataType: "long", IsPrimaryKey: true},
		{Name: "ingest_ts", DataType: "timestamptz"},
	}
	job := domain.SyncJob{
		SourceCatalog:  "lakehouse",
		SourceDatabase: "analytics",
		SourceTable:    "orders",
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeOverwrite,
	}

	insertSQL, err := buildGeneratedAccelerationInsertSQL(job, columns)
	if err != nil {
		t.Fatalf("buildGeneratedAccelerationInsertSQL() error = %v", err)
	}
	if !strings.Contains(insertSQL, "CAST(`ingest_ts` AS TIMESTAMP(6)) AS `ingest_ts`") {
		t.Fatalf("generated insert should convert timestamptz to the JDBC-supported local timestamp type:\n%s", insertSQL)
	}
	if strings.Contains(insertSQL, "TIMESTAMP_LTZ") {
		t.Fatalf("generated insert must not expose TIMESTAMP_LTZ to the ClickHouse JDBC sink:\n%s", insertSQL)
	}

	sinkSQL, err := buildAccelerationSinkBootstrapSQL(
		job,
		domain.SourceInstance{Type: domain.SourceTypeClickHouse},
		columns,
		"ck_orders_sink",
	)
	if err != nil {
		t.Fatalf("buildAccelerationSinkBootstrapSQL() error = %v", err)
	}
	if !strings.Contains(sinkSQL, "`ingest_ts` TIMESTAMP(6)") {
		t.Fatalf("generated sink should use the JDBC-supported timestamp type:\n%s", sinkSQL)
	}
	if !strings.Contains(sinkSQL, "'sink.max-retries' = '10'") {
		t.Fatalf("generated sink should default to 10 retries:\n%s", sinkSQL)
	}
	if strings.Contains(sinkSQL, "TIMESTAMP_LTZ") {
		t.Fatalf("generated sink must not contain TIMESTAMP_LTZ:\n%s", sinkSQL)
	}
}

func TestBuildAccelerationIncrementalWhereReplaysSingleFieldBoundary(t *testing.T) {
	job := domain.SyncJob{
		SyncMode: domain.SyncModeIncremental,
		Incremental: domain.IncrementalConfig{
			Enabled:    true,
			Conditions: []domain.IncrementalCondition{{Field: "dt"}},
			Cursor:     []string{"2026-08-12"},
		},
	}
	got, err := buildAccelerationIncrementalWhere(job, []domain.SourceColumn{{Name: "dt", DataType: "date", IsPrimaryKey: true}})
	if err != nil {
		t.Fatalf("buildAccelerationIncrementalWhere() error = %v", err)
	}
	if got != "WHERE\n  (`dt` >= DATE '2026-08-12')" {
		t.Fatalf("single-field cursor should replay the committed boundary, got:\n%s", got)
	}
}

func TestBuildAccelerationIncrementalWhereWithoutIdentifierDoesNotReplayBoundary(t *testing.T) {
	job := domain.SyncJob{
		SyncMode: domain.SyncModeIncremental,
		Incremental: domain.IncrementalConfig{
			Enabled:    true,
			Conditions: []domain.IncrementalCondition{{Field: "updated_at"}},
			Cursor:     []string{"2026-08-12 09:30:00.000000"},
		},
	}
	got, err := buildAccelerationIncrementalWhere(job, []domain.SourceColumn{{Name: "updated_at", DataType: "timestamp"}})
	if err != nil {
		t.Fatalf("buildAccelerationIncrementalWhere() error = %v", err)
	}
	if got != "WHERE\n  (`updated_at` > TIMESTAMP '2026-08-12 09:30:00.000000')" {
		t.Fatalf("identifier-less cursor must move strictly forward, got:\n%s", got)
	}
}

func TestAccelerationCursorValidationRejectsNullableAndComplexFields(t *testing.T) {
	if !accelerationCursorTypeSupported("timestamp") || !accelerationCursorTypeSupported("decimal(18,2)") {
		t.Fatal("comparable primitive cursor types should be supported")
	}
	for _, dataType := range []string{"list", "map", "struct", "binary", "boolean", "double", "float"} {
		if accelerationCursorTypeSupported(dataType) {
			t.Fatalf("%s should not be a supported cursor type", dataType)
		}
	}
}

func TestSameAccelerationCursorDefinitionPreservesOrder(t *testing.T) {
	left := []domain.IncrementalCondition{{Field: "updated_at"}, {Field: "id"}}
	if !sameAccelerationCursorDefinition(left, []domain.IncrementalCondition{{Field: "UPDATED_AT"}, {Field: "id"}}) {
		t.Fatal("same cursor fields should match case-insensitively")
	}
	if sameAccelerationCursorDefinition(left, []domain.IncrementalCondition{{Field: "id"}, {Field: "updated_at"}}) {
		t.Fatal("cursor field order must be significant")
	}
}

func TestIncrementalAccelerationIgnoresStaticSQLOverride(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		SourceCatalog:  "lakehouse",
		SourceDatabase: "analytics",
		SourceTable:    "orders",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLOverride:    "INSERT INTO stale_sink SELECT * FROM stale_source;",
		Incremental: domain.IncrementalConfig{
			Enabled:    true,
			Conditions: []domain.IncrementalCondition{{Field: "updated_at"}},
			Cursor:     []string{"2026-08-12 09:30:00.000"},
		},
	}
	table := domain.SourceTable{Columns: []domain.SourceColumn{
		{Name: "id", DataType: "long", IsPrimaryKey: true},
		{Name: "updated_at", DataType: "timestamp"},
	}}

	got, err := service.buildAccelerationSQL(job, domain.SourceInstance{Type: domain.SourceTypeClickHouse}, table)
	if err != nil {
		t.Fatalf("buildAccelerationSQL() error = %v", err)
	}
	if strings.Contains(got, "stale_sink") || !strings.Contains(got, "`updated_at` >= TIMESTAMP '2026-08-12 09:30:00.000'") {
		t.Fatalf("incremental acceleration should regenerate SQL from the committed cursor:\n%s", got)
	}
}

func TestNormalizeAccelerationIncrementalConfigPreservesCursorOnlyForSameOrderedFields(t *testing.T) {
	server := newAccelerationTableMetadataServer(t)
	defer server.Close()

	service := &JobService{templates: NewArtifactTemplateService(config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog-amoro",
	})}
	job := domain.SyncJob{
		SourceCatalog:  "lakehouse",
		SourceDatabase: "analytics",
		SourceTable:    "orders",
		Incremental: domain.IncrementalConfig{
			Enabled:     true,
			Conditions:  []domain.IncrementalCondition{{Field: "updated_at"}, {Field: "id"}},
			Cursor:      []string{"2026-08-12 09:30:00.000000", "42"},
			CursorRunID: "run-42",
		},
	}

	same, err := service.normalizeAccelerationIncrementalConfig(job, domain.SyncModeIncremental, domain.IncrementalConfig{
		Enabled:    true,
		Conditions: []domain.IncrementalCondition{{Field: "UPDATED_AT"}, {Field: "id"}},
	})
	if err != nil {
		t.Fatalf("normalize same cursor config error = %v", err)
	}
	if strings.Join(same.Cursor, ",") != "2026-08-12 09:30:00.000000,42" || same.CursorRunID != "run-42" {
		t.Fatalf("same cursor fields should preserve committed cursor: %#v", same)
	}

	changed, err := service.normalizeAccelerationIncrementalConfig(job, domain.SyncModeIncremental, domain.IncrementalConfig{
		Enabled:    true,
		Conditions: []domain.IncrementalCondition{{Field: "id"}, {Field: "updated_at"}},
	})
	if err != nil {
		t.Fatalf("normalize changed cursor config error = %v", err)
	}
	if len(changed.Cursor) != 0 || changed.CursorRunID != "" {
		t.Fatalf("reordered cursor fields must reset committed cursor: %#v", changed)
	}
}

func TestNormalizeAccelerationIncrementalConfigRejectsNullableField(t *testing.T) {
	server := newAccelerationTableMetadataServer(t)
	defer server.Close()

	service := &JobService{templates: NewArtifactTemplateService(config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog-amoro",
	})}
	_, err := service.normalizeAccelerationIncrementalConfig(domain.SyncJob{
		SourceCatalog:  "lakehouse",
		SourceDatabase: "analytics",
		SourceTable:    "orders",
	}, domain.SyncModeIncremental, domain.IncrementalConfig{
		Enabled:    true,
		Conditions: []domain.IncrementalCondition{{Field: "note"}},
	})
	if err == nil || !strings.Contains(err.Error(), "nullable") {
		t.Fatalf("nullable cursor field error = %v", err)
	}
}

func TestNormalizeAccelerationOverwriteAllowsTableWithoutIdentifierFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var body any
		switch r.URL.Path {
		case "/v1/config":
			body = map[string]any{"overrides": map[string]any{"prefix": "catalog-amoro"}}
		case "/v1/catalog-amoro/namespaces/analytics/tables/orders":
			body = map[string]any{"metadata": map[string]any{
				"current-schema-id": 1,
				"default-spec-id":   1,
				"schemas": []any{map[string]any{
					"schema-id": 1,
					"fields": []any{
						map[string]any{"id": 1, "name": "id", "type": "long", "required": true},
					},
				}},
				"partition-specs": []any{map[string]any{"spec-id": 1, "fields": []any{}}},
			}}
		default:
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(body); err != nil {
			t.Fatalf("write table metadata response: %v", err)
		}
	}))
	defer server.Close()

	service := &JobService{templates: NewArtifactTemplateService(config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog-amoro",
	})}
	config, err := service.normalizeAccelerationIncrementalConfig(domain.SyncJob{
		SourceCatalog:  "lakehouse",
		SourceDatabase: "analytics",
		SourceTable:    "orders",
	}, domain.SyncModeOverwrite, domain.IncrementalConfig{})
	if err != nil {
		t.Fatalf("overwrite table validation error = %v", err)
	}
	if config.Enabled || len(config.Conditions) != 0 {
		t.Fatalf("overwrite config = %#v, want disabled incremental config", config)
	}
}

func newAccelerationTableMetadataServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var body any
		switch r.URL.Path {
		case "/v1/config":
			body = map[string]any{"overrides": map[string]any{"prefix": "catalog-amoro"}}
		case "/v1/catalog-amoro/namespaces/analytics/tables/orders":
			body = map[string]any{"metadata": map[string]any{
				"current-schema-id": 1,
				"default-spec-id":   1,
				"schemas": []any{map[string]any{
					"schema-id":            1,
					"identifier-field-ids": []any{1},
					"fields": []any{
						map[string]any{"id": 1, "name": "id", "type": "long", "required": true},
						map[string]any{"id": 2, "name": "updated_at", "type": "timestamp", "required": true},
						map[string]any{"id": 3, "name": "note", "type": "string", "required": false},
					},
				}},
				"partition-specs": []any{map[string]any{"spec-id": 1, "fields": []any{}}},
			}}
		default:
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(body); err != nil {
			t.Fatalf("write table metadata response: %v", err)
		}
	}))
}

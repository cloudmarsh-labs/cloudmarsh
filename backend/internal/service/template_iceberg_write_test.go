package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestPrepareIcebergKeyedWriteTargetUpgradesV2WithCasCommit(t *testing.T) {
	var commits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/config" {
			writeJSON(t, w, map[string]any{"overrides": map[string]any{"prefix": "catalog"}})
			return
		}
		tablePath := "/v1/catalog/namespaces/ods/tables/orders"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == tablePath:
			writeJSON(t, w, map[string]any{"metadata": map[string]any{
				"format-version": 2,
				"table-uuid":     "table-orders-uuid",
				"schemas": []any{map[string]any{
					"schema-id": 0,
					"fields": []any{
						map[string]any{"id": 1, "name": "id", "required": true, "type": "long"},
						map[string]any{"id": 2, "name": "data_source", "required": true, "type": "string"},
					},
					"identifier-field-ids": []any{1, 2},
				}},
			}})
		case r.Method == http.MethodPost && r.URL.Path == tablePath:
			commits.Add(1)
			body := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(body)
			payload := string(body)
			for _, want := range []string{"assert-table-uuid", "table-orders-uuid", "assert-current-format-version", "upgrade-format-version"} {
				if !strings.Contains(payload, want) {
					t.Errorf("commit missing %q: %s", want, payload)
				}
			}
			writeJSON(t, w, map[string]any{"metadata": map[string]any{"format-version": 3}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	ctx := withIcebergKeyedWriteScope(context.Background(), &icebergKeyedWriteScope{checked: map[string]bool{}})
	job := domain.SyncJob{
		ID:             "job-iceberg-internal-upgrade",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		SourceID:       "src-mysql",
		TargetDatabase: "ods",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		UpdatedAt:      time.Unix(1770000000, 0),
	}
	table := domain.SourceTable{PrimaryKey: "id"}
	cfg := config.Config{AmoroRestURI: server.URL, AmoroWarehouse: "catalog"}
	if err := prepareIcebergKeyedWriteTarget(ctx, cfg, job, table, func(ctx context.Context, _, database, table string) (LakehouseTableStructure, error) {
		return inspectIcebergTargetForTest(ctx, cfg, domain.SyncJob{TargetDatabase: database, TargetTable: table})
	}); err != nil {
		t.Fatalf("prepareIcebergKeyedWriteTarget() error = %v", err)
	}
	if commits.Load() != 1 {
		t.Fatalf("format commits = %d, want 1", commits.Load())
	}
	if !isIcebergKeyedWriteTargetChecked(ctx, job) {
		t.Fatal("target should be marked checked for this release")
	}
}

func TestPrepareIcebergKeyedWriteTargetCreatesNewTablesWithoutNetwork(t *testing.T) {
	ctx := withIcebergKeyedWriteScope(context.Background(), &icebergKeyedWriteScope{checked: map[string]bool{}})
	job := domain.SyncJob{
		ID:             "job-new-target",
		TargetSourceID: domain.LakehouseSourceID,
		SourceID:       "src-mysql",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
	}
	if err := prepareIcebergKeyedWriteTarget(ctx, config.Config{}, job, domain.SourceTable{PrimaryKey: "id"}, func(context.Context, string, string, string) (LakehouseTableStructure, error) {
		return LakehouseTableStructure{}, icebergRESTError{statusCode: http.StatusNotFound}
	}); err != nil {
		t.Fatalf("prepareIcebergKeyedWriteTarget() error = %v", err)
	}
	if !isIcebergKeyedWriteTargetChecked(ctx, job) {
		t.Fatal("new target should be marked checked")
	}
}

func TestPrepareIcebergKeyedWriteTargetRejectsIncompatibleExistingLayout(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-old-layout",
		SourceID:       "src-mysql",
		TargetSourceID: domain.LakehouseSourceID,
		TargetDatabase: "ods",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
	}
	err := prepareIcebergKeyedWriteTarget(context.Background(), config.Config{}, job, domain.SourceTable{PrimaryKey: "id"}, func(context.Context, string, string, string) (LakehouseTableStructure, error) {
		return LakehouseTableStructure{
			Columns: []domain.SourceColumn{{Name: "id", IsPrimaryKey: true}},
		}, nil
	})
	if err == nil || !strings.Contains(err.Error(), "主键") {
		t.Fatalf("identifier mismatch error = %v", err)
	}
	err = prepareIcebergKeyedWriteTarget(context.Background(), config.Config{}, job, domain.SourceTable{PrimaryKey: "id"}, func(context.Context, string, string, string) (LakehouseTableStructure, error) {
		return LakehouseTableStructure{
			Columns:         []domain.SourceColumn{{Name: "id", IsPrimaryKey: true}, {Name: "data_source", IsPrimaryKey: true}},
			PartitionFields: []lakehousePartitionField{{Name: "dt"}},
		}, nil
	})
	if err == nil || !strings.Contains(err.Error(), "分区") {
		t.Fatalf("partition mismatch error = %v", err)
	}
}

func TestExtractIcebergCatalogFormatVersion(t *testing.T) {
	structure := icebergStructureFromMetadata(map[string]any{
		"format-version": 3,
		"schemas": []any{map[string]any{
			"schema-id": 0,
			"fields": []any{
				map[string]any{"id": 7, "name": "id", "required": true, "type": "long"},
			},
			"identifier-field-ids": []any{7},
		}},
	})
	if structure.FormatVersion != 3 || len(structure.Columns) != 1 || !structure.Columns[0].IsPrimaryKey {
		t.Fatalf("unexpected Iceberg structure: %#v", structure)
	}
}

func icebergStructureFromMetadata(metadata map[string]any) LakehouseTableStructure {
	defaultDataFileFormat := ""
	if properties, ok := metadata["properties"].(map[string]any); ok {
		defaultDataFileFormat = stringMapValue(properties, "write.format.default")
	}
	return LakehouseTableStructure{
		Columns:               icebergColumns(metadata),
		PartitionFields:       icebergPartitionFields(metadata),
		DefaultDataFileFormat: defaultDataFileFormat,
		FormatVersion:         intValue(metadata["format-version"]),
	}
}

func inspectIcebergTargetForTest(ctx context.Context, cfg icebergTargetInspectionConfig, job domain.SyncJob) (LakehouseTableStructure, error) {
	return InspectIcebergTarget(ctx, cfg, job)
}

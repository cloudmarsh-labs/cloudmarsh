package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestBuildSQLForExcelSourceEmbedsRowsWithoutTimestampLTZ(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-excel",
		SourceID:       "src-excel",
		SourceTableID:  "tbl-sheet",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "excel_sync",
		TargetTable:    "users_sheet",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeTemplate,
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeExcel,
		DatabaseName: "users",
	}
	table := domain.SourceTable{
		TableName: "sheet1",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "BIGINT"},
			{Name: "name", DataType: "STRING"},
			{Name: "created_at", DataType: "TIMESTAMP(3)"},
			{Name: "event_day", DataType: "TIMESTAMP(3)"},
			{Name: "score", DataType: "DOUBLE"},
		},
		ExcelRows: [][]string{
			{"1", "Alice", "2024/01/01 10:30:00", "2024/01/01", "98.5"},
			{"2", "Bob", "2024-01-02 11:00:00", "2024-01-02", ""},
		},
	}

	sql, err := service.buildSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	expectedParts := []string{
		"CREATE TEMPORARY VIEW default_catalog.default_database.job_excel_sheet1_snapshot AS",
		"CAST(1 AS BIGINT)",
		"CAST('Alice' AS STRING)",
		"CAST('2024-01-01 10:30:00' AS TIMESTAMP(3))",
		"CAST('2024-01-01 00:00:00' AS TIMESTAMP(3))",
		"CAST(98.5 AS DOUBLE)",
		"CAST(NULL AS DOUBLE)",
		"`created_at` TIMESTAMP(3)",
		"FROM default_catalog.default_database.job_excel_sheet1_snapshot",
	}
	for _, part := range expectedParts {
		if !strings.Contains(sql, part) {
			t.Fatalf("generated Excel SQL missing %q:\n%s", part, sql)
		}
	}
	if strings.Contains(sql, "TIMESTAMP_LTZ") {
		t.Fatalf("generated Excel SQL must not contain TIMESTAMP_LTZ:\n%s", sql)
	}
	if strings.Contains(sql, "'connector' = 'jdbc'") {
		t.Fatalf("generated Excel source should not use JDBC connector:\n%s", sql)
	}
}

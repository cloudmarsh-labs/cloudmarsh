package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestBuildSQLForExcelSourceReadsStagedParquetWithoutTimestampLTZ(t *testing.T) {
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
		ExcelStagingURI:    "s3://flink-state/excel-staging/tenant/src/tbl/data-plain-v1.parquet",
		ExcelStagingFormat: excelStagingFormatParquet,
	}

	sql, err := service.buildSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	expectedParts := []string{
		"CREATE TABLE default_catalog.default_database.job_excel_sheet1_snapshot",
		"'connector' = 'filesystem'",
		"'path' = 's3://flink-state/excel-staging/tenant/src/tbl/data-plain-v1.parquet'",
		"'format' = 'parquet'",
		"`id` STRING",
		"`created_at` TIMESTAMP(3)",
		"CAST(NULLIF(TRIM(CAST(`id` AS STRING)), '') AS BIGINT) AS `id`",
		"NULLIF(TRIM(CAST(`name` AS STRING)), '') AS `name`",
		"CAST(NULLIF(TRIM(CAST(`created_at` AS STRING)), '') AS TIMESTAMP(3)) AS `created_at`",
		"CAST(NULLIF(TRIM(CAST(`score` AS STRING)), '') AS DOUBLE) AS `score`",
		"FROM default_catalog.default_database.job_excel_sheet1_snapshot",
		"ALTER TABLE `users_sheet` SET ('write.upsert.enabled' = 'false')",
		"INSERT OVERWRITE users_sheet",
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
	if strings.Contains(sql, "VALUES") || strings.Contains(sql, "CREATE TEMPORARY VIEW") {
		t.Fatalf("generated Excel source should not inline rows:\n%s", sql)
	}
	if strings.Contains(sql, "'write.upsert.enabled' = 'true'") {
		t.Fatalf("generated Excel overwrite SQL must not enable upsert:\n%s", sql)
	}
}

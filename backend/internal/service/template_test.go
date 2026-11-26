package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestMapSourceTypeKeepsGenericFallbacks(t *testing.T) {
	testCases := []struct {
		name       string
		sourceType domain.SourceType
		dataType   string
		expected   string
	}{
		{name: "mysql bigint", sourceType: domain.SourceTypeMySQL, dataType: "bigint(20)", expected: "BIGINT"},
		{name: "mysql json", sourceType: domain.SourceTypeMySQL, dataType: "json", expected: "STRING"},
		{name: "mysql timestamp", sourceType: domain.SourceTypeMySQL, dataType: "timestamp", expected: "TIMESTAMP(3)"},
		{name: "mysql float source keeps jdbc float", sourceType: domain.SourceTypeMySQL, dataType: "float", expected: "FLOAT"},
		{name: "mysql double source keeps jdbc double", sourceType: domain.SourceTypeMySQL, dataType: "double", expected: "DOUBLE"},
		{name: "clickhouse datetime64 projects as millis", sourceType: domain.SourceTypeClickHouse, dataType: "DateTime64(3)", expected: "BIGINT"},
		{name: "mysql tinyint1 uses numeric mapping", sourceType: domain.SourceTypeMySQL, dataType: "tinyint(1)", expected: "TINYINT"},
		{name: "clickhouse bool uses numeric mapping", sourceType: domain.SourceTypeClickHouse, dataType: "bool", expected: "SMALLINT"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := mapSourceType(tc.sourceType, tc.dataType)
			if got != tc.expected {
				t.Fatalf("mapSourceType(%q, %q) = %q, want %q", tc.sourceType, tc.dataType, got, tc.expected)
			}
		})
	}
}

func TestMapSourceTypeOptimizesMySQLUnsignedTypes(t *testing.T) {
	testCases := []struct {
		name     string
		dataType string
		expected string
	}{
		{name: "tinyint unsigned", dataType: "tinyint(3) unsigned", expected: "SMALLINT"},
		{name: "smallint unsigned", dataType: "smallint(5) unsigned", expected: "INT"},
		{name: "mediumint unsigned", dataType: "mediumint(8) unsigned", expected: "INT"},
		{name: "int unsigned", dataType: "int(10) unsigned", expected: "BIGINT"},
		{name: "bigint unsigned", dataType: "bigint(20) unsigned", expected: "DECIMAL(20, 0)"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := mapSourceType(domain.SourceTypeMySQL, tc.dataType)
			if got != tc.expected {
				t.Fatalf("mapSourceType(mysql, %q) = %q, want %q", tc.dataType, got, tc.expected)
			}
			sink := mapSinkType(tc.dataType)
			if sink != tc.expected {
				t.Fatalf("mapSinkType(%q) = %q, want %q", tc.dataType, sink, tc.expected)
			}
		})
	}
}

func TestMapSinkTypeKeepsMySQLTinyint1Numeric(t *testing.T) {
	got := mapSinkType("tinyint(1)")
	if got != "TINYINT" {
		t.Fatalf("mapSinkType(%q) = %q, want %q", "tinyint(1)", got, "TINYINT")
	}
}

func TestMapSinkTypeKeepsMySQLFloatAsDouble(t *testing.T) {
	got := mapSinkType("float")
	if got != "DOUBLE" {
		t.Fatalf("mapSinkType(%q) = %q, want %q", "float", got, "DOUBLE")
	}
}

func TestMapSourceTypeOptimizesClickHouseTypes(t *testing.T) {
	testCases := []struct {
		name     string
		dataType string
		expected string
	}{
		{name: "uint64", dataType: "UInt64", expected: "DECIMAL(20, 0)"},
		{name: "uint32", dataType: "UInt32", expected: "BIGINT"},
		{name: "int16", dataType: "Int16", expected: "SMALLINT"},
		{name: "uint8 nullable", dataType: "Nullable(UInt8)", expected: "SMALLINT"},
		{name: "low cardinality string", dataType: "LowCardinality(String)", expected: "STRING"},
		{name: "decimal", dataType: "Decimal(18, 2)", expected: "DECIMAL(18, 2)"},
		{name: "datetime", dataType: "DateTime", expected: "BIGINT"},
		{name: "bool", dataType: "Bool", expected: "SMALLINT"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := mapSourceType(domain.SourceTypeClickHouse, tc.dataType)
			if got != tc.expected {
				t.Fatalf("mapSourceType(clickhouse, %q) = %q, want %q", tc.dataType, got, tc.expected)
			}
		})
	}
}

func TestBuildManagedSourceBootstrapSQLProjectsClickHouseColumns(t *testing.T) {
	service := &ArtifactTemplateService{}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeClickHouse,
		Host:         "clickhouse.example",
		Port:         8123,
		DatabaseName: "sample",
		Username:     "data_analyzes",
		Password:     "secret",
	}
	table := domain.SourceTable{
		TableName: "origin_host_traffic_data",
		Columns: []domain.SourceColumn{
			{Name: "timestamp", DataType: "DateTime"},
			{Name: "update_at", DataType: "Nullable(DateTime64(3))"},
			{Name: "server_id", DataType: "String"},
			{Name: "room_id", DataType: "UInt32"},
			{Name: "recv", DataType: "UInt64"},
			{Name: "audit_state", DataType: "UInt8"},
		},
	}

	sql, err := service.buildManagedSourceBootstrapSQL(source, table, "job_origin_snapshot")
	if err != nil {
		t.Fatalf("buildManagedSourceBootstrapSQL() error = %v", err)
	}
	expectedParts := []string{
		"`timestamp_ms` BIGINT",
		"`update_at_ms` BIGINT",
		"`server_id` STRING",
		"`room_id` BIGINT",
		"`recv` DECIMAL(20, 0)",
		"`audit_state` SMALLINT",
		"'table-name' = '(",
		"toInt64(toUnixTimestamp(`timestamp`)) * 1000 AS `timestamp_ms`",
		"toInt64(toUnixTimestamp(`update_at`)) * 1000 AS `update_at_ms`",
		"toString(`server_id`) AS `server_id`",
		"toInt64(`room_id`) AS `room_id`",
		"toDecimal128(`recv`, 0) AS `recv`",
		"toInt16(`audit_state`) AS `audit_state`",
		"FROM `origin_host_traffic_data`",
		"'driver' = 'com.clickhouse.jdbc.ClickHouseDriver'",
	}
	for _, part := range expectedParts {
		if !strings.Contains(sql, part) {
			t.Fatalf("managed ClickHouse source SQL missing %q:\n%s", part, sql)
		}
	}
	forbiddenParts := []string{
		"scan.partition.column",
		"scan.partition.num",
		"scan.partition.lower-bound",
		"scan.partition.upper-bound",
	}
	for _, part := range forbiddenParts {
		if strings.Contains(sql, part) {
			t.Fatalf("managed ClickHouse source SQL should not inject partition option %q:\n%s", part, sql)
		}
	}
}

func TestBuildManagedSourceBootstrapSQLKeepsMySQLColumnsUnchanged(t *testing.T) {
	service := &ArtifactTemplateService{}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example",
		Port:         3306,
		DatabaseName: "sample",
		Username:     "readonly",
		Password:     "secret",
	}
	table := domain.SourceTable{
		TableName: "orders",
		Columns: []domain.SourceColumn{
			{Name: "created_at", DataType: "timestamp"},
			{Name: "amount", DataType: "bigint(20) unsigned"},
		},
	}

	sql, err := service.buildManagedSourceBootstrapSQL(source, table, "mysql_orders_snapshot")
	if err != nil {
		t.Fatalf("buildManagedSourceBootstrapSQL() error = %v", err)
	}
	expectedParts := []string{
		"`created_at` TIMESTAMP(3)",
		"`amount` DECIMAL(20, 0)",
		"'table-name' = 'orders'",
		"'driver' = 'com.mysql.cj.jdbc.Driver'",
		"'scan.fetch-size' = '2000'",
	}
	for _, part := range expectedParts {
		if !strings.Contains(sql, part) {
			t.Fatalf("managed MySQL source SQL missing %q:\n%s", part, sql)
		}
	}
	if strings.Contains(sql, "created_at_ms") || strings.Contains(sql, "SELECT\n") {
		t.Fatalf("managed MySQL source SQL should not use ClickHouse projections:\n%s", sql)
	}
	forbiddenParts := []string{
		"scan.partition.column",
		"scan.partition.num",
		"scan.partition.lower-bound",
		"scan.partition.upper-bound",
	}
	for _, part := range forbiddenParts {
		if strings.Contains(sql, part) {
			t.Fatalf("managed MySQL source SQL should not inject unsafe partition option %q:\n%s", part, sql)
		}
	}
}

func TestBuildManagedSourceBootstrapSQLUsesTableDatabase(t *testing.T) {
	service := &ArtifactTemplateService{}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example",
		Port:         3306,
		DatabaseName: "default_db",
		Username:     "readonly",
		Password:     "secret",
	}
	table := domain.SourceTable{
		DatabaseName: "traffic",
		TableName:    "orders",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint"},
		},
	}

	sql, err := service.buildManagedSourceBootstrapSQL(source, table, "mysql_orders_snapshot")
	if err != nil {
		t.Fatalf("buildManagedSourceBootstrapSQL() error = %v", err)
	}
	if !strings.Contains(sql, "jdbc:mysql://mysql.example:3306/traffic?") {
		t.Fatalf("managed MySQL source SQL should use table database:\n%s", sql)
	}
	if strings.Contains(sql, "jdbc:mysql://mysql.example:3306/default_db?") {
		t.Fatalf("managed MySQL source SQL should not use source default database:\n%s", sql)
	}
}

func TestBuildGeneratedUserSQLCastsMySQLFloatIntoDoubleSink(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-mysql-float",
		SourceID:       "src-mysql",
		SourceTableID:  "tbl-bandwidth",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "bandwidth_snapshot",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example",
		Port:         3306,
		DatabaseName: "sample",
		Username:     "readonly",
		Password:     "secret",
	}
	table := domain.SourceTable{
		TableName:  "bandwidth",
		PrimaryKey: "id",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint(20)"},
			{Name: "down_bandwidth", DataType: "float"},
		},
	}

	sql, err := service.buildSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	expectedParts := []string{
		"`down_bandwidth` FLOAT",
		"`down_bandwidth` DOUBLE",
		"CAST(`down_bandwidth` AS DOUBLE) AS `down_bandwidth`",
		"'write.upsert.enabled' = 'true'",
		"'write.merge.mode' = 'merge-on-read'",
		"'write.update.mode' = 'merge-on-read'",
		"'write.delete.mode' = 'merge-on-read'",
		"PRIMARY KEY (`id`, `data_source`) NOT ENFORCED",
	}
	for _, part := range expectedParts {
		if !strings.Contains(sql, part) {
			t.Fatalf("generated SQL missing %q:\n%s", part, sql)
		}
	}
}

func TestBuildGeneratedUserSQLIncrementalDefaultsToNoWindowFilter(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-incremental-no-filter",
		SourceID:       "src-mysql",
		SourceTableID:  "tbl-orders",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "orders_snapshot",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
	}
	source := domain.SourceInstance{Type: domain.SourceTypeMySQL, DatabaseName: "sample"}
	table := domain.SourceTable{
		TableName: "orders",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint(20)"},
			{Name: "updated_at", DataType: "datetime"},
		},
	}

	sql, err := service.buildSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	if strings.Contains(sql, "${WINDOW_START}") || strings.Contains(sql, "${WINDOW_END}") {
		t.Fatalf("incremental mode without config should not add a window filter:\n%s", sql)
	}
}

func TestBuildGeneratedUserSQLRendersMixedIncrementalWindowConditions(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-incremental-filter",
		SourceID:       "src-mysql",
		SourceTableID:  "tbl-orders",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "orders_snapshot",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		Incremental: domain.IncrementalConfig{
			Enabled: true,
			Conditions: []domain.IncrementalCondition{
				{Field: "created_at"},
				{Field: "status", Logic: domain.IncrementalLogicOr},
				{Field: "deleted_at", Logic: domain.IncrementalLogicAnd},
			},
		},
	}
	source := domain.SourceInstance{Type: domain.SourceTypeMySQL, DatabaseName: "sample"}
	table := domain.SourceTable{
		TableName: "orders",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint(20)"},
			{Name: "created_at", DataType: "datetime"},
			{Name: "status", DataType: "varchar(32)"},
			{Name: "deleted_at", DataType: "datetime"},
		},
	}

	sql, err := service.buildSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	snapshotName := sourceSnapshotTableName(job, table)
	expectedParts := []string{
		"FROM default_catalog.default_database." + snapshotName + "\nWHERE (",
		"  (`created_at` >= TIMESTAMP '${WINDOW_START}' AND `created_at` < TIMESTAMP '${WINDOW_END}')",
		"  OR (`status` >= TIMESTAMP '${WINDOW_START}' AND `status` < TIMESTAMP '${WINDOW_END}')",
		"  AND (`deleted_at` >= TIMESTAMP '${WINDOW_START}' AND `deleted_at` < TIMESTAMP '${WINDOW_END}')",
		")\n)",
	}
	for _, part := range expectedParts {
		if !strings.Contains(sql, part) {
			t.Fatalf("generated SQL missing %q:\n%s", part, sql)
		}
	}
}

func TestBuildGeneratedUserSQLOverwriteIgnoresIncrementalWindowConditions(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-overwrite-filter",
		SourceID:       "src-mysql",
		SourceTableID:  "tbl-orders",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "orders_snapshot",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeTemplate,
		Incremental: domain.IncrementalConfig{
			Enabled: true,
			Conditions: []domain.IncrementalCondition{
				{Field: "updated_at"},
			},
		},
	}
	source := domain.SourceInstance{Type: domain.SourceTypeMySQL, DatabaseName: "sample"}
	table := domain.SourceTable{
		TableName: "orders",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint(20)"},
			{Name: "updated_at", DataType: "datetime"},
		},
	}

	sql, err := service.buildSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	if strings.Contains(sql, "${WINDOW_START}") || strings.Contains(sql, "${WINDOW_END}") {
		t.Fatalf("overwrite mode should ignore incremental window config:\n%s", sql)
	}
}

func TestBuildGeneratedUserSQLMySQLOverwriteDisablesUpsert(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-mysql-overwrite",
		SourceID:       "src-mysql",
		SourceTableID:  "tbl-orders",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "orders_snapshot",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeTemplate,
	}
	source := domain.SourceInstance{Type: domain.SourceTypeMySQL, DatabaseName: "sample"}
	table := domain.SourceTable{
		TableName: "orders",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint(20)"},
			{Name: "updated_at", DataType: "datetime"},
		},
	}

	sql, err := service.buildSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	if !strings.Contains(sql, "INSERT OVERWRITE orders_snapshot") {
		t.Fatalf("overwrite SQL missing INSERT OVERWRITE:\n%s", sql)
	}
	if !strings.Contains(sql, "ALTER TABLE `orders_snapshot` SET ('write.upsert.enabled' = 'false');") {
		t.Fatalf("overwrite SQL should disable an existing table upsert setting:\n%s", sql)
	}
	if strings.Contains(sql, "'write.upsert.enabled' = 'true'") {
		t.Fatalf("MySQL overwrite SQL must not enable upsert:\n%s", sql)
	}
	createStart := strings.Index(sql, "CREATE TABLE IF NOT EXISTS orders_snapshot")
	if createStart < 0 {
		t.Fatalf("overwrite SQL missing target CREATE TABLE statement:\n%s", sql)
	}
	createEnd := strings.Index(sql[createStart:], "\n);\n")
	if createEnd < 0 {
		t.Fatalf("overwrite SQL target CREATE TABLE statement is incomplete:\n%s", sql)
	}
	createSQL := sql[createStart : createStart+createEnd]
	if strings.Contains(createSQL, "write.upsert.enabled") {
		t.Fatalf("overwrite CREATE TABLE config must not contain upsert:\n%s", createSQL)
	}
}

func TestBuildGeneratedUserSQLInjectsSourceColumnCommentsAsMetadataBlock(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-comments",
		SourceID:       "src-mysql",
		SourceTableID:  "tbl-orders",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "orders_snapshot",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example",
		Port:         3306,
		DatabaseName: "sample",
		Username:     "readonly",
		Password:     "secret",
	}
	table := domain.SourceTable{
		TableName: "orders",
		Columns: []domain.SourceColumn{
			{Name: "status", DataType: "int(11)", Comment: "1=enabled,2=disabled,3=deleted"},
			{Name: "owner_name", DataType: "varchar(64)", Comment: "owner's display name"},
			{Name: "amount", DataType: "decimal(10,2)"},
		},
	}

	sql, err := service.buildSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	expectedParts := []string{
		"-- lakehouse-platform metadata:start",
		"ALTER TABLE orders_snapshot MODIFY (",
		"`status` INT COMMENT '1=enabled,2=disabled,3=deleted'",
		"`owner_name` STRING COMMENT 'owner''s display name'",
		"-- lakehouse-platform metadata:end",
		"`amount` DECIMAL(20, 6),",
	}
	for _, part := range expectedParts {
		if !strings.Contains(sql, part) {
			t.Fatalf("generated SQL missing %q:\n%s", part, sql)
		}
	}
	if strings.Contains(sql, "`amount` DECIMAL(20, 6) COMMENT") {
		t.Fatalf("generated SQL should not add empty comments:\n%s", sql)
	}
	createIndex := strings.Index(sql, "CREATE TABLE IF NOT EXISTS orders_snapshot")
	metadataIndex := strings.Index(sql, "-- lakehouse-platform metadata:start")
	insertIndex := strings.Index(sql, "INSERT INTO orders_snapshot")
	if createIndex < 0 || metadataIndex < 0 || insertIndex < 0 || !(createIndex < metadataIndex && metadataIndex < insertIndex) {
		t.Fatalf("metadata block should be injected after target CREATE TABLE and before INSERT:\n%s", sql)
	}
	if strings.Contains(sql, "CREATE TABLE IF NOT EXISTS orders_snapshot (\n  `status` INT COMMENT") {
		t.Fatalf("target CREATE TABLE should not inline managed comments:\n%s", sql)
	}
}

func TestBuildCustomSQLInjectsCommentsFromParsedTargetDDL(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-custom-comments",
		SourceID:       "src-mysql",
		SourceTableID:  "tbl-servers-plan",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "servers_plan_snapshot",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeCustom,
		SQLOverride: `USE CATALOG lakehouse;
USE mysql_sync_sample;

CREATE TABLE IF NOT EXISTS servers_plan_snapshot (
  id BIGINT NOT NULL,
  dispatch_interprovincial SMALLINT,
  created_at TIMESTAMP(3),
  PRIMARY KEY (dt, id) NOT ENFORCED,
  dt STRING
) WITH (
  'format-version' = '2'
);

INSERT INTO servers_plan_snapshot
SELECT id, dispatch_interprovincial, created_at, dt
FROM default_catalog.default_database.mysql_servers_plan_snapshot_snapshot;`,
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example",
		Port:         3306,
		DatabaseName: "sample",
		Username:     "readonly",
		Password:     "secret",
	}
	table := domain.SourceTable{
		TableName: "servers_plan_snapshot",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint(20)", Comment: "primary id"},
			{Name: "dispatch_interprovincial", DataType: "tinyint(1)", Comment: "1=yes,2=no"},
			{Name: "created_at", DataType: "datetime", Comment: "created time"},
		},
	}

	sql, err := service.buildSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	expectedParts := []string{
		"`id` BIGINT NOT NULL COMMENT 'primary id'",
		"`dispatch_interprovincial` SMALLINT COMMENT '1=yes,2=no'",
		"`created_at` TIMESTAMP(3) COMMENT 'created time'",
	}
	for _, part := range expectedParts {
		if !strings.Contains(sql, part) {
			t.Fatalf("custom SQL metadata missing %q:\n%s", part, sql)
		}
	}
	createIndex := strings.Index(sql, "CREATE TABLE IF NOT EXISTS servers_plan_snapshot")
	metadataIndex := strings.Index(sql, "-- lakehouse-platform metadata:start")
	insertIndex := strings.Index(sql, "INSERT INTO servers_plan_snapshot")
	if createIndex < 0 || metadataIndex < 0 || insertIndex < 0 || !(createIndex < metadataIndex && metadataIndex < insertIndex) {
		t.Fatalf("custom metadata block should be injected after target DDL and before INSERT:\n%s", sql)
	}
}

func TestBuildCustomSelfManagedBootstrapStillInjectsComments(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-self-managed-comments",
		SourceID:       "src-clickhouse",
		SourceTableID:  "tbl-origin-traffic",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "sync_sample_v2",
		TargetTable:    "origin_host_traffic_data",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeCustom,
		SQLOverride: `CREATE CATALOG lakehouse WITH (
  'type' = 'iceberg'
);

CREATE TABLE default_catalog.default_database.job_origin_snapshot (
  server_id STRING,
  audit_state SMALLINT
) WITH (
  'connector' = 'jdbc'
);

USE CATALOG lakehouse;
CREATE DATABASE IF NOT EXISTS sync_sample_v2;
USE sync_sample_v2;

CREATE TABLE IF NOT EXISTS origin_host_traffic_data (
  server_id STRING,
  audit_state SMALLINT,
  dt STRING
);

INSERT INTO origin_host_traffic_data
SELECT server_id, audit_state, '2026-05-22' AS dt
FROM default_catalog.default_database.job_origin_snapshot;`,
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeClickHouse,
		Protocol:     string(domain.ClickHouseProtocolHTTP),
		Host:         "clickhouse.example",
		Port:         8123,
		DatabaseName: "sample",
		Username:     "readonly",
		Password:     "secret",
	}
	table := domain.SourceTable{
		TableName: "origin_host_traffic_data",
		Columns: []domain.SourceColumn{
			{Name: "server_id", DataType: "String", Comment: "server id"},
			{Name: "audit_state", DataType: "UInt8", Comment: "audit state enum"},
		},
	}

	sql, err := service.buildSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	expectedParts := []string{
		"CREATE CATALOG lakehouse WITH",
		"-- lakehouse-platform metadata:start",
		"ALTER TABLE origin_host_traffic_data MODIFY (",
		"`server_id` STRING COMMENT 'server id'",
		"`audit_state` SMALLINT COMMENT 'audit state enum'",
		"-- lakehouse-platform metadata:end",
	}
	for _, part := range expectedParts {
		if !strings.Contains(sql, part) {
			t.Fatalf("self-managed custom SQL missing %q:\n%s", part, sql)
		}
	}
	if strings.Contains(sql, "-- lakehouse-platform bootstrap:start") {
		t.Fatalf("self-managed custom SQL should not inject bootstrap:\n%s", sql)
	}
	createIndex := strings.Index(sql, "CREATE TABLE IF NOT EXISTS origin_host_traffic_data")
	metadataIndex := strings.Index(sql, "-- lakehouse-platform metadata:start")
	insertIndex := strings.Index(sql, "INSERT INTO origin_host_traffic_data")
	if createIndex < 0 || metadataIndex < 0 || insertIndex < 0 || !(createIndex < metadataIndex && metadataIndex < insertIndex) {
		t.Fatalf("metadata block should be injected after target DDL and before INSERT:\n%s", sql)
	}
}

func TestBuildSQLDoesNotInjectManagedCommentsForLakehouseModeling(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-lakehouse-modeling",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "dwd",
		TargetTable:    "orders_model",
		SQLMode:        domain.SQLModeCustom,
		SQLOverride: `CREATE TABLE IF NOT EXISTS orders_model (
  id BIGINT,
  status INT
);

INSERT INTO orders_model
SELECT id, status FROM lakehouse.ods.orders;`,
	}

	sql, err := service.buildSQL(job, domain.SourceInstance{}, domain.SourceTable{
		Columns: []domain.SourceColumn{
			{Name: "status", DataType: "int(11)", Comment: "1=enabled,2=disabled"},
		},
	})
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	if strings.Contains(sql, "lakehouse-platform metadata:start") || strings.Contains(sql, "COMMENT '1=enabled") {
		t.Fatalf("lakehouse modeling SQL should not inject managed source comments:\n%s", sql)
	}
}

func TestParseTargetColumnDefinitionsSkipsComputedColumns(t *testing.T) {
	columns := parseTargetColumnDefinitions(`
  id BIGINT,
  computed_status AS status + 1,
  status INT COMMENT 'old comment'
`)
	if len(columns) != 2 {
		t.Fatalf("len(columns) = %d, want 2: %#v", len(columns), columns)
	}
	if columns[0].Name != "id" || columns[0].Body != "BIGINT" {
		t.Fatalf("id column parsed incorrectly: %#v", columns[0])
	}
	if columns[1].Name != "status" || columns[1].Body != "INT" {
		t.Fatalf("status column parsed incorrectly: %#v", columns[1])
	}
}

func TestBuildSQLKeepsLegacyJobsAsLakehouseTarget(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-legacy",
		SourceID:       "src-mysql",
		SourceTableID:  "tbl-servers-plan",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "servers_plan_snapshot",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example",
		Port:         3306,
		DatabaseName: "sample",
		Username:     "readonly",
		Password:     "secret",
	}
	table := domain.SourceTable{
		TableName: "servers_plan_snapshot",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "int(10) unsigned"},
			{Name: "server_id", DataType: "varchar(255)"},
		},
	}

	sql, err := service.buildSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	expectedParts := []string{
		"CREATE CATALOG lakehouse WITH",
		"CREATE TABLE default_catalog.default_database.job_legacy_servers_plan_snapshot_snapshot",
		"'url' = 'jdbc:mysql://mysql.example:3306/sample",
		"'table-name' = 'servers_plan_snapshot'",
		"CREATE TABLE IF NOT EXISTS servers_plan_snapshot",
	}
	for _, part := range expectedParts {
		if !strings.Contains(sql, part) {
			t.Fatalf("legacy lakehouse SQL missing %q:\n%s", part, sql)
		}
	}
	forbiddenParts := []string{
		"_ck_sink",
		"sink.buffer-flush.max-rows",
		"jdbc:clickhouse://",
	}
	for _, part := range forbiddenParts {
		if strings.Contains(sql, part) {
			t.Fatalf("legacy lakehouse SQL should not contain ClickHouse sink part %q:\n%s", part, sql)
		}
	}
}

func TestGeneratedFlinkDeploymentSetsBusyBoxTimezoneAndWindowScript(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:    "lakehouse",
		KubernetesFlinkImage:   "flink:1.20",
		KubernetesFlinkSA:      "flink-sa",
		FetchDepsImage:         "busybox:latest",
		FlinkJarsPVC:           "flink-jars",
		FlinkStateRoot:         "s3://flink-state/flink",
		S3Endpoint:             "http://minio:9000",
		S3PathStyleAccess:      "true",
		S3AccessKey:            "ak",
		S3SecretKey:            "sk",
		FlinkRunnerJarURL:      "runner.jar",
		IcebergRuntimeJarURL:   "iceberg-runtime.jar",
		IcebergAWSBundleJarURL: "iceberg-aws.jar",
		MySQLDriverJarURL:      "mysql.jar",
		ClickHouseDriverJarURL: "clickhouse.jar",
		ClickHouseFlinkJarURL:  "clickhouse-flink.jar",
	}}
	job := domain.SyncJob{
		ID:   "job-1778140309656169969",
		Name: "origin-host-traffic",
		Resources: domain.ResourceSpec{
			TaskManagerReplicas: 1,
			Parallelism:         1,
		},
	}

	yaml := service.buildGeneratedFlinkDeployment(job)
	expectedParts := []string{
		"- name: render-sql",
		"- name: fetch-deps",
		`value: "CST-8"`,
		`WINDOW_END_TS="$(date +%s)"`,
		`WINDOW_START_TS="$((WINDOW_END_TS - 3600))"`,
		`WINDOW_END="$(date -D '%s' -d "${WINDOW_END_TS}" '+%Y-%m-%d %H:%M:%S')"`,
		`WINDOW_START="$(date -D '%s' -d "${WINDOW_START_TS}" '+%Y-%m-%d %H:%M:%S')"`,
	}
	for _, part := range expectedParts {
		if !strings.Contains(yaml, part) {
			t.Fatalf("generated FlinkDeployment missing %q:\n%s", part, yaml)
		}
	}
	if strings.Contains(yaml, "1970-01-01 00:00:00") || strings.Contains(yaml, "2099-12-31 23:59:59") {
		t.Fatalf("generated FlinkDeployment should not keep static window defaults:\n%s", yaml)
	}
	if !strings.Contains(yaml, `echo "WINDOW_END=${WINDOW_END}"`) || !strings.Contains(yaml, `echo "WINDOW_START=${WINDOW_START}"`) {
		t.Fatalf("generated FlinkDeployment should retain the window logs:\n%s", yaml)
	}
	for _, forbidden := range []string{"cat /rendered-sql/statements.sql", "set -eux", "set -x"} {
		if strings.Contains(yaml, forbidden) {
			t.Fatalf("generated FlinkDeployment should not write the rendered SQL or shell trace to logs (%q):\n%s", forbidden, yaml)
		}
	}
	if !strings.Contains(yaml, `echo "Rendered SQL into /rendered-sql/statements.sql"`) {
		t.Fatalf("generated FlinkDeployment missing fixed render status:\n%s", yaml)
	}
	if count := strings.Count(yaml, `value: "CST-8"`); count != 2 {
		t.Fatalf("generated FlinkDeployment should set CST-8 on both busybox init containers, got %d:\n%s", count, yaml)
	}
}

func TestBuildConfigMapYAMLOmitsFlinkDeploymentArtifact(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{KubernetesNamespace: "lakehouse"}}
	job := domain.SyncJob{ID: "job-1781612230344519054", Name: "origin-host-traffic"}
	resources := service.ResourceRefs(job)
	configMap := service.BuildConfigMapYAML(job, domain.ArtifactPreview{
		SQL:                 "SELECT 1;",
		FlinkDeploymentYAML: "kind: FlinkDeployment\nmetadata:\n  name: should-not-be-stored\n",
		Resources:           resources,
	})

	if !strings.Contains(configMap, "statements.sql: |") {
		t.Fatalf("ConfigMap missing statements.sql:\n%s", configMap)
	}
	if strings.Contains(configMap, "flinkdeployment.yaml") || strings.Contains(configMap, "should-not-be-stored") {
		t.Fatalf("ConfigMap should not store FlinkDeployment YAML:\n%s", configMap)
	}
}

func TestGeneratedCronJobPatchesFlinkDeploymentRestartNonce(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:    "lakehouse",
		KubernetesCronJobSA:    "cron-sa",
		KubernetesKubectlImage: "kubectl:latest",
	}}
	job := domain.SyncJob{
		ID:   "job-1781612230344519054",
		Name: "origin-host-traffic",
		Schedule: domain.ScheduleSpec{
			Enabled: true,
			Cron:    "0 * * * *",
		},
	}

	cronJob := service.buildGeneratedCronJob(job)
	expectedParts := []string{
		`suspend: false`,
		`RESTART_NONCE="$(date +%s)"`,
		`kubectl patch flinkdeployment origin-host-traffic-44519054 -n lakehouse --type merge`,
		`\"restartNonce\":${RESTART_NONCE}`,
	}
	for _, part := range expectedParts {
		if !strings.Contains(cronJob, part) {
			t.Fatalf("generated CronJob missing %q:\n%s", part, cronJob)
		}
	}
	for _, forbidden := range []string{"kubectl delete flinkdeployment", "kubectl apply -f", "flinkdeployment.yaml", "flinkdeployment-artifact"} {
		if strings.Contains(cronJob, forbidden) {
			t.Fatalf("generated CronJob should not contain %q:\n%s", forbidden, cronJob)
		}
	}
}

func TestGeneratedDisabledCronJobIsSuspended(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:    "lakehouse",
		KubernetesCronJobSA:    "cron-sa",
		KubernetesKubectlImage: "kubectl:latest",
	}}
	job := domain.SyncJob{ID: "job-1781612230344519054", Name: "origin-host-traffic"}

	cronJob := service.buildGeneratedCronJob(job)

	if !strings.Contains(cronJob, "kind: CronJob") || !strings.Contains(cronJob, "suspend: true") {
		t.Fatalf("disabled schedule should render a suspended CronJob:\n%s", cronJob)
	}
	if strings.Contains(cronJob, "# scheduling disabled") {
		t.Fatalf("disabled schedule should not render comment-only CronJob:\n%s", cronJob)
	}
}

func TestResourceRefsUseStableRuntimeNameAfterJobRename(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{KubernetesNamespace: "lakehouse"}}
	job := domain.SyncJob{
		ID:          "job-1781612230344519054",
		Name:        "origin-host-traffic",
		RuntimeName: newJobRuntimeName("job-1781612230344519054"),
	}

	before := service.ResourceRefs(job)
	job.Name = "renamed-business-task"
	after := service.ResourceRefs(job)

	if before.FlinkDeploymentName != after.FlinkDeploymentName {
		t.Fatalf("FlinkDeploymentName changed after job rename: before=%s after=%s", before.FlinkDeploymentName, after.FlinkDeploymentName)
	}
	if before.FlinkDeploymentName != "sync-1781612230344519054" {
		t.Fatalf("unexpected stable runtime name: %s", before.FlinkDeploymentName)
	}
	if before.CronJobName != after.CronJobName || before.ConfigMapName != after.ConfigMapName {
		t.Fatalf("runtime resource refs changed after job rename: before=%+v after=%+v", before, after)
	}
}

func TestResourceRefsKeepLegacyFallbackWhenRuntimeNameIsEmpty(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{KubernetesNamespace: "lakehouse"}}
	job := domain.SyncJob{ID: "job-1781612230344519054", Name: "origin-host-traffic"}

	resources := service.ResourceRefs(job)

	if resources.FlinkDeploymentName != "origin-host-traffic-44519054" {
		t.Fatalf("legacy resource name changed unexpectedly: %s", resources.FlinkDeploymentName)
	}
}

func TestValidateRuntimeArtifactNamesRejectsChangedFlinkDeploymentName(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{KubernetesNamespace: "lakehouse"}}
	job := domain.SyncJob{
		ID:          "job-1781612230344519054",
		Name:        "origin-host-traffic",
		RuntimeName: "sync-1781612230344519054",
	}
	manifest := `apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: edited-runtime-name
  namespace: lakehouse
`

	if err := service.ValidateRuntimeArtifactNames(job, manifest, ""); err == nil {
		t.Fatal("expected metadata.name validation error")
	}
}

func TestValidateRuntimeArtifactNamesAcceptsExpectedNames(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{KubernetesNamespace: "lakehouse"}}
	job := domain.SyncJob{
		ID:          "job-1781612230344519054",
		Name:        "origin-host-traffic",
		RuntimeName: "sync-1781612230344519054",
	}
	flinkDeployment := `apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: sync-1781612230344519054
  namespace: lakehouse
`
	cronJob := `apiVersion: batch/v1
kind: CronJob
metadata:
  name: sync-1781612230344519054-scheduler
  namespace: lakehouse
`

	if err := service.ValidateRuntimeArtifactNames(job, flinkDeployment, cronJob); err != nil {
		t.Fatalf("expected runtime artifact names to pass: %v", err)
	}
}

func TestLakehouseToLakehouseUsesDedicatedFlinkDeploymentTemplate(t *testing.T) {
	defaultTemplate := defaultFlinkDeploymentTemplate()
	lakehouseTemplate := strings.Replace(
		defaultTemplate,
		`taskmanager.slot.timeout: "5 min"`,
		`taskmanager.slot.timeout: "66 min"`,
		1,
	)
	if lakehouseTemplate == defaultTemplate {
		t.Fatal("test template marker was not applied")
	}
	lakehouseBatchTemplate := withFlinkBatchTuning(lakehouseTemplate)
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:       "lakehouse",
		KubernetesFlinkImage:      "flink:1.20",
		KubernetesFlinkSA:         "flink-sa",
		FetchDepsImage:            "busybox:latest",
		FlinkJarsPVC:              "flink-jars",
		FlinkStateRoot:            "s3://flink-state/flink",
		S3Endpoint:                "http://minio:9000",
		S3PathStyleAccess:         "true",
		S3AccessKey:               "ak",
		S3SecretKey:               "sk",
		FlinkRunnerJarURL:         "runner.jar",
		IcebergRuntimeJarURL:      "iceberg-runtime.jar",
		IcebergAWSBundleJarURL:    "iceberg-aws.jar",
		MySQLDriverJarURL:         "mysql.jar",
		ClickHouseDriverJarURL:    "clickhouse.jar",
		ClickHouseFlinkJarURL:     "clickhouse-flink.jar",
		HadoopClientAPIJarURL:     "hadoop-api.jar",
		HadoopClientRuntimeJarURL: "hadoop-runtime.jar",
		S3PrestoPluginJarURL:      "s3-presto.jar",
		FlinkParquetJarURL:        "flink-parquet.jar",
		FlinkJDBCConnectorJarURL:  "flink-jdbc.jar",
		HTTPCore5JarURL:           "httpcore5.jar",
		HTTPClient5JarURL:         "httpclient5.jar",
		HTTPCore5H2JarURL:         "httpcore5-h2.jar",
	}, flinkDeploymentTemplate: defaultTemplate, lakehouseFlinkDeploymentTemplate: lakehouseBatchTemplate}
	lakehouseJob := domain.SyncJob{
		ID:             "job-lakehouse",
		Name:           "dwd-to-ads",
		SourceID:       domain.LakehouseSourceID,
		TargetSourceID: domain.LakehouseSourceID,
		Resources: domain.ResourceSpec{
			TaskManagerReplicas: 1,
			Parallelism:         1,
		},
	}
	defaultJob := lakehouseJob
	defaultJob.SourceID = "src-mysql"

	lakehouseYAML := service.buildGeneratedFlinkDeployment(lakehouseJob)
	expectedSharedParts := []string{
		"- name: render-sql",
		"- name: fetch-deps",
		"runner.jar",
		"iceberg-runtime.jar",
		"iceberg-aws.jar",
		"mysql-connector-j.jar",
		"clickhouse-jdbc.jar",
		"flink-parquet.jar",
		"s3-presto.jar",
		"/rendered-sql/statements.sql",
	}
	for _, part := range expectedSharedParts {
		if !strings.Contains(lakehouseYAML, part) {
			t.Fatalf("lakehouse FlinkDeployment missing %q:\n%s", part, lakehouseYAML)
		}
	}
	if !strings.Contains(lakehouseYAML, `taskmanager.slot.timeout: "66 min"`) {
		t.Fatalf("lakehouse FlinkDeployment should use dedicated template content:\n%s", lakehouseYAML)
	}
	if strings.Contains(lakehouseYAML, `taskmanager.slot.timeout: "5 min"`) {
		t.Fatalf("lakehouse FlinkDeployment should not use default template marker:\n%s", lakehouseYAML)
	}

	defaultYAML := service.buildGeneratedFlinkDeployment(defaultJob)
	for _, part := range expectedSharedParts {
		if !strings.Contains(defaultYAML, part) {
			t.Fatalf("default FlinkDeployment missing %q:\n%s", part, defaultYAML)
		}
	}
	if !strings.Contains(defaultYAML, `taskmanager.slot.timeout: "5 min"`) {
		t.Fatalf("default FlinkDeployment should keep original template content:\n%s", defaultYAML)
	}
	if strings.Contains(defaultYAML, `taskmanager.slot.timeout: "66 min"`) {
		t.Fatalf("default FlinkDeployment should not use lakehouse template marker:\n%s", defaultYAML)
	}
}

func TestDefaultFlinkDeploymentDoesNotUseAccelerationRunner(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:           "lakehouse",
		KubernetesFlinkImage:          "flink:1.20",
		KubernetesFlinkSA:             "flink-sa",
		FetchDepsImage:                "busybox:latest",
		FlinkJarsPVC:                  "flink-jars",
		FlinkStateRoot:                "s3://flink-state/flink",
		S3Endpoint:                    "http://minio:9000",
		S3PathStyleAccess:             "true",
		S3AccessKey:                   "ak",
		S3SecretKey:                   "sk",
		FlinkRunnerJarURL:             "flink-sql-runner-example-1.2.0.jar",
		FlinkAccelerationRunnerJarURL: "lakehouse-acceleration-runner-ci.jar",
		IcebergRuntimeJarURL:          "iceberg-runtime.jar",
		IcebergAWSBundleJarURL:        "iceberg-aws.jar",
		MySQLDriverJarURL:             "mysql.jar",
		ClickHouseDriverJarURL:        "clickhouse.jar",
		ClickHouseFlinkJarURL:         "clickhouse-flink.jar",
		HadoopClientAPIJarURL:         "hadoop-api.jar",
		HadoopClientRuntimeJarURL:     "hadoop-runtime.jar",
		S3PrestoPluginJarURL:          "s3-presto.jar",
		FlinkParquetJarURL:            "flink-parquet.jar",
		FlinkJDBCConnectorJarURL:      "flink-jdbc.jar",
		HTTPCore5JarURL:               "httpcore5.jar",
		HTTPClient5JarURL:             "httpclient5.jar",
		HTTPCore5H2JarURL:             "httpcore5-h2.jar",
	}}
	job := domain.SyncJob{
		ID:       "job-default-runner-isolation",
		Name:     "mysql-to-lakehouse",
		SourceID: "src-mysql",
		Resources: domain.ResourceSpec{
			TaskManagerReplicas: 1,
			Parallelism:         1,
		},
	}

	got := service.buildGeneratedFlinkDeployment(job)
	required := []string{
		"download_if_missing \"${USRLIB_DIR}/flink-sql-runner-example.jar\"",
		"entryClass: org.apache.flink.examples.SqlRunner",
		"args:\n      - /rendered-sql/statements.sql",
		"USRLIB_DIR=${SHARED_ROOT}/usrlib",
		"subPath: usrlib",
	}
	for _, part := range required {
		if !strings.Contains(got, part) {
			t.Fatalf("default FlinkDeployment missing %q:\n%s", part, got)
		}
	}
	forbidden := []string{
		"lakehouse-acceleration-runner",
		"com.lakehouse.flink.acceleration.AccelerationSqlRunner",
		"args:\n      - /rendered-sql/config.yaml",
		"USRLIB_DIR=${SHARED_ROOT}/acceleration-usrlib",
		"subPath: acceleration-usrlib",
	}
	for _, part := range forbidden {
		if strings.Contains(got, part) {
			t.Fatalf("default FlinkDeployment should not contain %q:\n%s", part, got)
		}
	}
}

func TestAccelerationJobUsesDefaultSQLRunner(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:           "lakehouse",
		KubernetesFlinkImage:          "flink:1.20",
		KubernetesFlinkSA:             "flink-sa",
		FetchDepsImage:                "busybox:latest",
		FlinkJarsPVC:                  "flink-jars",
		FlinkStateRoot:                "s3://flink-state/flink",
		S3Endpoint:                    "http://minio:9000",
		S3PathStyleAccess:             "true",
		S3AccessKey:                   "ak",
		S3SecretKey:                   "sk",
		FlinkRunnerJarURL:             "flink-sql-runner-example-1.2.0.jar",
		FlinkAccelerationRunnerJarURL: "lakehouse-acceleration-runner-ci.jar",
		IcebergRuntimeJarURL:          "iceberg-runtime.jar",
		IcebergAWSBundleJarURL:        "iceberg-aws.jar",
		MySQLDriverJarURL:             "mysql.jar",
		ClickHouseDriverJarURL:        "clickhouse.jar",
		ClickHouseFlinkJarURL:         "clickhouse-flink.jar",
		HadoopClientAPIJarURL:         "hadoop-api.jar",
		HadoopClientRuntimeJarURL:     "hadoop-runtime.jar",
		S3PrestoPluginJarURL:          "s3-presto.jar",
		FlinkParquetJarURL:            "flink-parquet.jar",
		FlinkJDBCConnectorJarURL:      "flink-jdbc.jar",
		HTTPCore5JarURL:               "httpcore5.jar",
		HTTPClient5JarURL:             "httpclient5.jar",
		HTTPCore5H2JarURL:             "httpcore5-h2.jar",
	}}
	job := domain.SyncJob{
		ID:             "job-acceleration-default-runner",
		JobType:        domain.JobTypeAcceleration,
		Name:           "orders-acceleration",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "analytics",
		SourceTable:    "orders",
		TargetSourceID: "src-clickhouse",
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		SQLOverride: `version: v1
sqlFile: statements.sql
iceberg: {}
clickhouse: {}
sync: {}`,
		FlinkDeploymentOverride: `apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: legacy-acceleration
spec:
  job:
    jarURI: local:///opt/flink/usrlib/lakehouse-acceleration-runner.jar
    entryClass: com.lakehouse.flink.acceleration.AccelerationSqlRunner
    args:
      - /rendered-sql/config.yaml`,
		Resources: domain.ResourceSpec{
			TaskManagerReplicas: 1,
			Parallelism:         2,
		},
	}

	target := domain.SourceInstance{Type: domain.SourceTypeClickHouse, Protocol: string(domain.ClickHouseProtocolHTTP)}
	table := domain.SourceTable{Columns: []domain.SourceColumn{{Name: "order_id", DataType: "long", IsPrimaryKey: true}}}
	preview, err := service.Build(job, target, table)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	got := preview.FlinkDeploymentYAML
	required := []string{
		"download_if_missing \"${USRLIB_DIR}/flink-sql-runner-example.jar\"",
		"entryClass: org.apache.flink.examples.SqlRunner",
		"args:\n      - /rendered-sql/statements.sql",
	}
	for _, part := range required {
		if !strings.Contains(got, part) {
			t.Fatalf("acceleration FlinkDeployment missing %q:\n%s", part, got)
		}
	}
	forbidden := []string{
		"lakehouse-acceleration-runner",
		"com.lakehouse.flink.acceleration.AccelerationSqlRunner",
		"/rendered-sql/config.yaml",
	}
	for _, part := range forbidden {
		if strings.Contains(got, part) {
			t.Fatalf("acceleration FlinkDeployment should not contain %q:\n%s", part, got)
		}
	}
	if !strings.Contains(preview.SQL, "INSERT INTO default_catalog.default_database.ck_orders_sink") || strings.Contains(preview.SQL, "sqlFile: statements.sql") {
		t.Fatalf("acceleration SQL should ignore legacy runner config:\n%s", preview.SQL)
	}
}

func TestAccelerationJobDisablesIndependentCronJob(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{KubernetesNamespace: "lakehouse"}}
	job := domain.SyncJob{
		ID:             "job-acceleration-no-cron",
		JobType:        domain.JobTypeAcceleration,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "analytics",
		SourceTable:    "orders",
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		Schedule: domain.ScheduleSpec{
			Enabled: true,
			Cron:    "*/5 * * * *",
		},
	}
	target := domain.SourceInstance{Type: domain.SourceTypeClickHouse, Protocol: string(domain.ClickHouseProtocolHTTP)}
	table := domain.SourceTable{Columns: []domain.SourceColumn{{Name: "order_id", DataType: "long", IsPrimaryKey: true}}}

	preview, err := service.Build(job, target, table)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if strings.Contains(preview.CronJobYAML, "kind: CronJob") || !strings.Contains(preview.CronJobYAML, "CronJob disabled") {
		t.Fatalf("acceleration CronJob should be disabled:\n%s", preview.CronJobYAML)
	}
}

func TestLegacyAccelerationArtifactDetection(t *testing.T) {
	legacySQL := `version: v1
sqlFile: statements.sql
iceberg: {}
clickhouse: {}
sync: {}`
	if !shouldApplyJobAccelerationRunnerOverride(legacySQL) {
		t.Fatal("legacy acceleration runner config should be detected")
	}
	if !isLegacyAccelerationFlinkDeployment("entryClass: com.lakehouse.flink.acceleration.AccelerationSqlRunner") {
		t.Fatal("legacy acceleration FlinkDeployment should be detected")
	}
	if isLegacyAccelerationFlinkDeployment("entryClass: org.apache.flink.examples.SqlRunner\nargs:\n  - /rendered-sql/statements.sql") {
		t.Fatal("default SQL Runner deployment should not be treated as legacy acceleration")
	}
}

func TestDeprecatedLakehouseFlinkDeploymentTemplateDetection(t *testing.T) {
	if isDeprecatedLakehouseFlinkDeploymentTemplate(defaultFlinkDeploymentTemplate()) {
		t.Fatal("default FlinkDeployment template should not be treated as deprecated")
	}
	deprecatedTemplate := `
      initContainers:
        - name: fetch-lakehouse-deps
      job:
        args:
          - /sql-template/statements.sql
`
	if !isDeprecatedLakehouseFlinkDeploymentTemplate(deprecatedTemplate) {
		t.Fatal("old lightweight lakehouse template should be treated as deprecated")
	}
}

func TestBuildLakehouseToClickHouseSQLInjectsClickHouseSink(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-1778140309656169969",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "sync_sample_v2",
		SourceTable:    "origin_host_traffic_data",
		TargetSourceID: "src-clickhouse",
		TargetDatabase: "lakehouse_sync_sample_v2",
		TargetTable:    "origin_host_traffic_data",
		SQLMode:        domain.SQLModeCustom,
		SQLOverride: `INSERT INTO default_catalog.default_database.ck_job_1778140309656169969_origin_host_traffic_data_sink
SELECT id, name FROM lakehouse.sync_sample_v2.origin_host_traffic_data;`,
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeClickHouse,
		Protocol:     string(domain.ClickHouseProtocolHTTP),
		Host:         "clickhouse.example",
		Port:         8123,
		DatabaseName: "default",
		Username:     "data_analyzes",
		Password:     "secret",
	}
	targetTable := domain.SourceTable{
		DatabaseName: "lakehouse_sync_sample_v2",
		TableName:    "origin_host_traffic_data",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "UInt64"},
			{Name: "name", DataType: "LowCardinality(String)"},
			{Name: "created_at", DataType: "DateTime64(3)"},
		},
	}

	sql, err := service.buildSQL(job, source, targetTable)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	expectedParts := []string{
		"CREATE CATALOG lakehouse WITH",
		"DROP TABLE IF EXISTS default_catalog.default_database.ck_job_1778140309656169969_origin_host_traffic_data_sink;",
		"CREATE TABLE default_catalog.default_database.ck_job_1778140309656169969_origin_host_traffic_data_sink",
		"`id` DECIMAL(20, 0)",
		"`name` STRING",
		"`created_at` TIMESTAMP(3)",
		"'url' = 'jdbc:clickhouse://clickhouse.example:8123/lakehouse_sync_sample_v2?compress=0&decompress=0'",
		"'table-name' = 'origin_host_traffic_data'",
		"'driver' = 'com.clickhouse.jdbc.ClickHouseDriver'",
		"'sink.buffer-flush.max-rows' = '10000'",
		"'sink.buffer-flush.interval' = '5s'",
		"'sink.max-retries' = '10'",
		"USE CATALOG lakehouse;",
		"USE sync_sample_v2;",
		"INSERT INTO default_catalog.default_database.ck_job_1778140309656169969_origin_host_traffic_data_sink",
	}
	for _, part := range expectedParts {
		if !strings.Contains(sql, part) {
			t.Fatalf("lakehouse to ClickHouse SQL missing %q:\n%s", part, sql)
		}
	}
}

func TestBuildLakehouseToClickHouseSQLUsesClickHouseTargetColumns(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-ck-target-columns",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "business_data_agg",
		SourceTable:    "ads_traffic_data_ninght_high_mf",
		TargetSourceID: "src-clickhouse",
		TargetDatabase: "business_data_agg",
		TargetTable:    "ads_traffic_data_ninght_high_mf",
		SQLMode:        domain.SQLModeCustom,
		SQLOverride: `INSERT INTO default_catalog.default_database.ck_ads_traffic_data_ninght_high_mf_sink
SELECT ftimestmp_month, timestmp_day, netsentspeed_g, recv
FROM lakehouse.business_data_agg.ads_traffic_data_ninght_high_mf;`,
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeClickHouse,
		Protocol:     string(domain.ClickHouseProtocolHTTP),
		Host:         "clickhouse.example.com",
		Port:         31620,
		DatabaseName: "default",
		Username:     "admin",
		Password:     "secret",
	}
	targetTable := domain.SourceTable{
		DatabaseName: "business_data_agg",
		TableName:    "ads_traffic_data_ninght_high_mf",
		Columns: []domain.SourceColumn{
			{Name: "ftimestmp_month", DataType: "String"},
			{Name: "timestmp_day", DataType: "DateTime"},
			{Name: "netsentspeed_g", DataType: "Float64"},
			{Name: "recv", DataType: "UInt64"},
		},
	}

	sql, err := service.buildSQL(job, source, targetTable)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	expectedParts := []string{
		"DROP TABLE IF EXISTS default_catalog.default_database.ck_ads_traffic_data_ninght_high_mf_sink;",
		"CREATE TABLE default_catalog.default_database.ck_ads_traffic_data_ninght_high_mf_sink",
		"`ftimestmp_month` STRING",
		"`timestmp_day` TIMESTAMP(3)",
		"`netsentspeed_g` DOUBLE",
		"`recv` DECIMAL(20, 0)",
		"'url' = 'jdbc:clickhouse://clickhouse.example.com:31620/business_data_agg?compress=0&decompress=0'",
		"'table-name' = 'ads_traffic_data_ninght_high_mf'",
		"INSERT INTO default_catalog.default_database.ck_ads_traffic_data_ninght_high_mf_sink",
	}
	for _, part := range expectedParts {
		if !strings.Contains(sql, part) {
			t.Fatalf("lakehouse to ClickHouse SQL missing %q:\n%s", part, sql)
		}
	}
	if count := strings.Count(sql, "CREATE TABLE default_catalog.default_database.ck_ads_traffic_data_ninght_high_mf_sink"); count != 1 {
		t.Fatalf("managed sink DDL should be injected once, got %d:\n%s", count, sql)
	}
}

func TestBuildLakehouseToLakehouseSQLInjectsOnlyCatalog(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-lakehouse-copy",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "source_table",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "dwd",
		TargetTable:    "target_table",
		SQLMode:        domain.SQLModeTemplate,
	}

	sql, err := service.buildSQL(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}
	expectedParts := []string{
		"CREATE CATALOG lakehouse WITH",
		"USE CATALOG lakehouse;",
		"USE ods;",
		"INSERT INTO `lakehouse`.`dwd`.`target_table`",
		"FROM `lakehouse`.`ods`.`source_table`",
	}
	for _, part := range expectedParts {
		if !strings.Contains(sql, part) {
			t.Fatalf("lakehouse to lakehouse SQL missing %q:\n%s", part, sql)
		}
	}
	forbiddenParts := []string{
		"jdbc:mysql://",
		"jdbc:clickhouse://",
		"_snapshot",
		"_ck_sink",
	}
	for _, part := range forbiddenParts {
		if strings.Contains(sql, part) {
			t.Fatalf("lakehouse to lakehouse SQL should not contain external connector part %q:\n%s", part, sql)
		}
	}
}

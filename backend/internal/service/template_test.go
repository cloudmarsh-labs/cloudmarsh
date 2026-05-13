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

	sql := service.buildManagedSourceBootstrapSQL(source, table, "job_origin_snapshot")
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

	sql := service.buildManagedSourceBootstrapSQL(source, table, "mysql_orders_snapshot")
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
	if count := strings.Count(yaml, `value: "CST-8"`); count != 2 {
		t.Fatalf("generated FlinkDeployment should set CST-8 on both busybox init containers, got %d:\n%s", count, yaml)
	}
}

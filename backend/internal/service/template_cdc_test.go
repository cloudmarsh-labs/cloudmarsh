package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestBuildMySQLCDCSQLUsesOfficialStartupOptions(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-cdc-orders",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "ods",
		TargetTable:    "ods_orders_cdc_mf",
		SyncMode:       domain.SyncModeCDC,
		CDC: domain.CDCConfig{
			Enabled:                true,
			StartupMode:            domain.CDCStartupModeTimestamp,
			StartupTimestampMillis: "1780588800000",
			ServerID:               "15400-15499",
			ServerTimeZone:         "Asia/Shanghai",
		},
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example",
		Port:         3306,
		DatabaseName: "orders",
		Username:     "sync",
		Password:     "secret",
	}
	table := domain.SourceTable{
		TableName:  "orders",
		PrimaryKey: "id",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint", IsPrimaryKey: true},
			{Name: "amount", DataType: "decimal(12,2)"},
			{Name: "updated_at", DataType: "datetime"},
		},
	}

	sql, err := service.buildMySQLCDCSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildMySQLCDCSQL() error = %v", err)
	}

	for _, want := range []string{
		"'connector' = 'mysql-cdc'",
		"'scan.startup.mode' = 'timestamp'",
		"'scan.startup.timestamp-millis' = '1780588800000'",
		"'server-id' = '15400-15499'",
		"PRIMARY KEY (`id`) NOT ENFORCED",
		"'write.upsert.enabled' = 'true'",
		"INSERT INTO `ods_orders_cdc_mf`",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("generated CDC SQL missing %q:\n%s", want, sql)
		}
	}
}

func TestBuildMySQLCDCSQLRequiresPrimaryKey(t *testing.T) {
	service := &ArtifactTemplateService{}
	_, err := service.buildMySQLCDCSQL(
		domain.SyncJob{SyncMode: domain.SyncModeCDC},
		domain.SourceInstance{Type: domain.SourceTypeMySQL},
		domain.SourceTable{TableName: "no_pk", Columns: []domain.SourceColumn{{Name: "id", DataType: "bigint"}}},
	)
	if err == nil || !strings.Contains(err.Error(), "主键") {
		t.Fatalf("buildMySQLCDCSQL() error = %v, want primary key error", err)
	}
}

func TestGeneratedCDCDeploymentInjectsConnectorAndStreamingMode(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:       "lakehouse-platform",
		KubernetesFlinkImage:      "flink:1.20.3",
		KubernetesFlinkSA:         "flink-sa",
		FlinkStateRoot:            "s3://flink-state/flink",
		S3Endpoint:                "http://minio:9000",
		S3PathStyleAccess:         "true",
		S3AccessKey:               "access",
		S3SecretKey:               "secret",
		FlinkJarsPVC:              "flink-jars-pvc",
		FetchDepsImage:            "busybox:latest",
		FlinkRunnerJarURL:         "runner.jar",
		IcebergRuntimeJarURL:      "iceberg-runtime.jar",
		IcebergAWSBundleJarURL:    "iceberg-aws.jar",
		MySQLDriverJarURL:         "mysql-driver.jar",
		ClickHouseDriverJarURL:    "clickhouse.jar",
		ClickHouseFlinkJarURL:     "clickhouse-flink.jar",
		HadoopClientAPIJarURL:     "hadoop-api.jar",
		HadoopClientRuntimeJarURL: "hadoop-runtime.jar",
		S3PrestoPluginJarURL:      "s3-presto.jar",
		FlinkParquetJarURL:        "parquet.jar",
		FlinkJDBCConnectorJarURL:  "jdbc.jar",
		FlinkMySQLCDCJarURL:       "mysql-cdc.jar",
		HTTPCore5JarURL:           "httpcore5.jar",
		HTTPClient5JarURL:         "httpclient5.jar",
		HTTPCore5H2JarURL:         "httpcore5-h2.jar",
	}}
	job := domain.SyncJob{
		ID:       "job-cdc-orders",
		Name:     "orders-cdc",
		SyncMode: domain.SyncModeCDC,
		Resources: domain.ResourceSpec{
			TaskManagerReplicas: 1,
			Parallelism:         1,
		},
	}

	yaml := service.buildGeneratedFlinkDeployment(job)
	for _, want := range []string{
		"execution.runtime-mode: STREAMING",
		`download_if_missing "${COREJARS_DIR}/flink-sql-connector-mysql-cdc.jar" "mysql-cdc.jar"`,
		"mountPath: /opt/flink/lib/flink-sql-connector-mysql-cdc.jar",
	} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("generated CDC FlinkDeployment missing %q:\n%s", want, yaml)
		}
	}
}

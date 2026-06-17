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
		SourceID:       "src-mysql",
		TargetSourceID: domain.LakehouseSourceID,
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
			{Name: "buyer_name", DataType: "varchar(64)", Comment: "buyer display name"},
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
		"PRIMARY KEY (`id`, `dt`) NOT ENFORCED",
		"PARTITIONED BY (`dt`)",
		"TRIM(CAST(`buyer_name` AS STRING)) AS `buyer_name`",
		"-- lakehouse-platform metadata:start",
		"ALTER TABLE `ods_orders_cdc_mf` MODIFY (",
		"`buyer_name` STRING COMMENT 'buyer display name'",
		"-- lakehouse-platform metadata:end",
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

func TestBuildCustomCDCSQLKeepsManagedBootstrap(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-cdc-collector",
		SourceID:       "src-mysql",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "ods",
		TargetTable:    "new_collector",
		SyncMode:       domain.SyncModeCDC,
		SQLMode:        domain.SQLModeCustom,
		SQLOverride: `CREATE TABLE IF NOT EXISTS ` + "`new_collector`" + ` (
  ` + "`server`" + ` STRING,
  ` + "`timestmp`" + ` TIMESTAMP(3),
  PRIMARY KEY (` + "`server`" + `, ` + "`timestmp`" + `) NOT ENFORCED
) WITH (
  'format-version' = '2',
  'write.upsert.enabled' = 'true'
);

INSERT INTO ` + "`new_collector`" + `
SELECT ` + "`server`" + `, ` + "`timestmp`" + `
FROM default_catalog.default_database.job_cdc_collector_collector_cdc;`,
		CDC: domain.CDCConfig{
			Enabled:        true,
			StartupMode:    domain.CDCStartupModeLatestOffset,
			ServerID:       "15400-15499",
			ServerTimeZone: "Asia/Shanghai",
		},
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
		TableName:  "collector",
		PrimaryKey: "server,timestmp",
		Columns: []domain.SourceColumn{
			{Name: "server", DataType: "varchar", IsPrimaryKey: true},
			{Name: "timestmp", DataType: "datetime", IsPrimaryKey: true},
		},
	}

	sql, err := service.buildSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildSQL() error = %v", err)
	}

	for _, want := range []string{
		"-- lakehouse-platform bootstrap:start",
		"CREATE CATALOG lakehouse WITH",
		"'connector' = 'mysql-cdc'",
		"CREATE TABLE default_catalog.default_database.job_cdc_collector_collector_cdc",
		"USE CATALOG lakehouse;",
		"USE ods;",
		"CREATE TABLE IF NOT EXISTS `new_collector`",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("custom CDC SQL missing %q:\n%s", want, sql)
		}
	}
}

func TestBuildMongoDBCDCSQLUsesHostsAndConnectionOptions(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-mongo-cdc",
		TargetCatalog:  "lakehouse",
		SourceID:       "src-mongo",
		TargetSourceID: domain.LakehouseSourceID,
		TargetDatabase: "ods",
		TargetTable:    "ods_accounts_mf",
		SyncMode:       domain.SyncModeCDC,
		CDC: domain.CDCConfig{
			Enabled:                true,
			StartupMode:            domain.CDCStartupModeTimestamp,
			StartupTimestampMillis: "1780588800000",
		},
	}
	source := domain.SourceInstance{
		Type:              domain.SourceTypeMongoDB,
		Protocol:          "mongodb",
		Host:              "mongo-a.example.com:3717,mongo-b.example.com:3717",
		DatabaseName:      "business",
		Username:          "readonly",
		Password:          "secret",
		ConnectionOptions: "authSource=admin&replicaSet=mgset-87256647",
	}
	table := domain.SourceTable{
		TableName:  "accounts",
		PrimaryKey: "_id",
		Columns: []domain.SourceColumn{
			{Name: "_id", DataType: "objectid", IsPrimaryKey: true},
			{Name: "server_id", DataType: "string", Comment: "server id"},
			{Name: "updated_at", DataType: "datetime"},
		},
	}

	sql, err := service.buildMongoDBCDCSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildMongoDBCDCSQL() error = %v", err)
	}

	for _, want := range []string{
		"'connector' = 'mongodb-cdc'",
		"'hosts' = 'mongo-a.example.com:3717,mongo-b.example.com:3717'",
		"'database' = 'business'",
		"'collection' = 'accounts'",
		"'connection.options' = 'authSource=admin&replicaSet=mgset-87256647'",
		"'scan.startup.mode' = 'timestamp'",
		"'scan.startup.timestamp-millis' = '1780588800000'",
		"PRIMARY KEY (`_id`, `dt`) NOT ENFORCED",
		"PARTITIONED BY (`dt`)",
		"TRIM(CAST(`server_id` AS STRING)) AS `server_id`",
		"-- lakehouse-platform metadata:start",
		"`server_id` STRING COMMENT 'server id'",
		"-- lakehouse-platform metadata:end",
		"'write.upsert.enabled' = 'true'",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("generated MongoDB CDC SQL missing %q:\n%s", want, sql)
		}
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

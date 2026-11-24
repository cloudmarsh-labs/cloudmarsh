package service

import (
	"strings"
	"testing"
	"time"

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

func TestBuildMySQLCDCSQLUsesTableDatabase(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		TargetCatalog:  "lakehouse",
		TargetDatabase: "ods",
		TargetTable:    "ods_orders_cdc",
		SyncMode:       domain.SyncModeCDC,
		CDC: domain.CDCConfig{
			Enabled:        true,
			StartupMode:    domain.CDCStartupModeLatestOffset,
			ServerTimeZone: "Asia/Shanghai",
		},
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example",
		Port:         3306,
		DatabaseName: "default_db",
		Username:     "sync",
		Password:     "secret",
	}
	table := domain.SourceTable{
		DatabaseName: "traffic",
		TableName:    "orders",
		PrimaryKey:   "id",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint", IsPrimaryKey: true},
		},
	}

	sql, err := service.buildMySQLCDCSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildMySQLCDCSQL() error = %v", err)
	}
	if !strings.Contains(sql, "'database-name' = 'traffic'") {
		t.Fatalf("generated CDC SQL should use table database:\n%s", sql)
	}
	if strings.Contains(sql, "'database-name' = 'default_db'") {
		t.Fatalf("generated CDC SQL should not use source default database:\n%s", sql)
	}
	if !strings.Contains(sql, "CAST('mysql.traffic.orders' AS STRING) AS data_source") {
		t.Fatalf("generated CDC SQL should label actual source database:\n%s", sql)
	}
}

func TestBuildCDCYAMLUsesValidatedIcebergRestCatalogOptions(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		AmoroRestURI:      "http://amoro-rest:1630/api/iceberg/rest",
		AmoroWarehouse:    "catalog-amoro",
		AmoroUsername:     "admin",
		AmoroPassword:     "amoro-secret",
		S3Endpoint:        "http://minio:9000",
		S3PathStyleAccess: "true",
		S3AccessKey:       "ak",
		S3SecretKey:       "sk",
	}}
	job := domain.SyncJob{
		ID:             "job-cdc-yaml",
		Name:           "servers-cdc-yaml",
		JobType:        domain.JobTypeCDCYAML,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "test_database",
		TargetTable:    "test_tables_11",
		CDC: domain.CDCConfig{
			StartupMode:    domain.CDCStartupModeInitial,
			ServerTimeZone: "Asia/Shanghai",
		},
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			ServerID:             "5400-5499",
			SchemaEvolution:      domain.CDCYAMLSchemaEvolutionLenient,
			IcebergFormatVersion: "2",
		},
		Resources: domain.ResourceSpec{Parallelism: 1},
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example.com",
		Port:         3306,
		DatabaseName: "sample",
		Username:     "readonly",
		Password:     "mysql-secret",
	}
	table := domain.SourceTable{
		DatabaseName: "sample",
		TableName:    "servers",
		PrimaryKey:   "id",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint", IsPrimaryKey: true},
			{Name: "hostname", DataType: "varchar(255)"},
		},
	}

	yaml, err := service.buildCDCYAML(job, source, table)
	if err != nil {
		t.Fatalf("buildCDCYAML() error = %v", err)
	}

	for _, want := range []string{
		`treat-tinyint1-as-boolean.enabled: "false"`,
		`catalog.properties.catalog-impl: org.apache.iceberg.rest.RESTCatalog`,
		`catalog.properties.uri: "http://amoro-rest:1630/api/iceberg/rest"`,
		`catalog.properties.rest.auth.basic.username: "admin"`,
		`catalog.properties.s3.path-style-access: "true"`,
		`table.properties.format-version: "2"`,
		`table.properties.write.upsert.enabled: "true"`,
		`transform.decimal.precision.mode: UP_TO_38`,
		`sink-table: "test_database.test_tables_11"`,
	} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("generated CDC YAML missing %q:\n%s", want, yaml)
		}
	}
	for _, forbidden := range []string{
		`catalog-name:`,
		`catalog.properties.catalog-type:`,
		`catalog.properties.type: iceberg`,
		"\n  format-version:",
	} {
		if strings.Contains(yaml, forbidden) {
			t.Fatalf("generated CDC YAML should not contain %q:\n%s", forbidden, yaml)
		}
	}
}

func TestBuildCDCYAMLUsesSpecificOffsetStartupOptions(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		AmoroRestURI:      "http://amoro-rest",
		AmoroWarehouse:    "catalog-amoro",
		AmoroUsername:     "admin",
		AmoroPassword:     "amoro-secret",
		S3Endpoint:        "http://minio:9000",
		S3PathStyleAccess: "true",
		S3AccessKey:       "ak",
		S3SecretKey:       "sk",
	}}
	job := domain.SyncJob{
		ID:             "job-cdc-yaml-offset",
		Name:           "servers-cdc-yaml-offset",
		JobType:        domain.JobTypeCDCYAML,
		TargetDatabase: "test_database",
		TargetTable:    "servers",
		CDC: domain.CDCConfig{
			StartupMode:       domain.CDCStartupModeSpecificOffset,
			StartupOffsetFile: "mysql-bin.000123",
			StartupOffsetPos:  "456789",
			ServerTimeZone:    "Asia/Shanghai",
		},
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			ServerID:             "5400-5499",
			SchemaEvolution:      domain.CDCYAMLSchemaEvolutionLenient,
			IcebergFormatVersion: "2",
		},
		Resources: domain.ResourceSpec{Parallelism: 1},
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example",
		Port:         3306,
		DatabaseName: "sample",
		Username:     "readonly",
		Password:     "mysql-secret",
	}
	table := domain.SourceTable{
		DatabaseName: "sample",
		TableName:    "servers",
		PrimaryKey:   "id",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint", IsPrimaryKey: true},
		},
	}

	yaml, err := service.buildCDCYAML(job, source, table)
	if err != nil {
		t.Fatalf("buildCDCYAML() error = %v", err)
	}

	for _, want := range []string{
		`scan.startup.mode: "specific-offset"`,
		`scan.startup.specific-offset.file: "mysql-bin.000123"`,
		`scan.startup.specific-offset.pos: "456789"`,
	} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("generated CDC YAML missing %q:\n%s", want, yaml)
		}
	}
}

func TestBuildCDCYAMLIncludesTransformProjectionAndOptionalKeys(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		AmoroRestURI:      "http://amoro-rest",
		AmoroWarehouse:    "catalog-amoro",
		AmoroUsername:     "admin",
		AmoroPassword:     "amoro-secret",
		S3Endpoint:        "http://minio:9000",
		S3PathStyleAccess: "true",
		S3AccessKey:       "ak",
		S3SecretKey:       "sk",
	}}
	job := domain.SyncJob{
		ID:             "job-cdc-yaml-transform",
		Name:           "collector-cdc-yaml",
		JobType:        domain.JobTypeCDCYAML,
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "collector",
		CDC: domain.CDCConfig{
			StartupMode:    domain.CDCStartupModeLatestOffset,
			ServerTimeZone: "Asia/Shanghai",
		},
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			ServerID:                      "5400-5499",
			SchemaEvolution:               domain.CDCYAMLSchemaEvolutionEvolve,
			IcebergFormatVersion:          "2",
			TransformFilterEnabled:        true,
			TransformFilter:               "server IS NOT NULL AND server <> '' AND timestmp IS NOT NULL",
			TransformPrimaryKeysEnabled:   true,
			TransformPrimaryKeys:          []string{"server", "timestmp", "dt"},
			TransformPartitionKeysEnabled: true,
			TransformPartitionKeys:        []string{"dt"},
			TransformPartitionExpressions: []domain.CDCYAMLPartitionExpr{
				{Field: "dt", Expression: "DATE_FORMAT(timestmp, 'yyyy-MM-dd')"},
			},
		},
		Resources: domain.ResourceSpec{Parallelism: 1},
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example",
		Port:         3306,
		DatabaseName: "sample",
		Username:     "readonly",
		Password:     "mysql-secret",
	}
	table := domain.SourceTable{
		DatabaseName: "sample",
		TableName:    "collector",
		PrimaryKey:   "server,timestmp",
		Columns: []domain.SourceColumn{
			{Name: "server", DataType: "varchar(255)", IsPrimaryKey: true},
			{Name: "timestmp", DataType: "datetime", IsPrimaryKey: true},
			{Name: "netsentspeed", DataType: "double"},
		},
	}

	yaml, err := service.buildCDCYAML(job, source, table)
	if err != nil {
		t.Fatalf("buildCDCYAML() error = %v", err)
	}

	for _, want := range []string{
		`transform:`,
		`  - source-table: "sample.collector"`,
		`projection: "*, 'mysql.sample.collector' AS data_source`,
		`localtimestamp AS ingest_ts`,
		`'CDC' AS cdc_op`,
		`DATE_FORMAT(localtimestamp, 'yyyyMMddHHmmss') AS batch_id`,
		"DATE_FORMAT(timestmp, 'yyyy-MM-dd') AS dt",
		`filter: "server IS NOT NULL AND server <> '' AND timestmp IS NOT NULL"`,
		`primary-keys: "server, timestmp, dt"`,
		`partition-keys: "dt"`,
	} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("generated CDC YAML missing %q:\n%s", want, yaml)
		}
	}
}

func TestBuildCDCYAMLUsesSameNamePatternRouteForMultipleSourceTables(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		AmoroRestURI:      "http://amoro-rest",
		AmoroWarehouse:    "catalog-amoro",
		AmoroUsername:     "admin",
		AmoroPassword:     "amoro-secret",
		S3Endpoint:        "http://minio:9000",
		S3PathStyleAccess: "true",
		S3AccessKey:       "ak",
		S3SecretKey:       "sk",
	}}
	job := domain.SyncJob{
		ID:             "job-cdc-yaml-multi",
		Name:           "multi-cdc-yaml",
		JobType:        domain.JobTypeCDCYAML,
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "collector",
		CDC: domain.CDCConfig{
			StartupMode:    domain.CDCStartupModeLatestOffset,
			ServerTimeZone: "Asia/Shanghai",
		},
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			ServerID:           "5400-5499",
			RouteMode:          domain.CDCYAMLRouteSameName,
			SourceTableIDs:     []string{"tbl-collector", "tbl-servers"},
			SourceTablePattern: "collector|servers",
		},
		Resources: domain.ResourceSpec{Parallelism: 1},
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example",
		Port:         3306,
		DatabaseName: "sample",
		Username:     "readonly",
		Password:     "mysql-secret",
	}
	table := domain.SourceTable{
		DatabaseName: "sample",
		TableName:    "collector",
		PrimaryKey:   "id",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint", IsPrimaryKey: true},
		},
	}

	yaml, err := service.buildCDCYAML(job, source, table)
	if err != nil {
		t.Fatalf("buildCDCYAML() error = %v", err)
	}

	for _, want := range []string{
		`tables: "sample.(collector|servers)"`,
		`source-table: "sample.(collector|servers)"`,
		`projection: "*, 'mysql.' || __namespace_name__ || '.' || __table_name__ AS data_source`,
		`sink-table: "mysql_sync_sample.<>"`,
		`replace-symbol: "<>"`,
	} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("generated CDC YAML missing %q:\n%s", want, yaml)
		}
	}
}

func TestBuildCDCYAMLUsesPerTableTransformsForMultipleSourceTables(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		AmoroRestURI:      "http://amoro-rest",
		AmoroWarehouse:    "catalog-amoro",
		AmoroUsername:     "admin",
		AmoroPassword:     "amoro-secret",
		S3Endpoint:        "http://minio:9000",
		S3PathStyleAccess: "true",
		S3AccessKey:       "ak",
		S3SecretKey:       "sk",
	}}
	tables := []domain.SourceTable{
		{
			ID:           "tbl-order",
			DatabaseName: "retail_core",
			TableName:    "trade_order",
			PrimaryKey:   "id",
			Columns: []domain.SourceColumn{
				{Name: "id", DataType: "bigint", IsPrimaryKey: true},
				{Name: "store_id", DataType: "bigint"},
				{Name: "updated_at", DataType: "datetime"},
				{Name: "pay_amount", DataType: "decimal(18,2)"},
			},
		},
		{
			ID:           "tbl-order-item",
			DatabaseName: "retail_core",
			TableName:    "trade_order_item",
			PrimaryKey:   "item_id",
			Columns: []domain.SourceColumn{
				{Name: "item_id", DataType: "bigint", IsPrimaryKey: true},
				{Name: "order_id", DataType: "bigint"},
				{Name: "sku_id", DataType: "bigint"},
				{Name: "updated_at", DataType: "datetime"},
			},
		},
	}
	job := domain.SyncJob{
		ID:             "job-cdc-yaml-per-table",
		Name:           "retail-trade-cdc",
		JobType:        domain.JobTypeCDCYAML,
		SourceTableID:  tables[0].ID,
		TargetDatabase: "ods",
		TargetTable:    "trade_order",
		CDC: domain.CDCConfig{
			StartupMode:    domain.CDCStartupModeLatestOffset,
			ServerTimeZone: "Asia/Shanghai",
			TableTransforms: []domain.CDCYAMLTableTransform{
				{
					SourceTableID: tables[0].ID,
					PrimaryKeys:   []string{"store_id", "id"},
					PartitionKeys: []string{"dt"},
					PartitionExpressions: []domain.CDCYAMLPartitionExpr{
						{Field: "dt", Expression: "DATE_FORMAT(updated_at, 'yyyy-MM-dd')"},
					},
					Filter: "pay_amount > 0",
				},
				{
					SourceTableID: tables[1].ID,
					PrimaryKeys:   []string{"order_id", "sku_id"},
					PartitionKeys: []string{"updated_at"},
				},
			},
		},
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			ServerID:           "6101-6200",
			RouteMode:          domain.CDCYAMLRouteSameName,
			SourceTableIDs:     []string{tables[0].ID, tables[1].ID},
			SourceTablePattern: "trade_order|trade_order_item",
		},
		Resources: domain.ResourceSpec{Parallelism: 2},
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example",
		Port:         3306,
		DatabaseName: "retail_core",
		Username:     "readonly",
		Password:     "mysql-secret",
	}

	yaml, err := service.buildCDCYAMLForTables(job, source, tables)
	if err != nil {
		t.Fatalf("buildCDCYAMLForTables() error = %v", err)
	}

	for _, want := range []string{
		`  - source-table: "retail_core.trade_order"`,
		`filter: "pay_amount > 0"`,
		`primary-keys: "store_id, id"`,
		`partition-keys: "dt"`,
		"DATE_FORMAT(updated_at, 'yyyy-MM-dd') AS dt",
		`  - source-table: "retail_core.trade_order_item"`,
		`primary-keys: "order_id, sku_id"`,
		`partition-keys: "updated_at"`,
		`sink-table: "ods.<>"`,
	} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("generated CDC YAML missing %q:\n%s", want, yaml)
		}
	}
	if strings.Contains(yaml, `source-table: "retail_core.(trade_order|trade_order_item)"\n    projection:`) {
		t.Fatalf("per-table transforms must not use one shared pattern transform:\n%s", yaml)
	}
}

func TestNormalizeCDCYAMLTableTransformsValidatesEachSourceTable(t *testing.T) {
	tables := []domain.SourceTable{
		{
			ID:        "tbl-order",
			TableName: "trade_order",
			Columns: []domain.SourceColumn{
				{Name: "id"},
				{Name: "updated_at"},
			},
		},
	}

	transforms, err := normalizeCDCYAMLTableTransforms([]domain.CDCYAMLTableTransform{
		{
			SourceTableID: tables[0].ID,
			PrimaryKeys:   []string{"id", "ID"},
			PartitionKeys: []string{"dt"},
			PartitionExpressions: []domain.CDCYAMLPartitionExpr{
				{Field: "dt", Expression: "DATE_FORMAT(updated_at, 'yyyy-MM-dd')"},
			},
		},
	}, tables)
	if err != nil {
		t.Fatalf("normalizeCDCYAMLTableTransforms() error = %v", err)
	}
	if len(transforms) != 1 || strings.Join(transforms[0].PrimaryKeys, ",") != "id" {
		t.Fatalf("normalized transforms = %#v", transforms)
	}

	_, err = normalizeCDCYAMLTableTransforms([]domain.CDCYAMLTableTransform{
		{SourceTableID: tables[0].ID, PrimaryKeys: []string{"missing"}},
	}, tables)
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("invalid field error = %v", err)
	}
}

func TestLegacyCDCYAMLTableTransformsRespectEnabledFlags(t *testing.T) {
	config := domain.CDCYAMLJobConfig{
		SourceTableIDs:                []string{"tbl-order"},
		TransformFilterEnabled:        true,
		TransformFilter:               "  status = 'PAID'  ",
		TransformPrimaryKeysEnabled:   false,
		TransformPrimaryKeys:          []string{"stale_id"},
		TransformPartitionKeysEnabled: false,
		TransformPartitionKeys:        []string{"stale_dt"},
		TransformPartitionExpressions: []domain.CDCYAMLPartitionExpr{{Field: "stale_dt", Expression: "updated_at"}},
		TransformPartitionField:       "stale_dt",
		TransformPartitionSourceField: "updated_at",
	}

	transforms := legacyCDCYAMLTableTransforms(config)
	if len(transforms) != 1 {
		t.Fatalf("legacy transforms count = %d, want 1", len(transforms))
	}
	if len(transforms[0].PrimaryKeys) != 0 || len(transforms[0].PartitionKeys) != 0 || len(transforms[0].PartitionExpressions) != 0 {
		t.Fatalf("disabled legacy rules must not be migrated: %+v", transforms[0])
	}
	if transforms[0].Filter != "status = 'PAID'" {
		t.Fatalf("legacy filter = %q, want trimmed filter", transforms[0].Filter)
	}
}

func TestNormalizeCDCYAMLTransformDropsInvalidFields(t *testing.T) {
	now := time.Now()
	job := domain.SyncJob{
		ID:            "job-cdc-yaml-normalize",
		TenantID:      "tenant-platform",
		ResourceScope: domain.ResourceScopePlatformInternal,
		SourceTableID: "table-collector",
	}
	table := domain.SourceTable{
		Columns: []domain.SourceColumn{
			{Name: "server"},
			{Name: "timestmp"},
		},
	}

	config := normalizeCDCYAMLConfigInput(domain.CDCYAMLJobConfig{
		TransformFilterEnabled:        true,
		TransformFilter:               "  timestmp IS NOT NULL  ",
		TransformPrimaryKeysEnabled:   true,
		TransformPrimaryKeys:          []string{"server", "missing", "DT", "server"},
		TransformPartitionKeysEnabled: true,
		TransformPartitionKeys:        []string{"missing"},
		TransformPartitionExpressions: []domain.CDCYAMLPartitionExpr{
			{Field: "dt", Expression: "DATE_FORMAT(timestmp, 'yyyy-MM-dd')"},
			{Field: "broken name", Expression: "timestmp"},
			{Field: "month_dt", Expression: "  "},
		},
	}, job, table, nil, now)

	if config.TransformFilter != "timestmp IS NOT NULL" {
		t.Fatalf("filter was not trimmed: %q", config.TransformFilter)
	}
	if got, want := strings.Join(config.TransformPrimaryKeys, ","), "server,dt"; got != want {
		t.Fatalf("primary keys = %q, want %q", got, want)
	}
	if config.TransformPartitionKeysEnabled {
		t.Fatalf("invalid partition keys should disable partition output: %#v", config.TransformPartitionKeys)
	}
	if got, want := len(config.TransformPartitionExpressions), 1; got != want {
		t.Fatalf("partition expressions count = %d, want %d: %#v", got, want, config.TransformPartitionExpressions)
	}
	if config.TransformPartitionExpressions[0].Field != "dt" {
		t.Fatalf("partition expression should survive partition key cleanup: %#v", config.TransformPartitionExpressions)
	}
}

func TestNormalizeCDCYAMLTransformKeepsSourcePartitionKeyWithoutExpression(t *testing.T) {
	now := time.Now()
	job := domain.SyncJob{
		ID:            "job-cdc-yaml-source-partition",
		TenantID:      "tenant-platform",
		ResourceScope: domain.ResourceScopePlatformInternal,
		SourceTableID: "table-collector",
	}
	table := domain.SourceTable{
		Columns: []domain.SourceColumn{
			{Name: "server"},
			{Name: "timestmp"},
		},
	}

	config := normalizeCDCYAMLConfigInput(domain.CDCYAMLJobConfig{
		TransformPartitionKeysEnabled: true,
		TransformPartitionKeys:        []string{"timestmp"},
	}, job, table, nil, now)

	if !config.TransformPartitionKeysEnabled {
		t.Fatalf("source-field partition key should stay enabled")
	}
	if got, want := strings.Join(config.TransformPartitionKeys, ","), "timestmp"; got != want {
		t.Fatalf("partition keys = %q, want %q", got, want)
	}
	if len(config.TransformPartitionExpressions) != 0 {
		t.Fatalf("source-field partition should not require expressions: %#v", config.TransformPartitionExpressions)
	}
}

func TestGeneratedCDCYAMLFlinkDeploymentUsesSharedLibClasspathForCDCDist(t *testing.T) {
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
		FlinkCDCDistJarURL:            "cdc-dist.jar",
		FlinkCDCPipelineMySQLJarURL:   "cdc-mysql.jar",
		FlinkCDCPipelineIcebergJarURL: "cdc-iceberg.jar",
		IcebergRuntimeJarURL:          "iceberg-runtime.jar",
		IcebergAWSBundleJarURL:        "iceberg-aws.jar",
		MySQLDriverJarURL:             "mysql.jar",
		HadoopClientAPIJarURL:         "hadoop-api.jar",
		HadoopClientRuntimeJarURL:     "hadoop-runtime.jar",
		S3PrestoPluginJarURL:          "s3-presto.jar",
		FlinkParquetJarURL:            "flink-parquet.jar",
		HTTPCore5JarURL:               "httpcore5.jar",
		HTTPClient5JarURL:             "httpclient5.jar",
		HTTPCore5H2JarURL:             "httpcore5-h2.jar",
	}}
	job := domain.SyncJob{
		ID:      "job-cdc-yaml",
		Name:    "servers-cdc-yaml",
		JobType: domain.JobTypeCDCYAML,
		Resources: domain.ResourceSpec{
			TaskManagerReplicas: 1,
			Parallelism:         1,
		},
	}

	yaml := service.buildGeneratedCDCYAMLFlinkDeployment(job)

	for _, want := range []string{
		`download_if_missing "${COREJARS_DIR}/flink-cdc-dist.jar" "cdc-dist.jar"`,
		`marker="${target}.url"`,
		`local://*|file://*`,
		`http://*|https://*`,
		`Unsupported artifact URL (expected local://, file://, http://, or https://)`,
		`printf '%s' "$url" > "$marker"`,
		`mountPath: /opt/flink/lib/flink-cdc-dist.jar`,
		`subPath: corejars/flink-cdc-dist.jar`,
		`jarURI: file:///opt/flink/lib/flink-cdc-dist.jar`,
		`classloader.resolve-order: parent-first`,
		`jobmanager.memory.flink.size: "512m"`,
		`jobmanager.memory.process.size: "1024m"`,
		`taskmanager.memory.flink.size: "768m"`,
		`taskmanager.memory.process.size: "1280m"`,
		`memory: "1024m"`,
		`memory: "1280m"`,
	} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("generated CDC YAML FlinkDeployment missing %q:\n%s", want, yaml)
		}
	}
	for _, forbidden := range []string{
		`USRLIB_DIR=`,
		`mountPath: /opt/flink/usrlib
              subPath: corejars`,
	} {
		if strings.Contains(yaml, forbidden) {
			t.Fatalf("generated CDC YAML FlinkDeployment should not contain %q:\n%s", forbidden, yaml)
		}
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

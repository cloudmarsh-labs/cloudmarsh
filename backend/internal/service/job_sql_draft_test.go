package service

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func newSQLDraftTestTemplates() *ArtifactTemplateService {
	return NewArtifactTemplateService(config.Config{
		KubernetesNamespace: "default",
		AmoroRestURI:        "http://amoro:1630",
		AmoroWarehouse:      "s3://warehouse",
		AmoroUsername:       "admin",
		AmoroPassword:       "amoro-super-secret",
		S3Endpoint:          "http://minio:9000",
		S3PathStyleAccess:   "true",
		S3AccessKey:         "AKIA_SECRET_ACCESS",
		S3SecretKey:         "s3-super-secret",
	})
}

func sqlDraftTestInput() SQLDraftInput {
	return SQLDraftInput{CreateJobInput: CreateJobInput{
		JobType:        domain.JobTypeSQLSync,
		SourceID:       "source-mysql",
		SourceTableID:  "table-orders",
		TargetSourceID: domain.LakehouseSourceID,
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeOverwrite,
	}}
}

func sqlDraftTestSource() domain.SourceInstance {
	return domain.SourceInstance{
		ID:           "source-mysql",
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.internal",
		Port:         3306,
		DatabaseName: "shop",
		Username:     "sync_user",
		Password:     "mysql-super-secret",
	}
}

func sqlDraftTestTable() domain.SourceTable {
	return domain.SourceTable{
		ID:           "table-orders",
		SourceID:     "source-mysql",
		DatabaseName: "shop",
		TableName:    "orders",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint"},
			{Name: "name", DataType: "varchar(128)"},
			{Name: "updated_at", DataType: "datetime"},
		},
	}
}

func sqlDraftTestJob() domain.SyncJob {
	return domain.SyncJob{
		ID:             "draft_unittest",
		JobType:        domain.JobTypeSQLSync,
		SourceID:       "source-mysql",
		SourceTableID:  "table-orders",
		SourceDatabase: "shop",
		SourceTable:    "orders",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeTemplate,
	}
}

func assertNoSQLDraftSecrets(t *testing.T, sql string) {
	t.Helper()
	lower := strings.ToLower(sql)
	for _, marker := range []string{
		"password",
		"secret",
		"access-key",
		"jdbc:",
		"create catalog",
		"-- lakehouse-platform bootstrap",
		"-- lakehouse-platform metadata",
		"mysql-super-secret",
		"amoro-super-secret",
		"s3-super-secret",
		"AKIA_SECRET_ACCESS",
	} {
		if strings.Contains(lower, strings.ToLower(marker)) {
			t.Fatalf("SQL draft leaked %q:\n%s", marker, sql)
		}
	}
}

func TestNormalizeSQLDraftInput(t *testing.T) {
	t.Run("accepts external source to lakehouse", func(t *testing.T) {
		normalized, err := normalizeSQLDraftInput(sqlDraftTestInput())
		if err != nil {
			t.Fatalf("normalizeSQLDraftInput() error = %v", err)
		}
		if normalized.TargetCatalog != "lakehouse" {
			t.Fatalf("TargetCatalog = %q, want lakehouse default", normalized.TargetCatalog)
		}
	})

	t.Run("accepts lakehouse to lakehouse", func(t *testing.T) {
		input := SQLDraftInput{CreateJobInput: CreateJobInput{
			SourceID:       domain.LakehouseSourceID,
			SourceCatalog:  "lakehouse",
			SourceDatabase: "analytics",
			SourceTable:    "orders",
			TargetSourceID: domain.LakehouseSourceID,
			TargetDatabase: "analytics",
			TargetTable:    "orders_copy",
			SyncMode:       domain.SyncModeIncremental,
		}}
		if _, err := normalizeSQLDraftInput(input); err != nil {
			t.Fatalf("normalizeSQLDraftInput() error = %v", err)
		}
	})

	t.Run("accepts lakehouse to clickhouse without fields", func(t *testing.T) {
		input := SQLDraftInput{CreateJobInput: CreateJobInput{
			SourceID:       domain.LakehouseSourceID,
			SourceCatalog:  "lakehouse",
			SourceDatabase: "analytics",
			SourceTable:    "orders",
			TargetSourceID: "source-clickhouse",
			TargetDatabase: "analytics",
			TargetTable:    "orders",
			SyncMode:       domain.SyncModeOverwrite,
		}}
		if _, err := normalizeSQLDraftInput(input); err != nil {
			t.Fatalf("normalizeSQLDraftInput() error = %v", err)
		}
	})

	cases := []struct {
		name     string
		mutate   func(*SQLDraftInput)
		wantText string
	}{
		{"sql override", func(in *SQLDraftInput) { in.SQLOverride = "INSERT INTO x SELECT * FROM y" }, "SQLOverride"},
		{"custom sql mode", func(in *SQLDraftInput) { in.SQLMode = domain.SQLModeCustom }, "sqlMode"},
		{"cdc yaml job type", func(in *SQLDraftInput) { in.JobType = domain.JobTypeCDCYAML }, "sql_sync"},
		{"acceleration job type", func(in *SQLDraftInput) { in.JobType = domain.JobTypeAcceleration }, "sql_sync"},
		{"cdc sync mode", func(in *SQLDraftInput) { in.SyncMode = domain.SyncModeCDC }, "overwrite"},
		{"empty sync mode", func(in *SQLDraftInput) { in.SyncMode = "" }, "overwrite"},
		{"external to external", func(in *SQLDraftInput) { in.TargetSourceID = "source-clickhouse" }, "外部数据库直接同步"},
		{"missing target table", func(in *SQLDraftInput) { in.TargetTable = "" }, "目标库和目标表"},
		{"missing source table", func(in *SQLDraftInput) { in.SourceTableID = "" }, "请选择源表"},
		{"lakehouse source missing database", func(in *SQLDraftInput) {
			in.SourceID = domain.LakehouseSourceID
			in.SourceCatalog = "lakehouse"
			in.SourceTable = "orders"
		}, "Catalog、库和表"},
		{"lakehouse source with fields", func(in *SQLDraftInput) {
			in.SourceID = domain.LakehouseSourceID
			in.SourceCatalog = "lakehouse"
			in.SourceDatabase = "analytics"
			in.SourceTable = "orders"
			in.Fields = []string{"id"}
		}, "SELECT *"},
		{"clickhouse target with fields", func(in *SQLDraftInput) {
			in.SourceID = domain.LakehouseSourceID
			in.SourceCatalog = "lakehouse"
			in.SourceDatabase = "analytics"
			in.SourceTable = "orders"
			in.TargetSourceID = "source-clickhouse"
			in.Fields = []string{"id"}
		}, "SELECT *"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := sqlDraftTestInput()
			tc.mutate(&input)
			_, err := normalizeSQLDraftInput(input)
			if err == nil {
				t.Fatal("normalizeSQLDraftInput() error = nil, want validation error")
			}
			var validationErr *SQLDraftValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("error type = %T, want *SQLDraftValidationError", err)
			}
			if !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantText)
			}
		})
	}
}

func TestSelectSQLDraftSourceColumns(t *testing.T) {
	table := sqlDraftTestTable()

	t.Run("empty selection keeps all columns", func(t *testing.T) {
		selected, err := selectSQLDraftSourceColumns(table, nil)
		if err != nil {
			t.Fatalf("selectSQLDraftSourceColumns() error = %v", err)
		}
		if len(selected.Columns) != len(table.Columns) {
			t.Fatalf("columns = %d, want %d", len(selected.Columns), len(table.Columns))
		}
	})

	t.Run("case insensitive and source order", func(t *testing.T) {
		selected, err := selectSQLDraftSourceColumns(table, []string{"NAME", "id"})
		if err != nil {
			t.Fatalf("selectSQLDraftSourceColumns() error = %v", err)
		}
		if len(selected.Columns) != 2 || selected.Columns[0].Name != "id" || selected.Columns[1].Name != "name" {
			t.Fatalf("selected = %#v, want [id name] in source order", selected.Columns)
		}
	})

	invalid := []struct {
		name   string
		fields []string
		want   string
	}{
		{"unknown", []string{"id", "missing"}, "不存在字段"},
		{"duplicate", []string{"id", "ID"}, "重复"},
		{"blank", []string{"id", "  "}, "空字段名"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			_, err := selectSQLDraftSourceColumns(table, tc.fields)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestValidateSQLDraftIncrementalFields(t *testing.T) {
	conditions := []domain.IncrementalCondition{{Field: "updated_at", Logic: ""}}
	if err := validateSQLDraftIncrementalFields(conditions, []string{"id", "updated_at"}); err != nil {
		t.Fatalf("validateSQLDraftIncrementalFields() error = %v", err)
	}
	if err := validateSQLDraftIncrementalFields(conditions, nil); err != nil {
		t.Fatalf("validateSQLDraftIncrementalFields(all columns) error = %v", err)
	}
	err := validateSQLDraftIncrementalFields(conditions, []string{"id"})
	if err == nil || !strings.Contains(err.Error(), "未包含在 fields") {
		t.Fatalf("error = %v, want missing incremental field error", err)
	}
}

func TestBuildSQLDraftBodyStripsBootstrapAndKeepsCustomSQLExecutable(t *testing.T) {
	templates := newSQLDraftTestTemplates()
	job := sqlDraftTestJob()
	source := sqlDraftTestSource()
	table := sqlDraftTestTable()

	body, err := buildSQLDraftBody(templates, job, source, table, source)
	if err != nil {
		t.Fatalf("buildSQLDraftBody() error = %v", err)
	}
	assertNoSQLDraftSecrets(t, body)
	if !strings.Contains(body, "INSERT OVERWRITE orders") {
		t.Fatalf("draft should contain the generated INSERT OVERWRITE:\n%s", body)
	}
	if !strings.Contains(body, "WITH snap AS") {
		t.Fatalf("draft should keep the snapshot CTE:\n%s", body)
	}
	snapshot := sourceSnapshotTableName(job, table)
	if !strings.Contains(body, snapshot) {
		t.Fatalf("draft should reference snapshot %q:\n%s", snapshot, body)
	}
	if got := resolveCustomSQLSnapshotTableName(job, table, body); got != snapshot {
		t.Fatalf("resolveCustomSQLSnapshotTableName() = %q, want %q", got, snapshot)
	}

	// Saving the draft as custom SQL must rebuild a bootstrap that materializes
	// exactly the snapshot table the draft body reads from.
	customJob := job
	customJob.SQLMode = domain.SQLModeCustom
	customJob.SQLOverride = body
	fullSQL, err := templates.buildSQL(customJob, source, table)
	if err != nil {
		t.Fatalf("buildSQL(custom draft) error = %v", err)
	}
	if !strings.Contains(fullSQL, "-- lakehouse-platform bootstrap:start") {
		t.Fatalf("custom SQL should re-inject managed bootstrap:\n%s", fullSQL)
	}
	if !strings.Contains(fullSQL, "CREATE TABLE default_catalog.default_database."+snapshot) {
		t.Fatalf("custom SQL should materialize snapshot %q:\n%s", snapshot, fullSQL)
	}
	if !strings.Contains(fullSQL, body) {
		t.Fatalf("custom SQL should keep the draft body intact")
	}
	if !strings.Contains(fullSQL, source.Password) {
		t.Fatalf("expected executable custom SQL to contain the managed source connection")
	}
}

func TestBuildSQLDraftBodyFieldSelection(t *testing.T) {
	templates := newSQLDraftTestTemplates()
	job := sqlDraftTestJob()
	source := sqlDraftTestSource()
	table := sqlDraftTestTable()

	selected, err := selectSQLDraftSourceColumns(table, []string{"id", "name"})
	if err != nil {
		t.Fatalf("selectSQLDraftSourceColumns() error = %v", err)
	}
	body, err := buildSQLDraftBody(templates, job, source, selected, source)
	if err != nil {
		t.Fatalf("buildSQLDraftBody() error = %v", err)
	}
	assertNoSQLDraftSecrets(t, body)
	if !strings.Contains(body, "`id`") || !strings.Contains(body, "`name`") {
		t.Fatalf("draft should contain selected columns:\n%s", body)
	}
	if strings.Contains(body, "`updated_at`") {
		t.Fatalf("draft must not contain excluded column updated_at:\n%s", body)
	}
}

func TestBuildSQLDraftBodyIncrementalPredicate(t *testing.T) {
	templates := newSQLDraftTestTemplates()
	job := sqlDraftTestJob()
	job.SyncMode = domain.SyncModeIncremental
	job.Incremental = domain.IncrementalConfig{
		Enabled:    true,
		Conditions: []domain.IncrementalCondition{{Field: "updated_at"}},
	}
	source := sqlDraftTestSource()
	table := sqlDraftTestTable()

	body, err := buildSQLDraftBody(templates, job, source, table, source)
	if err != nil {
		t.Fatalf("buildSQLDraftBody() error = %v", err)
	}
	assertNoSQLDraftSecrets(t, body)
	if !strings.Contains(body, "INSERT INTO orders") {
		t.Fatalf("incremental draft should use INSERT INTO:\n%s", body)
	}
	if !strings.Contains(body, "`updated_at` >= TIMESTAMP '${WINDOW_START}'") {
		t.Fatalf("incremental draft should keep the window predicate:\n%s", body)
	}
}

func TestBuildSQLDraftBodyRejectsTruncatedSnapshotName(t *testing.T) {
	templates := newSQLDraftTestTemplates()
	job := sqlDraftTestJob()
	source := sqlDraftTestSource()
	table := sqlDraftTestTable()
	table.TableName = strings.Repeat("t", 70)

	_, err := buildSQLDraftBody(templates, job, source, table, source)
	if err == nil || !strings.Contains(err.Error(), "快照表名无法被自定义 SQL 复用") {
		t.Fatalf("error = %v, want truncated snapshot validation error", err)
	}
}

func TestBuildSQLDraftBodyLakehouseToLakehouse(t *testing.T) {
	templates := newSQLDraftTestTemplates()
	job := domain.SyncJob{
		ID:             "draft_lakehouse",
		JobType:        domain.JobTypeSQLSync,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "analytics",
		SourceTable:    "orders",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "orders_copy",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeTemplate,
	}

	body, err := buildSQLDraftBody(templates, job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("buildSQLDraftBody() error = %v", err)
	}
	assertNoSQLDraftSecrets(t, body)
	if !strings.Contains(body, "INSERT INTO `lakehouse`.`analytics`.`orders_copy`") {
		t.Fatalf("lakehouse draft should insert into the target path:\n%s", body)
	}
	if !strings.Contains(body, "FROM `lakehouse`.`analytics`.`orders`") {
		t.Fatalf("lakehouse draft should read the source path:\n%s", body)
	}
}

func TestBuildSQLDraftBodyLakehouseToClickHouse(t *testing.T) {
	templates := newSQLDraftTestTemplates()
	job := domain.SyncJob{
		ID:             "draft_clickhouse",
		JobType:        domain.JobTypeSQLSync,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "analytics",
		SourceTable:    "orders",
		TargetSourceID: "source-clickhouse",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeTemplate,
	}
	target := domain.SourceInstance{
		ID:       "source-clickhouse",
		Type:     domain.SourceTypeClickHouse,
		Host:     "clickhouse.internal",
		Port:     8123,
		Username: "default",
		Password: "clickhouse-super-secret",
	}
	targetTable := domain.SourceTable{
		ID:           "table-ck-orders",
		SourceID:     "source-clickhouse",
		DatabaseName: "analytics",
		TableName:    "orders",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "UInt64"},
			{Name: "name", DataType: "String"},
		},
	}

	body, err := buildSQLDraftBody(templates, job, target, targetTable, target)
	if err != nil {
		t.Fatalf("buildSQLDraftBody() error = %v", err)
	}
	assertNoSQLDraftSecrets(t, body)
	if !strings.Contains(body, "INSERT INTO default_catalog.default_database.ck_orders_sink") {
		t.Fatalf("clickhouse draft should insert into the managed sink:\n%s", body)
	}

	customJob := job
	customJob.SQLMode = domain.SQLModeCustom
	customJob.SQLOverride = body
	fullSQL, err := templates.buildSQL(customJob, target, targetTable)
	if err != nil {
		t.Fatalf("buildSQL(custom draft) error = %v", err)
	}
	if !strings.Contains(fullSQL, "CREATE TABLE default_catalog.default_database.ck_orders_sink") {
		t.Fatalf("custom SQL should recreate the sink table:\n%s", fullSQL)
	}
	if !strings.Contains(fullSQL, target.Password) {
		t.Fatalf("expected executable custom SQL to contain the managed sink connection")
	}
}

func TestValidateSQLDraftBodySQLRejectsLeaks(t *testing.T) {
	cfg := newSQLDraftTestTemplates().cfg
	clean := "INSERT INTO `orders` SELECT * FROM default_catalog.default_database.draft_x_orders_snapshot;"
	if err := validateSQLDraftBodySQL(clean, cfg, sqlDraftTestSource()); err != nil {
		t.Fatalf("validateSQLDraftBodySQL(clean) error = %v", err)
	}
	for _, leaked := range []string{
		"CREATE CATALOG lakehouse WITH ('rest.auth.basic.password' = 'x');",
		"CREATE TABLE t (id INT) WITH ('password' = 'x');",
		"CREATE TABLE t (id INT) WITH ('url' = 'jdbc:mysql://db:3306/x');",
		"-- lakehouse-platform bootstrap:start\nSELECT 1;\n-- lakehouse-platform bootstrap:end",
		"SELECT '" + cfg.AmoroPassword + "';",
		"SELECT 'mysql-super-secret';",
	} {
		if err := validateSQLDraftBodySQL(leaked, cfg, sqlDraftTestSource()); err == nil {
			t.Fatalf("validateSQLDraftBodySQL(%q) error = nil, want rejection", leaked)
		}
	}
}

func TestBuildSQLDraftBodyAllowsIdentifiersMatchingAccessKey(t *testing.T) {
	templates := newSQLDraftTestTemplates()
	templates.cfg.S3AccessKey = "lakehouse"
	originalCfg := templates.cfg

	t.Run("lakehouse identifiers and catalog", func(t *testing.T) {
		job := domain.SyncJob{
			ID:             "draft_lakehouse",
			JobType:        domain.JobTypeSQLSync,
			SourceID:       domain.LakehouseSourceID,
			SourceCatalog:  "lakehouse",
			SourceDatabase: "lakehouse_sample",
			SourceTable:    "lakehouse",
			TargetSourceID: domain.LakehouseSourceID,
			TargetCatalog:  "lakehouse",
			TargetDatabase: "lakehouse_sample",
			TargetTable:    "lakehouse_orders_copy",
			SyncMode:       domain.SyncModeOverwrite,
			SQLMode:        domain.SQLModeTemplate,
		}

		body, err := buildSQLDraftBody(templates, job, domain.SourceInstance{}, domain.SourceTable{})
		if err != nil {
			t.Fatalf("buildSQLDraftBody() error = %v", err)
		}
		if !strings.Contains(body, "`lakehouse`.`lakehouse_sample`.`lakehouse`") {
			t.Fatalf("draft should keep source identifiers:\n%s", body)
		}
		if !strings.Contains(body, "`lakehouse`.`lakehouse_sample`.`lakehouse_orders_copy`") {
			t.Fatalf("draft should keep target identifiers:\n%s", body)
		}
	})

	t.Run("external source database and table", func(t *testing.T) {
		job := sqlDraftTestJob()
		job.SourceDatabase = "lakehouse_sample"
		job.SourceTable = "lakehouse"
		job.TargetCatalog = "lakehouse"
		source := sqlDraftTestSource()
		source.DatabaseName = "lakehouse_sample"
		table := sqlDraftTestTable()
		table.DatabaseName = "lakehouse_sample"
		table.TableName = "lakehouse"

		body, err := buildSQLDraftBody(templates, job, source, table, source)
		if err != nil {
			t.Fatalf("buildSQLDraftBody() error = %v", err)
		}
		if !strings.Contains(body, "lakehouse") {
			t.Fatalf("draft should keep lakehouse identifiers:\n%s", body)
		}
	})

	if !reflect.DeepEqual(templates.cfg, originalCfg) {
		t.Fatalf("template cfg mutated: got S3AccessKey=%q, want %q", templates.cfg.S3AccessKey, originalCfg.S3AccessKey)
	}
	if templates.cfg.S3AccessKey != "lakehouse" {
		t.Fatalf("original S3AccessKey = %q, want lakehouse", templates.cfg.S3AccessKey)
	}
}

func TestValidateSQLDraftBodySQLRejectsSentinelAndSecrets(t *testing.T) {
	templates := newSQLDraftTestTemplates()
	cfg := templates.cfg
	cfg.S3AccessKey = "__sql_draft_redacted_access_id__"
	clean := "INSERT INTO `lakehouse`.`analytics`.`orders` SELECT * FROM default_catalog.default_database.draft_x_orders_snapshot;"
	if err := validateSQLDraftBodySQL(clean, cfg, sqlDraftTestSource()); err != nil {
		t.Fatalf("validateSQLDraftBodySQL(clean) error = %v", err)
	}
	for _, leaked := range []string{
		"SELECT '" + cfg.S3AccessKey + "';",
		"SELECT '" + cfg.AmoroPassword + "';",
		"SELECT '" + cfg.S3SecretKey + "';",
		"SELECT '" + sqlDraftTestSource().Password + "';",
	} {
		if err := validateSQLDraftBodySQL(leaked, cfg, sqlDraftTestSource()); err == nil {
			t.Fatalf("validateSQLDraftBodySQL(%q) error = nil, want rejection", leaked)
		}
	}
}

func TestAsSQLDraftValidationErrorKeepsNotFound(t *testing.T) {
	notFound := errors.New("source not found")
	wrapped := asSQLDraftValidationError(notFound)
	var validationErr *SQLDraftValidationError
	if errors.As(wrapped, &validationErr) {
		t.Fatal("not found error must stay a 404-mapped error, not a validation error")
	}
	plain := asSQLDraftValidationError(errors.New("不支持外部数据库直接同步"))
	if !errors.As(plain, &validationErr) {
		t.Fatal("plain validation error should be wrapped as *SQLDraftValidationError")
	}
}

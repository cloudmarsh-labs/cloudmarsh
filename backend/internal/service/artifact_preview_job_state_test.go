package service

import (
	"strings"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestArtifactPreviewCredentialRedactionPreviewIsReadOnly(t *testing.T) {
	cfg := config.Config{
		AmoroUsername: "entry-user", AmoroPassword: "entry-password",
		S3AccessKey: "entry-access", S3SecretKey: "entry-secret",
	}
	fixture := newArtifactPreviewJobFixture(t, cfg)
	before := fixture.data.job(fixture.job.ID)
	preview, err := fixture.service.Preview(fixture.auth, fixture.job.ID)
	if err != nil {
		t.Fatalf("Preview error = %v", err)
	}
	assertPreviewCredentialMask(t, preview.SQL, cfg)
	if after := fixture.data.job(fixture.job.ID); after.SQLOverride != before.SQLOverride || after.SQLMode != before.SQLMode {
		t.Fatalf("Preview changed persisted job: before=%+v after=%+v", before, after)
	}
}

func TestArtifactPreviewCredentialRedactionSaveEntrypoints(t *testing.T) {
	cfg := config.Config{
		AmoroRestURI: "http://amoro-preview.example/rest", AmoroWarehouse: "catalog-amoro",
		AmoroUsername: "amoro-save-user", AmoroPassword: "amoro-save-password",
		S3Endpoint: "http://minio-preview.example:9000", S3PathStyleAccess: "true",
		S3AccessKey: "minio-save-access", S3SecretKey: "minio-save-secret",
		KubernetesNamespace: "lakehouse",
	}
	tests := []struct {
		name string
		call func(*managedPreviewTestJobFixture) (domain.ArtifactPreview, error)
	}{
		{name: "UpdateArtifacts", call: func(fixture *managedPreviewTestJobFixture) (domain.ArtifactPreview, error) {
			return fixture.service.UpdateArtifacts(fixture.auth, fixture.job.ID, UpdateJobArtifactsInput{SQL: "INSERT INTO orders SELECT id FROM default_catalog.default_database.job_artifact_preview_test_orders_snapshot;"})
		}},
		{name: "ApplyAISQL", call: func(fixture *managedPreviewTestJobFixture) (domain.ArtifactPreview, error) {
			return fixture.service.ApplyAISQL(fixture.auth, fixture.job.ID, ApplyAISQLInput{SQL: "INSERT INTO orders SELECT id FROM default_catalog.default_database.job_artifact_preview_test_orders_snapshot;"})
		}},
		{name: "ResetArtifacts", call: func(fixture *managedPreviewTestJobFixture) (domain.ArtifactPreview, error) {
			return fixture.service.ResetArtifacts(fixture.auth, fixture.job.ID, "")
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newArtifactPreviewJobFixture(t, cfg)
			preview, err := test.call(&fixture)
			if err != nil {
				t.Fatalf("%s error = %v", test.name, err)
			}
			assertPreviewCredentialMask(t, preview.SQL, cfg)
			stored := fixture.data.job(fixture.job.ID)
			if test.name == "ResetArtifacts" {
				if stored.SQLMode != domain.SQLModeTemplate || stored.SQLOverride != "" {
					t.Fatalf("%s persisted mode=%v override=%q, want template with empty override", test.name, stored.SQLMode, stored.SQLOverride)
				}
				return
			}
			if !strings.Contains(preview.SQL, "INSERT INTO orders") {
				t.Fatalf("%s changed user SQL in returned preview:\n%s", test.name, preview.SQL)
			}
			want := stripManagedBootstrapSQL("INSERT INTO orders SELECT id FROM default_catalog.default_database.job_artifact_preview_test_orders_snapshot;")
			if stored.SQLOverride != want || stored.SQLMode != domain.SQLModeCustom {
				t.Fatalf("%s persisted SQL mode=%v override=%q, want %q", test.name, stored.SQLMode, stored.SQLOverride, want)
			}
		})
	}
}

func TestArtifactPreviewCredentialRedactionKafkaPath(t *testing.T) {
	cfg := config.Config{
		AmoroRestURI: "http://amoro-preview.example/rest", AmoroWarehouse: "catalog-amoro",
		AmoroUsername: "amoro-path-user", AmoroPassword: "amoro-path-password",
		S3Endpoint: "http://minio-preview.example:9000", S3PathStyleAccess: "true",
		S3AccessKey: "minio-path-access", S3SecretKey: "minio-path-secret",
		KubernetesNamespace: "lakehouse",
	}
	base := domain.SyncJob{
		ID: "job-preview-path-extra", RuntimeName: "preview-path-extra",
		SourceID: "src-preview-path-extra", SourceTableID: "tbl-preview-path-extra",
		SourceCatalog: "lakehouse", SourceDatabase: "ods", SourceTable: "orders",
		TargetSourceID: "target-preview-path-extra", TargetCatalog: "lakehouse",
		TargetDatabase: "analytics", TargetTable: "orders",
		SyncMode: domain.SyncModeOverwrite, SQLMode: domain.SQLModeTemplate,
		Resources: domain.ResourceSpec{TaskManagerReplicas: 1, Parallelism: 1},
	}
	tests := []struct {
		name   string
		job    domain.SyncJob
		source domain.SourceInstance
		table  domain.SourceTable
		path   string
	}{
		{
			name: "Kafka",
			job: func() domain.SyncJob {
				job := base
				job.SyncMode = domain.SyncModeCDC
				job.CDC = domain.CDCConfig{Kafka: &domain.KafkaJobConfig{
					ConsumerGroup: "orders-task-group",
					Fields:        []domain.KafkaField{{Name: "id", DataType: "BIGINT"}},
				}}
				return job
			}(),
			source: domain.SourceInstance{Type: domain.SourceTypeKafka, Brokers: "kafka-preview.example:9092", Topic: "orders.events"},
			table:  domain.SourceTable{DatabaseName: "kafka", TableName: "orders.events"},
			path:   "'connector' = 'kafka'",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			preview, err := (&ArtifactTemplateService{cfg: cfg}).Build(test.job, test.source, test.table)
			if err != nil {
				t.Fatalf("Build(%s) error = %v", test.name, err)
			}
			if !strings.Contains(preview.SQL, test.path) || !strings.Contains(preview.SQL, cfg.AmoroPassword) {
				t.Fatalf("%s did not produce its real managed path and raw system credentials:\n%s", test.name, preview.SQL)
			}
			masked := (&JobService{templates: &ArtifactTemplateService{cfg: cfg}}).redactArtifactPreviewCredentials(preview)
			assertPreviewCredentialMask(t, masked.SQL, cfg)
			if !strings.Contains(masked.SQL, test.path) {
				t.Fatalf("%s preview lost its task SQL path:\n%s", test.name, masked.SQL)
			}
			cleaned := stripManagedBootstrapSQL(masked.SQL)
			if strings.Contains(cleaned, "CREATE CATALOG lakehouse WITH") || !strings.Contains(cleaned, "INSERT INTO `orders`") {
				t.Fatalf("%s masked SQL did not retain the existing runtime strip semantics:\n%s", test.name, cleaned)
			}
		})
	}
}

func TestArtifactPreviewCredentialRedactionUsesActualClickHouseAndMySQLCDCPaths(t *testing.T) {
	cfg := config.Config{
		AmoroRestURI: "http://amoro-preview.example/rest", AmoroWarehouse: "catalog-amoro",
		AmoroUsername: "amoro-path-user", AmoroPassword: "amoro-path-password",
		S3Endpoint: "http://minio-preview.example:9000", S3PathStyleAccess: "true",
		S3AccessKey: "minio-path-access", S3SecretKey: "minio-path-secret",
		KubernetesNamespace: "lakehouse",
	}
	for _, test := range []struct {
		name string
		job  domain.SyncJob
		path string
	}{
		{name: "ClickHouse", job: domain.SyncJob{
			SyncMode: domain.SyncModeOverwrite,
		}, path: "'connector' = 'jdbc'"},
		{name: "MySQLCDC", job: domain.SyncJob{
			SyncMode: domain.SyncModeCDC,
			CDC:      domain.CDCConfig{Enabled: true, StartupMode: domain.CDCStartupModeLatestOffset, ServerID: "16600-16699", ServerTimeZone: "Asia/Shanghai"},
		}, path: "'connector' = 'mysql-cdc'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newArtifactPreviewJobFixture(t, cfg)
			fixture.setJob(t, test.job)
			data := fixture.data
			source := data.sources[fixture.job.SourceID]
			table := data.tables[0]
			if test.name == "MySQLCDC" {
				source.Type = domain.SourceTypeMySQL
				source.Host = "mysql-preview.example"
				source.Port = 3306
				source.Username = "mysql-user"
				source.Password = "mysql-password"
			}
			job := fixture.data.job(fixture.job.ID)
			job.SQLMode = domain.SQLModeTemplate
			job.SQLOverride = ""
			if job.SyncMode == domain.SyncModeCDC {
				job.SQLMode = domain.SQLModeCustom
				job.SQLOverride = "INSERT INTO orders SELECT id FROM default_catalog.default_database.job_artifact_preview_test_orders_cdc;"
			}
			internal, err := (&ArtifactTemplateService{cfg: cfg}).Build(job, source, table)
			if err != nil {
				t.Fatalf("build %s preview: %v", test.name, err)
			}
			if !strings.Contains(internal.SQL, test.path) || !strings.Contains(internal.SQL, cfg.AmoroPassword) {
				t.Fatalf("fixture did not contain raw %s path:\n%s", test.name, internal.SQL)
			}
			public := fixture.service.redactArtifactPreviewCredentials(internal)
			assertPreviewCredentialMask(t, public.SQL, cfg)
			if !strings.Contains(public.SQL, test.path) {
				t.Fatalf("preview lost %s path:\n%s", test.name, public.SQL)
			}
			cleaned := stripManagedBootstrapSQL(public.SQL)
			if strings.Contains(cleaned, "CREATE CATALOG lakehouse WITH") {
				t.Fatalf("masked %s SQL did not strip:\n%s", test.name, cleaned)
			}
		})
	}
}

type managedPreviewTestJobFixture struct {
	auth    AuthContext
	data    *managedPreviewTestMemoryStore
	service *JobService
	job     domain.SyncJob
}

func newArtifactPreviewJobFixture(t *testing.T, cfg config.Config) managedPreviewTestJobFixture {
	t.Helper()
	auth := AuthContext{
		User:              AuthUser{ID: "usr-artifact-preview-test", Username: "artifact-preview-test"},
		GlobalRole:        domain.GlobalRoleSuperAdmin,
		CurrentTenantID:   "tenant-artifact-preview-test",
		CurrentTenantRole: domain.TenantRoleAdmin,
	}
	now := time.Now().UTC()
	source := domain.SourceInstance{
		ID: "src-artifact-preview-test", TenantID: auth.CurrentTenantID, Databases: []string{"orders"},
		ResourceScope: domain.ResourceScopeTenantPrivate, CreatedBy: auth.User.ID,
		Name: "artifact-preview-test", Type: domain.SourceTypeClickHouse,
		Protocol: string(domain.ClickHouseProtocolHTTP), Host: "ch-preview.example",
		Port: 8123, DatabaseName: "orders", Username: "clickhouse-user",
		Password: "clickhouse-password", Status: "ready", CreatedAt: now, UpdatedAt: now,
	}
	table := domain.SourceTable{
		ID: "tbl-artifact-preview-test", SourceID: source.ID, TenantID: auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate, CreatedBy: auth.User.ID,
		DatabaseName: "orders", TableName: "orders", PrimaryKey: "id",
		Columns:   []domain.SourceColumn{{Name: "id", DataType: "UInt64", IsPrimaryKey: true}},
		CreatedAt: now, UpdatedAt: now,
	}
	job := domain.SyncJob{
		ID: "job-artifact-preview-test", TenantID: auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate, CreatedBy: auth.User.ID,
		JobType: domain.JobTypeSQLSync, Name: "artifact-preview-test",
		RuntimeName: "artifact-preview-test", SourceID: source.ID, SourceTableID: table.ID,
		SourceDatabase: table.DatabaseName, SourceTable: table.TableName,
		TargetSourceID: domain.LakehouseSourceID, TargetCatalog: "lakehouse",
		TargetDatabase: "ods", TargetTable: "orders", SyncMode: domain.SyncModeOverwrite,
		SQLMode: domain.SQLModeTemplate, Status: domain.JobStatusDraft,
		Resources: domain.ResourceSpec{TaskManagerReplicas: 1, Parallelism: 1},
		CreatedAt: now, UpdatedAt: now,
	}
	data := &managedPreviewTestMemoryStore{
		jobs:    map[string]domain.SyncJob{job.ID: job},
		sources: map[string]domain.SourceInstance{source.ID: source},
		tables:  []domain.SourceTable{table},
	}
	db, _ := newArtifactPreviewMemoryRepository(t, data)
	return managedPreviewTestJobFixture{
		auth: auth, data: data, job: job,
		service: &JobService{store: store.NewRepository(db), templates: NewArtifactTemplateService(cfg)},
	}
}

func (fixture managedPreviewTestJobFixture) setJob(t *testing.T, changes domain.SyncJob) {
	t.Helper()
	fixture.data.mu.Lock()
	fixture.job = fixture.data.jobs[fixture.job.ID]
	fixture.job.SyncMode = changes.SyncMode
	fixture.job.CDC = changes.CDC
	fixture.data.jobs[fixture.job.ID] = fixture.job
	fixture.data.mu.Unlock()
}

const previewCredentialTestUserSQL = `CREATE TABLE IF NOT EXISTS ` + "`orders`" + ` (
  ` + "`id`" + ` BIGINT
) WITH (
  'format-version' = '2',
  's3.secret-access-key' = 'user-owned-sql-value'
);
INSERT INTO ` + "`orders`" + ` SELECT CAST(` + "`id`" + ` AS BIGINT) FROM default_catalog.default_database.job_preview_credential_entries_orders_snapshot;`

func assertPreviewCredentialMask(t *testing.T, sql string, cfg config.Config) {
	t.Helper()
	for _, secret := range []string{cfg.AmoroUsername, cfg.AmoroPassword, cfg.S3AccessKey, cfg.S3SecretKey} {
		if strings.Contains(sql, secret) {
			t.Fatalf("preview leaked system option value %q:\n%s", secret, sql)
		}
	}
	for _, option := range []string{
		"'rest.auth.basic.username' = '******'",
		"'rest.auth.basic.password' = '******'",
		"'s3.access-key-id' = '******'",
		"'s3.secret-access-key' = '******'",
	} {
		if !strings.Contains(sql, option) {
			t.Fatalf("preview missing %q:\n%s", option, sql)
		}
	}
}

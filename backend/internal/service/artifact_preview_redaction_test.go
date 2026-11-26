package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestRedactManagedBootstrapCredentialsKeepsSQLAndUserSQL(t *testing.T) {
	cfg := config.Config{
		AmoroRestURI:      "http://amoro.example/rest",
		AmoroWarehouse:    "catalog",
		AmoroUsername:     "amoro-user",
		AmoroPassword:     "system-amoro-password",
		S3Endpoint:        "http://minio.example:9000",
		S3PathStyleAccess: "true",
		S3AccessKey:       "minio-access",
		S3SecretKey:       "minio-secret",
	}
	userSQL := `-- user authored system-looking option: 's3.secret-access-key' = 'p''ass\word;''
CREATE TABLE user_secret WITH ('s3.secret-access-key' = 'p''ass\word;''');
SELECT 'buildstep:start end';`
	payloads := []struct {
		name       string
		job        domain.SyncJob
		source     domain.SourceInstance
		table      domain.SourceTable
		userSQL    string
		wantSource string
	}{
		{
			name: "clickhouse",
			job: domain.SyncJob{
				ID: "job-preview-ck", SourceID: "src-preview-ck", TargetSourceID: domain.LakehouseSourceID,
				TargetCatalog: "lakehouse", TargetDatabase: "ods", TargetTable: "orders", SyncMode: domain.SyncModeOverwrite,
			},
			source: domain.SourceInstance{
				Type: domain.SourceTypeClickHouse, Host: "ch.example", Protocol: "http", Port: 8123,
				DatabaseName: "orders", Username: "clickhouse-user", Password: "clickhouse-password",
			},
			table: domain.SourceTable{
				TableName: "orders", Columns: []domain.SourceColumn{{Name: "id", DataType: "UInt64"}},
			},
			wantSource: "'connector' = 'jdbc'",
		},
		{
			name: "mysql-cdc-custom",
			job: domain.SyncJob{
				ID: "job-preview-cdc", SourceID: "src-preview-cdc", TargetSourceID: domain.LakehouseSourceID,
				TargetCatalog: "lakehouse", TargetDatabase: "ods", TargetTable: "orders",
				SyncMode: domain.SyncModeCDC, SQLMode: domain.SQLModeCustom,
				CDC: domain.CDCConfig{Enabled: true, StartupMode: domain.CDCStartupModeLatestOffset},
			},
			source: domain.SourceInstance{
				Type: domain.SourceTypeMySQL, Host: "mysql.example", Port: 3306, DatabaseName: "orders",
				Username: "mysql-user", Password: "mysql-password",
			},
			table: domain.SourceTable{
				TableName: "orders", PrimaryKey: "id", Columns: []domain.SourceColumn{{Name: "id", DataType: "bigint", IsPrimaryKey: true}},
			},
			userSQL:    userSQL,
			wantSource: "'connector' = 'mysql-cdc'",
		},
		{
			name: "kafka",
			job: domain.SyncJob{
				ID: "job-preview-kafka", SourceID: "src-preview-kafka", TargetSourceID: domain.LakehouseSourceID,
				TargetCatalog: "lakehouse", TargetDatabase: "ods", TargetTable: "events", SyncMode: domain.SyncModeCDC,
				CDC: domain.CDCConfig{Kafka: &domain.KafkaJobConfig{
					ConsumerGroup: "events-group",
					Fields:        []domain.KafkaField{{Name: "id", DataType: "BIGINT"}},
				}},
			},
			source: domain.SourceInstance{
				Type: domain.SourceTypeKafka, Brokers: "kafka.example:9092", Topic: "events", ConsumerGroup: "source-group",
			},
			table:      domain.SourceTable{DatabaseName: "kafka", TableName: "events"},
			wantSource: "'connector' = 'kafka'",
		},
	}
	for _, payload := range payloads {
		t.Run(payload.name, func(t *testing.T) {
			templateService := &ArtifactTemplateService{cfg: cfg}
			job := payload.job
			job.SQLOverride = stripManagedBootstrapSQL(payload.userSQL)
			raw, err := templateService.Build(job, payload.source, payload.table)
			if err != nil {
				t.Fatalf("Build() error = %v", err)
			}
			if !strings.Contains(raw.SQL, cfg.AmoroPassword) || !strings.Contains(raw.SQL, cfg.S3AccessKey) ||
				!strings.Contains(raw.SQL, cfg.S3SecretKey) || !strings.Contains(raw.SQL, cfg.AmoroUsername) {
				t.Fatalf("test fixture does not expose the generated system credentials:\n%s", raw.SQL)
			}
			if payload.wantSource != "" && !strings.Contains(raw.SQL, payload.wantSource) {
				t.Fatalf("test fixture does not use the expected source path %q:\n%s", payload.wantSource, raw.SQL)
			}
			preview := redactManagedBootstrapCredentials(raw.SQL, cfg)
			for _, secret := range []string{cfg.AmoroUsername, cfg.AmoroPassword, cfg.S3AccessKey, cfg.S3SecretKey} {
				if strings.Contains(preview, secret) {
					t.Fatalf("preview still contains system credential %q:\n%s", secret, preview)
				}
			}
			for _, want := range []string{
				"-- lakehouse-platform bootstrap:start",
				"-- lakehouse-platform bootstrap:end",
				"'rest.auth.basic.username' = '******'",
				"'rest.auth.basic.password' = '******'",
				"'s3.access-key-id' = '******'",
				"'s3.secret-access-key' = '******'",
				"CREATE CATALOG lakehouse WITH (",
			} {
				if !strings.Contains(preview, want) {
					t.Fatalf("redacted preview missing %q:\n%s", want, preview)
				}
			}

			end := strings.Index(preview, "-- lakehouse-platform bootstrap:end")
			if end < 0 {
				t.Fatalf("redacted preview cannot retain managed boundaries:\n%s", preview)
			}
			end += len("-- lakehouse-platform bootstrap:end")
			userPreview := preview[end:]
			if payload.userSQL != "" && !strings.Contains(userPreview, payload.userSQL) {
				t.Fatalf("user SQL changed:\n%s", userPreview)
			}
			cleaned := stripManagedBootstrapSQL(preview)
			if strings.Contains(cleaned, "lakehouse-platform bootstrap") || strings.Contains(cleaned, "CREATE CATALOG lakehouse WITH") {
				t.Fatalf("existing runtime strip failed on redacted preview:\n%s", cleaned)
			}
			if payload.userSQL != "" && !strings.Contains(cleaned, payload.userSQL) {
				t.Fatalf("runtime strip changed user SQL:\n%s", cleaned)
			}
		})
	}
}

func TestRedactManagedBootstrapCredentialsDoesNotTouchUnmanagedSQL(t *testing.T) {
	cfg := config.Config{AmoroUsername: "system-user", S3SecretKey: "system-secret"}
	unmanaged := `CREATE TABLE sink WITH ('s3.secret-access-key' = 'system-secret');
SELECT 'system-user', '-- lakehouse-platform bootstrap:start';`
	if got := redactManagedBootstrapCredentials(unmanaged, cfg); got != unmanaged {
		t.Fatalf("unmanaged SQL changed:\n got: %s\nwant: %s", got, unmanaged)
	}
	managed := `-- lakehouse-platform bootstrap:start
CREATE TABLE source WITH (
  'password' = 'system-secret',
  's3.secret-access-key' = 'system-secret',
  'custom.credential' = 'system-secret'
);
-- lakehouse-platform bootstrap:end
CREATE TABLE sink WITH ('s3.secret-access-key' = 'system-secret');`
	got := redactManagedBootstrapCredentials(managed, cfg)
	end := strings.Index(managed, "-- lakehouse-platform bootstrap:end")
	if end < 0 {
		t.Fatal("test managed block lacks end marker")
	}
	end += len("-- lakehouse-platform bootstrap:end")
	wantTail := managed[end:]
	if !strings.HasSuffix(got, wantTail) {
		t.Fatalf("system-looking user SQL changed:\n%s", got)
	}
	if !strings.Contains(got, "'password' = 'system-secret'") || !strings.Contains(got, "'custom.credential' = 'system-secret'") {
		t.Fatalf("unsupported option was redacted:\n%s", got)
	}
	if strings.Count(got, "'s3.secret-access-key' = '******'") != 1 {
		t.Fatalf("only the exact managed option should be redacted:\n%s", got)
	}
}

func TestRedactManagedBootstrapCredentialsMatchesOptionLinesOnly(t *testing.T) {
	cfg := config.Config{
		AmoroUsername: "amoro'user",
		AmoroPassword: "amoro'pass",
		S3AccessKey:   "minio'access",
		S3SecretKey:   "minio''secret",
	}
	raw := `-- lakehouse-platform bootstrap:start
CREATE CATALOG lakehouse WITH (
  'rest.auth.basic.username' = 'amoro''user',
  'rest.auth.basic.password' = 'amoro''pass',
  's3.access-key-id' = 'minio''access',
  's3.secret-access-key' = 'minio''''secret'
);
-- lakehouse-platform bootstrap:end

CREATE TABLE user_table (
  's3.secret-access-key' = 'minio''''secret'
) WITH (
  's3.secret-access-key' = 'other''
);`
	got := redactManagedBootstrapCredentials(raw, cfg)
	for _, want := range []string{
		"'rest.auth.basic.username' = '******'",
		"'rest.auth.basic.password' = '******'",
		"'s3.access-key-id' = '******'",
		"'s3.secret-access-key' = '******'",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("escaped credentials not fully redacted, missing %q:\n%s", want, got)
		}
	}
	end := strings.Index(raw, "-- lakehouse-platform bootstrap:end")
	if end < 0 {
		t.Fatal("test managed block lacks end marker")
	}
	end += len("-- lakehouse-platform bootstrap:end")
	if !strings.HasSuffix(got, raw[end:]) {
		t.Fatalf("escaped quote in user SQL was changed:\n%s", got)
	}
	cleaned := stripManagedBootstrapSQL(got)
	if strings.Contains(cleaned, "CREATE CATALOG") ||
		!strings.Contains(cleaned, "'s3.secret-access-key' = 'minio''''secret'") ||
		!strings.Contains(cleaned, "'s3.secret-access-key' = 'other''") {
		t.Fatalf("escaped preview did not survive runtime strip:\n%s", cleaned)
	}
}

func TestRedactManagedBootstrapCredentialsPreservesOtherManagedOptions(t *testing.T) {
	cfg := config.Config{S3SecretKey: "s3-secret"}
	raw := `-- lakehouse-platform bootstrap:start
CREATE TABLE source WITH (
  'username' = 'source-user',
  'password' = 'source-password',
  's3.secret-access-key' = 's3-secret',
  's3.secret-access-key' = 'custom-secret'
);
-- lakehouse-platform bootstrap:end`
	got := redactManagedBootstrapCredentials(raw, cfg)
	for _, want := range []string{
		"'username' = 'source-user'",
		"'password' = 'source-password'",
		"'s3.secret-access-key' = 'custom-secret'",
		"'s3.secret-access-key' = '******'",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("managed option redaction changed the wrong line, missing %q:\n%s", want, got)
		}
	}
	if cleaned := stripManagedBootstrapSQL(got); cleaned != "" {
		t.Fatalf("redacted managed SQL not stripped by existing logic:\n%s", cleaned)
	}
}

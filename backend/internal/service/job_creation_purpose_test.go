package service

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestParseCreationPurpose(t *testing.T) {
	tests := []struct {
		input   string
		want    domain.CreationPurpose
		wantErr bool
	}{
		{input: "", want: ""},
		{input: "batch", want: domain.CreationPurposeBatch},
		{input: " Kafka ", want: domain.CreationPurposeKafka},
		{input: "sql", want: domain.CreationPurposeSQL},
		{input: "CDC", want: domain.CreationPurposeCDC},
		{input: "manual", wantErr: true},
	}
	for _, tt := range tests {
		got, err := parseCreationPurpose(tt.input)
		if tt.wantErr {
			if err == nil {
				t.Fatalf("parseCreationPurpose(%q) expected error", tt.input)
			}
			continue
		}
		if err != nil {
			t.Fatalf("parseCreationPurpose(%q) error = %v", tt.input, err)
		}
		if got != tt.want {
			t.Fatalf("parseCreationPurpose(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestValidateCreationPurposeKeepsLegacyJobsUnclassified(t *testing.T) {
	if err := validateCreationPurpose("", domain.JobTypeSQLSync, domain.SyncModeCDC, domain.CDCConfig{}); err != nil {
		t.Fatalf("legacy job without purpose must stay valid, got %v", err)
	}
}

func TestValidateCreationPurposeRules(t *testing.T) {
	tests := []struct {
		name     string
		purpose  domain.CreationPurpose
		jobType  domain.JobType
		syncMode domain.SyncMode
		cdc      domain.CDCConfig
		wantErr  bool
	}{
		{name: "batch", purpose: domain.CreationPurposeBatch, jobType: domain.JobTypeSQLSync, syncMode: domain.SyncModeIncremental},
		{name: "batch cannot be cdc", purpose: domain.CreationPurposeBatch, jobType: domain.JobTypeSQLSync, syncMode: domain.SyncModeCDC, cdc: domain.CDCConfig{Enabled: true}, wantErr: true},
		{name: "sql", purpose: domain.CreationPurposeSQL, jobType: domain.JobTypeSQLSync, syncMode: domain.SyncModeOverwrite},
		{name: "sql cannot be cdc mode", purpose: domain.CreationPurposeSQL, jobType: domain.JobTypeSQLSync, syncMode: domain.SyncModeCDC, cdc: domain.CDCConfig{Enabled: true}, wantErr: true},
		{name: "sql only for sql_sync", purpose: domain.CreationPurposeSQL, jobType: domain.JobTypeCDCYAML, syncMode: domain.SyncModeCDC, cdc: domain.CDCConfig{Enabled: true}, wantErr: true},
		{name: "kafka", purpose: domain.CreationPurposeKafka, jobType: domain.JobTypeSQLSync, syncMode: domain.SyncModeCDC, cdc: domain.CDCConfig{Enabled: true}},
		{name: "cdc", purpose: domain.CreationPurposeCDC, jobType: domain.JobTypeSQLSync, syncMode: domain.SyncModeCDC, cdc: domain.CDCConfig{Enabled: true}},
		{name: "cdc needs enabled", purpose: domain.CreationPurposeCDC, jobType: domain.JobTypeSQLSync, syncMode: domain.SyncModeCDC, wantErr: true},
		{name: "cdc needs cdc mode", purpose: domain.CreationPurposeCDC, jobType: domain.JobTypeSQLSync, syncMode: domain.SyncModeOverwrite, cdc: domain.CDCConfig{Enabled: true}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateCreationPurpose(tt.purpose, tt.jobType, tt.syncMode, tt.cdc)
			if tt.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestApplySubmittedSQLPreservesStandaloneSQLText(t *testing.T) {
	body := "-- keep this header\nWITH recent AS (\n    SELECT *\n    FROM lakehouse.ods.orders\n)\nSELECT a.id, b.amount\nFROM recent a\nJOIN lakehouse.ods.order_items b ON a.id = b.order_id\nWHERE a.dt = '2026-01-01';"
	job := domain.SyncJob{JobType: domain.JobTypeSQLSync, CreationPurpose: domain.CreationPurposeSQL, SQLMode: domain.SQLModeTemplate}
	if err := applySubmittedSQL(&job, UpdateJobInput{SQLOverride: &body}); err != nil {
		t.Fatalf("applySubmittedSQL() error = %v", err)
	}
	if job.SQLMode != domain.SQLModeCustom {
		t.Fatalf("sql mode = %q, want custom", job.SQLMode)
	}
	if job.SQLOverride != body {
		t.Fatalf("custom SQL was rewritten:\n%s", job.SQLOverride)
	}
}

func TestApplySubmittedSQLDoesNotClearBodyWhenOnlyScheduleChanges(t *testing.T) {
	body := "SELECT 1; -- keep me"
	job := domain.SyncJob{JobType: domain.JobTypeSQLSync, CreationPurpose: domain.CreationPurposeSQL, SQLMode: domain.SQLModeCustom, SQLOverride: body}
	if err := applySubmittedSQL(&job, UpdateJobInput{}); err != nil {
		t.Fatalf("applySubmittedSQL() error = %v", err)
	}
	if job.SQLMode != domain.SQLModeCustom || job.SQLOverride != body {
		t.Fatalf("schedule-only update must not touch SQL, got mode=%q sql=%q", job.SQLMode, job.SQLOverride)
	}
}

func TestApplySubmittedSQLKeepsLegacyRawBodyWhenPayloadEchoesEmptySQL(t *testing.T) {
	body := "-- legacy raw SQL\nINSERT INTO lakehouse.ods.orders SELECT * FROM lakehouse.ods.orders_snapshot;"
	empty := ""
	job := domain.SyncJob{
		JobType:     domain.JobTypeSQLSync,
		SQLMode:     domain.SQLModeCustom,
		SQLOverride: body,
		Resources:   domain.ResourceSpec{Parallelism: 1},
	}
	if err := applySubmittedSQL(&job, UpdateJobInput{
		SQLOverride: &empty,
		SQLMode:     domain.SQLModeCustom,
		Resources:   domain.ResourceSpec{Parallelism: 4},
	}); err != nil {
		t.Fatalf("applySubmittedSQL() error = %v", err)
	}
	if job.SQLMode != domain.SQLModeCustom || job.SQLOverride != body {
		t.Fatalf("legacy body was erased: mode=%q sql=%q", job.SQLMode, job.SQLOverride)
	}
}

func TestApplySubmittedSQLRejectsBlankStandaloneBody(t *testing.T) {
	empty := ""
	job := domain.SyncJob{
		JobType:         domain.JobTypeSQLSync,
		CreationPurpose: domain.CreationPurposeSQL,
		SQLMode:         domain.SQLModeCustom,
		SQLOverride:     "SELECT 1",
	}
	if err := applySubmittedSQL(&job, UpdateJobInput{SQLOverride: &empty}); err == nil {
		t.Fatal("blank standalone SQL body must be rejected")
	}
	if job.SQLOverride != "SELECT 1" {
		t.Fatalf("rejected body must not be persisted, got %q", job.SQLOverride)
	}
}

func TestApplySubmittedSQLRejectsTemplateModeWithBody(t *testing.T) {
	body := "SELECT 1"
	job := domain.SyncJob{JobType: domain.JobTypeSQLSync}
	err := applySubmittedSQL(&job, UpdateJobInput{SQLOverride: &body, SQLMode: domain.SQLModeTemplate})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBatchPurposeCustomSQLIsReadOnly(t *testing.T) {
	job := domain.SyncJob{JobType: domain.JobTypeSQLSync, CreationPurpose: domain.CreationPurposeBatch}
	if customSQLWritesAllowed(job) {
		t.Fatal("batch purpose must not allow custom SQL writes")
	}
	legacy := domain.SyncJob{JobType: domain.JobTypeSQLSync}
	if !customSQLWritesAllowed(legacy) {
		t.Fatal("legacy job without purpose must keep custom SQL writes")
	}
}

func TestCreatedSQLOverrideKeepsStandaloneTextButStripsManagedSQL(t *testing.T) {
	raw := "  -- note\nSELECT 1;\n"
	if got := createdSQLOverride(domain.CreationPurposeSQL, raw); got != raw {
		t.Fatalf("standalone SQL changed: %q", got)
	}
	managed := "-- lakehouse-platform bootstrap:start\nCREATE CATALOG x;\n-- lakehouse-platform bootstrap:end\nSELECT 1"
	if got := createdSQLOverride(domain.CreationPurposeBatch, managed); strings.Contains(got, "bootstrap") {
		t.Fatalf("managed bootstrap not stripped: %q", got)
	}
}

func TestStandaloneBlankSQLJobBuildsEmptyPreviewSQL(t *testing.T) {
	templates := NewArtifactTemplateService(config.Config{})
	job := domain.SyncJob{
		JobType:         domain.JobTypeSQLSync,
		CreationPurpose: domain.CreationPurposeSQL,
		SQLMode:         domain.SQLModeCustom,
		SourceID:        domain.LakehouseSourceID,
		SourceCatalog:   "lakehouse",
		TargetSourceID:  domain.LakehouseSourceID,
		TargetCatalog:   "lakehouse",
	}
	preview, err := templates.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if strings.TrimSpace(preview.SQL) != "" {
		t.Fatalf("blank standalone job should not generate SQL, got %q", preview.SQL)
	}
	if strings.TrimSpace(preview.FlinkDeploymentYAML) == "" {
		t.Fatal("blank standalone job should still render runtime artifacts")
	}
}

func TestParseExpectedUpdatedAt(t *testing.T) {
	parsed, err := parseExpectedUpdatedAt("2026-02-03T04:05:06.123456Z")
	if err != nil {
		t.Fatalf("parseExpectedUpdatedAt() error = %v", err)
	}
	if parsed == nil || parsed.IsZero() {
		t.Fatal("expected parsed timestamp")
	}
	if _, err := parseExpectedUpdatedAt("yesterday"); err == nil {
		t.Fatal("invalid timestamp must be rejected")
	}
	if parsed, err := parseExpectedUpdatedAt(" "); err != nil || parsed != nil {
		t.Fatalf("empty expected timestamp should be ignored, got %v, %v", parsed, err)
	}
}

func TestEnsureJobExpectedVersionRejectsStaleSave(t *testing.T) {
	job := domain.SyncJob{UpdatedAt: mustParseTime(t, "2026-02-03T04:05:06Z")}
	stale := mustParseTime(t, "2026-02-03T04:05:00Z")
	if err := ensureJobExpectedVersion(job, &stale); !errors.Is(err, errJobVersionConflict) {
		t.Fatalf("stale version error = %v, want conflict", err)
	}
	current := mustParseTime(t, "2026-02-03T04:05:06Z")
	if err := ensureJobExpectedVersion(job, &current); err != nil {
		t.Fatalf("current version should pass, got %v", err)
	}
}

func mustParseTime(t *testing.T, value string) (parsedTime time.Time) {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestCreationPurposeJSONRoundTrip(t *testing.T) {
	job := domain.SyncJob{ID: "job-1", JobType: domain.JobTypeSQLSync, CreationPurpose: domain.CreationPurposeSQL}
	encoded, err := json.Marshal(job)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"creationPurpose":"sql"`) {
		t.Fatalf("creationPurpose missing from job JSON: %s", encoded)
	}

	legacy, err := json.Marshal(domain.SyncJob{ID: "job-2", JobType: domain.JobTypeSQLSync})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(legacy), "creationPurpose") {
		t.Fatalf("legacy job must not be classified: %s", legacy)
	}
}

func TestUpdateJobInputKeepsAbsentSQLOverrideDistinctFromEmpty(t *testing.T) {
	var partial UpdateJobInput
	if err := json.Unmarshal([]byte(`{"name":"n","schedule":{"enabled":false},"expectedUpdatedAt":"2026-02-03T04:05:06Z"}`), &partial); err != nil {
		t.Fatal(err)
	}
	if partial.SQLOverride != nil {
		t.Fatal("absent sqlOverride must stay nil so schedule-only saves preserve the body")
	}
	var explicit UpdateJobInput
	if err := json.Unmarshal([]byte(`{"sqlOverride":"","sqlMode":"custom"}`), &explicit); err != nil {
		t.Fatal(err)
	}
	if explicit.SQLOverride == nil || *explicit.SQLOverride != "" {
		t.Fatal("explicit empty sqlOverride must be distinguishable")
	}
}

func TestStandaloneSQLJobCanSaveWithoutSourceOrTarget(t *testing.T) {
	service := &JobService{}
	err := service.validateJobEndpoints(AuthContext{}, domain.JobTypeSQLSync, domain.CreationPurposeSQL,
		domain.LakehouseSourceID, "", domain.LakehouseSourceID, "lakehouse", "", "", "lakehouse", "")
	if err != nil {
		t.Fatalf("blank standalone SQL save should be allowed, got %v", err)
	}
}

func TestValidateExplicitCDCYAMLCreateInputRequiresAllTargets(t *testing.T) {
	valid := CreateJobInput{
		JobType:        domain.JobTypeCDCYAML,
		SourceID:       "src-mysql",
		SourceDatabase: "shop",
		TargetSourceID: domain.LakehouseSourceID,
		TargetDatabase: "ods",
	}
	if err := validateExplicitCDCYAMLCreateInput(valid); err != nil {
		t.Fatalf("explicit CDC YAML input rejected: %v", err)
	}

	cases := []struct {
		name  string
		input CreateJobInput
	}{
		{name: "missing source", input: func() CreateJobInput { v := valid; v.SourceID = ""; return v }()},
		{name: "missing target", input: func() CreateJobInput { v := valid; v.TargetSourceID = ""; return v }()},
		{name: "missing source database", input: func() CreateJobInput { v := valid; v.SourceDatabase = ""; return v }()},
		{name: "missing target database", input: func() CreateJobInput { v := valid; v.TargetDatabase = ""; return v }()},
		{name: "placeholder target database", input: func() CreateJobInput { v := valid; v.TargetDatabase = "default_database"; return v }()},
		{name: "lakehouse source", input: func() CreateJobInput { v := valid; v.SourceID = domain.LakehouseSourceID; return v }()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateExplicitCDCYAMLCreateInput(tc.input); err == nil {
				t.Fatal("expected explicit CDC YAML validation error")
			}
		})
	}
}

package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestApplyArtifactOverridesPreservesAndNormalizes(t *testing.T) {
	templateJob := domain.SyncJob{
		JobType:                 domain.JobTypeSQLSync,
		CreationPurpose:         domain.CreationPurposeBatch,
		SQLMode:                 domain.SQLModeTemplate,
		FlinkDeploymentOverride: "old-flink",
		CronJobOverride:         "old-cron",
	}

	// Empty object enters joint edit mode without changing any custom artifact
	// or marking template SQL as custom; legacy sqlMode is ignored.
	job := templateJob
	legacyMode := UpdateJobInput{SQLMode: domain.SQLModeCustom, ArtifactOverrides: &JobArtifactOverrides{}}
	if err := (&JobService{}).applyArtifactOverrides(&job, templateJob, legacyMode); err != nil {
		t.Fatalf("empty artifactOverrides error = %v", err)
	}
	if job.SQLMode != domain.SQLModeTemplate || job.SQLOverride != "" ||
		job.FlinkDeploymentOverride != "old-flink" || job.CronJobOverride != "old-cron" {
		t.Fatalf("empty artifactOverrides changed job: %+v", job)
	}

	// Updating only FlinkDeployment must not touch SQL mode or CronJob.
	deployment := "new-flink"
	job = templateJob
	onlyFlink := UpdateJobInput{ArtifactOverrides: &JobArtifactOverrides{FlinkDeploymentYAML: &deployment}}
	if err := (&JobService{}).applyArtifactOverrides(&job, templateJob, onlyFlink); err != nil {
		t.Fatalf("flink-only artifactOverrides error = %v", err)
	}
	if job.SQLMode != domain.SQLModeTemplate || job.SQLOverride != "" ||
		job.FlinkDeploymentOverride != "new-flink" || job.CronJobOverride != "old-cron" {
		t.Fatalf("flink-only override changed unrelated fields: %+v", job)
	}

	// Explicit SQL strips managed bootstrap for non-pipeline tasks.
	rawSQL := "-- lakehouse-platform bootstrap:start\nCREATE CATALOG x;\n-- lakehouse-platform bootstrap:end\nSELECT 1;"
	job = templateJob
	explicitSQL := UpdateJobInput{ArtifactOverrides: &JobArtifactOverrides{SQL: &rawSQL}}
	if err := (&JobService{}).applyArtifactOverrides(&job, templateJob, explicitSQL); err != nil {
		t.Fatalf("explicit SQL override error = %v", err)
	}
	if job.SQLMode != domain.SQLModeCustom || job.SQLOverride != "SELECT 1;" {
		t.Fatalf("explicit SQL normalized to mode=%q sql=%q", job.SQLMode, job.SQLOverride)
	}
	if job.FlinkDeploymentOverride != "old-flink" || job.CronJobOverride != "old-cron" {
		t.Fatalf("explicit SQL erased other custom artifacts: %+v", job)
	}

	// CDC YAML pipeline.yaml is never stripped like managed bootstrap SQL, and
	// invalid YAML is rejected.
	cdcTemplate := domain.SyncJob{JobType: domain.JobTypeCDCYAML, CreationPurpose: domain.CreationPurposeCDC, SQLMode: domain.SQLModeTemplate}
	withBootstrapMarkers := "  -- lakehouse-platform bootstrap:start\nroute: []\n-- lakehouse-platform bootstrap:end\n"
	if got := normalizeArtifactOverrideSQL(cdcTemplate, withBootstrapMarkers); got != strings.TrimSpace(withBootstrapMarkers) {
		t.Fatalf("pipeline SQL was stripped: %q", got)
	}
	pipeline := "  route:\n    - source-table: \"sales.orders\"\n      sink-table: \"analytics.orders\"\n"
	job = cdcTemplate
	cdcSQL := UpdateJobInput{ArtifactOverrides: &JobArtifactOverrides{SQL: &pipeline}}
	if err := (&JobService{}).applyArtifactOverrides(&job, cdcTemplate, cdcSQL); err != nil {
		t.Fatalf("pipeline override error = %v", err)
	}
	if job.SQLMode != domain.SQLModeCustom || job.SQLOverride != strings.TrimSpace(pipeline) {
		t.Fatalf("pipeline override rewritten: mode=%q sql=%q", job.SQLMode, job.SQLOverride)
	}
	invalid := "route: [not-valid-yaml"
	job = cdcTemplate
	if err := (&JobService{}).applyArtifactOverrides(&job, cdcTemplate, UpdateJobInput{
		ArtifactOverrides: &JobArtifactOverrides{SQL: &invalid},
	}); err == nil {
		t.Fatal("invalid pipeline YAML was accepted")
	}
}

type jobEditTestFixture struct {
	data    *managedPreviewTestMemoryStore
	repo    *store.Repository
	auth    AuthContext
	service *JobService
}

func newJobEditTestFixture(t *testing.T) jobEditTestFixture {
	t.Helper()
	auth := lightweightListAuth()
	now := time.Now().UTC()
	sources := map[string]domain.SourceInstance{}
	tables := make([]domain.SourceTable, 0, 3)
	for _, source := range []struct {
		id, name, database string
		tables             []string
	}{
		{id: "source-edit-a", name: "Edit Source A", database: "sales", tables: []string{"orders", "events"}},
		{id: "source-edit-b", name: "Edit Source B", database: "crm", tables: []string{"customers"}},
	} {
		sources[source.id] = domain.SourceInstance{
			ID:            source.id,
			TenantID:      auth.CurrentTenantID,
			ResourceScope: domain.ResourceScopeTenantPrivate,
			CreatedBy:     auth.User.ID,
			Name:          source.name,
			Type:          domain.SourceTypeClickHouse,
			Protocol:      string(domain.ClickHouseProtocolHTTP),
			Host:          "ch-edit.example",
			Port:          8123,
			DatabaseName:  source.database,
			Username:      "edit-user",
			Password:      "edit-password",
			Status:        "ready",
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		for _, tableName := range source.tables {
			tables = append(tables, domain.SourceTable{
				ID:            "table-edit-" + tableName,
				SourceID:      source.id,
				TenantID:      auth.CurrentTenantID,
				ResourceScope: domain.ResourceScopeTenantPrivate,
				CreatedBy:     auth.User.ID,
				DatabaseName:  source.database,
				TableName:     tableName,
				PrimaryKey:    "id",
				Columns:       []domain.SourceColumn{{Name: "id", DataType: "UInt64", IsPrimaryKey: true}},
				CreatedAt:     now,
				UpdatedAt:     now,
			})
		}
	}
	data := &managedPreviewTestMemoryStore{
		jobs:    map[string]domain.SyncJob{},
		sources: sources,
		tables:  tables,
	}
	db, _ := newArtifactPreviewMemoryRepository(t, data)
	repo := store.NewRepository(db)
	return jobEditTestFixture{
		data:    data,
		repo:    repo,
		auth:    auth,
		service: &JobService{store: repo, templates: &ArtifactTemplateService{cfg: cdcYAMLTestConfig()}},
	}
}

func createJobEditSQLJob(t *testing.T, fixture jobEditTestFixture, id string, purpose domain.CreationPurpose) domain.SyncJob {
	t.Helper()
	now := time.Now().UTC()
	job := domain.SyncJob{
		ID:              id,
		TenantID:        fixture.auth.CurrentTenantID,
		ResourceScope:   domain.ResourceScopeTenantPrivate,
		CreatedBy:       fixture.auth.User.ID,
		JobType:         domain.JobTypeSQLSync,
		CreationPurpose: purpose,
		Name:            "edit-job",
		RuntimeName:     "sync-edit-artifacts",
		SourceID:        "source-edit-a",
		SourceTableID:   "table-edit-orders",
		SourceDatabase:  "sales",
		SourceTable:     "orders",
		TargetSourceID:  domain.LakehouseSourceID,
		TargetCatalog:   "lakehouse",
		TargetDatabase:  "analytics",
		TargetTable:     "orders",
		SyncMode:        domain.SyncModeOverwrite,
		SQLMode:         domain.SQLModeTemplate,
		Status:          domain.JobStatusPublished,
		Resources:       domain.ResourceSpec{Parallelism: 1, TaskManagerReplicas: 1},
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	fixture.data.saveJob(job)
	return job
}

func sqlJobEditInput(job domain.SyncJob) UpdateJobInput {
	return UpdateJobInput{
		JobType:         job.JobType,
		CreationPurpose: string(job.CreationPurpose),
		Name:            job.Name,
		SourceID:        job.SourceID,
		SourceTableID:   job.SourceTableID,
		SourceDatabase:  job.SourceDatabase,
		SourceTable:     job.SourceTable,
		TargetSourceID:  job.TargetSourceID,
		TargetCatalog:   job.TargetCatalog,
		TargetDatabase:  job.TargetDatabase,
		TargetTable:     job.TargetTable,
		SyncMode:        job.SyncMode,
		SQLMode:         job.SQLMode,
		Resources:       job.Resources,
	}
}

func TestUpdateJointArtifactsPreservesCustomAndRejectsInvalidYAML(t *testing.T) {
	fixture := newJobEditTestFixture(t)
	job := createJobEditSQLJob(t, fixture, "job-edit-artifacts", domain.CreationPurposeBatch)
	resources := fixture.service.templates.ResourceRefs(job)
	oldFlink := "apiVersion: flink.apache.org/v1beta1\nkind: FlinkDeployment\nmetadata:\n  name: " + resources.FlinkDeploymentName + "\nspec: {}\n"
	newFlink := "apiVersion: flink.apache.org/v1beta1\nkind: FlinkDeployment\nmetadata:\n  name: " + resources.FlinkDeploymentName + "\nspec:\n  jobManager: {}\n"
	oldCron := "apiVersion: batch/v1\nkind: CronJob\nmetadata:\n  name: " + resources.CronJobName + "\nspec: {}\n"
	job.FlinkDeploymentOverride = oldFlink
	job.CronJobOverride = oldCron
	fixture.data.saveJob(job)

	// Empty object + form change: no custom SQL, custom deployment/cron retained.
	input := sqlJobEditInput(job)
	input.Name = "edit-job-renamed"
	input.ArtifactOverrides = &JobArtifactOverrides{}
	updated, err := fixture.service.Update(fixture.auth, job.ID, input)
	if err != nil {
		t.Fatalf("empty artifactOverrides update error = %v", err)
	}
	if updated.SQLMode != domain.SQLModeTemplate || updated.SQLOverride != "" {
		t.Fatalf("form-only save marked SQL custom: mode=%q sql=%q", updated.SQLMode, updated.SQLOverride)
	}
	if updated.FlinkDeploymentOverride != oldFlink || updated.CronJobOverride != oldCron {
		t.Fatalf("form-only save lost custom artifacts: %q %q", updated.FlinkDeploymentOverride, updated.CronJobOverride)
	}
	if updated.Status != domain.JobStatusPublished {
		t.Fatalf("update changed status to %q", updated.Status)
	}

	// Only FlinkDeployment changes; SQL stays template and cron is preserved.
	input = sqlJobEditInput(updated)
	input.ArtifactOverrides = &JobArtifactOverrides{FlinkDeploymentYAML: strPtr(newFlink)}
	updated, err = fixture.service.Update(fixture.auth, job.ID, input)
	if err != nil {
		t.Fatalf("flink-only update error = %v", err)
	}
	if updated.SQLMode != domain.SQLModeTemplate || updated.SQLOverride != "" {
		t.Fatalf("flink-only update marked SQL custom: mode=%q sql=%q", updated.SQLMode, updated.SQLOverride)
	}
	if updated.FlinkDeploymentOverride != newFlink || updated.CronJobOverride != oldCron {
		t.Fatalf("flink-only update artifacts = %q %q", updated.FlinkDeploymentOverride, updated.CronJobOverride)
	}

	// Explicit SQL then a later form-only save keep the custom body.
	rawSQL := "-- lakehouse-platform bootstrap:start\nCREATE CATALOG x;\n-- lakehouse-platform bootstrap:end\nINSERT INTO orders SELECT 1;"
	input = sqlJobEditInput(updated)
	input.ArtifactOverrides = &JobArtifactOverrides{SQL: &rawSQL}
	updated, err = fixture.service.Update(fixture.auth, job.ID, input)
	if err != nil {
		t.Fatalf("explicit SQL update error = %v", err)
	}
	if updated.SQLMode != domain.SQLModeCustom || updated.SQLOverride != "INSERT INTO orders SELECT 1;" {
		t.Fatalf("custom SQL not saved: mode=%q sql=%q", updated.SQLMode, updated.SQLOverride)
	}
	empty := ""
	input = sqlJobEditInput(updated)
	input.Name = "edit-job-form-only"
	input.SQLMode = domain.SQLModeCustom
	input.SQLOverride = &empty
	input.ArtifactOverrides = &JobArtifactOverrides{}
	updated, err = fixture.service.Update(fixture.auth, job.ID, input)
	if err != nil {
		t.Fatalf("form-only after custom error = %v", err)
	}
	if updated.SQLMode != domain.SQLModeCustom || updated.SQLOverride != "INSERT INTO orders SELECT 1;" ||
		updated.FlinkDeploymentOverride != newFlink || updated.CronJobOverride != oldCron {
		t.Fatalf("form-only after custom lost content: %+v", updated)
	}

	// Invalid YAML fails before the single write.
	before := updated
	input = sqlJobEditInput(updated)
	input.Name = "must-not-persist"
	input.ArtifactOverrides = &JobArtifactOverrides{FlinkDeploymentYAML: strPtr("apiVersion: [not-valid-yaml")}
	if _, err := fixture.service.Update(fixture.auth, job.ID, input); err == nil {
		t.Fatal("invalid YAML update succeeded")
	}
	saved, err := fixture.repo.GetJob(fixture.auth.CurrentTenantID, job.ID)
	if err != nil {
		t.Fatalf("GetJob(after invalid) error = %v", err)
	}
	if saved.Name != before.Name || saved.SQLOverride != before.SQLOverride || !saved.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("invalid update persisted partial change: before=%+v after=%+v", before, saved)
	}

	// Stale expectedUpdatedAt returns the existing conflict error and writes nothing.
	stale := before.UpdatedAt.Add(-time.Second).Format(time.RFC3339Nano)
	input = sqlJobEditInput(before)
	input.Name = "conflict-must-not-persist"
	input.ExpectedUpdatedAt = stale
	input.ArtifactOverrides = &JobArtifactOverrides{SQL: strPtr("INSERT INTO orders SELECT 2;")}
	if _, err := fixture.service.Update(fixture.auth, job.ID, input); !errors.Is(err, errJobVersionConflict) {
		t.Fatalf("stale update error = %v, want %v", err, errJobVersionConflict)
	}
	saved, err = fixture.repo.GetJob(fixture.auth.CurrentTenantID, job.ID)
	if err != nil {
		t.Fatalf("GetJob(after conflict) error = %v", err)
	}
	if saved.Name != before.Name || saved.SQLOverride != before.SQLOverride || !saved.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("conflict update persisted change: before=%+v after=%+v", before, saved)
	}
}

func TestUpdateBatchExplicitArtifactSQLAndFormOnlySave(t *testing.T) {
	fixture := newJobEditTestFixture(t)
	job := createJobEditSQLJob(t, fixture, "job-edit-batch-sql", domain.CreationPurposeBatch)

	// Old interface keeps rejecting batch custom SQL.
	legacySQL := "INSERT INTO orders SELECT 1;"
	legacy := sqlJobEditInput(job)
	legacy.SQLOverride = &legacySQL
	if _, err := fixture.service.Update(fixture.auth, job.ID, legacy); !errors.Is(err, errBatchJobSQLReadOnly) {
		t.Fatalf("legacy batch SQL update error = %v, want %v", err, errBatchJobSQLReadOnly)
	}

	// Explicit artifactOverrides.sql is allowed for batch and strips bootstrap.
	rawSQL := "-- lakehouse-platform bootstrap:start\nCREATE CATALOG x;\n-- lakehouse-platform bootstrap:end\nINSERT INTO orders SELECT 1;"
	input := sqlJobEditInput(job)
	input.ArtifactOverrides = &JobArtifactOverrides{SQL: &rawSQL}
	updated, err := fixture.service.Update(fixture.auth, job.ID, input)
	if err != nil {
		t.Fatalf("batch artifact SQL update error = %v", err)
	}
	if updated.SQLMode != domain.SQLModeCustom || updated.SQLOverride != "INSERT INTO orders SELECT 1;" {
		t.Fatalf("batch custom SQL saved as mode=%q sql=%q", updated.SQLMode, updated.SQLOverride)
	}

	// A custom batch edited again with only form changes and no SQL patch keeps
	// its custom SQL even when the legacy sqlMode says custom and sqlOverride is empty.
	empty := ""
	input = sqlJobEditInput(updated)
	input.Name = "edit-batch-renamed"
	input.SQLMode = domain.SQLModeCustom
	input.SQLOverride = &empty
	input.ArtifactOverrides = &JobArtifactOverrides{}
	updated, err = fixture.service.Update(fixture.auth, job.ID, input)
	if err != nil {
		t.Fatalf("custom batch form-only update error = %v", err)
	}
	if updated.Name != "edit-batch-renamed" || updated.SQLMode != domain.SQLModeCustom || updated.SQLOverride != "INSERT INTO orders SELECT 1;" {
		t.Fatalf("custom batch form-only save changed SQL: name=%q mode=%q sql=%q", updated.Name, updated.SQLMode, updated.SQLOverride)
	}
}

func TestUpdateJointModeUpdatesPublishedSourceAndTarget(t *testing.T) {
	fixture := newJobEditTestFixture(t)
	job := createJobEditSQLJob(t, fixture, "job-edit-source-target", domain.CreationPurposeBatch)
	input := sqlJobEditInput(job)
	input.SourceID = "source-edit-b"
	input.SourceTableID = "table-edit-customers"
	input.SourceDatabase = "crm"
	input.SourceTable = "customers"
	input.TargetCatalog = "lakehouse"
	input.TargetDatabase = "mart"
	input.TargetTable = "customers"
	input.ArtifactOverrides = &JobArtifactOverrides{}

	updated, err := fixture.service.Update(fixture.auth, job.ID, input)
	if err != nil {
		t.Fatalf("published source/target update error = %v", err)
	}
	if updated.SourceID != "source-edit-b" || updated.SourceTableID != "table-edit-customers" ||
		updated.SourceDatabase != "crm" || updated.SourceTable != "customers" {
		t.Fatalf("source update ignored: %q/%q/%q/%q", updated.SourceID, updated.SourceTableID, updated.SourceDatabase, updated.SourceTable)
	}
	if updated.TargetDatabase != "mart" || updated.TargetTable != "customers" {
		t.Fatalf("target update ignored: %q/%q", updated.TargetDatabase, updated.TargetTable)
	}
	saved, err := fixture.repo.GetJob(fixture.auth.CurrentTenantID, job.ID)
	if err != nil {
		t.Fatalf("GetJob() error = %v", err)
	}
	if saved.SourceID != "source-edit-b" || saved.TargetDatabase != "mart" || saved.TargetTable != "customers" {
		t.Fatalf("source/target persisted = %q/%q/%q", saved.SourceID, saved.TargetDatabase, saved.TargetTable)
	}
}

func strPtr(value string) *string {
	return &value
}

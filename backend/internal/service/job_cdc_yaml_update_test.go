package service

import (
	"strings"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestUpdateCDCYAMLJobPersistsSubmittedTableSelectionForPublishedJob(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateLightweightListTestTables(t, db)

	repo := store.NewRepository(db)
	auth := lightweightListAuth()
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)
	now := time.Now()
	source, err := repo.CreateSource(domain.SourceInstance{
		ID:            "source-cdc-yaml-update",
		TenantID:      auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate,
		CreatedBy:     auth.User.ID,
		Name:          "CDC YAML Update Source",
		Type:          domain.SourceTypeMySQL,
		Host:          "mysql.example",
		Port:          3306,
		DatabaseName:  "sales",
		Username:      "sync",
		Password:      "secret",
		Status:        "ready",
		CreatedAt:     now,
		UpdatedAt:     now,
	})
	if err != nil {
		t.Fatalf("CreateSource() error = %v", err)
	}
	if err := repo.UpsertTables(source.ID, []domain.SourceTable{
		{
			ID:            "table-cdc-orders",
			SourceID:      source.ID,
			TenantID:      auth.CurrentTenantID,
			ResourceScope: domain.ResourceScopeTenantPrivate,
			CreatedBy:     auth.User.ID,
			DatabaseName:  "sales",
			TableName:     "orders",
			PrimaryKey:    "id",
			Columns: []domain.SourceColumn{
				{Name: "id", DataType: "bigint", IsPrimaryKey: true},
				{Name: "updated_at", DataType: "datetime"},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:            "table-cdc-events",
			SourceID:      source.ID,
			TenantID:      auth.CurrentTenantID,
			ResourceScope: domain.ResourceScopeTenantPrivate,
			CreatedBy:     auth.User.ID,
			DatabaseName:  "sales",
			TableName:     "events",
			PrimaryKey:    "id",
			Columns: []domain.SourceColumn{
				{Name: "id", DataType: "bigint", IsPrimaryKey: true},
				{Name: "event_time", DataType: "datetime"},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
	}); err != nil {
		t.Fatalf("UpsertTables() error = %v", err)
	}

	job, err := repo.CreateJob(domain.SyncJob{
		ID:             "job-cdc-yaml-update",
		TenantID:       auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeCDCYAML,
		Name:           "sales-cdc",
		RuntimeName:    "runtime-job-cdc-yaml-update",
		SourceID:       source.ID,
		SourceTableID:  "table-cdc-orders",
		SourceDatabase: "sales",
		SourceTable:    "orders",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeCDC,
		SQLMode:        domain.SQLModeTemplate,
		Status:         domain.JobStatusPublished,
		Resources:      domain.ResourceSpec{Parallelism: 1, TaskManagerReplicas: 1},
		CDC: domain.CDCConfig{
			StartupMode:    domain.CDCStartupModeInitial,
			ServerID:       "99000-99099",
			ServerTimeZone: "Asia/Shanghai",
		},
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			ID:                   "cdcyaml-update",
			SourceTableIDs:       []string{"table-cdc-orders"},
			CaptureScope:         domain.CDCYAMLCaptureScopeTable,
			SchemaEvolution:      domain.CDCYAMLSchemaEvolutionLenient,
			IcebergFormatVersion: "2",
			CheckpointInterval:   "60s",
			ServerID:             "99000-99099",
		},
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("CreateJob() error = %v", err)
	}

	service := &JobService{
		store:     repo,
		templates: &ArtifactTemplateService{cfg: cdcYAMLTestConfig()},
	}
	updated, err := service.Update(auth, job.ID, UpdateJobInput{
		Name:           job.Name,
		SourceDatabase: "sales",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "*",
		SyncMode:       domain.SyncModeCDC,
		Resources:      job.Resources,
		CDC:            job.CDC,
		CDCYAML: domain.CDCYAMLJobConfig{
			SourceTableIDs:       []string{"table-cdc-orders", "table-cdc-events"},
			CaptureScope:         domain.CDCYAMLCaptureScopeTable,
			SchemaEvolution:      domain.CDCYAMLSchemaEvolutionLenient,
			IcebergFormatVersion: "2",
			CheckpointInterval:   "60s",
		},
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	wantIDs := []string{"table-cdc-orders", "table-cdc-events"}
	assertCDCYAMLSourceTableIDs(t, updated, wantIDs)

	saved, err := repo.GetJob(auth.CurrentTenantID, job.ID)
	if err != nil {
		t.Fatalf("GetJob() error = %v", err)
	}
	assertCDCYAMLSourceTableIDs(t, saved, wantIDs)

	preview, err := service.buildCDCYAMLPreview(auth, saved)
	if err != nil {
		t.Fatalf("buildCDCYAMLPreview() error = %v", err)
	}
	for _, want := range []string{
		`source-table: "sales.(orders|events)"`,
		`sink-table: "analytics.<>"`,
	} {
		if !strings.Contains(preview.SQL, want) {
			t.Fatalf("preview SQL missing %q:\n%s", want, preview.SQL)
		}
	}

	updated, err = service.Update(auth, job.ID, UpdateJobInput{
		Name:           job.Name,
		SourceDatabase: "sales",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "events",
		SyncMode:       domain.SyncModeCDC,
		Resources:      job.Resources,
		CDC:            job.CDC,
		CDCYAML: domain.CDCYAMLJobConfig{
			SourceTableIDs:       []string{"table-cdc-events"},
			CaptureScope:         domain.CDCYAMLCaptureScopeTable,
			SchemaEvolution:      domain.CDCYAMLSchemaEvolutionLenient,
			IcebergFormatVersion: "2",
			CheckpointInterval:   "60s",
		},
	})
	if err != nil {
		t.Fatalf("Update(remove old anchor) error = %v", err)
	}
	assertCDCYAMLSourceTableIDs(t, updated, []string{"table-cdc-events"})
	if updated.SourceTableID != "table-cdc-events" || updated.SourceTable != "events" {
		t.Fatalf("updated anchor = %q/%q, want events table", updated.SourceTableID, updated.SourceTable)
	}
}

func assertCDCYAMLSourceTableIDs(t *testing.T, job domain.SyncJob, want []string) {
	t.Helper()
	if job.CDCYAMLConfig == nil {
		t.Fatal("CDC YAML config is nil")
	}
	got := job.CDCYAMLConfig.SourceTableIDs
	if len(got) != len(want) {
		t.Fatalf("source table ids = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("source table ids = %+v, want %+v", got, want)
		}
	}
}

package service

import (
	"errors"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestJobVersionConflictAllowsOnlyOneConcurrentSave(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateLightweightListTestTables(t, db)

	repo := store.NewRepository(db)
	auth := lightweightListAuth()
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)

	version := time.Now().UTC().Truncate(time.Microsecond)
	job, err := repo.CreateJob(domain.SyncJob{
		ID:             "job-version-cas",
		TenantID:       auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeSQLSync,
		Name:           "cas",
		RuntimeName:    "runtime-job-version-cas",
		SourceID:       domain.LakehouseSourceID,
		TargetSourceID: domain.LakehouseSourceID,
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeTemplate,
		Status:         domain.JobStatusDraft,
		CreatedAt:      version,
		UpdatedAt:      version,
	})
	if err != nil {
		t.Fatalf("CreateJob() error = %v", err)
	}

	first := job
	first.Name = "first-writer"
	first.UpdatedAt = time.Now().UTC()
	second := job
	second.Name = "second-writer"
	second.UpdatedAt = time.Now().UTC()

	_, errFirst := repo.UpdateJobIfUnchanged(first, job.UpdatedAt)
	_, errSecond := repo.UpdateJobIfUnchanged(second, job.UpdatedAt)

	if (errFirst == nil) == (errSecond == nil) {
		t.Fatalf("exactly one save must succeed, first=%v second=%v", errFirst, errSecond)
	}
	conflict := errFirst
	if conflict == nil {
		conflict = errSecond
	}
	if !errors.Is(conflict, store.ErrJobVersionConflict) {
		t.Fatalf("losing save error = %v, want version conflict", conflict)
	}

	stored, err := repo.GetJob(auth.CurrentTenantID, job.ID)
	if err != nil {
		t.Fatalf("GetJob() error = %v", err)
	}
	if stored.Name != "first-writer" && stored.Name != "second-writer" {
		t.Fatalf("unexpected stored name %q", stored.Name)
	}
}

func TestReleaseRejectsStaleUpdatedAt(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateLightweightListTestTables(t, db)

	repo := store.NewRepository(db)
	auth := lightweightListAuth()
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)

	version := time.Now().UTC().Truncate(time.Microsecond)
	job, err := repo.CreateJob(domain.SyncJob{
		ID:              "job-release-cas",
		TenantID:        auth.CurrentTenantID,
		ResourceScope:   domain.ResourceScopeTenantPrivate,
		CreatedBy:       auth.User.ID,
		JobType:         domain.JobTypeSQLSync,
		CreationPurpose: domain.CreationPurposeSQL,
		Name:            "release-cas",
		RuntimeName:     "runtime-job-release-cas",
		SourceID:        domain.LakehouseSourceID,
		TargetSourceID:  domain.LakehouseSourceID,
		SyncMode:        domain.SyncModeOverwrite,
		SQLMode:         domain.SQLModeCustom,
		SQLOverride:     "SELECT 1",
		Status:          domain.JobStatusDraft,
		CreatedAt:       version,
		UpdatedAt:       version,
	})
	if err != nil {
		t.Fatalf("CreateJob() error = %v", err)
	}

	stale := job.UpdatedAt.Add(-time.Minute)
	release := domain.JobRelease{
		ID:        "rel-stale",
		JobID:     job.ID,
		TenantID:  job.TenantID,
		Version:   1,
		SQL:       "SELECT 1",
		CreatedAt: time.Now().UTC(),
	}
	publishJob := job
	publishJob.Status = domain.JobStatusPublished
	publishJob.UpdatedAt = time.Now().UTC()
	if _, err := repo.RecordReleaseIfUnchanged(publishJob, release, stale); !errors.Is(err, store.ErrJobVersionConflict) {
		t.Fatalf("stale release error = %v, want version conflict", err)
	}

	if _, err := repo.RecordReleaseIfUnchanged(publishJob, release, job.UpdatedAt); err != nil {
		t.Fatalf("current release should succeed, got %v", err)
	}
}

func TestReleaseWithExpectedRejectsStaleLoadedJob(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateLightweightListTestTables(t, db)

	repo := store.NewRepository(db)
	auth := lightweightListAuth()
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)

	version := time.Now().UTC().Truncate(time.Microsecond)
	job, err := repo.CreateJob(domain.SyncJob{
		ID:              "job-release-service-cas",
		TenantID:        auth.CurrentTenantID,
		ResourceScope:   domain.ResourceScopeTenantPrivate,
		CreatedBy:       auth.User.ID,
		JobType:         domain.JobTypeSQLSync,
		CreationPurpose: domain.CreationPurposeSQL,
		Name:            "release-service-cas",
		RuntimeName:     "runtime-job-release-service-cas",
		SourceID:        domain.LakehouseSourceID,
		TargetSourceID:  domain.LakehouseSourceID,
		SyncMode:        domain.SyncModeOverwrite,
		SQLMode:         domain.SQLModeCustom,
		SQLOverride:     "SELECT 1",
		Status:          domain.JobStatusDraft,
		CreatedAt:       version,
		UpdatedAt:       version,
	})
	if err != nil {
		t.Fatalf("CreateJob() error = %v", err)
	}

	service := &JobService{
		store:     repo,
		templates: &ArtifactTemplateService{cfg: cdcYAMLTestConfig()},
	}
	_, err = service.ReleaseWithExpected(auth, job.ID, job.UpdatedAt.Add(-time.Minute).Format(time.RFC3339Nano))
	if !errors.Is(err, errJobVersionConflict) {
		t.Fatalf("ReleaseWithExpected() error = %v, want version conflict", err)
	}
}

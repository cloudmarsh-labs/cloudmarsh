package service

import (
	"testing"
	"time"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestDeleteManualBackfillRemovesActiveBatchAndInstances(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repo := store.NewRepository(db)
	now := time.Now()
	batch := manualBackfillTestBatch("mbf-delete", "tenant-backfill-test", 2, now)
	instances := []domain.ManualBackfillInstance{
		manualBackfillTestInstance("mbfi-delete-1", batch, 1, "2026-07-01", now),
		manualBackfillTestInstance("mbfi-delete-2", batch, 2, "2026-07-02", now),
	}
	if _, err := repo.CreateManualBackfillBatch(batch, instances); err != nil {
		t.Fatal(err)
	}

	jobs := &JobService{store: repo}
	dags := NewDAGService(repo, jobs)
	manual, err := NewManualBackfillService(repo, config.Config{AppTimeZone: "Asia/Shanghai"}, jobs, dags)
	if err != nil {
		t.Fatal(err)
	}
	auth := AuthContext{
		User:              AuthUser{ID: "usr-delete", Username: "delete", DisplayName: "Delete User"},
		CurrentTenantID:   batch.TenantID,
		CurrentTenantRole: domain.TenantRoleAdmin,
	}
	if err := manual.Delete(auth, batch.ID); err != nil {
		t.Fatal(err)
	}

	var batchCount int64
	if err := db.Model(&domain.ManualBackfillBatch{}).Where("id = ?", batch.ID).Count(&batchCount).Error; err != nil {
		t.Fatal(err)
	}
	var instanceCount int64
	if err := db.Model(&domain.ManualBackfillInstance{}).Where("batch_id = ?", batch.ID).Count(&instanceCount).Error; err != nil {
		t.Fatal(err)
	}
	if batchCount != 0 || instanceCount != 0 {
		t.Fatalf("delete counts = batch %d, instances %d", batchCount, instanceCount)
	}
}

func TestDeleteManualBackfillBatchRecordsIsTenantScoped(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repo := store.NewRepository(db)
	now := time.Now()
	batch := manualBackfillTestBatch("mbf-delete-scope", "tenant-backfill-test", 1, now)
	instance := manualBackfillTestInstance("mbfi-delete-scope", batch, 1, "2026-07-01", now)
	if _, err := repo.CreateManualBackfillBatch(batch, []domain.ManualBackfillInstance{instance}); err != nil {
		t.Fatal(err)
	}

	if err := repo.DeleteManualBackfillBatchRecords("tenant-other", batch.ID); err == nil {
		t.Fatal("DeleteManualBackfillBatchRecords() error = nil, want tenant scope rejection")
	}
	var count int64
	if err := db.Model(&domain.ManualBackfillBatch{}).
		Where("id = ?", batch.ID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("batch count = %d, want 1", count)
	}
}

func TestDeleteJobRemovesRuntimeLogArchive(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repo := store.NewRepository(db)
	tenantID := "tenant-runtime-log-delete"
	seedBackfillSensorTenant(t, repo, tenantID)
	now := time.Now()
	job := domain.SyncJob{
		ID:             "job-runtime-log-delete",
		TenantID:       tenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		CreatedBy:      "usr-delete",
		JobType:        domain.JobTypeSQLSync,
		Name:           "Runtime Log Delete",
		RuntimeName:    "runtime-log-delete",
		SourceID:       domain.LakehouseSourceID,
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "runtime_log_delete",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeCustom,
		Status:         domain.JobStatusPaused,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if _, err := repo.CreateJob(job); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SaveJobRuntimeLog(domain.JobRuntimeLog{
		JobID:           job.ID,
		JobRunID:        "run-runtime-log-delete",
		TenantID:        tenantID,
		ResourceScope:   job.ResourceScope,
		RunStatus:       domain.JobRunStatusSuccess,
		RunTriggeredAt:  now,
		PodName:         "runtime-log-delete-jm",
		Container:       "flink-main-container",
		Content:         []byte("compressed"),
		ContentEncoding: "identity",
		CollectedAt:     now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteJob(job.ID); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&domain.JobRuntimeLog{}).Where("job_id = ?", job.ID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("runtime log archive count = %d, want 0", count)
	}
}

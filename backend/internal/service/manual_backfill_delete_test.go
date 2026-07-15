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

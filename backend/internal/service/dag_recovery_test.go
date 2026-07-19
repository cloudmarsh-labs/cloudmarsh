package service

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"k8s.io/client-go/util/workqueue"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestMissingDAGNodeResourceResetsOnlyAffectedNode(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repository := store.NewRepository(db)
	const tenantID = "tenant-backfill-test"
	seedBackfillSensorTenant(t, repository, tenantID)
	auth := AuthContext{CurrentTenantID: tenantID}
	job := seedBackfillSensorJobTarget(t, repository, auth, "job-dag-recovery", "DAG Recovery")
	now := time.Now()
	jobRun := saveEventDrivenTestJobRun(t, repository, job, "run-dag-recovery", domain.JobRunStatusDeploying, now.Add(-20*time.Minute))
	startedAt := now.Add(-5 * time.Minute)
	affected := domain.DAGNodeRun{
		ID:            "dnrun-missing-resource",
		DAGRunID:      "dagrun-recovery",
		TenantID:      tenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate,
		DAGNodeID:     "node-missing-resource",
		JobID:         job.ID,
		JobRunID:      jobRun.ID,
		Status:        domain.DAGNodeRunStatusRunning,
		StartedAt:     &startedAt,
		CreatedAt:     startedAt,
		UpdatedAt:     startedAt,
	}
	if _, err := repository.SaveDAGNodeRun(affected); err != nil {
		t.Fatal(err)
	}
	completed := domain.DAGNodeRun{
		ID:            "dnrun-completed",
		DAGRunID:      affected.DAGRunID,
		TenantID:      tenantID,
		ResourceScope: affected.ResourceScope,
		DAGNodeID:     "node-completed",
		JobID:         "job-completed",
		Status:        domain.DAGNodeRunStatusSuccess,
		CreatedAt:     startedAt,
		UpdatedAt:     now,
	}
	if _, err := repository.SaveDAGNodeRun(completed); err != nil {
		t.Fatal(err)
	}

	service := &DAGService{store: repository, jobs: newEventDrivenTestJobService(repository)}
	run := domain.DAGRun{
		ID:            affected.DAGRunID,
		TenantID:      tenantID,
		ResourceScope: affected.ResourceScope,
		Status:        domain.DAGRunStatusRunning,
	}
	workflow := domain.DAGWorkflow{Nodes: []domain.DAGNode{
		{ID: affected.DAGNodeID, JobID: affected.JobID},
		{ID: completed.DAGNodeID, JobID: completed.JobID},
	}}
	nodeRuns := map[string]domain.DAGNodeRun{
		affected.DAGNodeID:  affected,
		completed.DAGNodeID: completed,
	}
	if err := service.refreshRunningDAGNodes(context.Background(), workflow, run, nodeRuns); err != nil {
		t.Fatalf("refreshRunningDAGNodes() error = %v", err)
	}

	stored, err := repository.ListDAGNodeRuns(tenantID, affected.DAGRunID)
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]domain.DAGNodeRun, len(stored))
	for _, nodeRun := range stored {
		byID[nodeRun.ID] = nodeRun
	}
	if got := byID[affected.ID]; got.Status != domain.DAGNodeRunStatusPending || got.JobRunID != "" {
		t.Fatalf("affected node after recovery = %+v, want pending with cleared JobRun", got)
	}
	if got := byID[completed.ID]; got.Status != domain.DAGNodeRunStatusSuccess {
		t.Fatalf("completed sibling changed to %s", got.Status)
	}
}

func TestDAGNodeRetryCASAllowsSingleResetAndSingleLaunchClaim(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repository := store.NewRepository(db)
	now := time.Now()
	nodeRun := domain.DAGNodeRun{
		ID:            "dnrun-cas",
		DAGRunID:      "dagrun-cas",
		TenantID:      "tenant-backfill-test",
		ResourceScope: domain.ResourceScopeTenantPrivate,
		DAGNodeID:     "node-cas",
		JobID:         "job-cas",
		JobRunID:      "run-cas",
		Status:        domain.DAGNodeRunStatusRunning,
		StartedAt:     &now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if _, err := repository.SaveDAGNodeRun(nodeRun); err != nil {
		t.Fatal(err)
	}

	var resetWins atomic.Int32
	var waitGroup sync.WaitGroup
	for range 8 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			_, changed, err := repository.ResetRunningDAGNodeRunForRetry(nodeRun.TenantID, nodeRun.ID, nodeRun.JobRunID, time.Now())
			if err != nil {
				t.Errorf("ResetRunningDAGNodeRunForRetry() error = %v", err)
				return
			}
			if changed {
				resetWins.Add(1)
			}
		}()
	}
	waitGroup.Wait()
	if resetWins.Load() != 1 {
		t.Fatalf("reset CAS winners = %d, want 1", resetWins.Load())
	}

	var claimWins atomic.Int32
	for range 8 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			_, claimed, err := repository.ClaimPendingDAGNodeRun(nodeRun.TenantID, nodeRun.ID, time.Now())
			if err != nil {
				t.Errorf("ClaimPendingDAGNodeRun() error = %v", err)
				return
			}
			if claimed {
				claimWins.Add(1)
			}
		}()
	}
	waitGroup.Wait()
	if claimWins.Load() != 1 {
		t.Fatalf("launch claim winners = %d, want 1", claimWins.Load())
	}
}

func TestDAGStartupRecoverySeedsEveryRunningRunBeyondOnePage(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repository := store.NewRepository(db)
	now := time.Now()
	for index := range 205 {
		if _, err := repository.SaveDAGRun(domain.DAGRun{
			ID:            fmt.Sprintf("dagrun-page-%03d", index),
			DAGID:         fmt.Sprintf("dag-page-%03d", index),
			TenantID:      "tenant-backfill-test",
			ResourceScope: domain.ResourceScopeTenantPrivate,
			RunKey:        fmt.Sprintf("startup:%03d", index),
			Status:        domain.DAGRunStatusRunning,
			TriggeredAt:   now,
			CreatedAt:     now,
			UpdatedAt:     now,
		}); err != nil {
			t.Fatal(err)
		}
	}

	queue := workqueue.NewNamedRateLimitingQueue(workqueue.DefaultControllerRateLimiter(), "dag-startup-test")
	defer queue.ShutDown()
	service := &DAGService{store: repository, recoveryQueue: queue}
	if err := service.seedRunningDAGRuns(context.Background()); err != nil {
		t.Fatalf("seedRunningDAGRuns() error = %v", err)
	}
	if queue.Len() != 205 {
		t.Fatalf("startup queue length = %d, want 205", queue.Len())
	}
}

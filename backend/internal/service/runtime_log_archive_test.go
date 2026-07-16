package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

type fakeRuntimeLogArchiveStore struct {
	latest   *domain.JobRun
	archived *domain.JobRuntimeLog
	saves    int
}

func (s *fakeRuntimeLogArchiveStore) GetLatestJobRunForJob(string) (*domain.JobRun, error) {
	if s.latest == nil {
		return nil, nil
	}
	copy := *s.latest
	return &copy, nil
}

func (s *fakeRuntimeLogArchiveStore) GetJobRuntimeLog(string, string) (*domain.JobRuntimeLog, error) {
	if s.archived == nil {
		return nil, nil
	}
	copy := *s.archived
	copy.Content = append([]byte(nil), s.archived.Content...)
	return &copy, nil
}

func (s *fakeRuntimeLogArchiveStore) SaveJobRuntimeLog(archived domain.JobRuntimeLog) (domain.JobRuntimeLog, error) {
	copy := archived
	copy.Content = append([]byte(nil), archived.Content...)
	s.archived = &copy
	s.saves++
	return archived, nil
}

type fakeRuntimeLogCollector struct {
	observed *FlinkObservedJob
	snapshot domain.RuntimeLogSnapshot
	err      error
	calls    int
}

func (c *fakeRuntimeLogCollector) RuntimeLogs(context.Context, domain.ArtifactResources) (domain.RuntimeLogSnapshot, error) {
	c.calls++
	return c.snapshot, c.err
}

func (c *fakeRuntimeLogCollector) ObserveFlinkDeploymentJob(context.Context, string, string) (*FlinkObservedJob, error) {
	return c.observed, nil
}

func TestRuntimeLogArchiveKeepsOnlyLatestCompletedRun(t *testing.T) {
	now := time.Now()
	job := domain.SyncJob{
		ID:            "job-1",
		TenantID:      "tenant-1",
		ResourceScope: domain.ResourceScopeTenantPrivate,
	}
	run := domain.JobRun{
		ID:          "run-1",
		JobID:       job.ID,
		Status:      domain.JobRunStatusSuccess,
		TriggeredAt: now.Add(-time.Minute),
		FinishedAt:  runtimeLogTimePointer(now),
		FlinkJobID:  "flink-1",
		UpdatedAt:   now,
	}
	store := &fakeRuntimeLogArchiveStore{latest: &run}
	collector := &fakeRuntimeLogCollector{
		observed: &FlinkObservedJob{JobID: run.FlinkJobID, State: "FINISHED"},
		snapshot: domain.RuntimeLogSnapshot{
			PodName:     "job-1-jm-1",
			Container:   "flink-main-container",
			Content:     "first run log",
			CollectedAt: now,
		},
	}
	archive := NewRuntimeLogArchiveService(store, collector)
	resources := domain.ArtifactResources{Namespace: "lakehouse", FlinkDeploymentName: "job-1"}

	if err := archive.Archive(context.Background(), job, run, resources); err != nil {
		t.Fatal(err)
	}
	if store.archived == nil || store.archived.JobRunID != run.ID || store.saves != 1 {
		t.Fatalf("archive after first run = %+v, saves=%d", store.archived, store.saves)
	}
	snapshot, err := archive.LatestSnapshot(job.TenantID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot == nil || snapshot.Content != "first run log" {
		t.Fatalf("archived snapshot = %+v", snapshot)
	}

	next := run
	next.ID = "run-2"
	next.FlinkJobID = "flink-2"
	next.TriggeredAt = now.Add(time.Minute)
	next.FinishedAt = nil
	next.Status = domain.JobRunStatusRunning
	store.latest = &next
	snapshot, err = archive.LatestSnapshot(job.TenantID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot != nil {
		t.Fatalf("running job exposed stale archive: %+v", snapshot)
	}

	next.Status = domain.JobRunStatusSuccess
	next.FinishedAt = runtimeLogTimePointer(now.Add(2 * time.Minute))
	next.UpdatedAt = *next.FinishedAt
	store.latest = &next
	collector.observed = &FlinkObservedJob{JobID: next.FlinkJobID, State: "FINISHED"}
	collector.snapshot.Content = "second run log"
	collector.snapshot.CollectedAt = *next.FinishedAt
	if err := archive.Archive(context.Background(), job, next, resources); err != nil {
		t.Fatal(err)
	}
	if store.archived == nil || store.archived.JobRunID != next.ID || store.saves != 2 {
		t.Fatalf("archive after second run = %+v, saves=%d", store.archived, store.saves)
	}
	snapshot, err = archive.LatestSnapshot(job.TenantID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot == nil || snapshot.Content != "second run log" {
		t.Fatalf("latest archived snapshot = %+v", snapshot)
	}
}

func TestRuntimeLogArchiveSkipsMismatchedFlinkJob(t *testing.T) {
	now := time.Now()
	run := domain.JobRun{
		ID:          "run-old",
		JobID:       "job-1",
		Status:      domain.JobRunStatusFailed,
		TriggeredAt: now.Add(-time.Minute),
		FinishedAt:  runtimeLogTimePointer(now),
		FlinkJobID:  "flink-old",
		UpdatedAt:   now,
	}
	store := &fakeRuntimeLogArchiveStore{latest: &run}
	collector := &fakeRuntimeLogCollector{
		observed: &FlinkObservedJob{JobID: "flink-new", State: "RUNNING"},
		snapshot: domain.RuntimeLogSnapshot{Content: "wrong run"},
	}
	archive := NewRuntimeLogArchiveService(store, collector)

	err := archive.Archive(
		context.Background(),
		domain.SyncJob{ID: run.JobID, TenantID: "tenant-1"},
		run,
		domain.ArtifactResources{FlinkDeploymentName: "job-1"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if collector.calls != 0 || store.archived != nil {
		t.Fatalf("mismatched Flink job was archived: calls=%d archive=%+v", collector.calls, store.archived)
	}
}

func TestRuntimeLogArchiveReturnsCollectorError(t *testing.T) {
	now := time.Now()
	run := domain.JobRun{
		ID:          "run-1",
		JobID:       "job-1",
		Status:      domain.JobRunStatusFailed,
		TriggeredAt: now.Add(-time.Minute),
		FinishedAt:  runtimeLogTimePointer(now),
		FlinkJobID:  "flink-1",
		UpdatedAt:   now,
	}
	store := &fakeRuntimeLogArchiveStore{latest: &run}
	collectorErr := errors.New("pod disappeared")
	collector := &fakeRuntimeLogCollector{
		observed: &FlinkObservedJob{JobID: run.FlinkJobID, State: "FAILED"},
		err:      collectorErr,
	}
	archive := NewRuntimeLogArchiveService(store, collector)

	err := archive.Archive(
		context.Background(),
		domain.SyncJob{ID: run.JobID, TenantID: "tenant-1"},
		run,
		domain.ArtifactResources{FlinkDeploymentName: "job-1"},
	)
	if !errors.Is(err, collectorErr) {
		t.Fatalf("Archive() error = %v, want %v", err, collectorErr)
	}
}

func runtimeLogTimePointer(value time.Time) *time.Time {
	return &value
}

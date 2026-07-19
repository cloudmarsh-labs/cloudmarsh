package service

import (
	"context"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestDAGLaunchesPausedJobResourcesAndTracksCompletion(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repository := store.NewRepository(db)
	const tenantID = "tenant-backfill-test"
	seedBackfillSensorTenant(t, repository, tenantID)
	auth := AuthContext{
		User:            AuthUser{ID: "usr-dag-paused"},
		CurrentTenantID: tenantID,
	}
	job := seedBackfillSensorLakehouseJobTarget(t, repository, auth, "job-dag-paused", "Paused DAG Job")
	job.Status = domain.JobStatusPaused
	job.Schedule = domain.ScheduleSpec{Enabled: false}
	if err := repository.UpdateJob(job); err != nil {
		t.Fatal(err)
	}

	jobs := newEventDrivenTestJobService(repository)
	jobs.runs = NewJobRunTrackerService(repository, jobs.releaser, jobs.templates, nil, nil)
	dags := &DAGService{store: repository, jobs: jobs}
	now := time.Now()
	nodeRun := domain.DAGNodeRun{
		ID:            "dnrun-paused-job",
		DAGRunID:      "dagrun-paused-job",
		TenantID:      tenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate,
		DAGNodeID:     "node-paused-job",
		JobID:         job.ID,
		Status:        domain.DAGNodeRunStatusPending,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if _, err := repository.SaveDAGNodeRun(nodeRun); err != nil {
		t.Fatal(err)
	}

	triggered, err := dags.triggerDAGNode(
		auth,
		domain.DAGNode{ID: nodeRun.DAGNodeID, JobID: job.ID},
		nodeRun,
		map[string]string{"backfill_time": "2026-07-01 00:00:00"},
	)
	if err != nil {
		t.Fatalf("triggerDAGNode(paused job) error = %v", err)
	}
	if triggered.Status != domain.DAGNodeRunStatusRunning || triggered.JobRunID == "" {
		t.Fatalf("triggered DAG node = %+v, want running with JobRun binding", triggered)
	}

	storedJob, err := repository.GetJob(tenantID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if storedJob.Status != domain.JobStatusPaused {
		t.Fatalf("job status after DAG launch = %s, want paused", storedJob.Status)
	}
	refs := jobs.templates.ResourceRefs(storedJob)
	if _, err := jobs.releaser.client.Resource(schema.GroupVersionResource{
		Group: "", Version: "v1", Resource: "configmaps",
	}).Namespace(refs.Namespace).Get(context.Background(), refs.ConfigMapName, metav1.GetOptions{}); err != nil {
		t.Fatalf("DAG did not submit ConfigMap for paused job: %v", err)
	}
	deployment, err := jobs.releaser.client.Resource(flinkDeploymentResource).
		Namespace(refs.Namespace).
		Get(context.Background(), refs.FlinkDeploymentName, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("DAG did not submit FlinkDeployment for paused job: %v", err)
	}
	finishedAt := time.Now()
	deployment.Object["status"] = map[string]any{
		"jobStatus": map[string]any{
			"jobId":      "flink-paused-job",
			"jobName":    "paused-dag-job",
			"state":      "FINISHED",
			"startTime":  now.UnixMilli(),
			"updateTime": finishedAt.UnixMilli(),
		},
	}
	if _, err := jobs.releaser.client.Resource(flinkDeploymentResource).
		Namespace(refs.Namespace).
		Update(context.Background(), deployment, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}

	if err := jobs.runs.SyncJob(context.Background(), storedJob); err != nil {
		t.Fatalf("SyncJob(paused DAG job) error = %v", err)
	}
	jobRun, err := repository.GetJobRunByID(tenantID, triggered.JobRunID)
	if err != nil || jobRun == nil {
		t.Fatalf("GetJobRunByID() = %#v, %v", jobRun, err)
	}
	if jobRun.Status != domain.JobRunStatusSuccess {
		t.Fatalf("paused job run status = %s, want success", jobRun.Status)
	}

	run := domain.DAGRun{
		ID:            nodeRun.DAGRunID,
		TenantID:      tenantID,
		ResourceScope: nodeRun.ResourceScope,
		Status:        domain.DAGRunStatusRunning,
	}
	nodeRuns := map[string]domain.DAGNodeRun{nodeRun.DAGNodeID: triggered}
	workflow := domain.DAGWorkflow{Nodes: []domain.DAGNode{{ID: nodeRun.DAGNodeID, JobID: job.ID}}}
	if err := dags.refreshRunningDAGNodes(context.Background(), workflow, run, nodeRuns); err != nil {
		t.Fatalf("refreshRunningDAGNodes(paused job) error = %v", err)
	}
	if nodeRuns[nodeRun.DAGNodeID].Status != domain.DAGNodeRunStatusSuccess {
		t.Fatalf("paused DAG node status = %s, want success", nodeRuns[nodeRun.DAGNodeID].Status)
	}
	trackedJob, err := repository.GetJobForRunSync(job.ID)
	if err != nil || trackedJob == nil || trackedJob.Status != domain.JobStatusPaused {
		t.Fatalf("GetJobForRunSync(paused job) = %#v, %v", trackedJob, err)
	}
}

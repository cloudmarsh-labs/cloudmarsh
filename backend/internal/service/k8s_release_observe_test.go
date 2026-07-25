package service

import (
	"context"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic/fake"
)

func TestObserveFlinkDeploymentIncludesReleaseGenerationContext(t *testing.T) {
	const (
		namespace     = "lakehouse"
		deploymentID  = "sync-demo"
		releaseID     = "rel-1781760000123456789"
		restartNonce  = int64(1781760000123456789)
		generation    = int64(12)
		jobStartMilli = int64(1781760001123)
	)

	deployment := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "flink.apache.org/v1beta1",
		"kind":       "FlinkDeployment",
		"metadata": map[string]any{
			"name":       deploymentID,
			"namespace":  namespace,
			"generation": generation,
			"annotations": map[string]any{
				managedRunReleaseIDAnnotation: releaseID,
			},
		},
		"spec": map[string]any{
			"restartNonce": restartNonce,
		},
		"status": map[string]any{
			"observedGeneration": generation,
			"jobStatus": map[string]any{
				"jobId":     "flink-current",
				"jobName":   "sync-demo",
				"state":     "RUNNING",
				"startTime": jobStartMilli,
			},
		},
	}}

	releaser := &KubernetesReleaseService{
		client:    fake.NewSimpleDynamicClient(runtime.NewScheme(), deployment),
		namespace: namespace,
	}
	observed, err := releaser.ObserveFlinkDeployment(context.Background(), namespace, deploymentID)
	if err != nil {
		t.Fatalf("ObserveFlinkDeployment() error = %v", err)
	}
	if observed == nil || observed.Job == nil {
		t.Fatal("ObserveFlinkDeployment() = nil, want deployment and job observation")
	}
	if observed.ReleaseID != releaseID || observed.RestartNonce != restartNonce {
		t.Fatalf("runtime identity = (%q, %d), want (%q, %d)", observed.ReleaseID, observed.RestartNonce, releaseID, restartNonce)
	}
	if observed.Generation != generation || observed.ObservedGeneration != generation {
		t.Fatalf("generations = (%d, %d), want (%d, %d)", observed.Generation, observed.ObservedGeneration, generation, generation)
	}
	if observed.Job.JobID != "flink-current" || observed.Job.State != "RUNNING" {
		t.Fatalf("job observation = %+v, want current RUNNING job", observed.Job)
	}
	wantStartedAt := time.UnixMilli(jobStartMilli)
	if observed.Job.StartedAt == nil || !observed.Job.StartedAt.Equal(wantStartedAt) {
		t.Fatalf("job start = %v, want %v", observed.Job.StartedAt, wantStartedAt)
	}
}

func TestObserveFlinkDeploymentMarksMaxCrashLoopBackoffAsFailed(t *testing.T) {
	const (
		namespace    = "lakehouse"
		deploymentID = "sync-crash-loop"
		releaseID    = "rel-crash-loop"
		generation   = int64(7)
	)
	operatorError := `{"type":"DeploymentFailedException","message":"[flink-main-container] back-off 5m0s restarting failed container","additionalMetadata":{"reason":"CrashLoopBackOff"}}`

	deployment := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "flink.apache.org/v1beta1",
		"kind":       "FlinkDeployment",
		"metadata": map[string]any{
			"name":       deploymentID,
			"namespace":  namespace,
			"generation": generation,
			"annotations": map[string]any{
				managedRunReleaseIDAnnotation: releaseID,
			},
		},
		"spec": map[string]any{
			"restartNonce": flinkDeploymentReleaseNonce(releaseID),
		},
		"status": map[string]any{
			"observedGeneration":         generation,
			"jobManagerDeploymentStatus": "ERROR",
			"error":                      operatorError,
			"jobStatus": map[string]any{
				"jobId":     "flink-crash-loop",
				"jobName":   deploymentID,
				"state":     "RECONCILING",
				"startTime": int64(1784797778716),
			},
		},
	}}

	releaser := &KubernetesReleaseService{
		client:    fake.NewSimpleDynamicClient(runtime.NewScheme(), deployment),
		namespace: namespace,
	}
	observed, err := releaser.ObserveFlinkDeployment(context.Background(), namespace, deploymentID)
	if err != nil {
		t.Fatalf("ObserveFlinkDeployment() error = %v", err)
	}
	if observed == nil || observed.Job == nil {
		t.Fatal("ObserveFlinkDeployment() = nil, want failed job observation")
	}
	if observed.Job.State != "FAILED" {
		t.Fatalf("job state = %q, want FAILED", observed.Job.State)
	}
	if observed.Job.ErrorSummary != operatorError {
		t.Fatalf("error summary = %q, want %q", observed.Job.ErrorSummary, operatorError)
	}
	if observed.Job.FinishedAt == nil {
		t.Fatal("job finish time = nil, want failure observation time")
	}
}

func TestTerminalJobManagerCrashLoopRequiresAllSignals(t *testing.T) {
	maxBackoffError := `{"message":"[flink-main-container] back-off 5m0s restarting failed container","additionalMetadata":{"reason":"CrashLoopBackOff"}}`
	tests := []struct {
		name          string
		deployment    string
		operatorError string
		wantTerminal  bool
	}{
		{
			name:          "all conditions match",
			deployment:    "ERROR",
			operatorError: maxBackoffError,
			wantTerminal:  true,
		},
		{
			name:          "job manager is not error",
			deployment:    "READY",
			operatorError: maxBackoffError,
		},
		{
			name:          "restart backoff has not reached maximum",
			deployment:    "ERROR",
			operatorError: `{"message":"back-off 40s restarting failed container","additionalMetadata":{"reason":"CrashLoopBackOff"}}`,
		},
		{
			name:          "error reason is not crash loop",
			deployment:    "ERROR",
			operatorError: `{"message":"back-off 5m0s restarting failed container","additionalMetadata":{"reason":"ImagePullBackOff"}}`,
		},
		{
			name:          "operator error is not structured json",
			deployment:    "ERROR",
			operatorError: "CrashLoopBackOff back-off 5m0s",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isTerminalJobManagerCrashLoop(test.deployment, test.operatorError); got != test.wantTerminal {
				t.Fatalf("isTerminalJobManagerCrashLoop() = %v, want %v", got, test.wantTerminal)
			}
		})
	}
}

func TestPreferObservedFlinkJobUsesJobManagerFailureForSameJob(t *testing.T) {
	startedAt := time.Now().Add(-time.Minute)
	restObserved := &FlinkObservedJob{
		JobID:     "flink-current",
		JobName:   "sync-current",
		State:     "RUNNING",
		StartedAt: &startedAt,
	}
	failedAt := time.Now()
	deploymentObserved := &FlinkObservedJob{
		JobID:        "flink-current",
		JobName:      "sync-current",
		State:        "FAILED",
		StartedAt:    &startedAt,
		FinishedAt:   &failedAt,
		ErrorSummary: "CrashLoopBackOff",
	}

	selected := preferObservedFlinkJob(restObserved, deploymentObserved)
	if selected == nil {
		t.Fatal("preferObservedFlinkJob() = nil, want failed deployment observation")
	}
	if selected.State != "FAILED" || selected.ErrorSummary != "CrashLoopBackOff" {
		t.Fatalf("preferObservedFlinkJob() = %+v, want JobManager failure", selected)
	}
}

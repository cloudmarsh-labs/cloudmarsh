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

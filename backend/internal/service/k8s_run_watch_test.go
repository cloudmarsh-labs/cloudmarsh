package service

import (
	"context"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubernetesfake "k8s.io/client-go/kubernetes/fake"
)

func TestWatchRunResourcesListsExistingObjectsAndWatchesUpdates(t *testing.T) {
	t.Parallel()
	const namespace = "lakehouse"
	labels := func(jobID string) map[string]string {
		return map[string]string{
			"app.kubernetes.io/part-of":    "lakehouse-platform",
			"app.kubernetes.io/managed-by": "lakehouse-platform-api",
			managedRunJobIDLabel:           jobID,
		}
	}

	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name:      "sync-job",
		Namespace: namespace,
		Labels:    labels("job-from-list"),
	}}
	cronJob := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{
		Name:      "sync-cronjob",
		Namespace: namespace,
		Labels:    labels("cron-from-list"),
	}}
	coreClient := kubernetesfake.NewSimpleClientset(job, cronJob)

	flinkResource := schema.GroupVersionResource{
		Group:    "flink.apache.org",
		Version:  "v1beta1",
		Resource: "flinkdeployments",
	}
	flinkDeployment := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "flink.apache.org/v1beta1",
		"kind":       "FlinkDeployment",
		"metadata": map[string]any{
			"name":      "sync-flink",
			"namespace": namespace,
			"labels":    stringMapToAny(labels("flink-from-list")),
		},
	}}
	flinkDeployment.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   flinkResource.Group,
		Version: flinkResource.Version,
		Kind:    "FlinkDeployment",
	})
	dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(
		runtime.NewScheme(),
		map[schema.GroupVersionResource]string{flinkResource: "FlinkDeploymentList"},
		flinkDeployment,
	)

	releaser := &KubernetesReleaseService{
		client:    dynamicClient,
		core:      coreClient,
		namespace: namespace,
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := make(chan KubernetesRunResourceEvent, 16)
	done := make(chan error, 1)
	go func() {
		done <- releaser.WatchRunResources(ctx, func(event KubernetesRunResourceEvent) {
			events <- event
		})
	}()

	initialKinds := map[string]bool{}
	deadline := time.After(5 * time.Second)
	for len(initialKinds) < 3 {
		select {
		case event := <-events:
			if event.Type == watch.Added {
				initialKinds[event.Kind] = true
			}
		case <-deadline:
			t.Fatalf("timed out waiting for initial list events; received kinds: %v", initialKinds)
		}
	}

	deadline = time.After(5 * time.Second)
	updateTicker := time.NewTicker(100 * time.Millisecond)
	defer updateTicker.Stop()
	for {
		select {
		case event := <-events:
			if event.Kind == "Job" && event.Type == watch.Modified && event.JobID == "job-from-list" {
				cancel()
				select {
				case err := <-done:
					if err != nil {
						t.Fatalf("watch shutdown: %v", err)
					}
				case <-time.After(3 * time.Second):
					t.Fatal("watch did not stop after context cancellation")
				}
				return
			}
		case <-deadline:
			t.Fatal("timed out waiting for Job watch update")
		case <-updateTicker.C:
			current, err := coreClient.BatchV1().Jobs(namespace).Get(ctx, job.Name, metav1.GetOptions{})
			if err != nil {
				t.Fatalf("get watched job: %v", err)
			}
			current.Annotations = map[string]string{"test-update": time.Now().String()}
			if _, err := coreClient.BatchV1().Jobs(namespace).Update(ctx, current, metav1.UpdateOptions{}); err != nil {
				t.Fatalf("update watched job: %v", err)
			}
		}
	}
}

func TestFlinkDeploymentExistsUsesCurrentKubernetesState(t *testing.T) {
	t.Parallel()
	const namespace = "lakehouse"
	deployment := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "flink.apache.org/v1beta1",
		"kind":       "FlinkDeployment",
		"metadata": map[string]any{
			"name":      "sync-present",
			"namespace": namespace,
		},
	}}
	deployment.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   flinkDeploymentResource.Group,
		Version: flinkDeploymentResource.Version,
		Kind:    "FlinkDeployment",
	})
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(
		runtime.NewScheme(),
		map[schema.GroupVersionResource]string{flinkDeploymentResource: "FlinkDeploymentList"},
		deployment,
	)
	service := &KubernetesReleaseService{client: client, namespace: namespace}

	exists, err := service.FlinkDeploymentExists(context.Background(), namespace, deployment.GetName())
	if err != nil || !exists {
		t.Fatalf("FlinkDeploymentExists(present) = %v, %v", exists, err)
	}
	exists, err = service.FlinkDeploymentExists(context.Background(), namespace, "sync-missing")
	if err != nil || exists {
		t.Fatalf("FlinkDeploymentExists(missing) = %v, %v", exists, err)
	}
}

func stringMapToAny(values map[string]string) map[string]any {
	result := make(map[string]any, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

package service

import (
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubernetesfake "k8s.io/client-go/kubernetes/fake"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func newEventDrivenTestJobService(repository *store.Repository) *JobService {
	dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(
		runtime.NewScheme(),
		map[schema.GroupVersionResource]string{
			flinkDeploymentResource: "FlinkDeploymentList",
		},
	)
	releaser := &KubernetesReleaseService{
		client:    dynamicClient,
		core:      kubernetesfake.NewSimpleClientset(),
		namespace: "lakehouse",
	}
	templates := &ArtifactTemplateService{cfg: config.Config{KubernetesNamespace: "lakehouse"}}
	return &JobService{
		store:     repository,
		templates: templates,
		releaser:  releaser,
	}
}

func saveEventDrivenTestJobRun(
	t *testing.T,
	repository *store.Repository,
	job domain.SyncJob,
	id string,
	status domain.JobRunStatus,
	triggeredAt time.Time,
) domain.JobRun {
	t.Helper()
	run, err := repository.SaveJobRun(domain.JobRun{
		ID:            id,
		JobID:         job.ID,
		TenantID:      job.TenantID,
		ResourceScope: job.ResourceScope,
		RunKey:        "manual:" + id,
		Status:        status,
		TriggeredAt:   triggeredAt,
		CreatedAt:     triggeredAt,
		UpdatedAt:     triggeredAt,
	})
	if err != nil {
		t.Fatalf("SaveJobRun(%q) error = %v", id, err)
	}
	return run
}

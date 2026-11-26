package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubernetesfake "k8s.io/client-go/kubernetes/fake"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestIcebergIncrementalReleasePersistsV3MergeOnReadSQL(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateJobAccelerationTestTables(t, db)
	repo := store.NewRepository(db)
	auth := AuthContext{
		User:              AuthUser{ID: "usr-iceberg-release", Username: "iceberg-release", DisplayName: "Iceberg Release"},
		GlobalRole:        domain.GlobalRoleSuperAdmin,
		CurrentTenantID:   domain.PlatformTenantID,
		CurrentTenantRole: domain.TenantRoleAdmin,
	}
	now := time.Now()
	source, err := repo.CreateSource(domain.SourceInstance{
		ID:            "src-iceberg-release-mysql",
		TenantID:      domain.PlatformTenantID,
		ResourceScope: domain.ResourceScopePlatformInternal,
		Name:          "iceberg-release-mysql",
		Type:          domain.SourceTypeMySQL,
		Host:          "mysql.test",
		Port:          3306,
		DatabaseName:  "orders",
		Username:      "sync",
		Password:      "secret",
		Status:        "ready",
		CreatedAt:     now,
		UpdatedAt:     now,
	})
	if err != nil {
		t.Fatalf("CreateSource() error = %v", err)
	}
	if err := repo.UpsertTables(source.ID, []domain.SourceTable{{
		ID:            "tbl-iceberg-release-orders",
		SourceID:      source.ID,
		TenantID:      domain.PlatformTenantID,
		ResourceScope: domain.ResourceScopePlatformInternal,
		DatabaseName:  "orders",
		TableName:     "orders",
		PrimaryKey:    "id",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "bigint", IsPrimaryKey: true},
			{Name: "updated_at", DataType: "datetime"},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}}); err != nil {
		t.Fatalf("UpsertTables() error = %v", err)
	}
	job, err := repo.CreateJob(domain.SyncJob{
		ID:             "job-iceberg-release",
		TenantID:       domain.PlatformTenantID,
		ResourceScope:  domain.ResourceScopePlatformInternal,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeSQLSync,
		Name:           "iceberg-release",
		RuntimeName:    "iceberg-release",
		SourceID:       source.ID,
		SourceTableID:  "tbl-iceberg-release-orders",
		SourceDatabase: "orders",
		SourceTable:    "orders",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "ods",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		Status:         domain.JobStatusDraft,
		Resources:      domain.ResourceSpec{TaskManagerReplicas: 1, Parallelism: 1},
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		t.Fatalf("CreateJob() error = %v", err)
	}

	var metadataReads atomic.Int32
	var commits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/config" {
			writeJSON(t, w, map[string]any{"overrides": map[string]any{"prefix": "catalog"}})
			return
		}
		if r.URL.Path != "/v1/catalog/namespaces/ods/tables/orders" {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet:
			metadataReads.Add(1)
			writeJSON(t, w, map[string]any{"metadata": map[string]any{
				"format-version": 2,
				"table-uuid":     "orders-v2-uuid",
				"schemas": []any{map[string]any{
					"schema-id": 0,
					"fields": []any{
						map[string]any{"id": 1, "name": "id", "required": true, "type": "long"},
						map[string]any{"id": 2, "name": "data_source", "required": true, "type": "string"},
					},
					"identifier-field-ids": []any{1, 2},
				}},
				"partition-specs": []any{map[string]any{"spec-id": 0, "fields": []any{}}},
			}})
		case http.MethodPost:
			commits.Add(1)
			writeJSON(t, w, map[string]any{"metadata": map[string]any{"format-version": 3}})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	cfg := config.Config{
		KubernetesNamespace: "lakehouse",
		FlinkStateRoot:      "s3://state",
		AmoroRestURI:        server.URL,
		AmoroWarehouse:      "catalog",
	}
	templates := NewArtifactTemplateService(cfg)
	releaser := &KubernetesReleaseService{
		client:    dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()),
		core:      kubernetesfake.NewSimpleClientset(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: templates.ResourceRefs(job).ConfigMapName, Namespace: "lakehouse"}}),
		namespace: "lakehouse",
	}
	jobs := &JobService{store: repo, templates: templates, releaser: releaser}
	release, err := jobs.Release(auth, job.ID)
	if err != nil {
		t.Fatalf("Release() error = %v", err)
	}
	if commits.Load() != 1 {
		t.Fatalf("format commits = %d, want 1", commits.Load())
	}
	if metadataReads.Load() < 2 || metadataReads.Load() > 3 {
		t.Fatalf("metadata reads = %d, want target check and CAS metadata load", metadataReads.Load())
	}
	for _, want := range []string{
		"'format-version' = '3'",
		"'write.merge.mode' = 'merge-on-read'",
		"'write.update.mode' = 'merge-on-read'",
		"'write.delete.mode' = 'merge-on-read'",
		"PRIMARY KEY (`id`, `data_source`) NOT ENFORCED",
	} {
		if !strings.Contains(release.SQL, want) {
			t.Fatalf("released SQL missing %q:\n%s", want, release.SQL)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := jobs.WaitForBackground(ctx); err != nil {
		t.Fatalf("WaitForBackground() error = %v", err)
	}
}

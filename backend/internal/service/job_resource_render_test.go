package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestRenderFlinkDeploymentTemplateProtectsResourcePlaceholders(t *testing.T) {
	template := `apiVersion: flink.apache.org/v1beta1
spec:
  image: %s
  jobManager:
    resource:
      cpu: "%s"
      memory: '%s'
  taskManager:
    replicas: %d
    resource:
      memory: "%s"
      cpu: %s
  marker: %s
`

	got := renderFlinkDeploymentTemplate(template, domain.ResourceSpec{
		JobManagerCPU:     "100m",
		JobManagerMemory:  "2048m",
		TaskManagerCPU:    "250m",
		TaskManagerMemory: "4096m",
	}, "flink:1.20", 2, "tail")

	for _, want := range []string{
		"image: flink:1.20",
		"cpu: 0.1",
		"memory: \"2048m\"",
		"replicas: 2",
		"cpu: 0.25",
		"memory: \"4096m\"",
		"marker: tail",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("rendered template missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, `cpu: "0.1"`) || strings.Contains(got, `cpu: "0.25"`) {
		t.Fatalf("CPU resource must be a YAML number, got:\n%s", got)
	}
	if strings.Contains(got, "%!") || strings.Contains(got, "__LAKEHOUSE_") {
		t.Fatalf("rendered template contains a formatting error or protected token:\n%s", got)
	}
}

func TestNormalizeFlinkDeploymentResourceLinesOverridesLegacyValues(t *testing.T) {
	input := `spec:
  jobManager:
    resource:
      cpu: "0.5"
      memory: "1024m"
  taskManager:
    replicas: 1
    resource:
      cpu: 0.5
      memory: "1024m"
`

	got := normalizeFlinkDeploymentResourceLines(input, domain.ResourceSpec{
		JobManagerCPU:     "0.1",
		JobManagerMemory:  "3072m",
		TaskManagerCPU:    "0.2",
		TaskManagerMemory: "4096m",
	})

	for _, want := range []string{
		"cpu: 0.1",
		"memory: \"3072m\"",
		"cpu: 0.2",
		"memory: \"4096m\"",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("normalized template missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, `cpu: "0.1"`) || strings.Contains(got, `cpu: "0.2"`) {
		t.Fatalf("CPU resource must be a YAML number, got:\n%s", got)
	}
}

func TestRenderResourceCPUDefaultsAndConvertsMilliCPU(t *testing.T) {
	cases := map[string]string{
		"":      "0.1",
		"0.1":   "0.1",
		"100m":  "0.1",
		"250m":  "0.25",
		"500m":  "0.5",
		"1":     "1",
		"bogus": "0.1",
	}
	for input, want := range cases {
		if got := renderResourceCPU(input); got != want {
			t.Errorf("renderResourceCPU(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestGeneratedFlinkDeploymentVariantsRenderResourceConfig(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:           "lakehouse",
		KubernetesFlinkImage:          "flink:1.20",
		KubernetesFlinkSA:             "flink-sa",
		FetchDepsImage:                "busybox:latest",
		FlinkJarsPVC:                  "flink-jars",
		FlinkStateRoot:                "s3://flink-state/flink",
		S3Endpoint:                    "http://minio:9000",
		S3PathStyleAccess:             "true",
		S3AccessKey:                   "ak",
		S3SecretKey:                   "sk",
		FlinkRunnerJarURL:             "runner.jar",
		FlinkCDCDistJarURL:            "cdc-dist.jar",
		FlinkCDCPipelineMySQLJarURL:   "cdc-mysql.jar",
		FlinkCDCPipelineIcebergJarURL: "cdc-iceberg.jar",
		IcebergRuntimeJarURL:          "iceberg-runtime.jar",
		IcebergAWSBundleJarURL:        "iceberg-aws.jar",
		MySQLDriverJarURL:             "mysql.jar",
		HadoopClientAPIJarURL:         "hadoop-api.jar",
		HadoopClientRuntimeJarURL:     "hadoop-runtime.jar",
		S3PrestoPluginJarURL:          "s3-presto.jar",
		FlinkParquetJarURL:            "flink-parquet.jar",
		HTTPCore5JarURL:               "httpcore5.jar",
		HTTPClient5JarURL:             "httpclient5.jar",
		HTTPCore5H2JarURL:             "httpcore5-h2.jar",
	}}
	job := domain.SyncJob{
		ID:   "job-resource-render",
		Name: "resource-render",
		Resources: domain.ResourceSpec{
			JobManagerCPU:       "100m",
			JobManagerMemory:    "2048m",
			TaskManagerCPU:      "250m",
			TaskManagerMemory:   "4096m",
			TaskManagerReplicas: 2,
			Parallelism:         2,
		},
	}

	variants := map[string]string{
		"default":   service.buildGeneratedFlinkDeployment(job),
		"lakehouse": service.buildGeneratedLakehouseFlinkDeployment(job),
		"cdc-yaml":  service.buildGeneratedCDCYAMLFlinkDeployment(job),
	}
	for name, got := range variants {
		for _, want := range []string{
			"cpu: 0.1",
			"memory: \"2048m\"",
			"replicas: 2",
			"cpu: 0.25",
			"memory: \"4096m\"",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("%s FlinkDeployment missing %q:\n%s", name, want, got)
			}
		}
		if strings.Contains(got, `cpu: "0.1"`) || strings.Contains(got, `cpu: "0.25"`) || strings.Contains(got, "%!") {
			t.Errorf("%s FlinkDeployment has invalid CPU type or format error:\n%s", name, got)
		}
	}
}

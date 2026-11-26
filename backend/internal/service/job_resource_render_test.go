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

func TestNormalizeFlinkDeploymentResourceLinesDoesNotSkipTaskManagerResource(t *testing.T) {
	input := `apiVersion: flink.apache.org/v1beta1
spec:
  jobManager:
    resource:
      cpu: 1
      memory: "2g"
  taskManager:
    replicas: 2
    resource:
      cpu: 1
      memory: "2g"
`
	got := normalizeFlinkDeploymentResourceLines(input, domain.ResourceSpec{
		JobManagerCPU:       "200m",
		JobManagerMemory:    "1536m",
		TaskManagerCPU:      "300m",
		TaskManagerMemory:   "2048m",
		TaskManagerReplicas: 2,
	})
	for _, want := range []string{
		"  jobManager:\n    resource:\n      cpu: 0.2\n      memory: \"1536m\"",
		"  taskManager:\n    replicas: 2\n    resource:\n      cpu: 0.3\n      memory: \"2048m\"",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("normalized resources missing %q:\n%s", want, got)
		}
	}
}

func TestNormalizeFlinkRuntimeResourcesEnsuresMemoryEnvelope(t *testing.T) {
	got := normalizeFlinkRuntimeResources(domain.ResourceSpec{
		JobManagerMemory:  "768m",
		TaskManagerMemory: "768m",
	})
	if got.JobManagerMemory != "1024m" || got.TaskManagerMemory != "1280m" {
		t.Fatalf("normalized low memory = %+v, want JM 1024m and TM 1280m", got)
	}

	got = normalizeFlinkRuntimeResources(domain.ResourceSpec{
		JobManagerMemory:  "2g",
		TaskManagerMemory: "2048Mi",
	})
	if got.JobManagerMemory != "2g" || got.TaskManagerMemory != "2048Mi" {
		t.Fatalf("normalization should preserve larger memory values, got %+v", got)
	}

	got = normalizeFlinkRuntimeResources(domain.ResourceSpec{})
	if got.JobManagerMemory != "1024m" || got.TaskManagerMemory != "1280m" {
		t.Fatalf("normalization should replace missing memory values, got %+v", got)
	}
}

func TestConfiguredMemoryMBAndFlinkMemoryForProcess(t *testing.T) {
	cases := map[string]int{
		"1024m":  1024,
		"1280Mi": 1280,
		"2g":     2048,
		"1.5Gi":  1536,
	}
	for input, want := range cases {
		got, ok := configuredMemoryMB(input)
		if !ok || got != want {
			t.Errorf("configuredMemoryMB(%q) = (%d, %t), want (%d, true)", input, got, ok, want)
		}
	}
	if got, ok := configuredMemoryMB("invalid"); ok || got != 0 {
		t.Fatalf("configuredMemoryMB(invalid) = (%d, %t), want (0, false)", got, ok)
	}
	for input, want := range map[string]string{"1024m": "512m", "1280m": "768m", "2g": "1536m", "4g": "3430m"} {
		if got := flinkMemoryForProcess(input); got != want {
			t.Errorf("flinkMemoryForProcess(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestNormalizeFlinkDeploymentMemoryConfigurationAddsMissingConfigurationBlock(t *testing.T) {
	got := normalizeFlinkDeploymentMemoryConfiguration(`apiVersion: flink.apache.org/v1beta1
spec:
  podTemplate:
`, domain.ResourceSpec{})
	if !strings.Contains(got, "  flinkConfiguration:\n") || !strings.Contains(got, `jobmanager.memory.process.size: "1024m"`) {
		t.Fatalf("normalized deployment did not create a valid Flink configuration block:\n%s", got)
	}
}

func TestNormalizeFlinkDeploymentMemoryConfigurationKeepsJVMOverheadInRange(t *testing.T) {
	input := `apiVersion: flink.apache.org/v1beta1
spec:
  flinkConfiguration:
    execution.runtime-mode: BATCH
  podTemplate:
`
	got := normalizeFlinkDeploymentMemoryConfiguration(input, domain.ResourceSpec{
		JobManagerMemory:  "2g",
		TaskManagerMemory: "4g",
	})
	for _, want := range []string{
		`jobmanager.memory.flink.size: "1536m"`,
		`jobmanager.memory.process.size: "2g"`,
		`jobmanager.memory.jvm-metaspace.size: "256m"`,
		`jobmanager.memory.jvm-overhead.fraction: "0.1"`,
		`jobmanager.memory.jvm-overhead.min: "192m"`,
		`jobmanager.memory.jvm-overhead.max: "1024m"`,
		`taskmanager.memory.flink.size: "3430m"`,
		`taskmanager.memory.process.size: "4g"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("normalized memory configuration missing %q:\n%s", want, got)
		}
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
		for _, want := range []string{
			`jobmanager.memory.flink.size: "1536m"`,
			`jobmanager.memory.process.size: "2048m"`,
			`taskmanager.memory.flink.size: "3430m"`,
			`taskmanager.memory.process.size: "4096m"`,
			`jobmanager.memory.jvm-overhead.fraction: "0.1"`,
			`jobmanager.memory.jvm-overhead.min: "192m"`,
			`taskmanager.memory.jvm-overhead.max: "1024m"`,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("%s FlinkDeployment missing %q:\n%s", name, want, got)
			}
		}
	}
}

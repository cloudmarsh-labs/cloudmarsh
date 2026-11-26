package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestNormalizeFlinkDeploymentFetchDepsTemplateIsIdempotent(t *testing.T) {
	legacy := `prefix
              download_if_missing() {
                target="$1"
                url="$2"
                if [ -f "$target" ]; then
                  echo "Reuse cached $(basename "$target")"
                else
                  tmp="${target}.downloading"
                  wget "$url" -O "$tmp"
                  mv "$tmp" "$target"
                fi
              }
suffix`

	normalized := normalizeFlinkDeploymentFetchDepsTemplate(legacy)
	for _, want := range []string{
		"prefix",
		"suffix",
		`local://*|file://*`,
		`http://*|https://*`,
		`cp "$source_path" "$tmp"`,
		`wget -O "$tmp" "$url"`,
		`marker="${target}.url"`,
	} {
		if !strings.Contains(normalized, want) {
			t.Fatalf("normalized fetch helper missing %q:\n%s", want, normalized)
		}
	}
	if got := normalizeFlinkDeploymentFetchDepsTemplate(normalized); got != normalized {
		t.Fatalf("normalizing an already normalized template changed it:\n%s", got)
	}
}

func TestGeneratedDefaultFlinkDeploymentFetchDepsRoutesLocalAndRemoteURLs(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:    "lakehouse",
		KubernetesFlinkImage:   "flink:1.20",
		KubernetesFlinkSA:      "flink-sa",
		FetchDepsImage:         "busybox:latest",
		FlinkJarsPVC:           "flink-jars",
		FlinkStateRoot:         "s3://flink-state/flink",
		S3Endpoint:             "http://minio:9000",
		S3PathStyleAccess:      "true",
		FlinkRunnerJarURL:      "local:///shared/usrlib/flink-sql-runner-example.jar",
		IcebergRuntimeJarURL:   "https://example.test/iceberg-runtime.jar",
		ClickHouseFlinkJarURL:  "file:///shared/corejars/flink-connector-jdbc-clickhouse.jar",
		MySQLDriverJarURL:      "http://example.test/mysql.jar",
		ClickHouseDriverJarURL: "https://example.test/clickhouse.jar",
	}}

	job := domain.SyncJob{ID: "job-fetch-deps-default", Resources: domain.ResourceSpec{TaskManagerReplicas: 1, Parallelism: 1}}
	got := service.buildGeneratedFlinkDeployment(job)

	for _, want := range []string{
		`if [ -f "$target" ] && [ -f "$marker" ] && [ "$(cat "$marker")" = "$url" ]; then`,
		`local://*|file://*`,
		`cp "$source_path" "$tmp"`,
		`http://*|https://*`,
		`wget -O "$tmp" "$url"`,
		`local:///shared/usrlib/flink-sql-runner-example.jar`,
		`file:///shared/corejars/flink-connector-jdbc-clickhouse.jar`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("generated FlinkDeployment missing %q:\n%s", want, got)
		}
	}
}

func TestGeneratedCDCYAMLFlinkDeploymentFetchDepsRoutesLocalAndRemoteURLs(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:           "lakehouse",
		KubernetesFlinkImage:          "flink:1.20",
		KubernetesFlinkSA:             "flink-sa",
		FetchDepsImage:                "busybox:latest",
		FlinkJarsPVC:                  "flink-jars",
		FlinkStateRoot:                "s3://flink-state/flink",
		S3Endpoint:                    "http://minio:9000",
		S3PathStyleAccess:             "true",
		FlinkCDCDistJarURL:            "local:///shared/corejars/flink-cdc-dist.jar",
		FlinkCDCPipelineMySQLJarURL:   "file:///opt/artifacts/flink-cdc-pipeline-connector-mysql.jar",
		FlinkCDCPipelineIcebergJarURL: "https://example.test/flink-cdc-pipeline-connector-iceberg.jar",
		IcebergRuntimeJarURL:          "https://example.test/iceberg-runtime.jar",
		IcebergAWSBundleJarURL:        "https://example.test/iceberg-aws.jar",
		MySQLDriverJarURL:             "https://example.test/mysql.jar",
		HadoopClientAPIJarURL:         "https://example.test/hadoop-api.jar",
		HadoopClientRuntimeJarURL:     "https://example.test/hadoop-runtime.jar",
		S3PrestoPluginJarURL:          "https://example.test/s3-presto.jar",
		FlinkParquetJarURL:            "https://example.test/flink-parquet.jar",
		HTTPCore5JarURL:               "https://example.test/httpcore5.jar",
		HTTPClient5JarURL:             "https://example.test/httpclient5.jar",
		HTTPCore5H2JarURL:             "https://example.test/httpcore5-h2.jar",
	}}
	job := domain.SyncJob{ID: "job-fetch-deps-cdc-yaml", JobType: domain.JobTypeCDCYAML, Resources: domain.ResourceSpec{TaskManagerReplicas: 1, Parallelism: 1}}
	got := service.buildGeneratedCDCYAMLFlinkDeployment(job)

	for _, want := range []string{
		`if [ -f "$target" ] && [ -f "$marker" ] && [ "$(cat "$marker")" = "$url" ]; then`,
		`local://*|file://*`,
		`cp "$source_path" "$tmp"`,
		`http://*|https://*`,
		`wget -O "$tmp" "$url"`,
		`local:///shared/corejars/flink-cdc-dist.jar`,
		`file:///opt/artifacts/flink-cdc-pipeline-connector-mysql.jar`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("generated CDC YAML FlinkDeployment missing %q:\n%s", want, got)
		}
	}
}

func TestRuntimeTemplateFormatNormalizesLegacyFetchDepsBeforeKafkaPatching(t *testing.T) {
	legacy := `apiVersion: flink.apache.org/v1beta1
spec:
  podTemplate:
    spec:
      initContainers:
        - name: fetch-deps
          args:
            - |
              download_if_missing() {
                target="$1"
                url="$2"
                wget -O "$tmp" "$url"
              }
`
	service := &ArtifactTemplateService{flinkDeploymentTemplate: legacy}
	got := service.flinkDeploymentTemplateFormat()
	for _, want := range []string{`local://*|file://*`, `cp "$source_path" "$tmp"`, `wget -O "$tmp" "$url"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("runtime template missing normalized fetch branch %q:\n%s", want, got)
		}
	}
}

func TestImageModeBundledRuntimePathsOmitLegacyArtifactBlocks(t *testing.T) {
	cfg := config.Config{
		KubernetesNamespace:       "lakehouse",
		KubernetesFlinkImage:      "registry.example/flink-runtime:v1",
		FlinkArtifactMode:         "image",
		FlinkJarsPVC:              "flink-jars-pvc",
		FlinkRunnerJarURL:         "local:///opt/flink/usrlib/flink-sql-runner-example.jar",
		IcebergRuntimeJarURL:      "local:///opt/flink/lib/iceberg-flink-runtime.jar",
		IcebergAWSBundleJarURL:    "local:///opt/flink/lib/iceberg-aws-bundle.jar",
		MySQLDriverJarURL:         "local:///opt/flink/lib/mysql-connector-j.jar",
		ClickHouseDriverJarURL:    "local:///opt/flink/lib/clickhouse-jdbc.jar",
		ClickHouseFlinkJarURL:     "local:///opt/flink/lib/flink-connector-jdbc-clickhouse.jar",
		FlinkJDBCConnectorJarURL:  "local:///opt/flink/lib/flink-connector-jdbc.jar",
		DorisDriverJarURL:         "local:///opt/flink/lib/mysql-connector-j.jar",
		DorisFlinkConnectorJarURL: "local:///opt/flink/lib/flink-doris-connector.jar",
		PostgreSQLDriverJarURL:    "local:///opt/flink/lib/postgresql.jar",
		FlinkStateRoot:            "s3://flink-state/flink",
		S3Endpoint:                "http://lakehouse-minio:9000",
		S3PathStyleAccess:         "true",
	}
	for _, test := range []struct {
		name string
		job  domain.SyncJob
	}{
		{name: "default"},
		{name: "cdc-yaml", job: domain.SyncJob{JobType: domain.JobTypeCDCYAML}},
		{name: "kafka", job: domain.SyncJob{SyncMode: domain.SyncModeCDC, Kafka: &domain.KafkaJobConfig{ConsumerGroup: "group-a"}}},
		{name: "cdc", job: domain.SyncJob{SyncMode: domain.SyncModeCDC}},
		{name: "doris-template", job: domain.SyncJob{JobType: domain.JobTypeDorisSync, SyncMode: domain.SyncModeIncremental, SQLMode: domain.SQLModeTemplate}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := NewArtifactTemplateService(cfg).buildGeneratedFlinkDeployment(test.job)
			if strings.TrimSpace(got) == "" {
				t.Fatal("generated FlinkDeployment is empty")
			}
			for _, forbidden := range []string{"shared-jars", "fetch-deps", "flink-jars-pvc", "corejars/postgresql.jar"} {
				if strings.Contains(got, forbidden) {
					t.Fatalf("image-mode %s deployment contains %q:\n%s", test.name, forbidden, got)
				}
			}
			if !strings.Contains(got, "image: registry.example/flink-runtime:v1") {
				t.Fatalf("image-mode %s deployment lost runtime image:\n%s", test.name, got)
			}
		})
	}
}

func TestPVCPostgreSQLDriverIsStillAttached(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:    "lakehouse",
		KubernetesFlinkImage:   "flink:1.20",
		FlinkJarsPVC:           "flink-jars",
		PostgreSQLDriverJarURL: "https://example.test/postgresql.jar",
	}}
	got := service.buildGeneratedFlinkDeployment(domain.SyncJob{ID: "job-pvc-postgresql"})
	for _, want := range []string{
		`download_if_missing "${COREJARS_DIR}/postgresql.jar" "https://example.test/postgresql.jar"`,
		`mountPath: /opt/flink/lib/postgresql.jar`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("PVC deployment missing %q:\n%s", want, got)
		}
	}
}

func TestGeneratedKafkaFlinkDeploymentUsesLocalConnectorURLWithoutWgetLocal(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:       "lakehouse",
		KubernetesFlinkImage:      "flink:1.20",
		KubernetesFlinkSA:         "flink-sa",
		FetchDepsImage:            "busybox:latest",
		FlinkJarsPVC:              "flink-jars",
		FlinkStateRoot:            "s3://flink-state/flink",
		S3Endpoint:                "http://minio:9000",
		S3PathStyleAccess:         "true",
		FlinkRunnerJarURL:         "https://example.test/flink-runner.jar",
		FlinkKafkaConnectorJarURL: "local:///shared/corejars/flink-sql-connector-kafka.jar",
	}}
	job := domain.SyncJob{ID: "job-fetch-deps-kafka", SyncMode: domain.SyncModeCDC, Kafka: &domain.KafkaJobConfig{ConsumerGroup: "group-a"}}
	got := service.buildGeneratedFlinkDeployment(job)

	for _, want := range []string{
		`execution.runtime-mode: STREAMING`,
		`download_if_missing "${COREJARS_DIR}/flink-sql-connector-kafka.jar" "local:///shared/corejars/flink-sql-connector-kafka.jar"`,
		`mountPath: /opt/flink/lib/flink-sql-connector-kafka.jar`,
		`local://*|file://*`,
		`http://*|https://*`,
		`wget -O "$tmp" "$url"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("generated Kafka FlinkDeployment missing %q:\n%s", want, got)
		}
	}
}

func TestImageModeGeneratedFlinkDeploymentVariantsOmitLegacyArtifacts(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:       "lakehouse",
		KubernetesFlinkImage:      "registry.example.com/lakehouse/flink-runtime:v1",
		KubernetesFlinkSA:         "lakehouse-runtime",
		KubernetesCronJobSA:       "lakehouse-runtime",
		KubernetesKubectlImage:    "bitnami/kubectl:latest",
		FetchDepsImage:            "busybox:latest",
		FlinkArtifactMode:         "image",
		FlinkJarsPVC:              "flink-jars-pvc",
		FlinkRunnerJarURL:         "https://example.test/flink-runner.jar",
		FlinkKafkaConnectorJarURL: "https://example.test/flink-kafka.jar",
		FlinkMySQLCDCJarURL:       "https://example.test/flink-mysql-cdc.jar",
		FlinkStateRoot:            "s3://flink-state/flink",
		S3Endpoint:                "http://minio:9000",
		S3PathStyleAccess:         "true",
		S3AccessKey:               "minioadmin",
		S3SecretKey:               "change-me-minio",
	}}

	variants := map[string]domain.SyncJob{
		"default":  {ID: "job-image-default"},
		"kafka":    {ID: "job-image-kafka", SyncMode: domain.SyncModeCDC, Kafka: &domain.KafkaJobConfig{ConsumerGroup: "group-a"}},
		"cdc":      {ID: "job-image-cdc", SyncMode: domain.SyncModeCDC},
		"cdc-yaml": {ID: "job-image-cdc-yaml", JobType: domain.JobTypeCDCYAML},
	}
	for name, job := range variants {
		t.Run(name, func(t *testing.T) {
			yaml := service.buildGeneratedFlinkDeployment(job)
			if strings.TrimSpace(yaml) == "" {
				t.Fatal("generated FlinkDeployment is empty")
			}
			for _, forbidden := range []string{"shared-jars", "fetch-deps", "flink-jars-pvc"} {
				if strings.Contains(yaml, forbidden) {
					t.Fatalf("image-mode %s FlinkDeployment contains forbidden legacy artifact %q:\n%s", name, forbidden, yaml)
				}
			}
			for _, want := range []string{
				"image: registry.example.com/lakehouse/flink-runtime:v1",
				"s3.endpoint: http://minio:9000",
				"s3.path.style.access: \"true\"",
				"state.checkpoints.dir: s3://flink-state/flink",
			} {
				if !strings.Contains(yaml, want) {
					t.Fatalf("image-mode %s FlinkDeployment lost %q:\n%s", name, want, yaml)
				}
			}
		})
	}
}

func TestFlinkFetchDepsFunctionUsesCpForLocalAndWgetForHTTP(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.Mkdir(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	wgetCalled := filepath.Join(dir, "wget-called")
	fakeWget := filepath.Join(binDir, "wget")
	if err := os.WriteFile(fakeWget, []byte(fmt.Sprintf(`#!/bin/sh
printf 'called' > %q
output=''
while [ "$#" -gt 0 ]; do
  if [ "$1" = "-O" ]; then
    shift
    output="$1"
  fi
  shift
done
printf 'remote-jar' > "$output"
`, wgetCalled)), 0o755); err != nil {
		t.Fatal(err)
	}

	env := make([]string, 0, len(os.Environ())+1)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "PATH=") {
			env = append(env, entry)
		}
	}
	env = append(env, "PATH="+binDir+":"+os.Getenv("PATH"))
	run := func(t *testing.T, target, url string) {
		t.Helper()
		helper := strings.ReplaceAll(canonicalFlinkFetchDepsFunction, "%%s", "%s")
		cmd := exec.Command("sh", "-eu", "-c", helper+fmt.Sprintf("\ndownload_if_missing %q %q\n", target, url))
		cmd.Env = env
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fetch-deps helper failed: %v\n%s", err, output)
		}
	}

	localSource := filepath.Join(dir, "local.jar")
	localTarget := filepath.Join(dir, "local-target.jar")
	if err := os.WriteFile(localSource, []byte("local-jar"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, localTarget, "local://"+localSource)
	if got, err := os.ReadFile(localTarget); err != nil || string(got) != "local-jar" {
		t.Fatalf("local artifact target = %q, err=%v", got, err)
	}
	if _, err := os.Stat(wgetCalled); !os.IsNotExist(err) {
		t.Fatalf("local artifact unexpectedly invoked wget, stat error=%v", err)
	}
	if err := os.Remove(localSource); err != nil {
		t.Fatal(err)
	}
	// A matching marker makes the second run reuse the PVC cache even if the
	// original local source is no longer visible in the init container.
	run(t, localTarget, "local://"+localSource)

	httpTarget := filepath.Join(dir, "http-target.jar")
	run(t, httpTarget, "https://example.test/remote.jar")
	if got, err := os.ReadFile(httpTarget); err != nil || string(got) != "remote-jar" {
		t.Fatalf("HTTP artifact target = %q, err=%v", got, err)
	}
	if _, err := os.Stat(wgetCalled); err != nil {
		t.Fatalf("HTTP artifact did not invoke wget: %v", err)
	}
}

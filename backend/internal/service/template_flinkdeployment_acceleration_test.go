package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestAccelerationFlinkDeploymentTemplateFromBaseRewritesPartialRenderBlock(t *testing.T) {
	partial := defaultFlinkDeploymentTemplate()
	partial = strings.ReplaceAll(partial, "org.apache.flink.examples.SqlRunner", "com.lakehouse.flink.acceleration.AccelerationSqlRunner")
	partial = strings.ReplaceAll(partial, "      - /rendered-sql/statements.sql", "      - /rendered-sql/config.yaml")
	partial = strings.ReplaceAll(partial, "/sql-template/acceleration.yaml", "/sql-template/config.yaml")
	partial = strings.ReplaceAll(partial, "/rendered-sql/acceleration.yaml", "/rendered-sql/config.yaml")

	got := accelerationFlinkDeploymentTemplateFromBase(partial)

	if !strings.Contains(got, "/sql-template/config.yaml > /rendered-sql/config.yaml") {
		t.Fatalf("normalized acceleration template missing config render block:\n%s", got)
	}
	if !strings.Contains(got, "/sql-template/statements.sql > /rendered-sql/statements.sql") {
		t.Fatalf("normalized acceleration template missing statements render block:\n%s", got)
	}
	for _, forbidden := range []string{
		"cat /rendered-sql/config.yaml",
		"cat /rendered-sql/statements.sql",
		"set -eux",
		"set -x",
	} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("acceleration rendered artifacts must not be written to logs (%q):\n%s", forbidden, got)
		}
	}
	if !strings.Contains(got, `echo "Rendered acceleration config and SQL into /rendered-sql"`) {
		t.Fatalf("acceleration template missing fixed render status:\n%s", got)
	}
	if !strings.Contains(got, "args:\n      - /rendered-sql/config.yaml") {
		t.Fatalf("normalized acceleration template missing config entry arg:\n%s", got)
	}
	if strings.Contains(got, "date -D") {
		t.Fatalf("normalized acceleration template should not depend on GNU date -D flags:\n%s", got)
	}
	if !strings.Contains(got, `WINDOW_END="$(date '+%%Y-%%m-%%d %%H:%%M:%%S')"`) {
		t.Fatalf("normalized acceleration template missing portable current window end:\n%s", got)
	}
	if !strings.Contains(got, `WINDOW_START="${WINDOW_END}"`) {
		t.Fatalf("normalized acceleration template missing portable current window start:\n%s", got)
	}
	if !strings.Contains(got, `-e "s|\${WINDOW_START}|${WINDOW_START}|g"`) {
		t.Fatalf("normalized acceleration template should preserve shell variable placeholders:\n%s", got)
	}
	if !strings.Contains(got, `-e "s|\${WINDOW_END}|${WINDOW_END}|g"`) {
		t.Fatalf("normalized acceleration template should preserve shell variable placeholders:\n%s", got)
	}
}

func TestAccelerationFlinkDeploymentTemplateFromBaseRewritesVersionedSQLRunnerJar(t *testing.T) {
	base := strings.ReplaceAll(defaultFlinkDeploymentTemplate(),
		"flink-sql-runner-example.jar",
		"flink-sql-runner-example-1.2.0.jar",
	)

	got := accelerationFlinkDeploymentTemplateFromBase(base)

	if strings.Contains(got, "flink-sql-runner-example-1.2.0.jar") ||
		strings.Contains(got, "flink-sql-runner-example.jar") {
		t.Fatalf("normalized acceleration template should not keep ordinary SQL runner jars:\n%s", got)
	}
	if !strings.Contains(got, "lakehouse-acceleration-runner.jar") {
		t.Fatalf("normalized acceleration template missing acceleration runner jar:\n%s", got)
	}
}

func TestAccelerationFlinkDeploymentTemplateFromBaseRemovesLegacyRunnerCleanup(t *testing.T) {
	base := strings.ReplaceAll(
		defaultFlinkDeploymentTemplate(),
		`              mkdir -p "${USRLIB_DIR}" "${COREJARS_DIR}" "${S3_PRESTO_DIR}"`,
		`              mkdir -p "${USRLIB_DIR}" "${COREJARS_DIR}" "${S3_PRESTO_DIR}"
              rm -f "${USRLIB_DIR}"/lakehouse-acceleration-runner*.jar "${USRLIB_DIR}"/flink-sql-runner-example*.jar`,
	)

	got := accelerationFlinkDeploymentTemplateFromBase(base)

	if strings.Contains(got, `rm -f "${USRLIB_DIR}"/lakehouse-acceleration-runner*.jar`) {
		t.Fatalf("normalized acceleration template should remove legacy runner cleanup:\n%s", got)
	}
	if !strings.Contains(got, "USRLIB_DIR=${SHARED_ROOT}/acceleration-usrlib") {
		t.Fatalf("normalized acceleration template should keep isolated usrlib:\n%s", got)
	}
}

func TestBuildGeneratedAccelerationFlinkDeploymentUsesAccelerationRunner(t *testing.T) {
	service := &ArtifactTemplateService{
		cfg: config.Config{
			KubernetesNamespace:           "lakehouse",
			KubernetesFlinkImage:          "flink:1.20.3",
			KubernetesFlinkSA:             "flink-sa",
			FlinkJarsPVC:                  "flink-jars-pvc",
			FetchDepsImage:                "busybox",
			FlinkRunnerJarURL:             "https://example.com/flink-sql-runner-example-1.2.0.jar",
			FlinkAccelerationRunnerJarURL: "https://example.com/lakehouse-acceleration-runner-ci.jar",
			IcebergRuntimeJarURL:          "https://example.com/iceberg-runtime.jar",
			IcebergAWSBundleJarURL:        "https://example.com/iceberg-aws.jar",
			MySQLDriverJarURL:             "https://example.com/mysql.jar",
			ClickHouseDriverJarURL:        "https://example.com/clickhouse.jar",
			ClickHouseFlinkJarURL:         "https://example.com/clickhouse-flink.jar",
			HadoopClientAPIJarURL:         "https://example.com/hadoop-api.jar",
			HadoopClientRuntimeJarURL:     "https://example.com/hadoop-runtime.jar",
			S3PrestoPluginJarURL:          "https://example.com/s3-presto.jar",
			FlinkParquetJarURL:            "https://example.com/flink-parquet.jar",
			FlinkJDBCConnectorJarURL:      "https://example.com/flink-jdbc.jar",
			HTTPCore5JarURL:               "https://example.com/httpcore5.jar",
			HTTPClient5JarURL:             "https://example.com/httpclient5.jar",
			HTTPCore5H2JarURL:             "https://example.com/httpcore5-h2.jar",
			S3Endpoint:                    "http://minio:9000",
			S3PathStyleAccess:             "true",
			S3AccessKey:                   "ak",
			S3SecretKey:                   "sk",
		},
		accelerationFlinkDeploymentTemplate: strings.ReplaceAll(
			defaultAccelerationFlinkDeploymentTemplate(),
			"lakehouse-acceleration-runner.jar",
			"flink-sql-runner-example-1.2.0.jar",
		),
	}
	job := domain.SyncJob{
		ID:      "accel-1783164019231149207",
		Name:    "accel-test-database-collect-178316401923",
		JobType: domain.JobTypeAcceleration,
		Resources: domain.ResourceSpec{
			TaskManagerReplicas: 1,
			Parallelism:         4,
		},
	}

	got := service.buildGeneratedAccelerationFlinkDeployment(job)

	required := []string{
		"download_if_missing \"${USRLIB_DIR}/lakehouse-acceleration-runner-ci.jar\"",
		"jarURI: local:///opt/flink/usrlib/lakehouse-acceleration-runner-ci.jar",
		"entryClass: com.lakehouse.flink.acceleration.AccelerationSqlRunner",
		"args:\n      - /rendered-sql/config.yaml",
		"USRLIB_DIR=${SHARED_ROOT}/acceleration-usrlib",
		"subPath: acceleration-usrlib",
		`parallelism.default: "4"`,
		`table.exec.resource.default-parallelism: "4"`,
		"parallelism: 4",
	}
	for _, part := range required {
		if !strings.Contains(got, part) {
			t.Fatalf("generated acceleration FlinkDeployment missing %q:\n%s", part, got)
		}
	}
	forbidden := []string{
		"flink-sql-runner-example-1.2.0.jar",
		"entryClass: org.apache.flink.examples.SqlRunner",
		"args:\n      - /rendered-sql/statements.sql",
		"USRLIB_DIR=${SHARED_ROOT}/usrlib",
		"subPath: usrlib",
		`rm -f "${USRLIB_DIR}"/lakehouse-acceleration-runner*.jar`,
	}
	for _, part := range forbidden {
		if strings.Contains(got, part) {
			t.Fatalf("generated acceleration FlinkDeployment should not contain %q:\n%s", part, got)
		}
	}
	if strings.Contains(got, "%!") {
		t.Fatalf("generated acceleration FlinkDeployment contains fmt placeholder error:\n%s", got)
	}
}

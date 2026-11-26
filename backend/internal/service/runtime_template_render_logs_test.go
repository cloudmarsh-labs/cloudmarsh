package service

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

// These are copies of the old persisted platform defaults. The full default
// template keeps its long positional printf list and exercises the real hook.
func persistedDefaultRenderSQLTemplate() string {
	return strings.Replace(`# Persisted default before the log fix
apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: %s
  namespace: %s
  labels:
%s
spec:
  image: image
  flinkVersion: v1_20
  serviceAccount: service-account
  jobManager:
    resource:
      cpu: 0.5
      memory: "512m"
  taskManager:
    replicas: 1
    resource:
      cpu: 0.5
      memory: "768m"
  flinkConfiguration:
    table.local-time-zone: Asia/Shanghai
    execution.runtime-mode: BATCH
    parallelism.default: "1"
    table.exec.resource.default-parallelism: "1"
    jobmanager.memory.flink.size: "512m"
    jobmanager.memory.process.size: "1024m"
    jobmanager.memory.jvm-metaspace.size: "256m"
    jobmanager.memory.jvm-overhead.fraction: "0.1"
    jobmanager.memory.jvm-overhead.min: "192m"
    jobmanager.memory.jvm-overhead.max: "1024m"
    cat-window: "keep-custom-value"
    taskmanager.memory.flink.size: "768m"
    taskmanager.memory.process.size: "1280m"
    taskmanager.memory.jvm-metaspace.size: "256m"
    taskmanager.memory.jvm-overhead.fraction: "0.1"
    taskmanager.memory.jvm-overhead.min: "192m"
    taskmanager.memory.jvm-overhead.max: "1024m"
    classloader.resolve-order: parent-first
    classloader.parent-first-patterns.additional: org.apache.pekko.;scala.
    kubernetes.jobmanager.cpu.amount: "0.5"
    kubernetes.taskmanager.cpu.amount: "0.5"
    taskmanager.numberOfTaskSlots: "1"
    taskmanager.slot.timeout: "5 min"
    slot.request.timeout: "5 min"
    jobmanager.scheduler: Default
    execution.batch.adaptive.auto-parallelism.enabled: "false"
    env.java.opts.all: "-Duser.timezone=Asia/Shanghai"
    high-availability:
      type: kubernetes
      storageDir: s3://state
    state.checkpoints.dir: s3://checkpoints
    state.savepoints.dir: s3://savepoints
    execution.checkpointing.interval: "60s"
    s3.endpoint: http://minio:9000
    s3.path.style.access: "true"
    s3.access-key: key
    s3.secret-key: secret
    restart-strategy.type: fixed-delay
    restart-strategy.fixed-delay.attempts: "1"
    restart-strategy.fixed-delay.delay: "10s"
  podTemplate:
    metadata:
      labels:
        app.kubernetes.io/name: lakehouse-platform
    spec:
      volumes:
        - name: sql-template
          configMap:
            name: sql-template
        - name: rendered-sql
          emptyDir: {}
        - name: shared-jars
          persistentVolumeClaim:
            claimName: jars
      initContainers:
        - name: render-sql
          image: busybox
          imagePullPolicy: Always
          env:
            - name: TZ
              value: "CST-8"
          command: ["/bin/sh", "-lc"]
          args:
            - |
              set -eux
              WINDOW_END_TS="$(date +%%s)"
              WINDOW_START_TS="$((WINDOW_END_TS - 3600))"
              WINDOW_END="$(date -D '%%s' -d "${WINDOW_END_TS}" '+%%Y-%%m-%%d %%H:%%M:%%S')"
              WINDOW_START="$(date -D '%%s' -d "${WINDOW_START_TS}" '+%%Y-%%m-%%d %%H:%%M:%%S')"

              sed \
                -e "s|\${WINDOW_START}|${WINDOW_START}|g" \
                -e "s|\${WINDOW_END}|${WINDOW_END}|g" \
                /sql-template/statements.sql > /rendered-sql/statements.sql

              echo "WINDOW_START=${WINDOW_START}"
              echo "WINDOW_END=${WINDOW_END}"
              cat /rendered-sql/statements.sql
          volumeMounts:
            - name: sql-template
              mountPath: /sql-template
              readOnly: true
            - name: rendered-sql
              mountPath: /rendered-sql
        - name: fetch-deps
          image: busybox
          imagePullPolicy: Always
          env:
            - name: TZ
              value: "CST-8"
          command: ["/bin/sh","-lc"]
          args:
            - |
              set -eu
              # The downloader's own diagnostics must remain untouched.
              cat /rendered-sql/statements.sql
            - |
              this: is-an-unrelated-argument
          volumeMounts:
            - name: shared-jars
              mountPath: /shared
        - name: custom-init
          image: busybox
          command: ["/bin/sh", "-lc"]
          args:
            - |
              set -eux
              cat /rendered-sql/statements.sql
  job:
    jarURI: local:///opt/flink/usrlib/flink-sql-runner-example.jar
    entryClass: org.apache.flink.examples.SqlRunner
    args:
      - /rendered-sql/statements.sql
    parallelism: 1
    upgradeMode: savepoint
    state: running
`, "%%s", "%s", 1)
}

func persistedLakehouseRenderSQLTemplate() string {
	return strings.Replace(persistedDefaultRenderSQLTemplate(), "  podTemplate:\n    metadata:\n      labels:\n%s\n    spec:\n", `  jobManager:
    podTemplate:
      spec:
        initContainers:
          - name: render-sql
            args:
              - |
                set -eux
                cat /rendered-sql/statements.sql
                cat /rendered-sql/config.yaml
                echo "Custom lakehouse renderer"
  taskManager:
    podTemplate:
      spec:
        initContainers:
          - name: render-sql
            args:
              - |-
                set -eux
                cat /rendered-sql/statements.sql
                cat /rendered-sql/config.yaml
                echo "Custom task renderer"
  podTemplate:
    metadata:
      labels:
%s
    spec:
`, 1)
}

func persistedAccelerationRenderSQLTemplate() string {
	return strings.ReplaceAll(strings.Replace(persistedDefaultRenderSQLTemplate(),
		"              cat /rendered-sql/statements.sql\n",
		"              cat /rendered-sql/statements.sql\n              cat /rendered-sql/config.yaml\n", 1),
		"> /rendered-sql/statements.sql", "> /rendered-sql/config.yaml")
}

func TestNormalizeRenderSQLLogCommandsUsesActualScalarLines(t *testing.T) {
	input := `spec:
  podTemplate:
    spec:
      initContainers:
        - name: render-sql
          args:
            - |
              set -eux
              cat /rendered-sql/statements.sql
              cat /rendered-sql/config.yaml
              echo "Rendered SQL into /rendered-sql/statements.sql"
        - name: custom-init
          args:
            - |
              set -eux
              cat /rendered-sql/statements.sql
        - name: fetch-deps
          args:
            - |
              set -eux
              cat /rendered-sql/statements.sql
`
	got := normalizeRenderSQLLogCommands(input)
	for _, want := range []string{
		"- |\n",
		"echo \"Rendered SQL into /rendered-sql/statements.sql\"",
		"        - name: custom-init\n          args:\n            - |\n              set -eux\n              cat /rendered-sql/statements.sql\n",
		"        - name: fetch-deps\n          args:\n            - |\n              set -eux\n              cat /rendered-sql/statements.sql\n",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected content missing %q:\n%s", want, got)
		}
	}
	if next := normalizeRenderSQLLogCommands(got); next != got {
		t.Fatalf("normalization is not idempotent:\n%s", next)
	}
}

func assertNoRenderSQLLogCommands(t *testing.T, script string) {
	t.Helper()
	for _, forbidden := range []string{"cat " + renderSQLStatementsFile, "cat " + renderSQLConfigFile, "set -x"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("render-sql still writes a diagnostic (%q):\n%s", forbidden, script)
		}
	}
}

func assertRenderSQLInitializationArgument(t *testing.T, content string) {
	t.Helper()
	for _, container := range renderSQLInitContainers(t, content) {
		args := runtimeLogMappingValue(container, "args")
		if args == nil || args.Kind != yaml.SequenceNode || len(args.Content) != 1 || !runtimeLogBlockScalar(args.Content[0]) {
			t.Fatalf("render-sql init container has an unexpected args block: %#v", container)
		}
	}
}

func TestRenderFlinkDeploymentFormatRemovesLegacyRenderSQLLogs(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{
		KubernetesNamespace:           "lakehouse",
		KubernetesFlinkImage:          "flink:1.20",
		KubernetesFlinkSA:             "flink-sa",
		FetchDepsImage:                "busybox:1.36",
		FlinkRunnerJarURL:             "runner.jar",
		FlinkAccelerationRunnerJarURL: "acceleration-runner.jar",
		IcebergRuntimeJarURL:          "iceberg.jar",
		IcebergAWSBundleJarURL:        "aws.jar",
		MySQLDriverJarURL:             "mysql.jar",
		ClickHouseDriverJarURL:        "clickhouse.jar",
		ClickHouseFlinkJarURL:         "clickhouse-flink.jar",
		HadoopClientAPIJarURL:         "hadoop-api.jar",
		HadoopClientRuntimeJarURL:     "hadoop-runtime.jar",
		S3PrestoPluginJarURL:          "s3-presto.jar",
		FlinkParquetJarURL:            "parquet.jar",
		FlinkJDBCConnectorJarURL:      "jdbc.jar",
		HTTPCore5JarURL:               "httpcore5.jar",
		HTTPClient5JarURL:             "httpclient5.jar",
		HTTPCore5H2JarURL:             "httpcore5-h2.jar",
	})
	job := domain.SyncJob{
		ID:        "job-persisted-render-log",
		Resources: domain.ResourceSpec{TaskManagerReplicas: 1, Parallelism: 1},
	}
	for _, test := range []struct {
		name string
		old  string
	}{
		{name: "default", old: persistedDefaultRenderSQLTemplate()},
		{name: "lakehouse", old: persistedLakehouseRenderSQLTemplate()},
		{name: "acceleration", old: persistedAccelerationRenderSQLTemplate()},
	} {
		t.Run(test.name, func(t *testing.T) {
			var got string
			if test.name == "acceleration" {
				service.accelerationFlinkDeploymentTemplate = test.old
				got = service.buildGeneratedAccelerationFlinkDeployment(job)
			} else {
				got = service.buildGeneratedFlinkDeploymentWithTemplate(job, test.old)
			}
			containers := renderSQLInitContainers(t, got)
			if strings.Contains(test.old, " echo \"Custom lakehouse renderer\"") && len(containers) != 3 {
				t.Fatalf("lakehouse output render-sql container count = %d, want 3:\n%s", len(containers), got)
			}
			for _, container := range containers {
				assertNoRenderSQLLogCommands(t, runtimeLogMappingValue(container, "args").Content[0].Value)
			}
			for _, want := range []string{
				"echo \"WINDOW_START=${WINDOW_START}\"",
				"echo \"WINDOW_END=${WINDOW_END}\"",
				"    cat-window: \"keep-custom-value\"",
				"              set -eu\n              # The downloader's own diagnostics must remain untouched.\n              cat /rendered-sql/statements.sql\n",
				"              this: is-an-unrelated-argument\n",
				"        - name: custom-init\n          image: busybox\n          command: [\"/bin/sh\", \"-lc\"]\n          args:\n            - |\n              set -eux\n              cat /rendered-sql/statements.sql\n",
				"        - name: sidecar\n          args:\n            - |\n              set -eux\n              cat /rendered-sql/statements.sql\n",
			} {
				if strings.Contains(test.old, want) && !strings.Contains(got, want) {
					t.Fatalf("%s output lost render status %q:\n%s", test.name, want, got)
				}
			}
			var document yaml.Node
			if err := yaml.Unmarshal([]byte(got), &document); err != nil {
				t.Fatalf("rendered %s template is invalid YAML: %v\n%s", test.name, err, got)
			}
		})
	}
}

package service

import (
	"fmt"
	"regexp"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) BuildConfigMapYAML(job domain.SyncJob, preview domain.ArtifactPreview) string {
	return fmt.Sprintf(`apiVersion: v1
kind: ConfigMap
metadata:
  name: %s
  namespace: %s
  labels:
%s
data:
  statements.sql: |
%s
  flinkdeployment.yaml: |
%s
`,
		preview.Resources.ConfigMapName,
		s.cfg.KubernetesNamespace,
		s.resourceLabelsYAML(job, 4),
		indentYAML(preview.SQL, 4),
		indentYAML(preview.FlinkDeploymentYAML, 4),
	)
}

func (s *ArtifactTemplateService) buildGeneratedFlinkDeployment(job domain.SyncJob) string {
	resources := s.ResourceRefs(job)
	return fmt.Sprintf(`apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: %s
  namespace: %s
  labels:
%s
spec:
  image: %s
  flinkVersion: v1_20
  serviceAccount: %s
  jobManager:
    resource:
      memory: "1024m"
  taskManager:
    replicas: %d
    resource:
      memory: "1024m"
  flinkConfiguration:
    table.local-time-zone: Asia/Shanghai
    execution.runtime-mode: BATCH
    parallelism.default: "1"
    table.exec.resource.default-parallelism: "1"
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
      storageDir: %s
    state.checkpoints.dir: %s
    state.savepoints.dir: %s
    execution.checkpointing.interval: "%s"
    s3.endpoint: %s
    s3.path.style.access: "%s"
    s3.access-key: %s
    s3.secret-key: %s
    restart-strategy.type: fixed-delay
    restart-strategy.fixed-delay.attempts: "1"
    restart-strategy.fixed-delay.delay: "10s"
  podTemplate:
    metadata:
      labels:
%s
    spec:
      volumes:
        - name: sql-template
          configMap:
            name: %s
        - name: rendered-sql
          emptyDir: {}
        - name: shared-jars
          persistentVolumeClaim:
            claimName: %s
      initContainers:
        - name: render-sql
          image: %s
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
          image: %s
          imagePullPolicy: Always
          env:
            - name: TZ
              value: "CST-8"
          command: ["/bin/sh","-lc"]
          args:
            - |
              set -eux
              SHARED_ROOT=/shared
              USRLIB_DIR=${SHARED_ROOT}/usrlib
              COREJARS_DIR=${SHARED_ROOT}/corejars
              PLUGINS_DIR=${SHARED_ROOT}/plugins
              S3_PRESTO_DIR=${PLUGINS_DIR}/s3-fs-presto
              mkdir -p "${USRLIB_DIR}" "${COREJARS_DIR}" "${S3_PRESTO_DIR}"
              download_if_missing() {
                target="$1"
                url="$2"
                if [ -f "$target" ]; then
                  echo "Reuse cached $(basename "$target")"
                else
                  tmp="${target}.downloading"
                  rm -f "$tmp"
                  echo "Downloading $(basename "$target")"
                  wget -O "$tmp" "$url"
                  mv "$tmp" "$target"
                fi
              }
              download_if_missing "${USRLIB_DIR}/flink-sql-runner-example.jar" "%s"
              download_if_missing "${COREJARS_DIR}/iceberg-flink-runtime.jar" "%s"
              download_if_missing "${COREJARS_DIR}/iceberg-aws-bundle.jar" "%s"
              download_if_missing "${COREJARS_DIR}/mysql-connector-j.jar" "%s"
              download_if_missing "${COREJARS_DIR}/clickhouse-jdbc.jar" "%s"
              download_if_missing "${COREJARS_DIR}/flink-connector-jdbc-clickhouse.jar" "%s"
              download_if_missing "${COREJARS_DIR}/hadoop-client-api.jar" "%s"
              download_if_missing "${COREJARS_DIR}/hadoop-client-runtime.jar" "%s"
              download_if_missing "${S3_PRESTO_DIR}/flink-s3-fs-presto.jar" "%s"
              download_if_missing "${COREJARS_DIR}/flink-parquet.jar" "%s"
              download_if_missing "${COREJARS_DIR}/flink-connector-jdbc.jar" "%s"
              download_if_missing "${COREJARS_DIR}/httpcore5.jar" "%s"
              download_if_missing "${COREJARS_DIR}/httpclient5.jar" "%s"
              download_if_missing "${COREJARS_DIR}/httpcore5-h2.jar" "%s"
          volumeMounts:
            - name: shared-jars
              mountPath: /shared
      containers:
        - name: flink-main-container
          env:
            - name: TZ
              value: "Asia/Shanghai"
          volumeMounts:
            - name: rendered-sql
              mountPath: /rendered-sql
              readOnly: true
            - name: shared-jars
              mountPath: /opt/flink/usrlib
              subPath: usrlib
            - name: shared-jars
              mountPath: /opt/flink/lib/flink-connector-jdbc.jar
              subPath: corejars/flink-connector-jdbc.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/flink-connector-jdbc-clickhouse.jar
              subPath: corejars/flink-connector-jdbc-clickhouse.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/clickhouse-jdbc.jar
              subPath: corejars/clickhouse-jdbc.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/iceberg-flink-runtime.jar
              subPath: corejars/iceberg-flink-runtime.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/iceberg-aws-bundle.jar
              subPath: corejars/iceberg-aws-bundle.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/mysql-connector-j.jar
              subPath: corejars/mysql-connector-j.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/hadoop-client-api.jar
              subPath: corejars/hadoop-client-api.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/hadoop-client-runtime.jar
              subPath: corejars/hadoop-client-runtime.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/flink-parquet.jar
              subPath: corejars/flink-parquet.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/httpcore5.jar
              subPath: corejars/httpcore5.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/httpclient5.jar
              subPath: corejars/httpclient5.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/httpcore5-h2.jar
              subPath: corejars/httpcore5-h2.jar
            - name: shared-jars
              mountPath: /opt/flink/plugins/s3-fs-presto
              subPath: plugins/s3-fs-presto
  job:
    jarURI: local:///opt/flink/usrlib/flink-sql-runner-example.jar
    entryClass: org.apache.flink.examples.SqlRunner
    args:
      - /rendered-sql/statements.sql
    parallelism: %d
    upgradeMode: savepoint
    state: running
`, resources.FlinkDeploymentName,
		s.cfg.KubernetesNamespace,
		s.resourceLabelsYAML(job, 4),
		s.cfg.KubernetesFlinkImage,
		s.cfg.KubernetesFlinkSA,
		job.Resources.TaskManagerReplicas,
		s.flinkHAStorageDir(job),
		s.flinkCheckpointDir(job),
		s.flinkSavepointDir(job),
		s.checkpointInterval(job),
		s.cfg.S3Endpoint,
		s.cfg.S3PathStyleAccess,
		s.cfg.S3AccessKey,
		s.cfg.S3SecretKey,
		s.resourceLabelsYAML(job, 8),
		resources.ConfigMapName,
		s.cfg.FlinkJarsPVC,
		s.cfg.FetchDepsImage,
		s.cfg.FetchDepsImage,
		s.cfg.FlinkRunnerJarURL,
		s.cfg.IcebergRuntimeJarURL,
		s.cfg.IcebergAWSBundleJarURL,
		s.cfg.MySQLDriverJarURL,
		s.cfg.ClickHouseDriverJarURL,
		s.cfg.ClickHouseFlinkJarURL,
		s.cfg.HadoopClientAPIJarURL,
		s.cfg.HadoopClientRuntimeJarURL,
		s.cfg.S3PrestoPluginJarURL,
		s.cfg.FlinkParquetJarURL,
		s.cfg.FlinkJDBCConnectorJarURL,
		s.cfg.HTTPCore5JarURL,
		s.cfg.HTTPClient5JarURL,
		s.cfg.HTTPCore5H2JarURL,
		job.Resources.Parallelism)
}

func (s *ArtifactTemplateService) buildGeneratedCronJob(job domain.SyncJob) string {
	if !job.Schedule.Enabled {
		return "# scheduling disabled\n"
	}
	resources := s.ResourceRefs(job)
	return fmt.Sprintf(`apiVersion: batch/v1
kind: CronJob
metadata:
  name: %s
  namespace: %s
  labels:
%s
spec:
  schedule: "%s"
  timeZone: "Asia/Shanghai"
  startingDeadlineSeconds: 300
  concurrencyPolicy: Replace
  successfulJobsHistoryLimit: 3
  failedJobsHistoryLimit: 3
  jobTemplate:
    metadata:
      labels:
%s
    spec:
      activeDeadlineSeconds: 180
      backoffLimit: 1
      template:
        metadata:
          labels:
%s
        spec:
          serviceAccountName: %s
          restartPolicy: Never
          containers:
            - name: trigger
              image: %s
              env:
                - name: TZ
                  value: "Asia/Shanghai"
              command:
                - /bin/sh
                - -c
                - |
                  echo "[$(date)] Deleting old FlinkDeployment..."
                  kubectl delete flinkdeployment %s -n %s --ignore-not-found=true
                  echo "[$(date)] Waiting for cleanup..."
                  sleep 15
                  echo "[$(date)] Creating new FlinkDeployment..."
                  kubectl apply -f /opt/flink-deployment/flinkdeployment.yaml
                  echo "[$(date)] Done."
              volumeMounts:
                - name: flinkdeployment-artifact
                  mountPath: /opt/flink-deployment
          volumes:
            - name: flinkdeployment-artifact
              configMap:
                name: %s
                items:
                  - key: flinkdeployment.yaml
                    path: flinkdeployment.yaml
`, resources.CronJobName, s.cfg.KubernetesNamespace, s.resourceLabelsYAML(job, 4), job.Schedule.Cron, s.resourceLabelsYAML(job, 8), s.resourceLabelsYAML(job, 12), s.cfg.KubernetesCronJobSA, s.cfg.KubernetesKubectlImage, resources.FlinkDeploymentName, s.cfg.KubernetesNamespace, resources.ConfigMapName)
}

func (s *ArtifactTemplateService) configMapName(job domain.SyncJob) string {
	return s.ResourceRefs(job).ConfigMapName
}

func (s *ArtifactTemplateService) flinkDeploymentName(job domain.SyncJob) string {
	return s.ResourceRefs(job).FlinkDeploymentName
}

func (s *ArtifactTemplateService) cronJobName(job domain.SyncJob) string {
	return s.ResourceRefs(job).CronJobName
}

func shouldUseCronJobOverride(value string) bool {
	trimmed := strings.TrimSpace(value)
	return trimmed != "" && !strings.HasPrefix(trimmed, "#")
}

func (s *ArtifactTemplateService) flinkHAStorageDir(job domain.SyncJob) string {
	return fmt.Sprintf("%s/ha/%s", strings.TrimRight(s.cfg.FlinkStateRoot, "/"), s.flinkDeploymentName(job))
}

func (s *ArtifactTemplateService) flinkCheckpointDir(job domain.SyncJob) string {
	return fmt.Sprintf("%s/checkpoints/%s", strings.TrimRight(s.cfg.FlinkStateRoot, "/"), s.flinkDeploymentName(job))
}

func (s *ArtifactTemplateService) flinkSavepointDir(job domain.SyncJob) string {
	return fmt.Sprintf("%s/savepoints/%s", strings.TrimRight(s.cfg.FlinkStateRoot, "/"), s.flinkDeploymentName(job))
}

func (s *ArtifactTemplateService) checkpointInterval(job domain.SyncJob) string {
	if job.SyncMode == domain.SyncModeIncremental {
		return "60s"
	}
	return "120s"
}

func indentYAML(value string, spaces int) string {
	padding := strings.Repeat(" ", spaces)
	lines := strings.Split(strings.TrimRight(value, "\n"), "\n")
	for index, line := range lines {
		lines[index] = padding + line
	}
	return strings.Join(lines, "\n")
}

func k8sName(value string) string {
	normalized := strings.ToLower(value)
	normalized = regexp.MustCompile(`[^a-z0-9-]+`).ReplaceAllString(normalized, "-")
	normalized = strings.Trim(normalized, "-")
	if normalized == "" {
		return "lakehouse-job"
	}
	if len(normalized) > 53 {
		return normalized[:53]
	}
	return normalized
}

func k8sJoinedName(base, suffix string, maxLen int) string {
	joined := k8sName(strings.Trim(strings.Join([]string{base, suffix}, "-"), "-"))
	if maxLen <= 0 || len(joined) <= maxLen {
		return joined
	}
	return strings.Trim(joined[:maxLen], "-")
}

func (s *ArtifactTemplateService) resourceBaseName(job domain.SyncJob) string {
	namePart := trimK8sToken(k8sName(job.Name), 28)
	if namePart == "" {
		namePart = "lakehouse-job"
	}
	suffix := shortK8sSuffix(job.ID)
	return k8sJoinedName(namePart, suffix, 40)
}

func (s *ArtifactTemplateService) resourceLabelsYAML(job domain.SyncJob, spaces int) string {
	padding := strings.Repeat(" ", spaces)
	safeName := s.resourceBaseName(job)
	return strings.Join([]string{
		fmt.Sprintf("%sapp.kubernetes.io/name: lakehouse-platform", padding),
		fmt.Sprintf("%sapp.kubernetes.io/part-of: lakehouse-platform", padding),
		fmt.Sprintf("%sapp.kubernetes.io/managed-by: lakehouse-platform-api", padding),
		fmt.Sprintf("%slakehouse-platform/job-id: %q", padding, job.ID),
		fmt.Sprintf("%slakehouse-platform/job-name: %q", padding, safeName),
	}, "\n")
}

func shortK8sSuffix(value string) string {
	cleaned := regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(value), "")
	if cleaned == "" {
		return "runtime"
	}
	if len(cleaned) > 8 {
		return cleaned[len(cleaned)-8:]
	}
	return cleaned
}

func trimK8sToken(value string, maxLen int) string {
	value = strings.Trim(value, "-")
	if maxLen <= 0 || len(value) <= maxLen {
		return value
	}
	return strings.Trim(value[:maxLen], "-")
}

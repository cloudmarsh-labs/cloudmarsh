package service

import (
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) buildGeneratedCDCYAMLFlinkDeployment(job domain.SyncJob) string {
	resources := s.ResourceRefs(job)
	template := s.cdcYAMLFlinkDeploymentTemplateFormat()
	args := []any{
		resources.FlinkDeploymentName,
		s.cfg.KubernetesNamespace,
		s.resourceLabelsYAML(job, 4),
		s.cfg.KubernetesFlinkImage,
		s.cfg.KubernetesFlinkSA,
		job.Resources.TaskManagerReplicas,
		maxInt(job.Resources.Parallelism, 1),
		maxInt(job.Resources.Parallelism, 1),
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
		s.cfg.FlinkCDCDistJarURL,
		s.cfg.FlinkCDCPipelineMySQLJarURL,
		s.cfg.FlinkCDCPipelineIcebergJarURL,
		s.cfg.IcebergRuntimeJarURL,
		s.cfg.IcebergAWSBundleJarURL,
		s.cfg.MySQLDriverJarURL,
		s.cfg.HadoopClientAPIJarURL,
		s.cfg.HadoopClientRuntimeJarURL,
		s.cfg.S3PrestoPluginJarURL,
		s.cfg.FlinkParquetJarURL,
		s.cfg.HTTPCore5JarURL,
		s.cfg.HTTPClient5JarURL,
		s.cfg.HTTPCore5H2JarURL,
		maxInt(job.Resources.Parallelism, 1),
	}
	if strings.Contains(template, "upgradeMode: %s") {
		args = append(args, string(normalizeCDCUpgradeMode(job.CDC.UpgradeMode)))
	}
	return renderFlinkDeploymentTemplate(template, job.Resources, args...)
}

func defaultCDCYAMLFlinkDeploymentTemplate() string {
	return `apiVersion: flink.apache.org/v1beta1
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
      cpu: %s
      memory: "%s"
  taskManager:
    replicas: %d
    resource:
      cpu: %s
      memory: "%s"
  flinkConfiguration:
    table.local-time-zone: Asia/Shanghai
    execution.runtime-mode: STREAMING
    parallelism.default: "%d"
    table.exec.resource.default-parallelism: "%d"
    classloader.resolve-order: parent-first
    kubernetes.jobmanager.cpu.amount: "0.5"
    kubernetes.taskmanager.cpu.amount: "0.5"
    taskmanager.numberOfTaskSlots: "1"
    taskmanager.slot.timeout: "5 min"
    slot.request.timeout: "5 min"
    jobmanager.scheduler: Default
    env.java.opts.all: "-Duser.timezone=Asia/Shanghai"
    high-availability:
      type: kubernetes
      storageDir: %s
    state.checkpoints.dir: %s
    state.savepoints.dir: %s
    execution.checkpointing.interval: "%s"
    execution.checkpointing.externalized-checkpoint-retention: RETAIN_ON_CANCELLATION
    s3.endpoint: %s
    s3.path.style.access: "%s"
    s3.access-key: %s
    s3.secret-key: %s
    restart-strategy.type: fixed-delay
    restart-strategy.fixed-delay.attempts: "10"
    restart-strategy.fixed-delay.delay: "120s"
  podTemplate:
    metadata:
      labels:
%s
    spec:
      volumes:
        - name: pipeline-yaml
          configMap:
            name: %s
            items:
              - key: pipeline.yaml
                path: pipeline.yaml
        - name: shared-jars
          persistentVolumeClaim:
            claimName: %s
      initContainers:
        - name: fetch-deps
          image: %s
          imagePullPolicy: Always
          env:
            - name: TZ
              value: "CST-8"
          command: ["/bin/sh", "-lc"]
          args:
            - |
              set -eux
              SHARED_ROOT=/shared
              COREJARS_DIR=${SHARED_ROOT}/corejars
              PLUGINS_DIR=${SHARED_ROOT}/plugins
              S3_PRESTO_DIR=${PLUGINS_DIR}/s3-fs-presto
              mkdir -p "${COREJARS_DIR}" "${S3_PRESTO_DIR}"

              download_if_missing() {
                target="$1"
                url="$2"
                marker="${target}.url"
                if [ -f "$target" ] && [ -f "$marker" ] && [ "$(cat "$marker")" = "$url" ]; then
                  echo "Reuse cached $(basename "$target")"
                else
                  tmp="${target}.$$.downloading"
                  rm -f "$tmp"
                  echo "Downloading $(basename "$target")"
                  wget -O "$tmp" "$url"
                  mv "$tmp" "$target"
                  printf '%%s' "$url" > "$marker"
                fi
              }

              download_if_missing "${COREJARS_DIR}/flink-cdc-dist.jar" "%s"
              download_if_missing "${COREJARS_DIR}/flink-cdc-pipeline-connector-mysql.jar" "%s"
              download_if_missing "${COREJARS_DIR}/flink-cdc-pipeline-connector-iceberg.jar" "%s"
              download_if_missing "${COREJARS_DIR}/iceberg-flink-runtime.jar" "%s"
              download_if_missing "${COREJARS_DIR}/iceberg-aws-bundle.jar" "%s"
              download_if_missing "${COREJARS_DIR}/mysql-connector-j.jar" "%s"
              download_if_missing "${COREJARS_DIR}/hadoop-client-api.jar" "%s"
              download_if_missing "${COREJARS_DIR}/hadoop-client-runtime.jar" "%s"
              download_if_missing "${S3_PRESTO_DIR}/flink-s3-fs-presto.jar" "%s"
              download_if_missing "${COREJARS_DIR}/flink-parquet.jar" "%s"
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
            - name: pipeline-yaml
              mountPath: /opt/flink/flink-cdc/conf
              readOnly: true
            - name: shared-jars
              mountPath: /opt/flink/lib/flink-cdc-dist.jar
              subPath: corejars/flink-cdc-dist.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/flink-cdc-pipeline-connector-mysql.jar
              subPath: corejars/flink-cdc-pipeline-connector-mysql.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/flink-cdc-pipeline-connector-iceberg.jar
              subPath: corejars/flink-cdc-pipeline-connector-iceberg.jar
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
    jarURI: local:///opt/flink/lib/flink-cdc-dist.jar
    entryClass: org.apache.flink.cdc.cli.CliFrontend
    args:
      - --use-mini-cluster
      - /opt/flink/flink-cdc/conf/pipeline.yaml
    parallelism: %d
    upgradeMode: %s
    state: running
`
}

package service

import (
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) buildGeneratedCDCYAMLFlinkDeployment(job domain.SyncJob) string {
	resources := s.ResourceRefs(job)
	runtimeResources := job.Resources
	template := s.cdcYAMLFlinkDeploymentTemplateFormat()
	args := []any{
		resources.FlinkDeploymentName,
		s.cfg.KubernetesNamespace,
		s.resourceLabelsYAML(job, 4),
		s.cfg.KubernetesFlinkImage,
		s.cfg.KubernetesFlinkSA,
		runtimeResources.TaskManagerReplicas,
		maxInt(runtimeResources.Parallelism, 1),
		maxInt(runtimeResources.Parallelism, 1),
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
		maxInt(runtimeResources.Parallelism, 1),
	}
	if strings.Contains(template, "upgradeMode: %s") {
		args = append(args, string(normalizeCDCUpgradeMode(job.CDC.UpgradeMode)))
	}
	tuneMemory := false
	for _, line := range strings.Split(template, "\n") {
		if strings.HasPrefix(line, "    jobmanager.memory.") || strings.HasPrefix(line, "    taskmanager.memory.") {
			tuneMemory = true
			break
		}
	}
	rendered := renderFlinkDeploymentTemplateWithMemoryTuning(template, runtimeResources, tuneMemory, args...)
	if strings.EqualFold(strings.TrimSpace(s.cfg.FlinkArtifactMode), "image") {
		rendered = stripFlinkSharedArtifacts(rendered)
	}
	return rendered
}

func defaultCDCYAMLFlinkDeploymentYAMLTemplate() string {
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
    # Keep the process sizes above Flink's framework, metaspace, and JVM
    # overhead requirements while keeping the local profile small enough for
    # Docker Desktop. The resource.memory values below are the process sizes.
    jobmanager.memory.flink.size: "512m"
    jobmanager.memory.process.size: "1024m"
    taskmanager.memory.flink.size: "768m"
    taskmanager.memory.process.size: "1280m"
    jobmanager.memory.jvm-metaspace.size: "256m"
    jobmanager.memory.jvm-overhead.fraction: "0.1"
    jobmanager.memory.jvm-overhead.min: "192m"
    jobmanager.memory.jvm-overhead.max: "1024m"
    taskmanager.memory.jvm-metaspace.size: "256m"
    taskmanager.memory.jvm-overhead.fraction: "0.1"
    taskmanager.memory.jvm-overhead.min: "192m"
    taskmanager.memory.jvm-overhead.max: "1024m"
    # Iceberg RESTCatalog must share the parent Iceberg API classes loaded by
    # Flink; child-first loading creates a second Catalog interface and causes
    # a ClassCastException in the CDC Iceberg sink.
    classloader.resolve-order: parent-first
    classloader.parent-first-patterns.additional: org.apache.pekko.;scala.
    kubernetes.jobmanager.cpu.amount: "0.5"
    kubernetes.taskmanager.cpu.amount: "0.5"
    taskmanager.numberOfTaskSlots: "1"
    taskmanager.slot.timeout: "5 min"
    slot.request.timeout: "5 min"
    jobmanager.scheduler: Default
    env.java.opts.all: "-Duser.timezone=Asia/Shanghai"
    high-availability.type: kubernetes
    high-availability.storageDir: %s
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
                  return 0
                fi
                tmp="${target}.$$.downloading"
                rm -f "$tmp"
                case "$url" in
                  local://*|file://*)
                    source_path="${url#*://}"
                    [ -f "$source_path" ] || { echo "Missing local artifact: $source_path" >&2; exit 1; }
                    if [ "$source_path" = "$target" ]; then
                      echo "Using local artifact $(basename "$target")"
                      printf '%%s' "$url" > "$marker"
                      return 0
                    fi
                    echo "Copying local $(basename "$target")"
                    cp "$source_path" "$tmp"
                    ;;
                  http://*|https://*)
                    echo "Downloading $(basename "$target")"
                    wget -O "$tmp" "$url"
                    ;;
                  *)
                    echo "Unsupported artifact URL (expected local://, file://, http://, or https://): $url" >&2
                    exit 1
                    ;;
                esac
                mv "$tmp" "$target"
                printf '%%s' "$url" > "$marker"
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
            # The CDC connector factories are loaded from Flink's parent
            # classloader. Keep the distribution beside the connector
            # libraries so org.apache.flink.cdc.common classes are visible
            # when the Iceberg sink factory is discovered.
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
    # The CDC composer feeds pipeline.jars through Flink's URL parser.  The
    # local scheme is accepted by the Flink operator for ordinary jobs but
    # is rejected by that parser (unknown protocol: local), so use a local
    # file URI for the mounted distribution jar.
    jarURI: file:///opt/flink/lib/flink-cdc-dist.jar
    entryClass: org.apache.flink.cdc.cli.CliFrontend
    args:
      - --use-mini-cluster
      - /opt/flink/flink-cdc/conf/pipeline.yaml
    parallelism: %d
    upgradeMode: %s
    state: running
`
}

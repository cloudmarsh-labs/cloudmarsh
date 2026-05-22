package service

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

type ArtifactTemplateService struct {
	cfg config.Config
}

func NewArtifactTemplateService(cfg config.Config) *ArtifactTemplateService {
	return &ArtifactTemplateService{
		cfg: cfg,
	}
}

func (s *ArtifactTemplateService) Build(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (domain.ArtifactPreview, error) {
	sql, err := s.buildSQL(job, source, table)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}

	resources := s.ResourceRefs(job)

	flinkDeploymentYAML := s.buildGeneratedFlinkDeployment(job)
	if strings.TrimSpace(job.FlinkDeploymentOverride) != "" {
		flinkDeploymentYAML = job.FlinkDeploymentOverride
	}

	cronJobYAML := s.buildGeneratedCronJob(job)
	if job.Schedule.Enabled && shouldUseCronJobOverride(job.CronJobOverride) {
		cronJobYAML = job.CronJobOverride
	}

	return domain.ArtifactPreview{
		SQL:                 sql,
		FlinkDeploymentYAML: flinkDeploymentYAML,
		CronJobYAML:         cronJobYAML,
		Resources:           resources,
	}, nil
}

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

func (s *ArtifactTemplateService) ResourceRefs(job domain.SyncJob) domain.ArtifactResources {
	baseName := s.resourceBaseName(job)
	return domain.ArtifactResources{
		Namespace:            s.cfg.KubernetesNamespace,
		BaseName:             baseName,
		ConfigMapName:        k8sJoinedName(baseName, "artifacts", 52),
		FlinkDeploymentName:  baseName,
		CronJobName:          k8sJoinedName(baseName, "scheduler", 52),
		JobManagerPodPrefix:  k8sJoinedName(baseName, "jm", 58),
		TaskManagerPodPrefix: k8sJoinedName(baseName, "tm", 58),
		LabelSelector:        fmt.Sprintf("app.kubernetes.io/part-of=lakehouse-platform,lakehouse-platform/job-id=%s", job.ID),
	}
}

func (s *ArtifactTemplateService) buildSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	if isLakehouseEndpoint(job.SourceID) && isLakehouseEndpoint(job.TargetSourceID) {
		return s.buildLakehouseToLakehouseSQL(job), nil
	}
	if !isLakehouseEndpoint(job.TargetSourceID) {
		return s.buildLakehouseToClickHouseSQL(job, source, table)
	}

	if job.SQLMode == domain.SQLModeCustom && job.SQLOverride != "" {
		userSQL := stripManagedMetadataSQL(strings.TrimSpace(job.SQLOverride))
		userSQL = s.injectManagedMetadataSQL(job, table, userSQL)
		return s.buildCustomSQLWithManagedBootstrap(job, source, table, userSQL), nil
	}

	if err := validateJobSourceCompatibility(source); err != nil {
		return "", err
	}

	bootstrapSQL := s.buildManagedBootstrapSQL(job, source, table)
	userSQL := s.buildGeneratedUserSQL(job, source, table)
	userSQL = s.injectManagedMetadataSQL(job, table, userSQL)
	return bootstrapSQL + "\n\n" + userSQL, nil
}

func (s *ArtifactTemplateService) buildLakehouseToLakehouseSQL(job domain.SyncJob) string {
	userSQL := strings.TrimSpace(job.SQLOverride)
	if userSQL == "" {
		userSQL = s.buildGeneratedLakehouseToLakehouseUserSQL(job)
	}
	if !shouldInjectManagedBootstrap(userSQL) || isSelfManagedCustomSQL(userSQL, job.SourceCatalog) {
		return userSQL
	}

	sections := []string{
		s.buildManagedCatalogBootstrapSQLForCatalog(job.SourceCatalog),
	}
	if contextSection := buildManagedLakehouseSourceContextSectionIfMissing(userSQL, job.SourceCatalog, job.SourceDatabase); contextSection != "" {
		sections = append(sections, contextSection)
	}
	bootstrapSQL := wrapManagedBootstrapSQL(sections)
	if bootstrapSQL == "" {
		return userSQL
	}
	return bootstrapSQL + "\n\n" + userSQL
}

func (s *ArtifactTemplateService) buildLakehouseToClickHouseSQL(job domain.SyncJob, target domain.SourceInstance, targetTable domain.SourceTable) (string, error) {
	if err := validateJobSourceCompatibility(target); err != nil {
		return "", err
	}
	if len(targetTable.Columns) == 0 {
		return "", errors.New("ClickHouse 目标表没有字段信息，请先在数据源页面探测目标表")
	}

	userSQL := strings.TrimSpace(job.SQLOverride)
	if userSQL == "" {
		userSQL = s.buildGeneratedLakehouseToClickHouseUserSQL(job)
	}
	if !shouldInjectManagedBootstrap(userSQL) || isSelfManagedCustomSQL(userSQL, job.SourceCatalog) {
		return userSQL, nil
	}
	sinkTableName := clickHouseSinkTableName(job)
	if sinkDef, ok := extractClickHouseSinkDefinition(userSQL); ok {
		sinkTableName = sinkDef.TableName
		userSQL = strings.TrimSpace(sinkDef.UserSQL)
	} else if insertSinkName := extractClickHouseInsertTarget(userSQL); insertSinkName != "" {
		sinkTableName = insertSinkName
	}

	sections := []string{
		s.buildManagedCatalogBootstrapSQLForCatalog(job.SourceCatalog),
		s.buildManagedClickHouseSinkBootstrapSQL(job, target, targetTable, sinkTableName),
	}
	if contextSection := buildManagedLakehouseSourceContextSectionIfMissing(userSQL, job.SourceCatalog, job.SourceDatabase); contextSection != "" {
		sections = append(sections, contextSection)
	}
	bootstrapSQL := wrapManagedBootstrapSQL(sections)
	if bootstrapSQL == "" {
		return userSQL, nil
	}
	return bootstrapSQL + "\n\n" + userSQL, nil
}

func (s *ArtifactTemplateService) buildManagedClickHouseSinkBootstrapSQL(job domain.SyncJob, source domain.SourceInstance, targetTable domain.SourceTable, sinkTableName string) string {
	return fmt.Sprintf(`DROP TABLE IF EXISTS default_catalog.default_database.%s;
CREATE TABLE default_catalog.default_database.%s (
%s
) WITH (
%s
);`,
		sinkTableName,
		sinkTableName,
		strings.Join(clickHouseSinkColumnDefs(targetTable), ",\n"),
		strings.Join(clickHouseSinkConnectorOptions(source, job), ",\n"),
	)
}

func (s *ArtifactTemplateService) buildGeneratedLakehouseToLakehouseUserSQL(job domain.SyncJob) string {
	return fmt.Sprintf(`INSERT INTO %s
SELECT *
FROM %s;`,
		quoteLakehousePath(job.TargetCatalog, job.TargetDatabase, job.TargetTable),
		quoteLakehousePath(job.SourceCatalog, job.SourceDatabase, job.SourceTable),
	)
}

func (s *ArtifactTemplateService) buildGeneratedLakehouseToClickHouseUserSQL(job domain.SyncJob) string {
	return fmt.Sprintf(`INSERT INTO default_catalog.default_database.%s
SELECT *
FROM %s;`,
		clickHouseSinkTableName(job),
		quoteLakehousePath(job.SourceCatalog, job.SourceDatabase, job.SourceTable),
	)
}

func (s *ArtifactTemplateService) buildManagedBootstrapSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) string {
	snapshotTableName := sourceSnapshotTableName(job, table)
	sections := []string{
		s.buildManagedCatalogBootstrapSQL(job),
		s.buildManagedSourceBootstrapSQL(source, table, snapshotTableName),
		s.buildManagedContextBootstrapSQL(job),
	}
	return wrapManagedBootstrapSQL(sections)
}

func (s *ArtifactTemplateService) buildManagedCatalogBootstrapSQL(job domain.SyncJob) string {
	return s.buildManagedCatalogBootstrapSQLForCatalog(job.TargetCatalog)
}

func (s *ArtifactTemplateService) buildManagedCatalogBootstrapSQLForCatalog(catalog string) string {
	return fmt.Sprintf(`CREATE CATALOG %s WITH (
  'type' = 'iceberg',
  'catalog-type' = 'rest',
  'uri' = '%s',
  'warehouse' = '%s',
  'io-impl' = 'org.apache.iceberg.aws.s3.S3FileIO',
  'rest.auth.type' = 'basic',
  'rest.auth.basic.username' = '%s',
  'rest.auth.basic.password' = '%s',
  's3.endpoint' = '%s',
  's3.path-style-access' = '%s',
  's3.access-key-id' = '%s',
  's3.secret-access-key' = '%s'
);`,
		catalog,
		s.cfg.AmoroRestURI,
		s.cfg.AmoroWarehouse,
		s.cfg.AmoroUsername,
		s.cfg.AmoroPassword,
		s.cfg.S3Endpoint,
		s.cfg.S3PathStyleAccess,
		s.cfg.S3AccessKey,
		s.cfg.S3SecretKey,
	)
}

func (s *ArtifactTemplateService) buildManagedSourceBootstrapSQL(source domain.SourceInstance, table domain.SourceTable, snapshotTableName string) string {
	if source.Type == domain.SourceTypeExcel {
		return buildManagedExcelSourceBootstrapSQL(table, snapshotTableName)
	}
	return fmt.Sprintf(`DROP TABLE IF EXISTS default_catalog.default_database.%s;
CREATE TABLE default_catalog.default_database.%s (
%s
) WITH (
%s
);`,
		snapshotTableName,
		snapshotTableName,
		strings.Join(sourceColumnDefs(table, source), ",\n"),
		strings.Join(sourceConnectorOptions(source, table), ",\n"),
	)
}

func (s *ArtifactTemplateService) buildManagedContextBootstrapSQL(job domain.SyncJob) string {
	return fmt.Sprintf(`USE CATALOG %s;
CREATE DATABASE IF NOT EXISTS %s;
USE %s;`,
		job.TargetCatalog,
		job.TargetDatabase,
		job.TargetDatabase,
	)
}

func (s *ArtifactTemplateService) buildCustomSQLWithManagedBootstrap(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, userSQL string) string {
	if !shouldInjectManagedBootstrap(userSQL) || isSelfManagedCustomSQL(userSQL, job.TargetCatalog) {
		return userSQL
	}

	snapshotTableName := resolveCustomSQLSnapshotTableName(job, table, userSQL)
	sections := make([]string, 0, 3)
	if !hasCreateCatalogStatement(userSQL, job.TargetCatalog) {
		sections = append(sections, s.buildManagedCatalogBootstrapSQL(job))
	}
	if !hasCreateSnapshotTableStatement(userSQL, snapshotTableName) {
		sections = append(sections, s.buildManagedSourceBootstrapSQL(source, table, snapshotTableName))
	}
	if contextSection := buildManagedContextSectionIfMissing(userSQL, job.TargetCatalog, job.TargetDatabase); contextSection != "" {
		sections = append(sections, contextSection)
	}

	bootstrapSQL := wrapManagedBootstrapSQL(sections)
	if bootstrapSQL == "" {
		return userSQL
	}
	return bootstrapSQL + "\n\n" + userSQL
}

func (s *ArtifactTemplateService) buildGeneratedUserSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) string {
	modeVerb := "INSERT OVERWRITE"
	cdcOp := "OVERWRITE"
	if job.SyncMode == domain.SyncModeIncremental {
		modeVerb = "INSERT INTO"
		cdcOp = "UPSERT"
	}

	snapshotTableName := sourceSnapshotTableName(job, table)

	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
%s,
  data_source STRING,
  ingest_ts TIMESTAMP(3),
  cdc_op STRING,
  cdc_op_ts TIMESTAMP(3),
  window_start TIMESTAMP(3),
  window_end TIMESTAMP(3),
  batch_id STRING,
  dt STRING
) WITH (
  'format-version' = '2',
  'write.target-file-size-bytes' = '268435456',
  'write.distribution-mode' = 'hash'
);

	%s %s
	WITH snap AS (
	SELECT
	%s,
  CURRENT_TIMESTAMP AS processed_at
FROM default_catalog.default_database.%s
)
SELECT
%s,
  CAST('%s.%s.%s' AS STRING) AS data_source,
  processed_at AS ingest_ts,
  '%s' AS cdc_op,
  CAST(processed_at AS TIMESTAMP(3)) AS cdc_op_ts,
  processed_at - INTERVAL '30' MINUTE AS window_start,
  processed_at AS window_end,
  DATE_FORMAT(processed_at, 'yyyyMMddHHmmss') AS batch_id,
  DATE_FORMAT(processed_at, 'yyyy-MM-dd') AS dt
FROM snap;
`,
		job.TargetTable,
		strings.Join(sinkColumnDefs(table), ",\n"),
		modeVerb,
		job.TargetTable,
		strings.Join(sourceSelects(table, source), ",\n"),
		snapshotTableName,
		strings.Join(sinkSelects(table, source), ",\n"),
		source.Type,
		source.DatabaseName,
		table.TableName,
		cdcOp,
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

func validateJobSourceCompatibility(source domain.SourceInstance) error {
	if source.Type == domain.SourceTypeExcel {
		return nil
	}
	if source.Type != domain.SourceTypeClickHouse {
		return nil
	}

	protocol := strings.ToLower(strings.TrimSpace(source.Protocol))
	if protocol == "" || protocol == string(domain.ClickHouseProtocolHTTP) {
		return nil
	}

	return errors.New("ClickHouse native 协议当前仅支持连接测试和探表，任务发布请改用 HTTP 协议端口")
}

func shouldInjectManagedBootstrap(sql string) bool {
	normalized := strings.TrimSpace(sql)
	if normalized == "" {
		return false
	}
	return !strings.Contains(strings.ToLower(normalized), strings.ToLower("-- lakehouse-platform bootstrap:start"))
}

func isSelfManagedCustomSQL(sql string, targetCatalog string) bool {
	return hasAnyCreateCatalogStatement(sql) || hasCreateCatalogStatement(sql, targetCatalog)
}

func wrapManagedBootstrapSQL(sections []string) string {
	trimmed := make([]string, 0, len(sections))
	for _, section := range sections {
		section = strings.TrimSpace(section)
		if section != "" {
			trimmed = append(trimmed, section)
		}
	}
	if len(trimmed) == 0 {
		return ""
	}
	return "-- lakehouse-platform bootstrap:start\n" + strings.Join(trimmed, "\n\n") + "\n-- lakehouse-platform bootstrap:end"
}

func (s *ArtifactTemplateService) injectManagedMetadataSQL(job domain.SyncJob, table domain.SourceTable, sql string) string {
	sql = stripManagedMetadataSQL(sql)
	if !shouldInjectManagedMetadata(job, table) {
		return sql
	}

	targetDDL, ok := extractTargetCreateTableDefinition(sql, job)
	if !ok {
		return sql
	}
	metadataSQL := buildManagedColumnCommentMetadataSQL(targetDDL.TableRef, targetDDL.Columns, table.Columns)
	if metadataSQL == "" {
		return sql
	}

	before := strings.TrimRight(sql[:targetDDL.StatementEnd], " \t\r\n")
	after := strings.TrimSpace(sql[targetDDL.StatementEnd:])
	if after == "" {
		return before + "\n\n" + metadataSQL
	}
	return before + "\n\n" + metadataSQL + "\n\n" + after
}

func shouldInjectManagedMetadata(job domain.SyncJob, table domain.SourceTable) bool {
	if !isLakehouseEndpoint(job.TargetSourceID) || isLakehouseEndpoint(job.SourceID) {
		return false
	}
	for _, column := range table.Columns {
		if strings.TrimSpace(column.Comment) != "" {
			return true
		}
	}
	return false
}

func stripManagedMetadataSQL(sql string) string {
	cleaned := regexp.MustCompile(`(?is)-- lakehouse-platform metadata:start[\s\S]*?-- lakehouse-platform metadata:end\s*`).ReplaceAllString(sql, "")
	cleaned = regexp.MustCompile(`(?im)^\s*-- lakehouse-platform metadata:(?:start|end)\s*$`).ReplaceAllString(cleaned, "")
	return strings.TrimSpace(cleaned)
}

func buildManagedContextSectionIfMissing(sql string, targetCatalog string, targetDatabase string) string {
	statements := make([]string, 0, 3)
	if !hasUseCatalogStatement(sql, targetCatalog) {
		statements = append(statements, fmt.Sprintf("USE CATALOG %s;", targetCatalog))
	}
	if !hasCreateDatabaseStatement(sql, targetDatabase) {
		statements = append(statements, fmt.Sprintf("CREATE DATABASE IF NOT EXISTS %s;", targetDatabase))
	}
	if !hasUseDatabaseStatement(sql, targetDatabase) {
		statements = append(statements, fmt.Sprintf("USE %s;", targetDatabase))
	}
	return strings.Join(statements, "\n")
}

func buildManagedLakehouseSourceContextSectionIfMissing(sql string, sourceCatalog string, sourceDatabase string) string {
	statements := make([]string, 0, 2)
	if !hasUseCatalogStatement(sql, sourceCatalog) {
		statements = append(statements, fmt.Sprintf("USE CATALOG %s;", sourceCatalog))
	}
	if !hasUseDatabaseStatement(sql, sourceDatabase) {
		statements = append(statements, fmt.Sprintf("USE %s;", sourceDatabase))
	}
	return strings.Join(statements, "\n")
}

func hasCreateCatalogStatement(sql string, catalog string) bool {
	return matchSQLStatement(sql, `\bcreate\s+catalog\s+(?:if\s+not\s+exists\s+)?%s\b`, catalog)
}

func hasAnyCreateCatalogStatement(sql string) bool {
	return regexp.MustCompile(`(?is)\bcreate\s+catalog\b`).MatchString(sql)
}

func hasCreateSnapshotTableStatement(sql string, table string) bool {
	qualifiedTable := `(?:default_catalog\s*\.\s*default_database\s*\.\s*)?%s`
	return matchSQLStatement(sql, `\bcreate\s+table\s+(?:if\s+not\s+exists\s+)?`+qualifiedTable+`\b`, table)
}

func hasUseCatalogStatement(sql string, catalog string) bool {
	return matchSQLStatement(sql, `(?:^|[;\n\r])\s*use\s+catalog\s+%s\b`, catalog)
}

func hasCreateDatabaseStatement(sql string, database string) bool {
	return matchSQLStatement(sql, `\bcreate\s+database\s+(?:if\s+not\s+exists\s+)?%s\b`, database)
}

func hasUseDatabaseStatement(sql string, database string) bool {
	return matchSQLStatement(sql, `(?:^|[;\n\r])\s*use\s+%s\b`, database)
}

func matchSQLStatement(sql string, pattern string, identifier string) bool {
	identifierPattern := sqlIdentifierPattern(identifier)
	return regexp.MustCompile(`(?is)` + fmt.Sprintf(pattern, identifierPattern)).MatchString(sql)
}

func sqlIdentifierPattern(identifier string) string {
	escaped := regexp.QuoteMeta(identifier)
	return fmt.Sprintf("(?:`%s`|%s)", escaped, escaped)
}

func sourceSnapshotTableName(job domain.SyncJob, table domain.SourceTable) string {
	return sqlIdentifier(fmt.Sprintf("%s_%s_snapshot", job.ID, table.TableName))
}

func clickHouseSinkTableName(job domain.SyncJob) string {
	return sqlIdentifier(fmt.Sprintf("ck_%s_sink", job.TargetTable))
}

type clickHouseSinkDefinition struct {
	TableName  string
	ColumnsSQL string
	UserSQL    string
}

func extractClickHouseSinkDefinition(sql string) (clickHouseSinkDefinition, bool) {
	re := regexp.MustCompile(`(?is)\bcreate\s+table\s+(?:if\s+not\s+exists\s+)?((?:` + "`" + `[^` + "`" + `]+` + "`" + `|[a-zA-Z_][\w-]*)(?:\s*\.\s*(?:` + "`" + `[^` + "`" + `]+` + "`" + `|[a-zA-Z_][\w-]*)){0,2})\s*\(`)
	matches := re.FindAllStringSubmatchIndex(sql, -1)
	for _, match := range matches {
		nameStart, nameEnd := match[2], match[3]
		tableName := normalizeLocalSinkTableName(sql[nameStart:nameEnd])
		if tableName == "" {
			continue
		}
		openParen := match[1] - 1
		closeParen := findMatchingParen(sql, openParen)
		if closeParen < 0 {
			continue
		}
		statementEnd := findSQLStatementEnd(sql, closeParen+1)
		columnsSQL := strings.TrimSpace(sql[openParen+1 : closeParen])
		if columnsSQL == "" {
			continue
		}
		userSQL := strings.TrimSpace(sql[:match[0]] + "\n" + sql[statementEnd:])
		return clickHouseSinkDefinition{
			TableName:  tableName,
			ColumnsSQL: strings.TrimSuffix(columnsSQL, ","),
			UserSQL:    userSQL,
		}, true
	}
	return clickHouseSinkDefinition{}, false
}

func extractClickHouseInsertTarget(sql string) string {
	re := regexp.MustCompile(`(?is)\binsert\s+into\s+((?:` + "`" + `[^` + "`" + `]+` + "`" + `|[a-zA-Z_][\w-]*)(?:\s*\.\s*(?:` + "`" + `[^` + "`" + `]+` + "`" + `|[a-zA-Z_][\w-]*)){0,2})\b`)
	match := re.FindStringSubmatch(sql)
	if len(match) < 2 {
		return ""
	}
	return normalizeLocalSinkTableName(match[1])
}

func normalizeLocalSinkTableName(ref string) string {
	parts := splitSQLIdentifierPath(ref)
	if len(parts) == 0 {
		return ""
	}
	if len(parts) == 3 && (!strings.EqualFold(parts[0], "default_catalog") || !strings.EqualFold(parts[1], "default_database")) {
		return ""
	}
	if len(parts) == 2 {
		return ""
	}
	return sqlIdentifier(parts[len(parts)-1])
}

func splitSQLIdentifierPath(ref string) []string {
	rawParts := strings.Split(ref, ".")
	parts := make([]string, 0, len(rawParts))
	for _, raw := range rawParts {
		part := strings.TrimSpace(raw)
		part = strings.Trim(part, "`")
		if part == "" {
			return nil
		}
		parts = append(parts, part)
	}
	return parts
}

func findMatchingParen(sql string, openParen int) int {
	if openParen < 0 || openParen >= len(sql) || sql[openParen] != '(' {
		return -1
	}
	depth := 0
	inSingleQuote := false
	inBacktick := false
	for i := openParen; i < len(sql); i++ {
		ch := sql[i]
		if inSingleQuote {
			if ch == '\'' {
				if i+1 < len(sql) && sql[i+1] == '\'' {
					i++
					continue
				}
				inSingleQuote = false
			}
			continue
		}
		if inBacktick {
			if ch == '`' {
				inBacktick = false
			}
			continue
		}
		if ch == '-' && i+1 < len(sql) && sql[i+1] == '-' {
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
			continue
		}
		if ch == '/' && i+1 < len(sql) && sql[i+1] == '*' {
			i += 2
			for i+1 < len(sql) && !(sql[i] == '*' && sql[i+1] == '/') {
				i++
			}
			i++
			continue
		}
		switch ch {
		case '\'':
			inSingleQuote = true
		case '`':
			inBacktick = true
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func findSQLStatementEnd(sql string, start int) int {
	inSingleQuote := false
	inBacktick := false
	for i := start; i < len(sql); i++ {
		ch := sql[i]
		if inSingleQuote {
			if ch == '\'' {
				if i+1 < len(sql) && sql[i+1] == '\'' {
					i++
					continue
				}
				inSingleQuote = false
			}
			continue
		}
		if inBacktick {
			if ch == '`' {
				inBacktick = false
			}
			continue
		}
		if ch == '-' && i+1 < len(sql) && sql[i+1] == '-' {
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
			continue
		}
		if ch == '/' && i+1 < len(sql) && sql[i+1] == '*' {
			i += 2
			for i+1 < len(sql) && !(sql[i] == '*' && sql[i+1] == '/') {
				i++
			}
			i++
			continue
		}
		switch ch {
		case '\'':
			inSingleQuote = true
		case '`':
			inBacktick = true
		case ';':
			return i + 1
		}
	}
	return len(sql)
}

func quoteLakehousePath(catalog string, database string, table string) string {
	parts := []string{catalog, database, table}
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		quoted = append(quoted, quoteColumn(part))
	}
	return strings.Join(quoted, ".")
}

func resolveCustomSQLSnapshotTableName(job domain.SyncJob, table domain.SourceTable, sql string) string {
	if referenced := extractReferencedSnapshotTableName(sql); referenced != "" {
		return referenced
	}
	return sourceSnapshotTableName(job, table)
}

func extractReferencedSnapshotTableName(sql string) string {
	patterns := []*regexp.Regexp{
		regexp.MustCompile("(?is)\\bdefault_catalog\\s*\\.\\s*default_database\\s*\\.\\s*`?([a-zA-Z0-9_]+_snapshot)`?"),
		regexp.MustCompile("(?is)\\b(?:from|join)\\s+`?([a-zA-Z0-9_]+_snapshot)`?\\b"),
	}
	for _, pattern := range patterns {
		matches := pattern.FindStringSubmatch(sql)
		if len(matches) > 1 {
			return stripQuotedIdentifier(matches[1])
		}
	}
	return ""
}

func stripQuotedIdentifier(value string) string {
	return strings.Trim(strings.TrimSpace(value), "`")
}

type targetCreateTableDefinition struct {
	TableRef     string
	Columns      []targetColumnDefinition
	StatementEnd int
}

type targetColumnDefinition struct {
	Name string
	Body string
}

func extractTargetCreateTableDefinition(sql string, job domain.SyncJob) (targetCreateTableDefinition, bool) {
	re := regexp.MustCompile(`(?is)\bcreate\s+table\s+(?:if\s+not\s+exists\s+)?((?:` + "`" + `[^` + "`" + `]+` + "`" + `|[a-zA-Z_][\w-]*)(?:\s*\.\s*(?:` + "`" + `[^` + "`" + `]+` + "`" + `|[a-zA-Z_][\w-]*)){0,2})\s*\(`)
	matches := re.FindAllStringSubmatchIndex(sql, -1)
	for _, match := range matches {
		tableRef := strings.TrimSpace(sql[match[2]:match[3]])
		if !isTargetTableRef(tableRef, job) {
			continue
		}
		openParen := match[1] - 1
		closeParen := findMatchingParen(sql, openParen)
		if closeParen < 0 {
			continue
		}
		columns := parseTargetColumnDefinitions(sql[openParen+1 : closeParen])
		if len(columns) == 0 {
			continue
		}
		return targetCreateTableDefinition{
			TableRef:     tableRef,
			Columns:      columns,
			StatementEnd: findSQLStatementEnd(sql, closeParen+1),
		}, true
	}
	return targetCreateTableDefinition{}, false
}

func isTargetTableRef(ref string, job domain.SyncJob) bool {
	parts := splitSQLIdentifierPath(ref)
	if len(parts) == 0 || len(parts) > 3 {
		return false
	}
	if !strings.EqualFold(parts[len(parts)-1], job.TargetTable) {
		return false
	}
	if len(parts) >= 2 && job.TargetDatabase != "" && !strings.EqualFold(parts[len(parts)-2], job.TargetDatabase) {
		return false
	}
	if len(parts) == 3 && job.TargetCatalog != "" && !strings.EqualFold(parts[0], job.TargetCatalog) {
		return false
	}
	return true
}

func parseTargetColumnDefinitions(columnsSQL string) []targetColumnDefinition {
	parts := splitTopLevelSQLList(stripSQLComments(columnsSQL))
	columns := make([]targetColumnDefinition, 0, len(parts))
	for _, part := range parts {
		name, body, ok := parseTargetColumnDefinition(part)
		if ok {
			columns = append(columns, targetColumnDefinition{Name: name, Body: body})
		}
	}
	return columns
}

func stripSQLComments(value string) string {
	var builder strings.Builder
	inSingleQuote := false
	inBacktick := false
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if inSingleQuote {
			builder.WriteByte(ch)
			if ch == '\'' {
				if i+1 < len(value) && value[i+1] == '\'' {
					i++
					builder.WriteByte(value[i])
					continue
				}
				inSingleQuote = false
			}
			continue
		}
		if inBacktick {
			builder.WriteByte(ch)
			if ch == '`' {
				if i+1 < len(value) && value[i+1] == '`' {
					i++
					builder.WriteByte(value[i])
					continue
				}
				inBacktick = false
			}
			continue
		}
		if ch == '-' && i+1 < len(value) && value[i+1] == '-' {
			for i < len(value) && value[i] != '\n' {
				i++
			}
			if i < len(value) {
				builder.WriteByte(value[i])
			}
			continue
		}
		if ch == '/' && i+1 < len(value) && value[i+1] == '*' {
			i += 2
			for i+1 < len(value) && !(value[i] == '*' && value[i+1] == '/') {
				i++
			}
			i++
			continue
		}
		switch ch {
		case '\'':
			inSingleQuote = true
		case '`':
			inBacktick = true
		}
		builder.WriteByte(ch)
	}
	return builder.String()
}

func parseTargetColumnDefinition(part string) (string, string, bool) {
	part = strings.TrimSpace(part)
	if part == "" {
		return "", "", false
	}
	lower := strings.ToLower(part)
	for _, keyword := range []string{"primary ", "constraint ", "watermark ", "unique ", "foreign "} {
		if strings.HasPrefix(lower, keyword) {
			return "", "", false
		}
	}

	name, rest, ok := readColumnNameAndRest(part)
	if !ok {
		return "", "", false
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(rest)), "as ") {
		return "", "", false
	}
	rest = stripColumnCommentClause(rest)
	if rest == "" {
		return "", "", false
	}
	return name, rest, true
}

func readColumnNameAndRest(part string) (string, string, bool) {
	part = strings.TrimSpace(part)
	if part == "" {
		return "", "", false
	}
	if part[0] == '`' {
		var builder strings.Builder
		for i := 1; i < len(part); i++ {
			if part[i] == '`' {
				if i+1 < len(part) && part[i+1] == '`' {
					builder.WriteByte('`')
					i++
					continue
				}
				return builder.String(), strings.TrimSpace(part[i+1:]), true
			}
			builder.WriteByte(part[i])
		}
		return "", "", false
	}

	match := regexp.MustCompile(`^([a-zA-Z_][\w$-]*)\s+([\s\S]+)$`).FindStringSubmatch(part)
	if len(match) != 3 {
		return "", "", false
	}
	return match[1], strings.TrimSpace(match[2]), true
}

func splitTopLevelSQLList(value string) []string {
	parts := make([]string, 0)
	var builder strings.Builder
	depth := 0
	inSingleQuote := false
	inBacktick := false
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if inSingleQuote {
			builder.WriteByte(ch)
			if ch == '\'' {
				if i+1 < len(value) && value[i+1] == '\'' {
					i++
					builder.WriteByte(value[i])
					continue
				}
				inSingleQuote = false
			}
			continue
		}
		if inBacktick {
			builder.WriteByte(ch)
			if ch == '`' {
				if i+1 < len(value) && value[i+1] == '`' {
					i++
					builder.WriteByte(value[i])
					continue
				}
				inBacktick = false
			}
			continue
		}
		switch ch {
		case '\'':
			inSingleQuote = true
			builder.WriteByte(ch)
		case '`':
			inBacktick = true
			builder.WriteByte(ch)
		case '(':
			depth++
			builder.WriteByte(ch)
		case ')':
			if depth > 0 {
				depth--
			}
			builder.WriteByte(ch)
		case ',':
			if depth == 0 {
				if part := strings.TrimSpace(builder.String()); part != "" {
					parts = append(parts, part)
				}
				builder.Reset()
				continue
			}
			builder.WriteByte(ch)
		default:
			builder.WriteByte(ch)
		}
	}
	if part := strings.TrimSpace(builder.String()); part != "" {
		parts = append(parts, part)
	}
	return parts
}

func stripColumnCommentClause(value string) string {
	if index := findTopLevelKeyword(value, "comment"); index >= 0 {
		return strings.TrimSpace(value[:index])
	}
	return strings.TrimSpace(value)
}

func findTopLevelKeyword(value string, keyword string) int {
	depth := 0
	inSingleQuote := false
	inBacktick := false
	lower := strings.ToLower(value)
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if inSingleQuote {
			if ch == '\'' {
				if i+1 < len(value) && value[i+1] == '\'' {
					i++
					continue
				}
				inSingleQuote = false
			}
			continue
		}
		if inBacktick {
			if ch == '`' {
				if i+1 < len(value) && value[i+1] == '`' {
					i++
					continue
				}
				inBacktick = false
			}
			continue
		}
		switch ch {
		case '\'':
			inSingleQuote = true
		case '`':
			inBacktick = true
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && strings.HasPrefix(lower[i:], keyword) && isKeywordBoundary(lower, i, len(keyword)) {
				return i
			}
		}
	}
	return -1
}

func isKeywordBoundary(value string, start int, length int) bool {
	beforeOK := start == 0 || !isIdentifierChar(value[start-1])
	after := start + length
	afterOK := after >= len(value) || !isIdentifierChar(value[after])
	return beforeOK && afterOK
}

func isIdentifierChar(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_'
}

func buildManagedColumnCommentMetadataSQL(tableRef string, targetColumns []targetColumnDefinition, sourceColumns []domain.SourceColumn) string {
	comments := make(map[string]string, len(sourceColumns))
	for _, column := range sourceColumns {
		comment := normalizeColumnComment(column.Comment)
		if comment != "" {
			comments[normalizedColumnKey(column.Name)] = comment
		}
	}

	defs := make([]string, 0, len(targetColumns))
	for _, column := range targetColumns {
		comment := comments[normalizedColumnKey(column.Name)]
		if comment == "" {
			continue
		}
		defs = append(defs, fmt.Sprintf("  %s %s COMMENT '%s'", quoteColumn(column.Name), column.Body, escapeSQLString(comment)))
	}
	if len(defs) == 0 {
		return ""
	}
	return "-- lakehouse-platform metadata:start\n" +
		"ALTER TABLE " + tableRef + " MODIFY (\n" +
		strings.Join(defs, ",\n") +
		"\n);\n-- lakehouse-platform metadata:end"
}

func normalizedColumnKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func normalizeColumnComment(comment string) string {
	comment = strings.TrimSpace(comment)
	if comment == "" {
		return ""
	}
	return strings.Join(strings.Fields(comment), " ")
}

func sourceColumnDefs(table domain.SourceTable, source domain.SourceInstance) []string {
	defs := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		name := column.Name
		if source.Type == domain.SourceTypeClickHouse && isClickHouseDateTimeType(column.DataType) {
			name = clickHouseProjectedDateTimeColumnName(column.Name)
		}
		defs = append(defs, fmt.Sprintf("  %s %s", quoteColumn(name), mapSourceType(source.Type, column.DataType)))
	}
	return defs
}

func sinkColumnDefs(table domain.SourceTable) []string {
	defs := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		defs = append(defs, fmt.Sprintf("  %s %s", quoteColumn(column.Name), mapSinkType(column.DataType)))
	}
	return defs
}

func clickHouseSinkColumnDefs(table domain.SourceTable) []string {
	defs := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		defs = append(defs, fmt.Sprintf("  %s %s", quoteColumn(column.Name), mapClickHouseSinkType(column.DataType)))
	}
	return defs
}

func sourceSelects(table domain.SourceTable, source domain.SourceInstance) []string {
	selects := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		selects = append(selects, fmt.Sprintf("  %s AS %s", normalizeSelectExpr(column, source), quoteColumn(column.Name)))
	}
	return selects
}

func sinkSelects(table domain.SourceTable, source domain.SourceInstance) []string {
	selects := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		selects = append(selects, sinkSelect(column, source))
	}
	return selects
}

func sinkSelect(column domain.SourceColumn, source domain.SourceInstance) string {
	ref := quoteColumn(column.Name)
	targetType := mapSinkType(column.DataType)
	if shouldCastGeneratedSinkSelect(column, source, targetType) {
		return fmt.Sprintf("  CAST(%s AS %s) AS %s", ref, targetType, ref)
	}
	return fmt.Sprintf("  %s", ref)
}

func sourceConnectorOptions(source domain.SourceInstance, table domain.SourceTable) []string {
	tableName := table.TableName
	if source.Type == domain.SourceTypeClickHouse {
		tableName = buildClickHouseSourceTableName(table)
	}

	options := []string{
		"  'connector' = 'jdbc'",
		fmt.Sprintf("  'url' = '%s'", buildSourceJDBCURL(source)),
		fmt.Sprintf("  'table-name' = '%s'", escapeSQLString(tableName)),
		fmt.Sprintf("  'username' = '%s'", escapeSQLString(source.Username)),
		fmt.Sprintf("  'password' = '%s'", escapeSQLString(source.Password)),
	}

	switch source.Type {
	case domain.SourceTypeClickHouse:
		options = append(options,
			"  'driver' = 'com.clickhouse.jdbc.ClickHouseDriver'",
			"  'scan.fetch-size' = '10000'",
		)
	default:
		options = append(options,
			"  'driver' = 'com.mysql.cj.jdbc.Driver'",
			"  'scan.fetch-size' = '2000'",
		)
	}

	return options
}

func clickHouseSinkConnectorOptions(source domain.SourceInstance, job domain.SyncJob) []string {
	return []string{
		"  'connector' = 'jdbc'",
		fmt.Sprintf("  'url' = '%s'", buildClickHouseSinkJDBCURL(source, job.TargetDatabase)),
		fmt.Sprintf("  'table-name' = '%s'", escapeSQLString(job.TargetTable)),
		"  'driver' = 'com.clickhouse.jdbc.ClickHouseDriver'",
		"  'sink.buffer-flush.max-rows' = '10000'",
		"  'sink.buffer-flush.interval' = '5s'",
		"  'sink.max-retries' = '3'",
		fmt.Sprintf("  'username' = '%s'", escapeSQLString(source.Username)),
		fmt.Sprintf("  'password' = '%s'", escapeSQLString(source.Password)),
	}
}

func buildClickHouseSourceTableName(table domain.SourceTable) string {
	projections := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		projections = append(projections, fmt.Sprintf("      %s AS %s", clickHouseProjectionExpr(column), quoteColumn(clickHouseProjectedColumnName(column))))
	}
	return fmt.Sprintf("(\n    SELECT\n%s\n    FROM %s\n  ) AS t", strings.Join(projections, ",\n"), quoteColumn(table.TableName))
}

func clickHouseProjectionExpr(column domain.SourceColumn) string {
	ref := quoteColumn(column.Name)
	normalized := normalizeClickHouseType(column.DataType)
	switch {
	case isClickHouseDateTimeType(column.DataType):
		return fmt.Sprintf("toInt64(toUnixTimestamp(%s)) * 1000", ref)
	case strings.Contains(normalized, "nullable("):
		inner := unwrapClickHouseType(normalized, "nullable")
		return clickHouseProjectionExpr(domain.SourceColumn{Name: column.Name, DataType: inner})
	case strings.Contains(normalized, "lowcardinality("):
		inner := unwrapClickHouseType(normalized, "lowcardinality")
		return clickHouseProjectionExpr(domain.SourceColumn{Name: column.Name, DataType: inner})
	case strings.HasPrefix(normalized, "string"), strings.HasPrefix(normalized, "fixedstring"), strings.HasPrefix(normalized, "enum"), strings.HasPrefix(normalized, "uuid"), strings.HasPrefix(normalized, "ipv4"), strings.HasPrefix(normalized, "ipv6"):
		return fmt.Sprintf("toString(%s)", ref)
	case strings.HasPrefix(normalized, "uint64"):
		return fmt.Sprintf("toDecimal128(%s, 0)", ref)
	case strings.HasPrefix(normalized, "uint32"), strings.HasPrefix(normalized, "int64"):
		return fmt.Sprintf("toInt64(%s)", ref)
	case strings.HasPrefix(normalized, "uint16"), strings.HasPrefix(normalized, "int32"):
		return fmt.Sprintf("toInt32(%s)", ref)
	case strings.HasPrefix(normalized, "uint8"), strings.HasPrefix(normalized, "int16"), strings.HasPrefix(normalized, "int8"):
		return fmt.Sprintf("toInt16(%s)", ref)
	case strings.HasPrefix(normalized, "bool"):
		return fmt.Sprintf("toInt16(%s)", ref)
	case strings.HasPrefix(normalized, "float32"), strings.HasPrefix(normalized, "float64"):
		return fmt.Sprintf("toFloat64(%s)", ref)
	case strings.HasPrefix(normalized, "decimal"), strings.HasPrefix(normalized, "date"):
		return ref
	default:
		return fmt.Sprintf("toString(%s)", ref)
	}
}

func clickHouseProjectedColumnName(column domain.SourceColumn) string {
	if isClickHouseDateTimeType(column.DataType) {
		return clickHouseProjectedDateTimeColumnName(column.Name)
	}
	return column.Name
}

func clickHouseProjectedDateTimeColumnName(name string) string {
	return name + "_ms"
}

func buildSourceJDBCURL(source domain.SourceInstance) string {
	switch source.Type {
	case domain.SourceTypeClickHouse:
		return buildClickHouseJDBCURL(source, source.DatabaseName)
	default:
		return fmt.Sprintf("jdbc:mysql://%s:%d/%s?useSSL=false&allowPublicKeyRetrieval=true&serverTimezone=Asia/Shanghai&zeroDateTimeBehavior=convertToNull&tinyInt1isBit=false", source.Host, source.Port, source.DatabaseName)
	}
}

func buildClickHouseJDBCURL(source domain.SourceInstance, database string) string {
	return fmt.Sprintf("jdbc:clickhouse://%s:%d/%s", source.Host, source.Port, database)
}

func buildClickHouseSinkJDBCURL(source domain.SourceInstance, database string) string {
	return fmt.Sprintf("jdbc:clickhouse://%s:%d/%s?compress=0&decompress=0", source.Host, source.Port, database)
}

func normalizeSelectExpr(column domain.SourceColumn, source domain.SourceInstance) string {
	if source.Type == domain.SourceTypeClickHouse && isClickHouseDateTimeType(column.DataType) {
		return fmt.Sprintf("TO_TIMESTAMP(FROM_UNIXTIME(CAST(%s / 1000 AS BIGINT)))", quoteColumn(clickHouseProjectedDateTimeColumnName(column.Name)))
	}
	ref := quoteColumn(column.Name)
	if isStringType(column.DataType) {
		return fmt.Sprintf("TRIM(CAST(%s AS STRING))", ref)
	}
	return ref
}

func mapSourceType(sourceType domain.SourceType, dataType string) string {
	normalized := strings.ToLower(strings.TrimSpace(dataType))
	if sourceType == domain.SourceTypeClickHouse {
		return mapClickHouseSourceType(normalized)
	}
	switch {
	case sourceType == domain.SourceTypeMySQL && strings.Contains(normalized, "tinyint(1)"):
		return "TINYINT"
	case strings.Contains(normalized, "bool"):
		return "BOOLEAN"
	case sourceType == domain.SourceTypeMySQL && isMySQLUnsignedBigIntType(normalized):
		return "DECIMAL(20, 0)"
	case sourceType == domain.SourceTypeMySQL && isMySQLUnsignedIntType(normalized):
		return "BIGINT"
	case sourceType == domain.SourceTypeMySQL && isMySQLUnsignedSmallIntType(normalized):
		return "INT"
	case sourceType == domain.SourceTypeMySQL && isMySQLUnsignedTinyIntType(normalized):
		return "SMALLINT"
	case strings.Contains(normalized, "bigint"):
		return "BIGINT"
	case strings.Contains(normalized, "smallint"):
		return "SMALLINT"
	case strings.Contains(normalized, "tinyint"):
		return "TINYINT"
	case strings.Contains(normalized, "int"):
		return "INT"
	case sourceType == domain.SourceTypeMySQL && strings.Contains(normalized, "float"):
		return "FLOAT"
	case strings.Contains(normalized, "double"), strings.Contains(normalized, "float"):
		return "DOUBLE"
	case strings.Contains(normalized, "decimal"), strings.Contains(normalized, "numeric"):
		return "DECIMAL(20, 6)"
	case strings.Contains(normalized, "timestamp"), strings.Contains(normalized, "datetime"):
		return "TIMESTAMP(3)"
	case strings.Contains(normalized, "date"):
		return "DATE"
	default:
		if sourceType == domain.SourceTypeClickHouse && strings.Contains(normalized, "datetime64") {
			return "TIMESTAMP(3)"
		}
		return "STRING"
	}
}

func mapClickHouseSourceType(normalized string) string {
	normalized = normalizeClickHouseType(normalized)
	if strings.Contains(normalized, "nullable(") {
		return mapClickHouseSourceType(unwrapClickHouseType(normalized, "nullable"))
	}
	if strings.Contains(normalized, "lowcardinality(") {
		return mapClickHouseSourceType(unwrapClickHouseType(normalized, "lowcardinality"))
	}

	switch {
	case strings.HasPrefix(normalized, "datetime"), strings.HasPrefix(normalized, "datetime64"):
		return "BIGINT"
	case strings.HasPrefix(normalized, "uint64"):
		return "DECIMAL(20, 0)"
	case strings.HasPrefix(normalized, "int64"):
		return "BIGINT"
	case strings.HasPrefix(normalized, "uint32"):
		return "BIGINT"
	case strings.HasPrefix(normalized, "int32"):
		return "INT"
	case strings.HasPrefix(normalized, "uint16"):
		return "INT"
	case strings.HasPrefix(normalized, "int16"):
		return "SMALLINT"
	case strings.HasPrefix(normalized, "uint8"), strings.HasPrefix(normalized, "int8"):
		return "SMALLINT"
	case strings.HasPrefix(normalized, "bool"):
		return "SMALLINT"
	case strings.HasPrefix(normalized, "float32"), strings.HasPrefix(normalized, "float64"):
		return "DOUBLE"
	case strings.HasPrefix(normalized, "decimal"):
		return clickHouseDecimalType(normalized)
	case strings.HasPrefix(normalized, "date"):
		return "DATE"
	default:
		return "STRING"
	}
}

func mapClickHouseSinkType(dataType string) string {
	normalized := normalizeClickHouseType(dataType)
	if strings.Contains(normalized, "nullable(") {
		return mapClickHouseSinkType(unwrapClickHouseType(normalized, "nullable"))
	}
	if strings.Contains(normalized, "lowcardinality(") {
		return mapClickHouseSinkType(unwrapClickHouseType(normalized, "lowcardinality"))
	}

	switch {
	case strings.HasPrefix(normalized, "datetime"), strings.HasPrefix(normalized, "datetime64"):
		return "TIMESTAMP(3)"
	case strings.HasPrefix(normalized, "date"):
		return "DATE"
	case strings.HasPrefix(normalized, "uint64"):
		return "DECIMAL(20, 0)"
	case strings.HasPrefix(normalized, "int64"):
		return "BIGINT"
	case strings.HasPrefix(normalized, "uint32"):
		return "BIGINT"
	case strings.HasPrefix(normalized, "int32"):
		return "INT"
	case strings.HasPrefix(normalized, "uint16"):
		return "INT"
	case strings.HasPrefix(normalized, "int16"):
		return "SMALLINT"
	case strings.HasPrefix(normalized, "uint8"), strings.HasPrefix(normalized, "int8"), strings.HasPrefix(normalized, "bool"):
		return "SMALLINT"
	case strings.HasPrefix(normalized, "float32"), strings.HasPrefix(normalized, "float64"):
		return "DOUBLE"
	case strings.HasPrefix(normalized, "decimal"):
		return clickHouseDecimalType(normalized)
	default:
		return "STRING"
	}
}

func normalizeClickHouseType(dataType string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(dataType)), " ", "")
}

func unwrapClickHouseType(normalized string, wrapper string) string {
	prefix := wrapper + "("
	if !strings.HasPrefix(normalized, prefix) || !strings.HasSuffix(normalized, ")") {
		return normalized
	}
	return strings.TrimSuffix(strings.TrimPrefix(normalized, prefix), ")")
}

func isClickHouseDateTimeType(dataType string) bool {
	normalized := normalizeClickHouseType(dataType)
	if strings.Contains(normalized, "nullable(") {
		return isClickHouseDateTimeType(unwrapClickHouseType(normalized, "nullable"))
	}
	if strings.Contains(normalized, "lowcardinality(") {
		return isClickHouseDateTimeType(unwrapClickHouseType(normalized, "lowcardinality"))
	}
	return strings.HasPrefix(normalized, "datetime") || strings.HasPrefix(normalized, "datetime64")
}

func clickHouseDecimalType(normalized string) string {
	start := strings.Index(normalized, "(")
	end := strings.LastIndex(normalized, ")")
	if start < 0 || end <= start+1 {
		return "DECIMAL(20, 6)"
	}
	parts := strings.Split(normalized[start+1:end], ",")
	if len(parts) < 2 {
		return "DECIMAL(20, 6)"
	}
	precision := strings.TrimSpace(parts[0])
	scale := strings.TrimSpace(parts[1])
	if precision == "" || scale == "" {
		return "DECIMAL(20, 6)"
	}
	return fmt.Sprintf("DECIMAL(%s, %s)", precision, scale)
}

func mapSinkType(dataType string) string {
	normalized := strings.ToLower(strings.TrimSpace(dataType))
	switch {
	case strings.Contains(normalized, "tinyint(1)"):
		return "TINYINT"
	case strings.Contains(normalized, "bool"):
		return "BOOLEAN"
	case isMySQLUnsignedBigIntType(normalized):
		return "DECIMAL(20, 0)"
	case isMySQLUnsignedIntType(normalized):
		return "BIGINT"
	case isMySQLUnsignedSmallIntType(normalized):
		return "INT"
	case isMySQLUnsignedTinyIntType(normalized):
		return "SMALLINT"
	case strings.Contains(normalized, "bigint"):
		return "BIGINT"
	case strings.Contains(normalized, "smallint"):
		return "SMALLINT"
	case strings.Contains(normalized, "tinyint"):
		return "TINYINT"
	case strings.Contains(normalized, "int"):
		return "INT"
	case strings.Contains(normalized, "double"), strings.Contains(normalized, "float"):
		return "DOUBLE"
	case strings.Contains(normalized, "decimal"), strings.Contains(normalized, "numeric"):
		return "DECIMAL(20, 6)"
	case strings.Contains(normalized, "timestamp"), strings.Contains(normalized, "datetime"):
		return "TIMESTAMP(3)"
	case strings.Contains(normalized, "date"):
		return "DATE"
	default:
		return "STRING"
	}
}

func shouldCastGeneratedSinkSelect(column domain.SourceColumn, source domain.SourceInstance, targetType string) bool {
	sourceType := mapSourceType(source.Type, column.DataType)
	if source.Type == domain.SourceTypeClickHouse && isClickHouseDateTimeType(column.DataType) {
		sourceType = "TIMESTAMP(3)"
	}
	return sourceType != targetType
}

func isMySQLUnsignedTinyIntType(normalized string) bool {
	return strings.Contains(normalized, "unsigned") &&
		strings.Contains(normalized, "tinyint") &&
		!strings.Contains(normalized, "tinyint(1)")
}

func isMySQLUnsignedSmallIntType(normalized string) bool {
	return strings.Contains(normalized, "unsigned") &&
		(strings.Contains(normalized, "smallint") || strings.Contains(normalized, "mediumint"))
}

func isMySQLUnsignedIntType(normalized string) bool {
	return strings.Contains(normalized, "unsigned") &&
		strings.Contains(normalized, "int") &&
		!strings.Contains(normalized, "tinyint") &&
		!strings.Contains(normalized, "smallint") &&
		!strings.Contains(normalized, "mediumint") &&
		!strings.Contains(normalized, "bigint")
}

func isMySQLUnsignedBigIntType(normalized string) bool {
	return strings.Contains(normalized, "unsigned") && strings.Contains(normalized, "bigint")
}

func isStringType(dataType string) bool {
	normalized := strings.ToLower(dataType)
	return strings.Contains(normalized, "char") || strings.Contains(normalized, "text") || strings.Contains(normalized, "string") || strings.Contains(normalized, "json")
}

func isNumericType(dataType string) bool {
	normalized := strings.ToLower(dataType)
	return strings.Contains(normalized, "int") || strings.Contains(normalized, "decimal") || strings.Contains(normalized, "numeric") || strings.Contains(normalized, "double") || strings.Contains(normalized, "float")
}

func quoteColumn(name string) string {
	return fmt.Sprintf("`%s`", strings.ReplaceAll(name, "`", "``"))
}

func escapeSQLString(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}

func sqlIdentifier(value string) string {
	normalized := strings.ToLower(value)
	normalized = regexp.MustCompile(`[^a-z0-9_]+`).ReplaceAllString(normalized, "_")
	normalized = strings.Trim(normalized, "_")
	if normalized == "" {
		return "lakehouse_snapshot"
	}
	if len(normalized) > 63 {
		return normalized[:63]
	}
	return normalized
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

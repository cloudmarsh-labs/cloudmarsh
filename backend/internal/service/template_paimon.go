package service

import (
	"fmt"
	"strconv"
	"strings"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

const (
	paimonDefaultIcebergJar  = "/opt/flink/lib/iceberg-flink-runtime.jar"
	paimonDefaultFileIO      = "org.apache.paimon.fs.LocalFileSystem"
	paimonAdapterBufferMax   = 2000
	paimonAdapterParallelism = 1
)

type paimonToIcebergPlan struct {
	SourceCatalog  string
	SourceDatabase string
	SourceTable    string
	TargetCatalog  string
	TargetDatabase string
	TargetTable    string
	PrimaryKeys    []string
	AdapterConfig  string
}

func isPaimonSource(source domain.SourceInstance) bool {
	return source.Type == domain.SourceTypePaimon
}

func isPaimonJob(job domain.SyncJob) bool {
	return isPaimonSource(domain.SourceInstance{Type: domain.SourceType(strings.ToLower(strings.TrimSpace(job.SourceCatalog)))})
}
func (s *ArtifactTemplateService) paimonToIcebergConfig() config.PaimonToIcebergConfig {
	result := s.cfg.PaimonToIceberg.Normalized()
	if result.Warehouse == "" {
		result.Warehouse = "s3://lakehouse/paimon"
	}
	if result.IcebergJarPath == "" {
		result.IcebergJarPath = paimonDefaultIcebergJar
	}
	return result
}

func (s *ArtifactTemplateService) validatePaimonAdapterRunner(adapter config.PaimonToIcebergConfig) error {
	adapter = adapter.Normalized()
	if adapter.AdapterRunnerJarURL == "" || adapter.AdapterEntryClass == "" {
		return fmt.Errorf("Paimon 适配器运行器未配置：请同时设置 PAIMON_ADAPTER_RUNNER_JAR_URL 和 PAIMON_ADAPTER_ENTRY_CLASS")
	}
	if strings.EqualFold(strings.TrimSpace(s.cfg.FlinkArtifactMode), "image") &&
		!strings.HasPrefix(adapter.AdapterRunnerJarURL, "local://") {
		return fmt.Errorf("Paimon 适配器运行器在 image 模式下必须是镜像内的 local:// Jar：%s", adapter.AdapterRunnerJarURL)
	}
	if _, err := paimonAdapterRunnerJarName(adapter.AdapterRunnerJarURL); err != nil {
		return err
	}
	return nil
}

func (s *ArtifactTemplateService) paimonAdapterDeployment(job domain.SyncJob, adapter config.PaimonToIcebergConfig) (string, error) {
	adapter = adapter.Normalized()
	if err := s.validatePaimonAdapterRunner(adapter); err != nil {
		return "", err
	}
	runnerJarName, err := paimonAdapterRunnerJarName(adapter.AdapterRunnerJarURL)
	if err != nil {
		return "", err
	}
	template := replaceFlinkSQLRunnerJarNames(withoutBuiltinBatchTuning(s.flinkDeploymentTemplateFormat()), runnerJarName)
	deployment := s.buildGeneratedFlinkDeploymentWithTemplateAndRunner(job, template, adapter.AdapterRunnerJarURL)
	if !strings.Contains(deployment, "org.apache.flink.examples.SqlRunner") {
		return "", fmt.Errorf("Paimon 适配器 FlinkDeployment 需要默认 SQL Runner 模板结构")
	}
	deployment = upsertFlinkConfigurationEntry(deployment, "execution.runtime-mode", "BATCH")
	const configVolume = "paimon-adapter-config"
	volumeMarker := "      volumes:\n"
	if !strings.Contains(deployment, volumeMarker) {
		return "", fmt.Errorf("Paimon 适配器 FlinkDeployment 缺少运行时 volumes 配置")
	}
	volume := "        - name: " + configVolume + "\n          configMap:\n            name: " + s.ResourceRefs(job).ConfigMapName + "\n"
	deployment = strings.Replace(deployment, volumeMarker, volumeMarker+volume, 1)
	containerMount := "          volumeMounts:\n            - name: " + configVolume + "\n              mountPath: /etc/lakehouse\n              readOnly: true\n"
	deployment = strings.Replace(deployment, "          volumeMounts:\n", containerMount, 1)

	imageMode := strings.EqualFold(strings.TrimSpace(s.cfg.FlinkArtifactMode), "image")
	jobJarURI := "local:///opt/flink/usrlib/" + runnerJarName
	if imageMode {
		jobJarURI = adapter.AdapterRunnerJarURL
		deployment = stripFlinkSharedArtifacts(deployment)
	}
	deployment, err = setPaimonAdapterJobRunner(deployment, jobJarURI, adapter.AdapterEntryClass)
	if err != nil {
		return "", err
	}
	deployment, err = setPaimonAdapterJobArgs(deployment)
	if err != nil {
		return "", err
	}
	return deployment, nil
}

func (s *ArtifactTemplateService) preparePaimonArtifacts(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, preview domain.ArtifactPreview) (domain.ArtifactPreview, error) {
	plan, err := s.buildPaimonToIcebergPlan(job, source, table)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	deployment, err := s.paimonAdapterDeployment(job, s.paimonToIcebergConfig())
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	preview.FlinkDeploymentYAML = deployment
	deployment, err = setPaimonAdapterJobEnv(preview.FlinkDeploymentYAML, plan.AdapterConfig)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	preview.FlinkDeploymentYAML = deployment
	preview.AdditionalFiles = map[string]string{"paimon-to-iceberg.yaml": plan.AdapterConfig + "\n"}
	return preview, nil
}

func (s *ArtifactTemplateService) buildPaimonToIcebergSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	plan, err := s.buildPaimonToIcebergPlan(job, source, table)
	if err != nil {
		return "", err
	}
	target := quoteColumn(plan.TargetTable)
	modeVerb := "INSERT OVERWRITE"
	cdcOp := "OVERWRITE"
	tableProperties := []string{
		"  'format-version' = '2'",
		"  'write.target-file-size-bytes' = '268435456'",
		"  'write.distribution-mode' = 'hash'",
		"  'write.upsert.enabled' = 'false'",
	}
	overwritePreparation := ""
	if job.SyncMode == domain.SyncModeIncremental {
		modeVerb = "INSERT INTO"
		cdcOp = "UPSERT"
		tableProperties[len(tableProperties)-1] = "  'write.upsert.enabled' = 'true'"
	} else {
		overwritePreparation = "ALTER TABLE " + target + " SET ('write.upsert.enabled' = 'false');"
	}
	sinkDefs := append([]string{}, sinkColumnDefs(table)...)
	if len(plan.PrimaryKeys) > 0 && job.SyncMode == domain.SyncModeIncremental {
		sinkDefs = append(sinkDefs, fmt.Sprintf("  PRIMARY KEY (%s) NOT ENFORCED", quoteColumnList(plan.PrimaryKeys)))
	}
	sinkDefs = append(sinkDefs,
		"  data_source STRING",
		"  ingest_ts TIMESTAMP(3)",
		"  cdc_op STRING",
		"  cdc_op_ts TIMESTAMP(3)",
		"  window_start TIMESTAMP(3)",
		"  window_end TIMESTAMP(3)",
		"  batch_id STRING",
		"  dt STRING",
	)
	targetPath := quoteLakehousePath(valueOrDefault(job.TargetCatalog, lakehouseFlinkCatalogName), job.TargetDatabase, plan.TargetTable)
	userSQL := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
%s
) WITH (
%s
);

%s
%s %s
SELECT
%s,
  CAST('%s' AS STRING) AS data_source,
  CAST(CURRENT_TIMESTAMP AS TIMESTAMP(3)) AS ingest_ts,
  '%s' AS cdc_op,
  CAST(CURRENT_TIMESTAMP AS TIMESTAMP(3)) AS cdc_op_ts,
  TIMESTAMP '${WINDOW_START}' AS window_start,
  TIMESTAMP '${WINDOW_END}' AS window_end,
  DATE_FORMAT(CURRENT_TIMESTAMP, 'yyyyMMddHHmmss') AS batch_id,
  DATE_FORMAT(CURRENT_TIMESTAMP, 'yyyy-MM-dd') AS dt
FROM %s;`,
		targetPath,
		strings.Join(sinkDefs, ",\n"),
		strings.Join(tableProperties, ",\n"),
		overwritePreparation,
		modeVerb,
		target,
		strings.Join(sinkSelects(table, source), ",\n"),
		sourceDataSourceLabel(source, table),
		cdcOp,
		quoteLakehousePath(plan.SourceCatalog, plan.SourceDatabase, plan.SourceTable),
	)
	userSQL = s.injectManagedMetadataSQL(job, table, userSQL)
	return wrapManagedBootstrapSQL([]string{
		s.buildManagedCatalogBootstrapSQL(job),
	}) + "\n\n" + userSQL, nil
}

func (s *ArtifactTemplateService) buildPaimonToIcebergPlan(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (paimonToIcebergPlan, error) {
	if !isPaimonSource(source) {
		return paimonToIcebergPlan{}, fmt.Errorf("Paimon 适配器需要 Paimon 数据源，当前类型为 %s", source.Type)
	}
	if job.SyncMode == domain.SyncModeCDC {
		return paimonToIcebergPlan{}, fmt.Errorf("Paimon 本轮支持全量和窗口增量快照，CDC 模式请使用 MySQL CDC YAML")
	}
	if len(table.Columns) == 0 {
		return paimonToIcebergPlan{}, fmt.Errorf("Paimon 源表 %s 没有字段信息，请先探测表结构", table.TableName)
	}
	sourceDatabase := effectivePaimonSourceDatabase(job, source, table)
	sourceTable := effectivePaimonSourceTable(job, table)
	if sourceDatabase == "" || sourceTable == "" {
		return paimonToIcebergPlan{}, fmt.Errorf("Paimon 同步任务缺少真实源库表")
	}
	if strings.TrimSpace(job.TargetDatabase) == "" || strings.TrimSpace(job.TargetTable) == "" {
		return paimonToIcebergPlan{}, fmt.Errorf("Paimon 同步任务缺少目标 Iceberg 库表")
	}
	if job.SyncMode == domain.SyncModeIncremental {
		columns := make(map[string]struct{}, len(table.Columns))
		for _, column := range table.Columns {
			columns[normalizedColumnKey(column.Name)] = struct{}{}
		}
		if !job.Incremental.Enabled || len(job.Incremental.Conditions) == 0 {
			return paimonToIcebergPlan{}, fmt.Errorf("Paimon 增量快照需要至少一个时间字段条件")
		}
		hasCursor := false
		for _, condition := range job.Incremental.Conditions {
			if _, ok := columns[normalizedColumnKey(condition.Field)]; ok {
				hasCursor = true
				break
			}
		}
		if !hasCursor {
			return paimonToIcebergPlan{}, fmt.Errorf("Paimon 增量快照的时间字段不在源表字段中")
		}
	}
	adapterConfig := s.paimonToIcebergConfig()
	if adapterConfig.SourceJarPath == "" {
		return paimonToIcebergPlan{}, fmt.Errorf("Paimon 源连接器 Jar 未配置：请将 connector 放入运行时可见路径并设置 PAIMON_SOURCE_JAR_PATH")
	}
	scanParallelism := paimonAdapterParallelism
	if job.Resources.Parallelism > 0 {
		scanParallelism = job.Resources.Parallelism
	}
	tempDatabase := adapterConfig.TempDatabase
	if tempDatabase == "" {
		tempDatabase = "lakehouse_sync_temp"
	}
	tempTable := sqlIdentifier(job.TargetTable + "_paimon_snapshot")
	primaryKeys := primaryKeyColumns(table)
	options := []string{
		"warehouse: " + yamlString(adapterConfig.Warehouse),
		"scan-parallelism: " + strconv.Itoa(scanParallelism),
	}
	if adapterConfig.FileIO != "" && adapterConfig.FileIO != paimonDefaultFileIO {
		options = append(options, "file-io: "+yamlString(adapterConfig.FileIO))
	}
	if adapterConfig.S3Endpoint != "" {
		options = append(options,
			"s3.endpoint: "+yamlString(adapterConfig.S3Endpoint),
			"s3.path.style.access: "+yamlString(adapterConfig.S3PathStyleAccess),
		)
	}
	if adapterConfig.S3AccessKey != "" {
		options = append(options, "s3.access-key-id: "+yamlString(adapterConfig.S3AccessKey))
	}
	if adapterConfig.S3SecretKey != "" {
		options = append(options, "s3.secret-access-key: "+yamlString(adapterConfig.S3SecretKey))
	}
	if adapterConfig.PaimonOptions != "" {
		options = append(options, "paimon-options: "+yamlString(adapterConfig.PaimonOptions))
	}
	lines := []string{
		"paimon-to-iceberg:",
		"  source-database: " + yamlString(sourceDatabase),
		"  source-table: " + yamlString(sourceTable),
		"  target-iceberg-catalog: " + yamlString(valueOrDefault(job.TargetCatalog, lakehouseFlinkCatalogName)),
		"  target-iceberg-database: " + yamlString(tempDatabase),
		"  target-iceberg-table: " + yamlString(tempTable),
		"  final-database: " + yamlString(job.TargetDatabase),
		"  final-table: " + yamlString(job.TargetTable),
		"  scan-mode: " + yamlString(paimonScanMode(job)),
		"  buffer-max-rows: " + strconv.Itoa(paimonAdapterBufferMax),
		"  source-jar-path: " + yamlString(adapterConfig.SourceJarPath),
		"  iceberg-jar-path: " + yamlString(adapterConfig.IcebergJarPath),
	}
	if source.Username != "" {
		lines = append(lines, "  source-user: "+yamlString(source.Username))
	}
	if source.Password != "" {
		lines = append(lines, "  source-password: "+yamlString(source.Password))
	}
	lines = append(lines,
		"  incremental:",
		fmt.Sprintf("    enabled: %t", job.SyncMode == domain.SyncModeIncremental),
	)
	if job.SyncMode == domain.SyncModeIncremental {
		lines = append(lines, "    start: "+yamlString("${WINDOW_START}"), "    end: "+yamlString("${WINDOW_END}"), "    columns:")
		for _, condition := range job.Incremental.Conditions {
			lines = append(lines, "      - "+yamlString(condition.Field))
		}
	}
	if len(primaryKeys) > 0 {
		lines = append(lines, "  primary-keys:")
		for _, key := range primaryKeys {
			lines = append(lines, "    - "+yamlString(key))
		}
	}
	lines = append(lines, "  paimon:")
	for _, option := range options {
		lines = append(lines, "    "+option)
	}
	return paimonToIcebergPlan{
		SourceCatalog:  effectivePaimonSourceCatalog(job, source),
		SourceDatabase: sourceDatabase,
		SourceTable:    sourceTable,
		TargetCatalog:  valueOrDefault(job.TargetCatalog, lakehouseFlinkCatalogName),
		TargetDatabase: tempDatabase,
		TargetTable:    tempTable,
		PrimaryKeys:    primaryKeys,
		AdapterConfig:  strings.Join(lines, "\n"),
	}, nil
}

func (s *ArtifactTemplateService) buildPaimonCustomSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	if _, err := s.buildPaimonToIcebergPlan(job, source, table); err != nil {
		return "", err
	}
	userSQL := stripManagedMetadataSQL(strings.TrimSpace(job.SQLOverride))
	userSQL = s.injectManagedMetadataSQL(job, table, userSQL)
	return s.buildCustomSQLWithManagedBootstrap(job, source, table, userSQL)
}

func effectivePaimonSourceCatalog(job domain.SyncJob, source domain.SourceInstance) string {
	catalog := strings.TrimSpace(job.SourceCatalog)
	targetCatalog := strings.TrimSpace(job.TargetCatalog)
	if catalog != "" && !strings.EqualFold(catalog, targetCatalog) && !strings.EqualFold(catalog, lakehouseFlinkCatalogName) {
		return catalog
	}
	if sourceType := strings.TrimSpace(string(source.Type)); sourceType != "" {
		return sourceType
	}
	return string(domain.SourceTypePaimon)
}

func effectivePaimonSourceDatabase(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) string {
	for _, value := range []string{table.DatabaseName, source.DatabaseName, job.SourceDatabase} {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func effectivePaimonSourceTable(job domain.SyncJob, table domain.SourceTable) string {
	for _, value := range []string{table.TableName, job.SourceTable} {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func paimonAdapterRunnerJarName(rawURL string) (string, error) {
	value := strings.TrimSpace(rawURL)
	if queryIndex := strings.IndexAny(value, "?#"); queryIndex >= 0 {
		value = value[:queryIndex]
	}
	if slashIndex := strings.LastIndex(value, "/"); slashIndex >= 0 {
		value = value[slashIndex+1:]
	}
	if value == "" || !strings.HasSuffix(strings.ToLower(value), ".jar") {
		return "", fmt.Errorf("Paimon 适配器运行器 Jar URL 必须以 .jar 结尾：%s", rawURL)
	}
	return value, nil
}

func paimonScanMode(job domain.SyncJob) string {
	if job.SyncMode == domain.SyncModeIncremental {
		return "incremental"
	}
	return "full"
}

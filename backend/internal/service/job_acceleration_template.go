package service

import (
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

const (
	jobAccelerationDefaultCluster  = "{cluster}"
	jobAccelerationDefaultCatalog  = "lakehouse"
	jobAccelerationDefaultDatabase = "default_database"
	jobAccelerationDefaultTable    = "lakehouse_asset"
	jobAccelerationSyncModeLabel   = "常驻监听湖仓 snapshot，发现变化后刷新 ClickHouse 影子表并切换"
	jobAccelerationMonitorInterval = "30s"
)

type JobAccelerationEngineMode string

const (
	JobAccelerationEngineMergeTree          JobAccelerationEngineMode = "merge_tree"
	JobAccelerationEngineReplacingMergeTree JobAccelerationEngineMode = "replacing_merge_tree"
)

type JobAccelerationConfig struct {
	Enabled             bool                      `json:"enabled"`
	TargetSourceID      string                    `json:"targetSourceId"`
	TargetCluster       string                    `json:"targetCluster"`
	EngineMode          JobAccelerationEngineMode `json:"engineMode"`
	VersionField        string                    `json:"versionField,omitempty"`
	PartitionEnabled    bool                      `json:"partitionEnabled"`
	PartitionExpression string                    `json:"partitionExpression,omitempty"`
	TTLDays             int                       `json:"ttlDays"`
}

type JobAccelerationPreviewPolicy struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type JobAccelerationArtifact struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Language    string `json:"language"`
	Content     string `json:"content"`
	Description string `json:"description,omitempty"`
}

type JobAccelerationResourceRefs struct {
	Namespace            string `json:"namespace"`
	BaseName             string `json:"baseName"`
	ConfigMapName        string `json:"configMapName"`
	FlinkDeploymentName  string `json:"flinkDeploymentName"`
	CronJobName          string `json:"cronJobName"`
	JobManagerPodPrefix  string `json:"jobManagerPodPrefix"`
	TaskManagerPodPrefix string `json:"taskManagerPodPrefix"`
	LabelSelector        string `json:"labelSelector"`
}

type JobAccelerationPreview struct {
	Enabled             bool                           `json:"enabled"`
	TargetCluster       string                         `json:"targetCluster"`
	TargetDatabase      string                         `json:"targetDatabase"`
	TargetTable         string                         `json:"targetTable"`
	SyncModeLabel       string                         `json:"syncModeLabel"`
	EngineName          string                         `json:"engineName"`
	EngineLabel         string                         `json:"engineLabel"`
	EngineExpression    string                         `json:"engineExpression"`
	EngineDescription   string                         `json:"engineDescription"`
	OrderByLabel        string                         `json:"orderByLabel"`
	PartitionByLabel    string                         `json:"partitionByLabel"`
	PartitionBySQL      string                         `json:"partitionBySql"`
	TTLLabel            string                         `json:"ttlLabel"`
	TTLSQL              string                         `json:"ttlSql"`
	DDL                 string                         `json:"ddl"`
	FlinkSQL            string                         `json:"flinkSql,omitempty"`
	RunnerConfigYAML    string                         `json:"runnerConfigYaml,omitempty"`
	FlinkDeploymentYAML string                         `json:"flinkDeploymentYaml,omitempty"`
	Resources           JobAccelerationResourceRefs    `json:"resources"`
	Artifacts           []JobAccelerationArtifact      `json:"artifacts,omitempty"`
	SyncPolicies        []JobAccelerationPreviewPolicy `json:"syncPolicies"`
}

type jobAccelerationPlan struct {
	config                  JobAccelerationConfig
	sourceCatalog           string
	sourceDatabase          string
	sourceTable             string
	targetCluster           string
	targetDatabase          string
	targetTable             string
	targetLocalTable        string
	sinkTableName           string
	fields                  []LakehouseAssetField
	versionField            string
	orderKeys               []string
	orderByLabel            string
	orderBySQL              string
	engineName              string
	engineLabel             string
	engineExpressionDisplay string
	engineExpressionSQL     string
	engineDescription       string
	partitionBySQL          string
	partitionByLabel        string
	ttlSQL                  string
	ttlLabel                string
	shardingSQL             string
	resources               JobAccelerationResourceRefs
}

func buildDefaultJobAccelerationConfig(asset LakehouseAssetDetail) JobAccelerationConfig {
	fields := jobAccelerationFields(asset)

	engineMode := JobAccelerationEngineMergeTree
	if jobAccelerationHasPrimaryKey(fields) {
		engineMode = JobAccelerationEngineReplacingMergeTree
	}

	return normalizeJobAccelerationConfig(asset, JobAccelerationConfig{
		Enabled:       false,
		TargetCluster: jobAccelerationDefaultCluster,
		EngineMode:    engineMode,
	})
}

func normalizeJobAccelerationConfig(asset LakehouseAssetDetail, config JobAccelerationConfig) JobAccelerationConfig {
	fields := jobAccelerationFields(asset)

	config.TargetSourceID = strings.TrimSpace(config.TargetSourceID)
	config.TargetCluster = jobAccelerationClusterMacro(strings.TrimSpace(config.TargetCluster))
	if config.TargetCluster == "" {
		config.TargetCluster = jobAccelerationDefaultCluster
	}

	switch config.EngineMode {
	case JobAccelerationEngineMergeTree, JobAccelerationEngineReplacingMergeTree:
	default:
		config.EngineMode = JobAccelerationEngineMergeTree
		if jobAccelerationHasPrimaryKey(fields) {
			config.EngineMode = JobAccelerationEngineReplacingMergeTree
		}
	}

	rawVersionField := strings.TrimSpace(config.VersionField)
	if len(fields) > 0 {
		config.VersionField = jobAccelerationResolveFieldName(fields, rawVersionField)
	} else {
		config.VersionField = rawVersionField
	}
	config.PartitionExpression = strings.TrimSpace(config.PartitionExpression)
	if config.TTLDays < 0 {
		config.TTLDays = 0
	}

	return config
}

func jobAccelerationClusterMacro(_ string) string {
	return jobAccelerationDefaultCluster
}

func jobAccelerationClusterExpression(value string) string {
	return "'" + escapeSQLString(firstNonEmpty(jobAccelerationClusterMacro(value), jobAccelerationDefaultCluster)) + "'"
}

func (s *ArtifactTemplateService) buildJobAccelerationResourceRefs(asset LakehouseAssetDetail, config JobAccelerationConfig) JobAccelerationResourceRefs {
	return s.buildJobAccelerationPlan(asset, config).resources
}

func (s *ArtifactTemplateService) buildJobAccelerationDDL(asset LakehouseAssetDetail, config JobAccelerationConfig) string {
	plan := s.buildJobAccelerationPlan(asset, config)
	ttlClause := ""
	if plan.ttlSQL != "" {
		ttlClause = "\nTTL " + plan.ttlSQL
	}

	statements := []string{
		fmt.Sprintf("CREATE DATABASE IF NOT EXISTS %s\nON CLUSTER %s", quoteColumn(plan.targetDatabase), jobAccelerationClusterExpression(plan.targetCluster)),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s.%s
ON CLUSTER %s
(
%s
)
ENGINE = %s
PARTITION BY %s
ORDER BY %s%s
SETTINGS index_granularity = 8192`,
			quoteColumn(plan.targetDatabase),
			quoteColumn(plan.targetLocalTable),
			jobAccelerationClusterExpression(plan.targetCluster),
			strings.Join(jobAccelerationClickHouseColumnDefs(plan.fields), ",\n"),
			plan.engineExpressionSQL,
			plan.partitionBySQL,
			plan.orderBySQL,
			ttlClause,
		),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s.%s
ON CLUSTER %s
AS %s.%s
ENGINE = Distributed(
  '%s',
  '%s',
  '%s',
  %s
)`,
			quoteColumn(plan.targetDatabase),
			quoteColumn(plan.targetTable),
			jobAccelerationClusterExpression(plan.targetCluster),
			quoteColumn(plan.targetDatabase),
			quoteColumn(plan.targetLocalTable),
			escapeSQLString(plan.targetCluster),
			escapeSQLString(plan.targetDatabase),
			escapeSQLString(plan.targetLocalTable),
			plan.shardingSQL,
		),
	}

	return strings.Join(statements, ";\n\n") + ";"
}

func (s *ArtifactTemplateService) buildJobAccelerationFlinkSQL(asset LakehouseAssetDetail, config JobAccelerationConfig, target domain.SourceInstance) (string, error) {
	if err := validateJobSourceCompatibility(target); err != nil {
		return "", err
	}

	plan := s.buildJobAccelerationPlan(asset, config)
	sections := []string{
		s.buildManagedCatalogBootstrapSQLForCatalog(plan.sourceCatalog),
		jobAccelerationSourceContextSQL(plan),
		jobAccelerationManagedSinkBootstrapSQL(plan, target),
	}
	bootstrapSQL := wrapManagedBootstrapSQL(sections)
	selectSQL := fmt.Sprintf(`INSERT INTO default_catalog.default_database.%s
SELECT
%s
FROM %s;`,
		plan.sinkTableName,
		strings.Join(jobAccelerationFlinkSelectColumns(plan.fields), ",\n"),
		quoteLakehousePath(plan.sourceCatalog, plan.sourceDatabase, plan.sourceTable),
	)

	return bootstrapSQL + "\n\n" + selectSQL, nil
}

func (s *ArtifactTemplateService) buildJobAccelerationPreview(asset LakehouseAssetDetail, config JobAccelerationConfig, target *domain.SourceInstance) (JobAccelerationPreview, error) {
	plan := s.buildJobAccelerationPlan(asset, config)
	preview := JobAccelerationPreview{
		Enabled:           plan.config.Enabled,
		TargetCluster:     plan.targetCluster,
		TargetDatabase:    plan.targetDatabase,
		TargetTable:       plan.targetTable,
		SyncModeLabel:     jobAccelerationSyncModeLabel,
		EngineName:        plan.engineName,
		EngineLabel:       plan.engineLabel,
		EngineExpression:  plan.engineExpressionDisplay,
		EngineDescription: plan.engineDescription,
		OrderByLabel:      plan.orderByLabel,
		PartitionByLabel:  plan.partitionByLabel,
		PartitionBySQL:    plan.partitionBySQL,
		TTLLabel:          plan.ttlLabel,
		TTLSQL:            plan.ttlSQL,
		DDL:               s.buildJobAccelerationDDL(asset, config),
		Resources:         plan.resources,
		SyncPolicies: []JobAccelerationPreviewPolicy{
			{
				Label: "同步方式",
				Value: jobAccelerationSyncModeLabel,
			},
			{
				Label: "写入链路",
				Value: fmt.Sprintf("%s -> Flink 加速任务 -> %s.%s", firstNonEmpty(asset.SourceName, asset.Path, plan.sourceTable), plan.targetDatabase, plan.targetTable),
			},
			{
				Label: "保留策略",
				Value: jobAccelerationRetentionPolicyLabel(plan.ttlLabel),
			},
		},
	}

	if target != nil {
		flinkSQL, err := s.buildJobAccelerationFlinkSQL(asset, config, *target)
		if err != nil {
			return JobAccelerationPreview{}, err
		}
		preview.FlinkSQL = flinkSQL
		preview.RunnerConfigYAML = s.buildJobAccelerationRunnerConfigYAML(asset, config, *target, flinkSQL)
	}

	return preview, nil
}

func (s *ArtifactTemplateService) buildJobAccelerationPlan(asset LakehouseAssetDetail, config JobAccelerationConfig) jobAccelerationPlan {
	config = normalizeJobAccelerationConfig(asset, config)
	fields := jobAccelerationFields(asset)
	orderKeys := jobAccelerationResolveOrderKeys(fields)
	orderByLabel := strings.Join(orderKeys, ", ")
	orderBySQL := jobAccelerationJoinSQLIdentifiers(orderKeys)
	if orderBySQL == "" {
		orderBySQL = "tuple()"
	} else {
		orderBySQL = fmt.Sprintf("(%s)", orderBySQL)
	}

	versionField := config.VersionField

	engineName, engineLabel, engineExpressionDisplay, engineExpressionSQL, engineDescription := jobAccelerationBuildEngine(
		config.EngineMode,
		versionField,
		orderKeys,
	)
	partitionBySQL := jobAccelerationPartitionBySQL(config, versionField)
	partitionByLabel := "不分区"
	if config.PartitionEnabled {
		partitionByLabel = partitionBySQL
	}
	ttlSQL := jobAccelerationTTLSQL(config.TTLDays, versionField)
	ttlLabel := "不淘汰"
	if ttlSQL != "" {
		ttlLabel = ttlSQL
	}

	plan := jobAccelerationPlan{
		config:                  config,
		sourceCatalog:           firstNonEmpty(strings.TrimSpace(asset.Catalog), jobAccelerationDefaultCatalog),
		sourceDatabase:          firstNonEmpty(strings.TrimSpace(asset.Database), jobAccelerationDefaultDatabase),
		sourceTable:             firstNonEmpty(strings.TrimSpace(asset.Table), jobAccelerationDefaultTable),
		targetCluster:           config.TargetCluster,
		targetDatabase:          jobAccelerationTargetDatabase(asset),
		targetTable:             jobAccelerationTargetTable(asset),
		targetLocalTable:        jobAccelerationTargetLocalTable(asset),
		sinkTableName:           jobAccelerationSinkTableName(asset),
		fields:                  fields,
		versionField:            versionField,
		orderKeys:               orderKeys,
		orderByLabel:            firstNonEmpty(orderByLabel, "不设置排序键"),
		orderBySQL:              orderBySQL,
		engineName:              engineName,
		engineLabel:             engineLabel,
		engineExpressionDisplay: engineExpressionDisplay,
		engineExpressionSQL:     engineExpressionSQL,
		engineDescription:       engineDescription,
		partitionBySQL:          partitionBySQL,
		partitionByLabel:        partitionByLabel,
		ttlSQL:                  ttlSQL,
		ttlLabel:                ttlLabel,
		shardingSQL:             jobAccelerationDistributedShardingSQL(orderKeys),
	}
	plan.resources = s.buildJobAccelerationResourceRefsForPlan(plan)
	return plan
}

func (s *ArtifactTemplateService) buildJobAccelerationResourceRefsForPlan(plan jobAccelerationPlan) JobAccelerationResourceRefs {
	baseName := jobAccelerationBaseName(plan)
	return JobAccelerationResourceRefs{
		Namespace:            s.cfg.KubernetesNamespace,
		BaseName:             baseName,
		ConfigMapName:        k8sJoinedName(baseName, "artifacts", 52),
		FlinkDeploymentName:  baseName,
		CronJobName:          k8sJoinedName(baseName, "scheduler", 52),
		JobManagerPodPrefix:  k8sJoinedName(baseName, "jm", 58),
		TaskManagerPodPrefix: k8sJoinedName(baseName, "tm", 58),
		LabelSelector: fmt.Sprintf(
			"app.kubernetes.io/part-of=lakehouse-platform,lakehouse-platform/acceleration-id=%s",
			shortK8sSuffix(plan.sourceCatalog+"-"+plan.sourceDatabase+"-"+plan.sourceTable),
		),
	}
}

func (s *ArtifactTemplateService) buildJobAccelerationResourceRefsForRuntime(
	asset LakehouseAssetDetail,
	config JobAccelerationConfig,
	job domain.SyncJob,
) JobAccelerationResourceRefs {
	plan := s.buildJobAccelerationPlan(asset, config)
	baseName := s.resourceBaseName(job)
	if baseName == "" {
		return plan.resources
	}
	resources := s.ResourceRefs(job)
	return JobAccelerationResourceRefs{
		Namespace:            resources.Namespace,
		BaseName:             resources.BaseName,
		ConfigMapName:        resources.ConfigMapName,
		FlinkDeploymentName:  resources.FlinkDeploymentName,
		CronJobName:          resources.CronJobName,
		JobManagerPodPrefix:  resources.JobManagerPodPrefix,
		TaskManagerPodPrefix: resources.TaskManagerPodPrefix,
		LabelSelector:        resources.LabelSelector,
	}
}

func jobAccelerationBaseName(plan jobAccelerationPlan) string {
	namePart := trimK8sToken(
		k8sName(fmt.Sprintf("accel-%s-%s", plan.sourceDatabase, plan.sourceTable)),
		28,
	)
	if namePart == "" {
		namePart = "lakehouse-accel"
	}
	return k8sJoinedName(namePart, shortK8sSuffix(plan.sourceCatalog+"-"+plan.sourceDatabase+"-"+plan.sourceTable), 40)
}

func jobAccelerationSourceContextSQL(plan jobAccelerationPlan) string {
	return fmt.Sprintf("USE CATALOG %s;\nUSE %s;", plan.sourceCatalog, plan.sourceDatabase)
}

func jobAccelerationManagedSinkBootstrapSQL(plan jobAccelerationPlan, target domain.SourceInstance) string {
	return fmt.Sprintf(`DROP TABLE IF EXISTS default_catalog.default_database.%s;
CREATE TABLE default_catalog.default_database.%s (
%s
) WITH (
%s
);`,
		plan.sinkTableName,
		plan.sinkTableName,
		strings.Join(jobAccelerationFlinkColumnDefs(plan.fields), ",\n"),
		strings.Join(jobAccelerationSinkConnectorOptions(target, plan), ",\n"),
	)
}

func jobAccelerationSinkConnectorOptions(target domain.SourceInstance, plan jobAccelerationPlan) []string {
	return []string{
		"  'connector' = 'jdbc'",
		fmt.Sprintf("  'url' = '%s'", buildClickHouseSinkJDBCURL(target, plan.targetDatabase)),
		fmt.Sprintf("  'table-name' = '%s'", escapeSQLString(plan.targetTable)),
		"  'driver' = 'com.clickhouse.jdbc.ClickHouseDriver'",
		"  'sink.buffer-flush.max-rows' = '10000'",
		"  'sink.buffer-flush.interval' = '5s'",
		"  'sink.max-retries' = '10'",
		fmt.Sprintf("  'username' = '%s'", escapeSQLString(target.Username)),
		fmt.Sprintf("  'password' = '%s'", escapeSQLString(target.Password)),
	}
}

func jobAccelerationFields(asset LakehouseAssetDetail) []LakehouseAssetField {
	fields := cloneLakehouseAssetFields(asset.Fields)
	if len(fields) > 0 {
		return fields
	}
	return []LakehouseAssetField{
		{Name: "id", Type: "bigint", DataType: "bigint", IsPrimaryKey: true},
		{Name: firstNonEmpty(jobAccelerationSQLIdentifier(asset.Table), "record_name"), Type: "string", DataType: "string"},
		{Name: "updated_at", Type: "timestamp", DataType: "timestamp"},
	}
}

func jobAccelerationHasPrimaryKey(fields []LakehouseAssetField) bool {
	for _, field := range fields {
		if field.IsPrimaryKey {
			return true
		}
	}
	return false
}

func jobAccelerationPickTimeField(fields []LakehouseAssetField) string {
	preferred := []string{
		"updated_at",
		"update_time",
		"event_time",
		"ts",
		"timestamp",
		"dt",
		"created_at",
		"create_time",
	}
	for _, candidate := range preferred {
		if fieldName := jobAccelerationResolveFieldName(fields, candidate); fieldName != "" {
			return fieldName
		}
	}
	for _, field := range fields {
		name := strings.ToLower(strings.TrimSpace(field.Name))
		if strings.Contains(name, "time") ||
			strings.Contains(name, "date") ||
			strings.Contains(name, "ts") ||
			strings.Contains(name, "version") ||
			strings.Contains(name, "updated") ||
			strings.Contains(name, "created") {
			return field.Name
		}
	}
	return ""
}

func jobAccelerationResolveFieldName(fields []LakehouseAssetField, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	for _, field := range fields {
		if strings.EqualFold(strings.TrimSpace(field.Name), name) {
			return field.Name
		}
	}
	return ""
}

func jobAccelerationResolveOrderKeys(fields []LakehouseAssetField) []string {
	values := make([]string, 0, 4)
	for _, field := range fields {
		if field.IsPrimaryKey && !field.Nullable {
			values = append(values, field.Name)
		}
	}
	for _, field := range fields {
		if len(values) >= 4 {
			break
		}
		if field.Nullable {
			continue
		}
		values = append(values, field.Name)
	}
	values = jobAccelerationUniqueNames(values)
	if len(values) > 4 {
		return values[:4]
	}
	return values
}

func jobAccelerationUniqueNames(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, trimmed)
	}
	return result
}

func jobAccelerationBuildEngine(mode JobAccelerationEngineMode, versionField string, orderKeys []string) (string, string, string, string, string) {
	anchorField := versionField
	if anchorField == "" && len(orderKeys) > 0 {
		anchorField = orderKeys[0]
	}

	switch mode {
	case JobAccelerationEngineReplacingMergeTree:
		display := "ReplacingMergeTree()"
		sqlExpr := "ReplicatedReplacingMergeTree('/clickhouse/{installation}/{cluster}/tables/{shard}/{database}/{table}', '{replica}')"
		if versionField != "" {
			display = fmt.Sprintf("ReplacingMergeTree(%s)", versionField)
			sqlExpr = fmt.Sprintf(
				"ReplicatedReplacingMergeTree('/clickhouse/{installation}/{cluster}/tables/{shard}/{database}/{table}', '{replica}', %s)",
				jobAccelerationSQLRef(versionField),
			)
		}
		return "ReplacingMergeTree",
			"主键合并",
			display,
			sqlExpr,
			fmt.Sprintf("按 %s 保留最新版本，适合最新态查询和维度覆盖。", firstNonEmpty(anchorField, "主键"))
	default:
		return "MergeTree",
			"明细追加",
			"MergeTree()",
			"ReplicatedMergeTree('/clickhouse/{installation}/{cluster}/tables/{shard}/{database}/{table}', '{replica}')",
			fmt.Sprintf("原样写入 ClickHouse，围绕 %s 组织排序键，适合直接加速查询。", firstNonEmpty(strings.Join(orderKeys, ", "), "id"))
	}
}

func jobAccelerationPartitionBySQL(config JobAccelerationConfig, versionField string) string {
	if !config.PartitionEnabled {
		return "tuple()"
	}
	if config.PartitionExpression != "" {
		return config.PartitionExpression
	}
	if versionField != "" {
		return fmt.Sprintf("toYYYYMMDD(%s)", jobAccelerationSQLRef(versionField))
	}
	return "tuple()"
}

func jobAccelerationTTLSQL(ttlDays int, versionField string) string {
	if ttlDays <= 0 || versionField == "" {
		return ""
	}
	return fmt.Sprintf("%s + INTERVAL %d DAY", jobAccelerationSQLRef(versionField), ttlDays)
}

func jobAccelerationRetentionPolicyLabel(ttlLabel string) string {
	if ttlLabel == "" || ttlLabel == "不淘汰" {
		return "默认长期保留，不自动淘汰数据"
	}
	return fmt.Sprintf("按 %s 执行淘汰", ttlLabel)
}

func jobAccelerationTargetDatabase(asset LakehouseAssetDetail) string {
	name := jobAccelerationSQLIdentifier(asset.Database)
	if name == "" {
		name = "lakehouse"
	}
	return name
}

func jobAccelerationTargetTable(asset LakehouseAssetDetail) string {
	name := jobAccelerationSQLIdentifier(asset.Table)
	if name == "" {
		return "accelerated_table"
	}
	return name
}

func jobAccelerationTargetLocalTable(asset LakehouseAssetDetail) string {
	return sqlIdentifier(jobAccelerationTargetTable(asset) + "_local")
}

func jobAccelerationSinkTableName(asset LakehouseAssetDetail) string {
	return sqlIdentifier(fmt.Sprintf("accel_%s_sink", jobAccelerationTargetTable(asset)))
}

func jobAccelerationSQLIdentifier(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	return sqlIdentifier(value)
}

func jobAccelerationSQLRef(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return quoteColumn("id")
	}
	return quoteColumn(name)
}

func jobAccelerationJoinSQLIdentifiers(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, jobAccelerationSQLRef(value))
	}
	return strings.Join(quoted, ", ")
}

func jobAccelerationDistributedShardingSQL(orderKeys []string) string {
	joined := jobAccelerationJoinSQLIdentifiers(orderKeys)
	if joined == "" {
		return "rand()"
	}
	return fmt.Sprintf("cityHash64(%s)", joined)
}

func jobAccelerationClickHouseColumnDefs(fields []LakehouseAssetField) []string {
	defs := make([]string, 0, len(fields))
	for _, field := range fields {
		dataType := jobAccelerationClickHouseType(field)
		if field.Nullable {
			dataType = fmt.Sprintf("Nullable(%s)", dataType)
		}
		defs = append(defs, fmt.Sprintf("  %s %s", quoteColumn(field.Name), dataType))
	}
	return defs
}

func jobAccelerationFlinkColumnDefs(fields []LakehouseAssetField) []string {
	defs := make([]string, 0, len(fields))
	for _, field := range fields {
		defs = append(defs, fmt.Sprintf("  %s %s", quoteColumn(field.Name), mapSinkType(jobAccelerationFieldType(field))))
	}
	return defs
}

func jobAccelerationFlinkSelectColumns(fields []LakehouseAssetField) []string {
	defs := make([]string, 0, len(fields))
	for _, field := range fields {
		defs = append(defs, fmt.Sprintf("  %s", quoteColumn(field.Name)))
	}
	return defs
}

func jobAccelerationFieldType(field LakehouseAssetField) string {
	return firstNonEmpty(strings.TrimSpace(field.DataType), strings.TrimSpace(field.Type), "string")
}

func jobAccelerationClickHouseType(field LakehouseAssetField) string {
	normalized := normalizeClickHouseType(jobAccelerationFieldType(field))
	if strings.Contains(normalized, "nullable(") {
		return jobAccelerationClickHouseType(LakehouseAssetField{Type: unwrapClickHouseType(normalized, "nullable"), DataType: unwrapClickHouseType(normalized, "nullable")})
	}
	if strings.Contains(normalized, "lowcardinality(") {
		return jobAccelerationClickHouseType(LakehouseAssetField{Type: unwrapClickHouseType(normalized, "lowcardinality"), DataType: unwrapClickHouseType(normalized, "lowcardinality")})
	}

	switch {
	case strings.HasPrefix(normalized, "uint64"):
		return "UInt64"
	case strings.HasPrefix(normalized, "bigint"), strings.HasPrefix(normalized, "int64"), strings.HasPrefix(normalized, "long"):
		return "Int64"
	case strings.HasPrefix(normalized, "uint32"):
		return "UInt32"
	case strings.HasPrefix(normalized, "int32"), strings.HasPrefix(normalized, "integer"), normalized == "int":
		return "Int32"
	case strings.HasPrefix(normalized, "uint16"):
		return "UInt16"
	case strings.HasPrefix(normalized, "smallint"), strings.HasPrefix(normalized, "int16"):
		return "Int16"
	case strings.HasPrefix(normalized, "uint8"):
		return "UInt8"
	case strings.HasPrefix(normalized, "tinyint"), strings.HasPrefix(normalized, "int8"):
		return "Int8"
	case strings.HasPrefix(normalized, "float64"), strings.HasPrefix(normalized, "double"), strings.HasPrefix(normalized, "real"):
		return "Float64"
	case strings.HasPrefix(normalized, "float32"):
		return "Float32"
	case normalized == "float":
		return "Float64"
	case strings.HasPrefix(normalized, "decimal"), strings.HasPrefix(normalized, "numeric"):
		return jobAccelerationClickHouseDecimalType(normalized)
	case strings.HasPrefix(normalized, "timestamp"), strings.HasPrefix(normalized, "datetime"), strings.HasPrefix(normalized, "datetime64"):
		return "DateTime64(3)"
	case strings.HasPrefix(normalized, "date"):
		return "Date"
	case strings.HasPrefix(normalized, "bool"), strings.HasPrefix(normalized, "boolean"):
		return "UInt8"
	default:
		return "String"
	}
}

func jobAccelerationClickHouseDecimalType(normalized string) string {
	start := strings.Index(normalized, "(")
	end := strings.LastIndex(normalized, ")")
	if start < 0 || end <= start+1 {
		return "Decimal(20, 6)"
	}
	parts := strings.Split(normalized[start+1:end], ",")
	if len(parts) < 2 {
		return "Decimal(20, 6)"
	}
	precision := strings.TrimSpace(parts[0])
	scale := strings.TrimSpace(parts[1])
	if precision == "" || scale == "" {
		return "Decimal(20, 6)"
	}
	return fmt.Sprintf("Decimal(%s, %s)", precision, scale)
}

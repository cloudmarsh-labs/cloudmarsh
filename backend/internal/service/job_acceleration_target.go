package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

const clickHouseClusterMacro = "{cluster}"

type accelerationClickHouseColumn struct {
	Name           string
	IcebergType    string
	FlinkType      string
	ClickHouseType string
	Nullable       bool
	Identifier     bool
}

type accelerationClickHousePlan struct {
	Database            string
	Table               string
	LocalTable          string
	Columns             []accelerationClickHouseColumn
	IdentifierColumns   []string
	PartitionExpression string
	ShardingExpression  string
}

func (s *JobService) loadAccelerationTemplateInputs(tenantID string, job domain.SyncJob) (domain.SourceInstance, domain.SourceTable, LakehouseTableStructure, error) {
	target, err := s.store.GetUsableSource(tenantID, job.TargetSourceID)
	if err != nil {
		return domain.SourceInstance{}, domain.SourceTable{}, LakehouseTableStructure{}, err
	}
	if target.Type != domain.SourceTypeClickHouse {
		return domain.SourceInstance{}, domain.SourceTable{}, LakehouseTableStructure{}, errors.New("数据加速任务的同步目标必须是 ClickHouse 数据源")
	}

	structure, err := s.loadAccelerationSourceStructure(job)
	if err != nil {
		return domain.SourceInstance{}, domain.SourceTable{}, LakehouseTableStructure{}, err
	}
	if _, err := buildAccelerationClickHousePlan(job, structure); err != nil {
		return domain.SourceInstance{}, domain.SourceTable{}, LakehouseTableStructure{}, err
	}

	primaryKeys := make([]string, 0)
	for _, column := range structure.Columns {
		if column.IsPrimaryKey {
			primaryKeys = append(primaryKeys, column.Name)
		}
	}
	table := domain.SourceTable{
		DatabaseName: job.TargetDatabase,
		TableName:    job.TargetTable,
		PrimaryKey:   strings.Join(primaryKeys, ","),
		Columns:      structure.Columns,
	}
	return target, table, structure, nil
}

func (s *JobService) loadAccelerationSourceStructure(job domain.SyncJob) (LakehouseTableStructure, error) {
	client, err := newIcebergRESTCatalogClient(s.templates.cfg)
	if err != nil {
		return LakehouseTableStructure{}, err
	}
	structure, err := client.LoadTableStructure(job.SourceDatabase, job.SourceTable)
	if err != nil {
		return LakehouseTableStructure{}, fmt.Errorf("读取湖仓源表结构失败: %w", err)
	}
	return structure, nil
}

func (s *JobService) prepareAccelerationTarget(ctx context.Context, job domain.SyncJob) error {
	if !isAccelerationJob(job) {
		return nil
	}
	target, _, structure, err := s.loadAccelerationTemplateInputs(job.TenantID, job)
	if err != nil {
		return err
	}
	plan, err := buildAccelerationClickHousePlan(job, structure)
	if err != nil {
		return err
	}
	truncate := job.SyncMode != domain.SyncModeIncremental || len(job.Incremental.Cursor) == 0
	return ensureAccelerationClickHouseTables(ctx, target, plan, job.SyncMode, truncate)
}

func (s *JobService) prepareAccelerationJobForRelease(ctx context.Context, job domain.SyncJob) (domain.SyncJob, error) {
	if !isAccelerationJob(job) {
		return job, nil
	}
	target, _, structure, err := s.loadAccelerationTemplateInputs(job.TenantID, job)
	if err != nil {
		return domain.SyncJob{}, err
	}
	plan, err := buildAccelerationClickHousePlan(job, structure)
	if err != nil {
		return domain.SyncJob{}, err
	}
	baselineRequired, err := ensureAccelerationClickHouseSchema(ctx, target, plan)
	if err != nil {
		if canRebuildAccelerationClickHouseSchema(job.SyncMode, err) {
			return job, nil
		}
		return domain.SyncJob{}, err
	}
	if baselineRequired && job.SyncMode == domain.SyncModeIncremental && len(job.Incremental.Cursor) > 0 {
		job.Incremental.Cursor = nil
		job.Incremental.CursorRunID = ""
		job.UpdatedAt = time.Now()
		if err := s.store.UpdateJob(job); err != nil {
			return domain.SyncJob{}, err
		}
	}
	return job, nil
}

func buildAccelerationClickHousePlan(job domain.SyncJob, structure LakehouseTableStructure) (accelerationClickHousePlan, error) {
	database := strings.TrimSpace(job.TargetDatabase)
	table := strings.TrimSpace(job.TargetTable)
	if database == "" || table == "" {
		return accelerationClickHousePlan{}, errors.New("数据加速任务缺少 ClickHouse 目标库表")
	}
	if len(structure.Columns) == 0 {
		return accelerationClickHousePlan{}, errors.New("湖仓源表没有可同步的字段")
	}

	columns := make([]accelerationClickHouseColumn, 0, len(structure.Columns))
	identifiers := make([]string, 0)
	columnByName := make(map[string]accelerationClickHouseColumn, len(structure.Columns))
	for _, sourceColumn := range structure.Columns {
		column, err := buildAccelerationClickHouseColumn(sourceColumn)
		if err != nil {
			return accelerationClickHousePlan{}, err
		}
		if column.Identifier {
			if column.Nullable {
				return accelerationClickHousePlan{}, fmt.Errorf("Iceberg identifier field %q 不能为 nullable", column.Name)
			}
			identifiers = append(identifiers, column.Name)
		}
		columns = append(columns, column)
		columnByName[strings.ToLower(column.Name)] = column
	}
	partitionExpression, err := accelerationPartitionExpression(structure.PartitionFields, columnByName)
	if err != nil {
		return accelerationClickHousePlan{}, err
	}
	if partitionExpression == "" {
		partitionExpression = "tuple()"
	}

	shardingExpression := "rand()"
	if len(identifiers) > 0 {
		shardingExpression = fmt.Sprintf("cityHash64(%s)", strings.Join(quoteAccelerationIdentifiers(identifiers), ", "))
	}
	return accelerationClickHousePlan{
		Database:            database,
		Table:               table,
		LocalTable:          table + "_local",
		Columns:             columns,
		IdentifierColumns:   identifiers,
		PartitionExpression: partitionExpression,
		ShardingExpression:  shardingExpression,
	}, nil
}

func buildAccelerationClickHouseColumn(source domain.SourceColumn) (accelerationClickHouseColumn, error) {
	name := strings.TrimSpace(source.Name)
	if name == "" {
		return accelerationClickHouseColumn{}, errors.New("湖仓源表存在空字段名")
	}
	flinkType, clickHouseType, err := accelerationColumnTypes(source.DataType)
	if err != nil {
		return accelerationClickHouseColumn{}, fmt.Errorf("字段 %q: %w", name, err)
	}
	if source.Nullable {
		clickHouseType = "Nullable(" + clickHouseType + ")"
	}
	return accelerationClickHouseColumn{
		Name:           name,
		IcebergType:    strings.TrimSpace(source.DataType),
		FlinkType:      flinkType,
		ClickHouseType: clickHouseType,
		Nullable:       source.Nullable,
		Identifier:     source.IsPrimaryKey,
	}, nil
}

func accelerationColumnTypes(dataType string) (string, string, error) {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(dataType), " ", ""))
	switch {
	case normalized == "boolean" || normalized == "bool":
		return "BOOLEAN", "UInt8", nil
	case normalized == "int" || normalized == "integer" || normalized == "int32":
		return "INT", "Int32", nil
	case normalized == "long" || normalized == "bigint" || normalized == "int64":
		return "BIGINT", "Int64", nil
	case normalized == "float" || normalized == "float32":
		return "FLOAT", "Float32", nil
	case normalized == "double" || normalized == "float64":
		return "DOUBLE", "Float64", nil
	case strings.HasPrefix(normalized, "decimal(") || strings.HasPrefix(normalized, "numeric("):
		declared := strings.Replace(formatDeclaredDecimalType(normalized), "NUMERIC", "DECIMAL", 1)
		return declared, strings.Replace(declared, "DECIMAL", "Decimal", 1), nil
	case normalized == "date":
		return "DATE", "Date", nil
	case strings.HasPrefix(normalized, "timestamptz"):
		return "TIMESTAMP(6)", "DateTime64(6, 'Asia/Shanghai')", nil
	case strings.HasPrefix(normalized, "timestamp") || normalized == "datetime":
		return "TIMESTAMP(6)", "DateTime64(6)", nil
	case normalized == "string" || normalized == "uuid" || strings.HasPrefix(normalized, "varchar") || strings.HasPrefix(normalized, "char"):
		return "STRING", "String", nil
	case normalized == "binary" || strings.HasPrefix(normalized, "fixed["):
		return "BYTES", "String", nil
	case normalized == "time" || strings.HasPrefix(normalized, "time("):
		return "", "", errors.New("暂不支持 Iceberg time 类型写入 ClickHouse")
	case normalized == "list" || normalized == "map" || normalized == "struct":
		return "", "", fmt.Errorf("暂不支持 Iceberg 复杂类型 %s", dataType)
	default:
		return "", "", fmt.Errorf("暂不支持 Iceberg 类型 %s", dataType)
	}
}

func accelerationPartitionExpression(fields []lakehousePartitionField, columns map[string]accelerationClickHouseColumn) (string, error) {
	expressions := make([]string, 0, len(fields))
	for _, field := range fields {
		column, ok := columns[strings.ToLower(strings.TrimSpace(field.Name))]
		if !ok {
			return "", fmt.Errorf("Iceberg 分区字段 %q 不存在于当前表结构", field.Name)
		}
		expression, err := accelerationPartitionTransform(column, field.Transform)
		if err != nil {
			return "", fmt.Errorf("Iceberg 分区字段 %q: %w", field.Name, err)
		}
		if expression != "" {
			expressions = append(expressions, expression)
		}
	}
	switch len(expressions) {
	case 0:
		return "tuple()", nil
	case 1:
		return expressions[0], nil
	default:
		return "tuple(" + strings.Join(expressions, ", ") + ")", nil
	}
}

var accelerationTransformArgumentPattern = regexp.MustCompile(`^(bucket|truncate)\[(\d+)\]$`)

func accelerationPartitionTransform(column accelerationClickHouseColumn, transform string) (string, error) {
	ref := quoteColumn(column.Name)
	normalized := strings.ToLower(strings.TrimSpace(transform))
	switch normalized {
	case "", "identity":
		return ref, nil
	case "void":
		return "", nil
	case "year", "years":
		return "toYear(" + ref + ")", nil
	case "month", "months":
		return "toYYYYMM(" + ref + ")", nil
	case "day", "days":
		return "toYYYYMMDD(" + ref + ")", nil
	case "hour", "hours":
		return "toStartOfHour(" + ref + ")", nil
	}

	match := accelerationTransformArgumentPattern.FindStringSubmatch(normalized)
	if len(match) != 3 {
		return "", fmt.Errorf("暂不支持 Iceberg 分区转换 %q", transform)
	}
	width, err := strconv.Atoi(match[2])
	if err != nil || width <= 0 {
		return "", fmt.Errorf("无效的 Iceberg 分区转换 %q", transform)
	}
	if match[1] == "bucket" {
		return "", fmt.Errorf("暂不支持 Iceberg bucket[%d] 分区转换：ClickHouse 内置哈希与 Iceberg bucket 哈希不等价", width)
	}

	typeName := strings.ToLower(strings.ReplaceAll(column.IcebergType, " ", ""))
	switch {
	case typeName == "string" || typeName == "uuid" || strings.HasPrefix(typeName, "varchar") || strings.HasPrefix(typeName, "char"):
		return fmt.Sprintf("substringUTF8(%s, 1, %d)", ref, width), nil
	case typeName == "int" || typeName == "integer" || typeName == "int32" || typeName == "long" || typeName == "bigint" || typeName == "int64":
		return fmt.Sprintf("%s - positiveModulo(%s, %d)", ref, ref, width), nil
	default:
		return "", fmt.Errorf("暂不支持 %s 类型的 truncate 分区转换", column.IcebergType)
	}
}

func accelerationClickHouseDDL(plan accelerationClickHousePlan) []string {
	columnDefs := make([]string, 0, len(plan.Columns))
	for _, column := range plan.Columns {
		columnDefs = append(columnDefs, fmt.Sprintf("  %s %s", quoteColumn(column.Name), column.ClickHouseType))
	}
	engine := fmt.Sprintf("ReplicatedMergeTree('%s', '{replica}')", escapeSQLString(accelerationClickHouseReplicaPath))
	keyClause := "ORDER BY tuple()"
	if len(plan.IdentifierColumns) > 0 {
		keys := strings.Join(quoteAccelerationIdentifiers(plan.IdentifierColumns), ", ")
		engine = fmt.Sprintf("ReplicatedReplacingMergeTree('%s', '{replica}')", escapeSQLString(accelerationClickHouseReplicaPath))
		keyClause = fmt.Sprintf("PRIMARY KEY (%s)\nORDER BY (%s)", keys, keys)
	}
	cluster := escapeSQLString(clickHouseClusterMacro)
	return []string{
		fmt.Sprintf("CREATE DATABASE IF NOT EXISTS %s ON CLUSTER '%s'", quoteColumn(plan.Database), cluster),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s.%s ON CLUSTER '%s'
(
%s
)
ENGINE = %s
PARTITION BY %s
%s`,
			quoteColumn(plan.Database),
			quoteColumn(plan.LocalTable),
			cluster,
			strings.Join(columnDefs, ",\n"),
			engine,
			plan.PartitionExpression,
			keyClause,
		),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s.%s ON CLUSTER '%s'
AS %s.%s
ENGINE = Distributed('%s', '%s', '%s', %s)`,
			quoteColumn(plan.Database),
			quoteColumn(plan.Table),
			cluster,
			quoteColumn(plan.Database),
			quoteColumn(plan.LocalTable),
			cluster,
			escapeSQLString(plan.Database),
			escapeSQLString(plan.LocalTable),
			plan.ShardingExpression,
		),
	}
}

func accelerationClickHouseTruncateDDL(plan accelerationClickHousePlan) string {
	return fmt.Sprintf(
		"TRUNCATE TABLE %s.%s ON CLUSTER '%s'",
		quoteColumn(plan.Database),
		quoteColumn(plan.LocalTable),
		escapeSQLString(clickHouseClusterMacro),
	)
}

func accelerationClickHouseDropDDL(plan accelerationClickHousePlan) []string {
	cluster := escapeSQLString(clickHouseClusterMacro)
	return []string{
		fmt.Sprintf(
			"DROP TABLE IF EXISTS %s.%s ON CLUSTER '%s'",
			quoteColumn(plan.Database),
			quoteColumn(plan.Table),
			cluster,
		),
		fmt.Sprintf(
			"DROP TABLE IF EXISTS %s.%s ON CLUSTER '%s'",
			quoteColumn(plan.Database),
			quoteColumn(plan.LocalTable),
			cluster,
		),
	}
}

func quoteAccelerationIdentifiers(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, quoteColumn(value))
	}
	return result
}

func canonicalClickHouseExpression(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "`", "")
	value = strings.ReplaceAll(value, "\"", "")
	value = strings.Join(strings.Fields(value), "")
	for strings.HasPrefix(value, "tuple(") && strings.HasSuffix(value, ")") {
		value = strings.TrimSuffix(strings.TrimPrefix(value, "tuple("), ")")
	}
	for strings.HasPrefix(value, "(") && strings.HasSuffix(value, ")") {
		value = strings.TrimSuffix(strings.TrimPrefix(value, "("), ")")
	}
	return value
}

func normalizeClickHouseDDLType(value string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), " ", ""))
}

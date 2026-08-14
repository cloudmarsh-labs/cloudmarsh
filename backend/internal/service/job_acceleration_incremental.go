package service

import (
	"errors"
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *JobService) normalizeAccelerationIncrementalConfig(
	job domain.SyncJob,
	syncMode domain.SyncMode,
	input domain.IncrementalConfig,
) (domain.IncrementalConfig, error) {
	if syncMode == "" {
		syncMode = domain.SyncModeOverwrite
	}
	if syncMode != domain.SyncModeOverwrite && syncMode != domain.SyncModeIncremental {
		return domain.IncrementalConfig{}, errors.New("数据加速任务仅支持全量覆盖或字段增量")
	}
	if syncMode == domain.SyncModeIncremental && !input.Enabled {
		return domain.IncrementalConfig{}, errors.New("字段增量模式必须选择增量字段")
	}

	structure, err := s.loadAccelerationSourceStructure(job)
	if err != nil {
		return domain.IncrementalConfig{}, err
	}
	planJob := job
	if strings.TrimSpace(planJob.TargetDatabase) == "" {
		planJob.TargetDatabase = planJob.SourceDatabase
	}
	if strings.TrimSpace(planJob.TargetTable) == "" {
		planJob.TargetTable = planJob.SourceTable
	}
	if _, err := buildAccelerationClickHousePlan(planJob, structure); err != nil {
		return domain.IncrementalConfig{}, fmt.Errorf("湖仓源表不满足数据加速要求: %w", err)
	}
	if syncMode == domain.SyncModeOverwrite {
		return emptyIncrementalConfig(), nil
	}

	columns := make(map[string]domain.SourceColumn, len(structure.Columns))
	for _, column := range structure.Columns {
		columns[normalizedColumnKey(column.Name)] = column
	}
	seen := make(map[string]struct{}, len(input.Conditions))
	conditions := make([]domain.IncrementalCondition, 0, len(input.Conditions))
	for _, condition := range input.Conditions {
		field := strings.TrimSpace(condition.Field)
		if field == "" {
			continue
		}
		key := normalizedColumnKey(field)
		if _, exists := seen[key]; exists {
			return domain.IncrementalConfig{}, fmt.Errorf("增量字段 %q 不能重复选择", field)
		}
		column, exists := columns[key]
		if !exists {
			return domain.IncrementalConfig{}, fmt.Errorf("增量字段 %q 不存在于湖仓表 %s.%s", field, job.SourceDatabase, job.SourceTable)
		}
		if column.Nullable {
			return domain.IncrementalConfig{}, fmt.Errorf("增量字段 %q 不能为 nullable", column.Name)
		}
		if !accelerationCursorTypeSupported(column.DataType) {
			return domain.IncrementalConfig{}, fmt.Errorf("增量字段 %q 的 Iceberg 类型 %s 不支持有序比较", column.Name, column.DataType)
		}
		seen[key] = struct{}{}
		conditions = append(conditions, domain.IncrementalCondition{Field: column.Name})
	}
	if len(conditions) == 0 {
		return domain.IncrementalConfig{}, errors.New("字段增量模式至少选择一个增量字段")
	}

	next := domain.IncrementalConfig{Enabled: true, Conditions: conditions}
	if sameAccelerationCursorDefinition(job.Incremental.Conditions, conditions) {
		next.Cursor = append([]string(nil), job.Incremental.Cursor...)
		next.CursorRunID = strings.TrimSpace(job.Incremental.CursorRunID)
	}
	return next, nil
}

func emptyIncrementalConfig() domain.IncrementalConfig {
	return domain.IncrementalConfig{Enabled: false, Conditions: []domain.IncrementalCondition{}}
}

func accelerationCursorTypeSupported(dataType string) bool {
	normalized := normalizeAccelerationIcebergType(dataType)
	switch {
	case normalized == "boolean" || normalized == "bool":
		return false
	case normalized == "int" || normalized == "integer" || normalized == "int32":
		return true
	case normalized == "long" || normalized == "bigint" || normalized == "int64":
		return true
	case normalized == "float" || normalized == "float32" || normalized == "double" || normalized == "float64":
		return false
	case strings.HasPrefix(normalized, "decimal(") || strings.HasPrefix(normalized, "numeric("):
		return true
	case normalized == "date" || normalized == "time" || strings.HasPrefix(normalized, "time("):
		return true
	case strings.HasPrefix(normalized, "timestamp") || normalized == "datetime" || strings.HasPrefix(normalized, "timestamptz"):
		return true
	case normalized == "string" || normalized == "uuid" || strings.HasPrefix(normalized, "varchar") || strings.HasPrefix(normalized, "char"):
		return true
	default:
		return false
	}
}

func normalizeAccelerationIcebergType(dataType string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(dataType), " ", ""))
}

func sameAccelerationCursorDefinition(left, right []domain.IncrementalCondition) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if normalizedColumnKey(left[index].Field) != normalizedColumnKey(right[index].Field) {
			return false
		}
	}
	return true
}

func sameAccelerationSource(left, right domain.SyncJob) bool {
	return strings.EqualFold(strings.TrimSpace(left.SourceCatalog), strings.TrimSpace(right.SourceCatalog)) &&
		strings.EqualFold(strings.TrimSpace(left.SourceDatabase), strings.TrimSpace(right.SourceDatabase)) &&
		strings.EqualFold(strings.TrimSpace(left.SourceTable), strings.TrimSpace(right.SourceTable)) &&
		strings.TrimSpace(left.TargetSourceID) == strings.TrimSpace(right.TargetSourceID)
}

func accelerationCursorColumns(job domain.SyncJob, columns []domain.SourceColumn) ([]domain.SourceColumn, error) {
	if job.SyncMode != domain.SyncModeIncremental || !job.Incremental.Enabled || len(job.Incremental.Conditions) == 0 {
		return nil, nil
	}
	byName := make(map[string]domain.SourceColumn, len(columns))
	for _, column := range columns {
		byName[normalizedColumnKey(column.Name)] = column
	}
	result := make([]domain.SourceColumn, 0, len(job.Incremental.Conditions))
	for _, condition := range job.Incremental.Conditions {
		column, ok := byName[normalizedColumnKey(condition.Field)]
		if !ok {
			return nil, fmt.Errorf("增量字段 %q 不存在于当前湖仓表结构", condition.Field)
		}
		if column.Nullable || !accelerationCursorTypeSupported(column.DataType) {
			return nil, fmt.Errorf("增量字段 %q 不再满足非空可比较要求", column.Name)
		}
		result = append(result, column)
	}
	return result, nil
}

func buildAccelerationIncrementalWhere(job domain.SyncJob, columns []domain.SourceColumn) (string, error) {
	cursorColumns, err := accelerationCursorColumns(job, columns)
	if err != nil || len(cursorColumns) == 0 || len(job.Incremental.Cursor) == 0 {
		return "", err
	}
	if len(cursorColumns) != len(job.Incremental.Cursor) {
		return "", errors.New("增量游标与增量字段数量不一致，请重新执行一次基线同步")
	}

	replayBoundary := false
	for _, column := range columns {
		if column.IsPrimaryKey {
			replayBoundary = true
			break
		}
	}

	branches := make([]string, 0, len(cursorColumns))
	for index, column := range cursorColumns {
		parts := make([]string, 0, index+1)
		for prefix := 0; prefix < index; prefix++ {
			literal, literalErr := accelerationFlinkLiteral(cursorColumns[prefix], job.Incremental.Cursor[prefix])
			if literalErr != nil {
				return "", literalErr
			}
			parts = append(parts, fmt.Sprintf("%s = %s", quoteColumn(cursorColumns[prefix].Name), literal))
		}
		literal, literalErr := accelerationFlinkLiteral(column, job.Incremental.Cursor[index])
		if literalErr != nil {
			return "", literalErr
		}
		operator := ">"
		if replayBoundary && index == len(cursorColumns)-1 {
			operator = ">="
		}
		parts = append(parts, fmt.Sprintf("%s %s %s", quoteColumn(column.Name), operator, literal))
		branches = append(branches, "("+strings.Join(parts, " AND ")+")")
	}
	return "WHERE\n  " + strings.Join(branches, "\n  OR "), nil
}

func accelerationFlinkLiteral(column domain.SourceColumn, value string) (string, error) {
	value = strings.TrimSpace(value)
	normalized := normalizeAccelerationIcebergType(column.DataType)
	switch {
	case normalized == "boolean" || normalized == "bool":
		if value != "0" && value != "1" && !strings.EqualFold(value, "true") && !strings.EqualFold(value, "false") {
			return "", fmt.Errorf("增量游标 %q 不是合法 BOOLEAN", value)
		}
		if value == "1" {
			return "TRUE", nil
		}
		if value == "0" {
			return "FALSE", nil
		}
		return strings.ToUpper(value), nil
	case normalized == "int" || normalized == "integer" || normalized == "int32",
		normalized == "long" || normalized == "bigint" || normalized == "int64",
		strings.HasPrefix(normalized, "decimal(") || strings.HasPrefix(normalized, "numeric("):
		return value, nil
	case normalized == "date":
		return "DATE '" + escapeSQLString(value) + "'", nil
	case normalized == "time" || strings.HasPrefix(normalized, "time("):
		return "CAST('" + escapeSQLString(value) + "' AS " + accelerationFlinkTimeType(column.DataType) + ")", nil
	case strings.HasPrefix(normalized, "timestamptz"):
		return "TO_TIMESTAMP_LTZ('" + escapeSQLString(value) + "', 'yyyy-MM-dd HH:mm:ss.SSSSSS')", nil
	case strings.HasPrefix(normalized, "timestamp") || normalized == "datetime":
		return "TIMESTAMP '" + escapeSQLString(value) + "'", nil
	case normalized == "string" || normalized == "uuid" || strings.HasPrefix(normalized, "varchar") || strings.HasPrefix(normalized, "char"):
		return "'" + escapeSQLString(value) + "'", nil
	default:
		return "", fmt.Errorf("增量字段 %q 的类型 %s 不支持生成 Flink SQL 游标", column.Name, column.DataType)
	}
}

func accelerationFlinkTimeType(dataType string) string {
	normalized := normalizeAccelerationIcebergType(dataType)
	if !strings.HasPrefix(normalized, "time(") || !strings.HasSuffix(normalized, ")") {
		return "TIME(6)"
	}
	precision := strings.TrimSuffix(strings.TrimPrefix(normalized, "time("), ")")
	if precision == "" {
		return "TIME(6)"
	}
	return "TIME(" + precision + ")"
}

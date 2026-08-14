package service

import (
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func normalizeCDCYAMLTableTransforms(
	values []domain.CDCYAMLTableTransform,
	tables []domain.SourceTable,
) ([]domain.CDCYAMLTableTransform, error) {
	tablesByID := make(map[string]domain.SourceTable, len(tables))
	for _, table := range tables {
		tablesByID[table.ID] = table
	}

	rulesByTableID := make(map[string]domain.CDCYAMLTableTransform, len(values))
	for _, value := range values {
		tableID := strings.TrimSpace(value.SourceTableID)
		if tableID == "" {
			continue
		}
		table, ok := tablesByID[tableID]
		if !ok {
			return nil, fmt.Errorf("CDC YAML 入湖规则对应的源表 %s 未被当前任务选中", tableID)
		}
		if value.PrimaryKeys != nil && len(value.PrimaryKeys) == 0 {
			return nil, fmt.Errorf("源表 %s 的自定义唯一键至少需要选择一个字段", table.TableName)
		}
		if value.PartitionKeys != nil && len(value.PartitionKeys) == 0 {
			return nil, fmt.Errorf("源表 %s 启用分区后至少需要选择一个分区字段", table.TableName)
		}

		rule, err := normalizeCDCYAMLTableTransform(value, table)
		if err != nil {
			return nil, err
		}
		if hasCDCYAMLTableTransform(rule) {
			rulesByTableID[tableID] = rule
		}
	}

	result := make([]domain.CDCYAMLTableTransform, 0, len(rulesByTableID))
	for _, table := range tables {
		if rule, ok := rulesByTableID[table.ID]; ok {
			result = append(result, rule)
		}
	}
	return result, nil
}

func normalizeCDCYAMLTableTransform(
	value domain.CDCYAMLTableTransform,
	table domain.SourceTable,
) (domain.CDCYAMLTableTransform, error) {
	expressions, err := normalizeCDCYAMLTablePartitionExpressions(value.PartitionExpressions, table)
	if err != nil {
		return domain.CDCYAMLTableTransform{}, err
	}
	derivedFields := cdcYAMLPartitionExpressionFields(expressions)

	primaryKeys, err := normalizeCDCYAMLTableFieldList(value.PrimaryKeys, table, derivedFields, "唯一键")
	if err != nil {
		return domain.CDCYAMLTableTransform{}, err
	}
	partitionKeys, err := normalizeCDCYAMLTableFieldList(value.PartitionKeys, table, derivedFields, "分区键")
	if err != nil {
		return domain.CDCYAMLTableTransform{}, err
	}

	return domain.CDCYAMLTableTransform{
		SourceTableID:        table.ID,
		PrimaryKeys:          primaryKeys,
		PartitionKeys:        partitionKeys,
		PartitionExpressions: expressions,
		Filter:               strings.TrimSpace(value.Filter),
	}, nil
}

func normalizeCDCYAMLTablePartitionExpressions(
	values []domain.CDCYAMLPartitionExpr,
	table domain.SourceTable,
) ([]domain.CDCYAMLPartitionExpr, error) {
	seen := make(map[string]bool, len(values))
	result := make([]domain.CDCYAMLPartitionExpr, 0, len(values))
	for _, value := range values {
		field := normalizeGeneratedTransformField(value.Field)
		expression := strings.TrimSpace(value.Expression)
		if field == "" && expression == "" {
			continue
		}
		if field == "" || expression == "" {
			return nil, fmt.Errorf("源表 %s 的分区表达式需要同时填写输出字段和表达式", table.TableName)
		}
		key := strings.ToLower(field)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, domain.CDCYAMLPartitionExpr{Field: field, Expression: expression})
	}
	return result, nil
}

func normalizeCDCYAMLTableFieldList(
	values []string,
	table domain.SourceTable,
	derivedFields []string,
	label string,
) ([]string, error) {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		field := normalizeSourceTransformField(value, table)
		if field == "" {
			field = normalizeDerivedTransformField(value, derivedFields)
		}
		if field == "" {
			return nil, fmt.Errorf("源表 %s 的%s字段 %s 不存在", table.TableName, label, strings.TrimSpace(value))
		}
		key := strings.ToLower(field)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, field)
	}
	return result, nil
}

func hasCDCYAMLTableTransform(value domain.CDCYAMLTableTransform) bool {
	return len(value.PrimaryKeys) > 0 ||
		len(value.PartitionKeys) > 0 ||
		len(value.PartitionExpressions) > 0 ||
		strings.TrimSpace(value.Filter) != ""
}

func cloneCDCYAMLTableTransforms(values []domain.CDCYAMLTableTransform) []domain.CDCYAMLTableTransform {
	if len(values) == 0 {
		return nil
	}
	result := make([]domain.CDCYAMLTableTransform, 0, len(values))
	for _, value := range values {
		result = append(result, domain.CDCYAMLTableTransform{
			SourceTableID:        value.SourceTableID,
			PrimaryKeys:          append([]string(nil), value.PrimaryKeys...),
			PartitionKeys:        append([]string(nil), value.PartitionKeys...),
			PartitionExpressions: append([]domain.CDCYAMLPartitionExpr(nil), value.PartitionExpressions...),
			Filter:               value.Filter,
		})
	}
	return result
}

func attachCDCYAMLTableTransforms(job *domain.SyncJob) {
	if job == nil || job.CDCYAMLConfig == nil {
		return
	}
	if len(job.CDC.TableTransforms) > 0 {
		job.CDCYAMLConfig.TableTransforms = cloneCDCYAMLTableTransforms(job.CDC.TableTransforms)
	} else {
		job.CDCYAMLConfig.TableTransforms = legacyCDCYAMLTableTransforms(*job.CDCYAMLConfig)
	}
	job.CDC.TableTransforms = nil
}

func restoreCDCYAMLTableTransformsForPersistence(job *domain.SyncJob) {
	if job == nil || !isCDCYAMLJob(*job) || len(job.CDC.TableTransforms) > 0 || job.CDCYAMLConfig == nil {
		return
	}
	job.CDC.TableTransforms = cloneCDCYAMLTableTransforms(job.CDCYAMLConfig.TableTransforms)
}

func omitCDCYAMLTableTransforms(jobs []domain.SyncJob) []domain.SyncJob {
	for index := range jobs {
		jobs[index].CDC.TableTransforms = nil
	}
	return jobs
}

func legacyCDCYAMLTableTransforms(config domain.CDCYAMLJobConfig) []domain.CDCYAMLTableTransform {
	rule := domain.CDCYAMLTableTransform{}
	if config.TransformPrimaryKeysEnabled {
		rule.PrimaryKeys = append([]string(nil), config.TransformPrimaryKeys...)
	}
	if config.TransformPartitionKeysEnabled {
		rule.PartitionKeys = append([]string(nil), config.TransformPartitionKeys...)
		rule.PartitionExpressions = append([]domain.CDCYAMLPartitionExpr(nil), config.TransformPartitionExpressions...)
	}
	if config.TransformFilterEnabled {
		rule.Filter = strings.TrimSpace(config.TransformFilter)
	}
	if !hasCDCYAMLTableTransform(rule) {
		return nil
	}

	result := make([]domain.CDCYAMLTableTransform, 0, len(config.SourceTableIDs))
	for _, tableID := range config.SourceTableIDs {
		tableID = strings.TrimSpace(tableID)
		if tableID == "" {
			continue
		}
		next := rule
		next.SourceTableID = tableID
		next.PrimaryKeys = append([]string(nil), rule.PrimaryKeys...)
		next.PartitionKeys = append([]string(nil), rule.PartitionKeys...)
		next.PartitionExpressions = append([]domain.CDCYAMLPartitionExpr(nil), rule.PartitionExpressions...)
		result = append(result, next)
	}
	return result
}

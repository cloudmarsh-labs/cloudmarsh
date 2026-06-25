package service

import (
	"strings"
	"unicode"

	"lakehouse-platform/backend/internal/domain"
)

func normalizeCDCYAMLTransformConfig(config *domain.CDCYAMLJobConfig, table domain.SourceTable) {
	if config == nil {
		return
	}

	config.TransformFilter = strings.TrimSpace(config.TransformFilter)
	if !config.TransformFilterEnabled || config.TransformFilter == "" {
		config.TransformFilterEnabled = false
		config.TransformFilter = ""
	}

	config.TransformPartitionExpressions = normalizeCDCYAMLPartitionExpressions(config.TransformPartitionExpressions)
	if len(config.TransformPartitionExpressions) == 0 {
		config.TransformPartitionExpressions = legacyCDCYAMLPartitionExpressions(config, table)
	}
	derivedFields := cdcYAMLPartitionExpressionFields(config.TransformPartitionExpressions)
	if len(config.TransformPartitionExpressions) > 0 {
		config.TransformPartitionField = config.TransformPartitionExpressions[0].Field
		config.TransformPartitionSourceField = ""
	} else {
		config.TransformPartitionField = ""
		config.TransformPartitionSourceField = ""
	}

	config.TransformPrimaryKeys = normalizeCDCYAMLTransformFieldList(config.TransformPrimaryKeys, table, derivedFields)
	if !config.TransformPrimaryKeysEnabled || len(config.TransformPrimaryKeys) == 0 {
		config.TransformPrimaryKeysEnabled = false
		config.TransformPrimaryKeys = nil
	}

	config.TransformPartitionKeys = normalizeCDCYAMLTransformFieldList(config.TransformPartitionKeys, table, derivedFields)
	if !config.TransformPartitionKeysEnabled || len(config.TransformPartitionKeys) == 0 {
		config.TransformPartitionKeysEnabled = false
		config.TransformPartitionKeys = nil
	}
}

func normalizeCDCYAMLTransformFieldList(values []string, table domain.SourceTable, derivedFields []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		field := normalizeSourceTransformField(value, table)
		if field == "" {
			field = normalizeDerivedTransformField(value, derivedFields)
		}
		key := strings.ToLower(field)
		if field == "" || seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, field)
	}
	return result
}

func normalizeCDCYAMLPartitionExpressions(values []domain.CDCYAMLPartitionExpr) []domain.CDCYAMLPartitionExpr {
	seen := map[string]bool{}
	result := make([]domain.CDCYAMLPartitionExpr, 0, len(values))
	for _, value := range values {
		field := normalizeGeneratedTransformField(value.Field)
		expression := strings.TrimSpace(value.Expression)
		key := strings.ToLower(field)
		if field == "" || expression == "" || seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, domain.CDCYAMLPartitionExpr{Field: field, Expression: expression})
	}
	return result
}

func legacyCDCYAMLPartitionExpressions(config *domain.CDCYAMLJobConfig, table domain.SourceTable) []domain.CDCYAMLPartitionExpr {
	field := normalizeGeneratedTransformField(config.TransformPartitionField)
	sourceField := normalizeSourceTransformField(config.TransformPartitionSourceField, table)
	if field == "" || sourceField == "" {
		return nil
	}
	return []domain.CDCYAMLPartitionExpr{{
		Field:      field,
		Expression: "DATE_FORMAT(" + quoteColumn(sourceField) + ", 'yyyy-MM-dd')",
	}}
}

func cdcYAMLPartitionExpressionFields(values []domain.CDCYAMLPartitionExpr) []string {
	fields := make([]string, 0, len(values))
	for _, value := range values {
		fields = append(fields, value.Field)
	}
	return fields
}

func normalizeDerivedTransformField(value string, derivedFields []string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	for _, field := range derivedFields {
		if strings.EqualFold(value, field) {
			return field
		}
	}
	return ""
}

func normalizeSourceTransformField(value string, table domain.SourceTable) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	for _, column := range table.Columns {
		if strings.EqualFold(strings.TrimSpace(column.Name), value) {
			return strings.TrimSpace(column.Name)
		}
	}
	return ""
}

func normalizeGeneratedTransformField(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	for index, char := range value {
		if char == '_' || unicode.IsLetter(char) || (index > 0 && unicode.IsDigit(char)) {
			continue
		}
		return ""
	}
	if unicode.IsDigit([]rune(value)[0]) {
		return ""
	}
	return value
}

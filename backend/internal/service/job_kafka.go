package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func isKafkaJob(job domain.SyncJob) bool {
	return job.Kafka != nil || job.CDC.Kafka != nil
}

func kafkaConfigFromJob(job domain.SyncJob) domain.KafkaJobConfig {
	if job.Kafka != nil {
		return *job.Kafka
	}
	if job.CDC.Kafka != nil {
		return *job.CDC.Kafka
	}
	return domain.KafkaJobConfig{}
}

var kafkaJSONSchemaTypeMap = map[string]string{
	"string":  "STRING",
	"integer": "BIGINT",
	"int":     "BIGINT",
	"number":  "DOUBLE",
	"float":   "DOUBLE",
	"boolean": "BOOLEAN",
	"bool":    "BOOLEAN",
}

// normalizeKafkaJobConfig turns the user-provided JSON schema or field list
// into the stable field list used by both the Kafka source DDL and Iceberg
// sink. A discovered Kafka topic has no relational metadata, so this explicit
// schema is required unless a source table already has columns.
func normalizeKafkaJobConfig(input domain.KafkaJobConfig, source domain.SourceInstance, table domain.SourceTable) (domain.KafkaJobConfig, domain.SourceTable, error) {
	input.ConsumerGroup = strings.TrimSpace(input.ConsumerGroup)
	input.StartupMode = strings.ToLower(strings.TrimSpace(input.StartupMode))
	input.JSONSchema = strings.TrimSpace(input.JSONSchema)
	if input.ConsumerGroup == "" {
		input.ConsumerGroup = strings.TrimSpace(source.ConsumerGroup)
	}
	if input.ConsumerGroup == "" {
		return input, table, errors.New("Kafka 任务需要填写 Consumer Group")
	}
	if input.StartupMode == "" {
		input.StartupMode = kafkaStartupModeFromSource(source)
	}
	if !isKafkaStartupMode(input.StartupMode) {
		return input, table, fmt.Errorf("Kafka 启动位点模式 %q 不支持，请使用 earliest-offset、latest-offset 或 group-offsets", input.StartupMode)
	}

	fields := make([]domain.KafkaField, 0, len(input.Fields))
	// JSON Schema is the explicit task-level contract. The web form clears
	// fields when it is present, but keeping this precedence server-side makes
	// API callers deterministic when both representations are submitted.
	if input.JSONSchema != "" {
		parsed, err := parseKafkaJSONSchema(input.JSONSchema)
		if err != nil {
			return input, table, err
		}
		fields = parsed
	} else if len(input.Fields) > 0 {
		fields = append(fields, input.Fields...)
	} else if len(table.Columns) > 0 {
		for _, column := range table.Columns {
			fields = append(fields, domain.KafkaField{
				Name:         column.Name,
				DataType:     mapSourceType(domain.SourceTypeKafka, column.DataType),
				Nullable:     column.Nullable,
				IsPrimaryKey: column.IsPrimaryKey,
				Comment:      column.Comment,
			})
		}
	}
	if len(fields) == 0 {
		return input, table, errors.New("Kafka 任务需要填写 JSON Schema 或消息字段")
	}

	seen := make(map[string]struct{}, len(fields))
	columns := make([]domain.SourceColumn, 0, len(fields))
	for index := range fields {
		field := &fields[index]
		field.Name = strings.TrimSpace(field.Name)
		field.DataType = normalizeKafkaFieldType(field.DataType)
		field.Comment = strings.TrimSpace(field.Comment)
		if field.Name == "" {
			return input, table, fmt.Errorf("Kafka 消息字段 #%d 名称不能为空", index+1)
		}
		key := normalizedColumnKey(field.Name)
		if _, exists := seen[key]; exists {
			return input, table, fmt.Errorf("Kafka 消息字段 %q 重复", field.Name)
		}
		seen[key] = struct{}{}
		if field.DataType == "" {
			return input, table, fmt.Errorf("Kafka 消息字段 %q 类型不能为空", field.Name)
		}
		if !isKafkaSQLType(field.DataType) {
			return input, table, fmt.Errorf("Kafka 消息字段 %q 类型 %q 不支持，请使用 STRING、BOOLEAN、BIGINT、DOUBLE、DECIMAL、DATE 或 TIMESTAMP", field.Name, field.DataType)
		}
		columns = append(columns, domain.SourceColumn{
			Name:         field.Name,
			DataType:     field.DataType,
			Nullable:     field.Nullable,
			IsPrimaryKey: field.IsPrimaryKey,
			Comment:      field.Comment,
		})
	}
	input.Fields = fields
	if table.DatabaseName == "" {
		table.DatabaseName = valueOrDefault(source.DatabaseName, defaultKafkaDatabase)
	}
	if table.TableName == "" {
		table.TableName = source.Topic
	}
	table.Columns = columns
	return input, table, nil
}

func normalizeKafkaFieldType(value string) string {
	normalized := strings.TrimSpace(strings.ToUpper(value))
	if normalized == "" {
		return ""
	}
	for source, target := range kafkaJSONSchemaTypeMap {
		if normalized == strings.ToUpper(source) {
			return target
		}
	}
	if normalized == "VARCHAR" || normalized == "CHAR" || normalized == "TEXT" {
		return "STRING"
	}
	if normalized == "INT" || normalized == "INTEGER" {
		return "BIGINT"
	}
	if normalized == "FLOAT" || normalized == "REAL" {
		return "DOUBLE"
	}
	switch normalized {
	case "STRING", "BOOLEAN", "TINYINT", "SMALLINT", "INT", "BIGINT", "DOUBLE", "DATE", "TIMESTAMP(3)":
		return normalized
	default:
		return normalized
	}
}

var kafkaSQLTypePattern = regexp.MustCompile(`^(STRING|BOOLEAN|TINYINT|SMALLINT|INT|BIGINT|DOUBLE|DATE|TIMESTAMP(?:\([0-9]{1,3}\))?|DECIMAL\([0-9]{1,3}(?:\s*,\s*[0-9]{1,3})?\))$`)

func isKafkaSQLType(value string) bool {
	return kafkaSQLTypePattern.MatchString(strings.ToUpper(strings.TrimSpace(value)))
}

func parseKafkaJSONSchema(raw string) ([]domain.KafkaField, error) {
	var schema struct {
		Type       string                     `json:"type"`
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal([]byte(raw), &schema); err != nil {
		return nil, fmt.Errorf("Kafka JSON Schema 格式错误: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(schema.Type), "object") {
		return nil, errors.New("Kafka JSON Schema 顶层 type 必须是 object")
	}
	if len(schema.Properties) == 0 {
		return nil, errors.New("Kafka JSON Schema 需要至少一个 properties 字段")
	}
	required := make(map[string]struct{}, len(schema.Required))
	for _, name := range schema.Required {
		required[normalizedColumnKey(name)] = struct{}{}
	}
	keys := make([]string, 0, len(schema.Properties))
	for name := range schema.Properties {
		keys = append(keys, name)
	}
	sort.Slice(keys, func(i, j int) bool {
		left, right := normalizedColumnKey(keys[i]), normalizedColumnKey(keys[j])
		if left == right {
			return keys[i] < keys[j]
		}
		return left < right
	})
	fields := make([]domain.KafkaField, 0, len(keys))
	for _, name := range keys {
		var property struct {
			Type   string `json:"type"`
			Format string `json:"format"`
		}
		if err := json.Unmarshal(schema.Properties[name], &property); err != nil {
			return nil, fmt.Errorf("Kafka JSON Schema 字段 %q 格式错误: %w", name, err)
		}
		dataType := kafkaJSONSchemaFieldType(property.Type, property.Format)
		if dataType == "" {
			return nil, fmt.Errorf("Kafka JSON Schema 字段 %q 仅支持 string、integer、number、boolean 类型", name)
		}
		_, isRequired := required[normalizedColumnKey(name)]
		fields = append(fields, domain.KafkaField{
			Name:     name,
			DataType: dataType,
			Nullable: !isRequired,
		})
	}
	return fields, nil
}

func kafkaJSONSchemaFieldType(dataType, format string) string {
	if strings.EqualFold(strings.TrimSpace(dataType), "string") {
		switch strings.ToLower(strings.TrimSpace(format)) {
		case "date":
			return "DATE"
		case "date-time", "datetime", "timestamp":
			return "TIMESTAMP(3)"
		default:
			return "STRING"
		}
	}
	normalized := normalizeKafkaFieldType(dataType)
	if !isKafkaSQLType(normalized) {
		return ""
	}
	return normalized
}

func kafkaStartupModeFromSource(source domain.SourceInstance) string {
	options, err := parseKafkaConnectionOptions(source.ConnectionOptions)
	if err == nil && strings.EqualFold(strings.TrimSpace(options.values["auto.offset.reset"]), "latest") {
		return "latest-offset"
	}
	return "earliest-offset"
}

func isKafkaStartupMode(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "earliest-offset", "latest-offset", "group-offsets":
		return true
	default:
		return false
	}
}

func kafkaSchemaTable(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (domain.SourceTable, error) {
	if source.Type != domain.SourceTypeKafka {
		return table, nil
	}
	config := kafkaConfigFromJob(job)
	_, normalized, err := normalizeKafkaJobConfig(config, source, table)
	if err != nil {
		return domain.SourceTable{}, err
	}
	return normalized, nil
}

func kafkaSourceTableName(job domain.SyncJob, table domain.SourceTable) string {
	return sqlIdentifier(fmt.Sprintf("%s_%s_kafka", job.ID, table.TableName))
}

package service

import (
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func mapSourceType(sourceType domain.SourceType, dataType string) string {
	normalized := strings.ToLower(strings.TrimSpace(dataType))
	if sourceType == domain.SourceTypePostgreSQL {
		return mapPostgreSQLSourceType(normalized)
	}
	if sourceType == domain.SourceTypeClickHouse {
		return mapClickHouseSourceType(normalized)
	}
	if sourceType == domain.SourceTypePaimon {
		return mapPaimonSourceType(normalized)
	}
	switch {
	case sourceType == domain.SourceTypeMySQL && strings.Contains(normalized, "tinyint(1)"):
		return "TINYINT"
	case sourceType == domain.SourceTypeMongoDB && strings.HasPrefix(normalized, "decimal("):
		return formatDeclaredDecimalType(normalized)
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
	case strings.HasPrefix(normalized, "interval"):
		return "STRING"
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
	case strings.HasPrefix(normalized, "numeric"):
		return postgreSQLDecimalType(normalized)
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

func mapPostgreSQLSourceType(normalized string) string {
	return mapPostgreSQLType(normalized)
}

func mapPostgreSQLSinkType(normalized string) string {
	return mapPostgreSQLType(strings.ToLower(strings.TrimSpace(normalized)))
}

func mapPostgreSQLType(normalized string) string {
	normalized = strings.Join(strings.Fields(normalized), " ")
	if strings.HasSuffix(normalized, "[]") || strings.HasPrefix(normalized, "array") {
		return "STRING"
	}
	switch {
	case strings.HasPrefix(normalized, "interval"):
		return "STRING"
	case strings.HasPrefix(normalized, "smallint"), strings.HasPrefix(normalized, "int2"),
		strings.HasPrefix(normalized, "smallserial"), strings.HasPrefix(normalized, "serial2"):
		return "SMALLINT"
	case strings.HasPrefix(normalized, "bigint"), strings.HasPrefix(normalized, "int8"),
		strings.HasPrefix(normalized, "bigserial"), strings.HasPrefix(normalized, "serial8"):
		return "BIGINT"
	case strings.HasPrefix(normalized, "integer"), strings.HasPrefix(normalized, "int4"),
		strings.HasPrefix(normalized, "serial"), strings.HasPrefix(normalized, "int"):
		return "INT"
	case normalized == "real", strings.HasPrefix(normalized, "real("), strings.HasPrefix(normalized, "float4"):
		return "FLOAT"
	case strings.HasPrefix(normalized, "double precision"), strings.HasPrefix(normalized, "float8"):
		return "DOUBLE"
	case strings.HasPrefix(normalized, "numeric"), strings.HasPrefix(normalized, "decimal"):
		return postgreSQLDecimalType(normalized)
	case normalized == "boolean", normalized == "bool":
		return "BOOLEAN"
	case strings.Contains(normalized, "with time zone"):
		return "TIMESTAMP_LTZ(3)"
	case strings.HasPrefix(normalized, "timestamp"), strings.HasPrefix(normalized, "datetime"):
		return "TIMESTAMP(3)"
	case strings.HasPrefix(normalized, "time"), strings.HasPrefix(normalized, "timetz"):
		return "TIME(3)"
	case strings.HasPrefix(normalized, "date"):
		return "DATE"
	case strings.HasPrefix(normalized, "bytea"):
		return "BYTES"
	case strings.HasPrefix(normalized, "bool"):
		return "BOOLEAN"
	default:
		return "STRING"
	}
}

func postgreSQLDecimalType(normalized string) string {
	start := strings.Index(normalized, "(")
	end := strings.LastIndex(normalized, ")")
	if start < 0 || end <= start+1 {
		return "DECIMAL(38, 18)"
	}
	parts := strings.Split(normalized[start+1:end], ",")
	if len(parts) < 2 {
		return "DECIMAL(38, 18)"
	}
	precision := strings.TrimSpace(parts[0])
	scale := strings.TrimSpace(parts[1])
	if precision == "" || scale == "" {
		return "DECIMAL(38, 18)"
	}
	return fmt.Sprintf("DECIMAL(%s, %s)", precision, scale)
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
	case normalized == "decimal(38,18)" || normalized == "decimal(38, 18)":
		return formatDeclaredDecimalType(normalized)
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
	case strings.Contains(normalized, "with time zone"):
		return "TIMESTAMP_LTZ(3)"
	case strings.Contains(normalized, "timestamp"), strings.Contains(normalized, "datetime"):
		return "TIMESTAMP(3)"
	case strings.HasPrefix(normalized, "time"):
		return "TIME(3)"
	case strings.HasPrefix(normalized, "bytea"):
		return "BYTES"
	case normalized == "real" || strings.HasPrefix(normalized, "real(") || strings.HasPrefix(normalized, "float4"):
		return "FLOAT"
	case strings.Contains(normalized, "date"):
		return "DATE"
	default:
		return "STRING"
	}
}

func formatDeclaredDecimalType(normalized string) string {
	normalized = strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(normalized)), " ", "")
	return strings.ReplaceAll(normalized, ",", ", ")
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

func mapPaimonSourceType(dataType string) string {
	normalized := strings.ToLower(strings.TrimSpace(dataType))
	if strings.HasPrefix(normalized, "decimal") || strings.HasPrefix(normalized, "numeric") {
		start := strings.Index(normalized, "(")
		end := strings.LastIndex(normalized, ")")
		if start >= 0 && end > start {
			parts := strings.Split(normalized[start+1:end], ",")
			if len(parts) == 2 && strings.TrimSpace(parts[0]) != "" && strings.TrimSpace(parts[1]) != "" {
				return fmt.Sprintf("DECIMAL(%s, %s)", strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]))
			}
		}
		return "DECIMAL(38, 18)"
	}
	switch {
	case strings.Contains(normalized, "timestamp_ltz"), strings.Contains(normalized, "timestamp"):
		return "TIMESTAMP(3)"
	case strings.Contains(normalized, "date"):
		return "DATE"
	case strings.Contains(normalized, "boolean"), normalized == "bool":
		return "BOOLEAN"
	case strings.Contains(normalized, "tinyint"), strings.Contains(normalized, "byte"):
		return "TINYINT"
	case strings.Contains(normalized, "smallint"), strings.Contains(normalized, "short"):
		return "SMALLINT"
	case strings.Contains(normalized, "bigint"):
		return "BIGINT"
	case strings.Contains(normalized, "int"):
		return "INT"
	case strings.Contains(normalized, "float"), strings.Contains(normalized, "double"):
		return "DOUBLE"
	case strings.Contains(normalized, "binary"), strings.Contains(normalized, "bytes"), strings.Contains(normalized, "blob"):
		return "BYTES"
	case strings.Contains(normalized, "char"), strings.Contains(normalized, "string"), strings.Contains(normalized, "varchar"), strings.Contains(normalized, "text"):
		return "STRING"
	default:
		return "STRING"
	}
}

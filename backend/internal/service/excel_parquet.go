package service

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/parquet-go/parquet-go"

	"lakehouse-platform/backend/internal/domain"
)

func buildExcelParquet(columns []domain.SourceColumn, rows [][]string) ([]byte, error) {
	schema := parquet.NewSchema("excel_sheet", excelParquetSchema(columns))
	var buffer bytes.Buffer
	writer := parquet.NewGenericWriter[map[string]any](&buffer, schema)

	batch := make([]map[string]any, 0, 256)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if _, err := writer.Write(batch); err != nil {
			return err
		}
		batch = batch[:0]
		return nil
	}

	for _, row := range rows {
		batch = append(batch, excelParquetRow(columns, row))
		if len(batch) >= cap(batch) {
			if err := flush(); err != nil {
				_ = writer.Close()
				return nil, fmt.Errorf("写入 Excel Parquet 失败: %w", err)
			}
		}
	}
	if err := flush(); err != nil {
		_ = writer.Close()
		return nil, fmt.Errorf("写入 Excel Parquet 失败: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("关闭 Excel Parquet writer 失败: %w", err)
	}
	return buffer.Bytes(), nil
}

func excelParquetSchema(columns []domain.SourceColumn) parquet.Group {
	group := make(parquet.Group, len(columns))
	for _, column := range columns {
		group[column.Name] = parquet.Optional(parquet.Encoded(parquet.String(), &parquet.Plain))
	}
	return group
}

func excelParquetRow(columns []domain.SourceColumn, row []string) map[string]any {
	result := make(map[string]any, len(columns))
	for index, column := range columns {
		value := ""
		if index < len(row) {
			value = row[index]
		}
		result[column.Name] = normalizeExcelParquetValue(value, mapSinkType(column.DataType))
	}
	return result
}

func normalizeExcelParquetValue(value string, targetType string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}

	upperType := strings.ToUpper(targetType)
	switch {
	case strings.HasPrefix(upperType, "TIMESTAMP"):
		normalized, ok := normalizeExcelTimestampLiteral(value)
		if !ok {
			return nil
		}
		return normalized
	case upperType == "DATE":
		normalized, ok := normalizeExcelDateLiteral(value)
		if !ok {
			return nil
		}
		return normalized
	case upperType == "BOOLEAN":
		normalized, ok := normalizeExcelBoolLiteral(value)
		if !ok {
			return nil
		}
		return normalized
	case upperType == "BIGINT" || upperType == "INT" || upperType == "SMALLINT" || upperType == "TINYINT":
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return nil
		}
		return value
	case upperType == "DOUBLE" || upperType == "FLOAT" || strings.HasPrefix(upperType, "DECIMAL"):
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return nil
		}
		return value
	default:
		return value
	}
}

func normalizeExcelDateLiteral(value string) (string, bool) {
	normalized, ok := normalizeExcelTimestampLiteral(value)
	if !ok || len(normalized) < len("2006-01-02") {
		return "", false
	}
	return normalized[:len("2006-01-02")], true
}

package service

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func decodeExcelCellValue(raw string, cellType string, style int, sharedStrings []string, dateStyles map[int]bool) string {
	raw = strings.TrimSpace(raw)
	switch cellType {
	case "s":
		index, err := strconv.Atoi(raw)
		if err == nil && index >= 0 && index < len(sharedStrings) {
			return strings.TrimSpace(sharedStrings[index])
		}
		return ""
	case "inlineStr", "str":
		return strings.TrimSpace(raw)
	case "b":
		if raw == "1" {
			return "true"
		}
		if raw == "0" {
			return "false"
		}
		return raw
	default:
		if dateStyles[style] {
			if serial, err := strconv.ParseFloat(raw, 64); err == nil {
				return excelSerialDateTime(serial)
			}
		}
		return raw
	}
}

func inferExcelColumnType(values []string) string {
	var nonEmpty []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			nonEmpty = append(nonEmpty, value)
		}
	}
	if len(nonEmpty) == 0 {
		return "STRING"
	}

	allBool, allInteger, allNumber, allTimestamp := true, true, true, true
	for _, value := range nonEmpty {
		if !isExcelBool(value) {
			allBool = false
		}
		if !isExcelInteger(value) {
			allInteger = false
		}
		if !isExcelNumber(value) {
			allNumber = false
		}
		if !isExcelTimestamp(value) {
			allTimestamp = false
		}
	}
	switch {
	case allBool:
		return "BOOLEAN"
	case allInteger:
		return "BIGINT"
	case allNumber:
		return "DOUBLE"
	case allTimestamp:
		return "TIMESTAMP(3)"
	default:
		return "STRING"
	}
}

func normalizeExcelHeaders(row []string) []string {
	headers := make([]string, 0, len(row))
	seen := make(map[string]int)
	for index, value := range row {
		header := strings.TrimSpace(value)
		if header == "" {
			header = fmt.Sprintf("column_%d", index+1)
		}
		header = regexp.MustCompile(`\s+`).ReplaceAllString(header, "_")
		count := seen[strings.ToLower(header)]
		seen[strings.ToLower(header)] = count + 1
		if count > 0 {
			header = fmt.Sprintf("%s_%d", header, count+1)
		}
		headers = append(headers, header)
	}
	return headers
}

func normalizeExcelDataRows(rows [][]string, width int) [][]string {
	normalized := make([][]string, 0, len(rows))
	for _, row := range rows {
		if isEmptyExcelRow(row) {
			continue
		}
		next := make([]string, width)
		for index := 0; index < width && index < len(row); index++ {
			next[index] = strings.TrimSpace(row[index])
		}
		normalized = append(normalized, next)
	}
	return normalized
}

func excelColumnNullable(values []string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return true
		}
	}
	return false
}

func excelSerialDateTime(serial float64) string {
	if serial <= 0 || math.IsNaN(serial) || math.IsInf(serial, 0) {
		return ""
	}
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	seconds := int64(math.Round(serial * 86400))
	return base.Add(time.Duration(seconds) * time.Second).Format("2006-01-02 15:04:05")
}

func isExcelBool(value string) bool {
	normalized := strings.ToLower(strings.TrimSpace(value))
	return normalized == "true" || normalized == "false" || normalized == "是" || normalized == "否"
}

func isExcelInteger(value string) bool {
	if strings.ContainsAny(value, ".eE") {
		return false
	}
	_, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return err == nil
}

func isExcelNumber(value string) bool {
	_, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return err == nil
}

func isExcelTimestamp(value string) bool {
	value = strings.TrimSpace(value)
	layouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"2006/01/02 15:04:05",
		"2006/01/02 15:04",
		"2006/01/02",
	}
	for _, layout := range layouts {
		if _, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return true
		}
	}
	return false
}

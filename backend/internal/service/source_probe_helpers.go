package service

import (
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func configureProbePool(db *sql.DB) {
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(time.Minute)
}

func finalizeDiscoveredTables(order []string, tableMap map[string]*domain.SourceTable, pkMap map[string][]string) []domain.SourceTable {
	tables := make([]domain.SourceTable, 0, len(order))
	for _, tableName := range order {
		table := tableMap[tableName]
		if table == nil {
			continue
		}
		if table.Columns == nil {
			table.Columns = []domain.SourceColumn{}
		}
		if table.Indexes == nil {
			table.Indexes = []domain.SourceIndex{}
		}
		table.PrimaryKey = strings.Join(pkMap[tableName], ",")
		table.UpdateColumn = detectUpdateColumn(table.Columns)
		tables = append(tables, *table)
	}
	return tables
}

func detectUpdateColumn(columns []domain.SourceColumn) string {
	preferredNames := []string{
		"updated_at",
		"update_time",
		"updated_time",
		"modify_time",
		"modified_at",
		"modified_time",
		"gmt_modified",
		"last_modified",
		"event_time",
		"ts",
	}

	for _, preferred := range preferredNames {
		for _, column := range columns {
			if strings.EqualFold(column.Name, preferred) {
				return column.Name
			}
		}
	}

	for _, column := range columns {
		name := strings.ToLower(column.Name)
		dataType := strings.ToLower(column.DataType)
		if (strings.Contains(name, "time") || strings.Contains(name, "date")) &&
			(strings.Contains(dataType, "time") || strings.Contains(dataType, "date")) {
			return column.Name
		}
	}

	return ""
}

func sameStringSlice(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if strings.TrimSpace(left[i]) != strings.TrimSpace(right[i]) {
			return false
		}
	}
	return true
}

func parseExpressionList(expr string) []string {
	expr = strings.TrimSpace(expr)
	if expr == "" || expr == "tuple()" {
		return nil
	}

	parts := make([]string, 0)
	var builder strings.Builder
	depth := 0
	var quote rune

	for _, char := range expr {
		switch char {
		case '\'', '"', '`':
			if quote == 0 {
				quote = char
			} else if quote == char {
				quote = 0
			}
			builder.WriteRune(char)
		case '(':
			if quote == 0 {
				depth++
			}
			builder.WriteRune(char)
		case ')':
			if quote == 0 && depth > 0 {
				depth--
			}
			builder.WriteRune(char)
		case ',':
			if quote == 0 && depth == 0 {
				part := strings.TrimSpace(builder.String())
				if part != "" {
					parts = append(parts, cleanExpressionToken(part))
				}
				builder.Reset()
				continue
			}
			builder.WriteRune(char)
		default:
			builder.WriteRune(char)
		}
	}

	last := strings.TrimSpace(builder.String())
	if last != "" {
		parts = append(parts, cleanExpressionToken(last))
	}
	if len(parts) == 0 {
		return []string{cleanExpressionToken(expr)}
	}
	return parts
}

func cleanExpressionToken(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "`")
	value = strings.Trim(value, "\"")
	return value
}

func scanSQLRow(columns []string, rows *sql.Rows) (map[string]string, error) {
	rawValues := make([]sql.NullString, len(columns))
	dest := make([]any, len(columns))
	for i := range rawValues {
		dest[i] = &rawValues[i]
	}

	if err := rows.Scan(dest...); err != nil {
		return nil, err
	}

	values := make(map[string]string, len(columns))
	for i, columnName := range columns {
		if rawValues[i].Valid {
			values[columnName] = rawValues[i].String
			continue
		}
		values[columnName] = ""
	}
	return values, nil
}

func firstNonEmptyLookup(values map[string]string, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key]; ok && strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func stableTableID(sourceID, tableName string) string {
	replacer := strings.NewReplacer(".", "-", "`", "", "\"", "", " ", "-")
	id := fmt.Sprintf("%s-%s", sourceID, replacer.Replace(tableName))
	if len(id) <= 64 {
		return id
	}

	sum := sha1.Sum([]byte(sourceID + ":" + tableName))
	hash := hex.EncodeToString(sum[:])[:16]
	prefix := sourceID
	if len(prefix) > 40 {
		prefix = prefix[:40]
	}
	return fmt.Sprintf("%s-%s", strings.Trim(prefix, "-"), hash)
}

func stableTableIDForDatabase(sourceID, defaultDatabaseName, databaseName, tableName string) string {
	normalizedDatabase := strings.TrimSpace(databaseName)
	if normalizedDatabase == "" || normalizedDatabase == strings.TrimSpace(defaultDatabaseName) {
		return stableTableID(sourceID, tableName)
	}
	sum := sha1.Sum([]byte(sourceID + ":" + normalizedDatabase + "." + tableName))
	hash := hex.EncodeToString(sum[:])[:16]
	id := fmt.Sprintf("%s-%s-%s-%s", sourceID, tableIDFragment(normalizedDatabase), tableIDFragment(tableName), hash)
	if len(id) <= 64 {
		return id
	}
	prefix := sourceID
	if len(prefix) > 40 {
		prefix = prefix[:40]
	}
	return fmt.Sprintf("%s-%s", strings.Trim(prefix, "-"), hash)
}

func tableIDFragment(value string) string {
	replacer := strings.NewReplacer(".", "-", "`", "", "\"", "", " ", "-", "/", "-", "\\", "-")
	return strings.Trim(replacer.Replace(value), "-")
}

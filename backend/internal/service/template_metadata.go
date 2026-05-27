package service

import (
	"fmt"
	"regexp"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) injectManagedMetadataSQL(job domain.SyncJob, table domain.SourceTable, sql string) string {
	sql = stripManagedMetadataSQL(sql)
	if !shouldInjectManagedMetadata(job, table) {
		return sql
	}

	targetDDL, ok := extractTargetCreateTableDefinition(sql, job)
	if !ok {
		return sql
	}
	metadataSQL := buildManagedColumnCommentMetadataSQL(targetDDL.TableRef, targetDDL.Columns, table.Columns)
	if metadataSQL == "" {
		return sql
	}

	before := strings.TrimRight(sql[:targetDDL.StatementEnd], " \t\r\n")
	after := strings.TrimSpace(sql[targetDDL.StatementEnd:])
	if after == "" {
		return before + "\n\n" + metadataSQL
	}
	return before + "\n\n" + metadataSQL + "\n\n" + after
}

func shouldInjectManagedMetadata(job domain.SyncJob, table domain.SourceTable) bool {
	if !isLakehouseEndpoint(job.TargetSourceID) || isLakehouseEndpoint(job.SourceID) {
		return false
	}
	for _, column := range table.Columns {
		if strings.TrimSpace(column.Comment) != "" {
			return true
		}
	}
	return false
}

func stripManagedMetadataSQL(sql string) string {
	cleaned := regexp.MustCompile(`(?is)-- lakehouse-platform metadata:start[\s\S]*?-- lakehouse-platform metadata:end\s*`).ReplaceAllString(sql, "")
	cleaned = regexp.MustCompile(`(?im)^\s*-- lakehouse-platform metadata:(?:start|end)\s*$`).ReplaceAllString(cleaned, "")
	return strings.TrimSpace(cleaned)
}

type targetCreateTableDefinition struct {
	TableRef     string
	Columns      []targetColumnDefinition
	StatementEnd int
}

type targetColumnDefinition struct {
	Name string
	Body string
}

func extractTargetCreateTableDefinition(sql string, job domain.SyncJob) (targetCreateTableDefinition, bool) {
	re := regexp.MustCompile(`(?is)\bcreate\s+table\s+(?:if\s+not\s+exists\s+)?((?:` + "`" + `[^` + "`" + `]+` + "`" + `|[a-zA-Z_][\w-]*)(?:\s*\.\s*(?:` + "`" + `[^` + "`" + `]+` + "`" + `|[a-zA-Z_][\w-]*)){0,2})\s*\(`)
	matches := re.FindAllStringSubmatchIndex(sql, -1)
	for _, match := range matches {
		tableRef := strings.TrimSpace(sql[match[2]:match[3]])
		if !isTargetTableRef(tableRef, job) {
			continue
		}
		openParen := match[1] - 1
		closeParen := findMatchingParen(sql, openParen)
		if closeParen < 0 {
			continue
		}
		columns := parseTargetColumnDefinitions(sql[openParen+1 : closeParen])
		if len(columns) == 0 {
			continue
		}
		return targetCreateTableDefinition{
			TableRef:     tableRef,
			Columns:      columns,
			StatementEnd: findSQLStatementEnd(sql, closeParen+1),
		}, true
	}
	return targetCreateTableDefinition{}, false
}

func isTargetTableRef(ref string, job domain.SyncJob) bool {
	parts := splitSQLIdentifierPath(ref)
	if len(parts) == 0 || len(parts) > 3 {
		return false
	}
	if !strings.EqualFold(parts[len(parts)-1], job.TargetTable) {
		return false
	}
	if len(parts) >= 2 && job.TargetDatabase != "" && !strings.EqualFold(parts[len(parts)-2], job.TargetDatabase) {
		return false
	}
	if len(parts) == 3 && job.TargetCatalog != "" && !strings.EqualFold(parts[0], job.TargetCatalog) {
		return false
	}
	return true
}

func parseTargetColumnDefinitions(columnsSQL string) []targetColumnDefinition {
	parts := splitTopLevelSQLList(stripSQLComments(columnsSQL))
	columns := make([]targetColumnDefinition, 0, len(parts))
	for _, part := range parts {
		name, body, ok := parseTargetColumnDefinition(part)
		if ok {
			columns = append(columns, targetColumnDefinition{Name: name, Body: body})
		}
	}
	return columns
}

func stripSQLComments(value string) string {
	var builder strings.Builder
	inSingleQuote := false
	inBacktick := false
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if inSingleQuote {
			builder.WriteByte(ch)
			if ch == '\'' {
				if i+1 < len(value) && value[i+1] == '\'' {
					i++
					builder.WriteByte(value[i])
					continue
				}
				inSingleQuote = false
			}
			continue
		}
		if inBacktick {
			builder.WriteByte(ch)
			if ch == '`' {
				if i+1 < len(value) && value[i+1] == '`' {
					i++
					builder.WriteByte(value[i])
					continue
				}
				inBacktick = false
			}
			continue
		}
		if ch == '-' && i+1 < len(value) && value[i+1] == '-' {
			for i < len(value) && value[i] != '\n' {
				i++
			}
			if i < len(value) {
				builder.WriteByte(value[i])
			}
			continue
		}
		if ch == '/' && i+1 < len(value) && value[i+1] == '*' {
			i += 2
			for i+1 < len(value) && !(value[i] == '*' && value[i+1] == '/') {
				i++
			}
			i++
			continue
		}
		switch ch {
		case '\'':
			inSingleQuote = true
		case '`':
			inBacktick = true
		}
		builder.WriteByte(ch)
	}
	return builder.String()
}

func parseTargetColumnDefinition(part string) (string, string, bool) {
	part = strings.TrimSpace(part)
	if part == "" {
		return "", "", false
	}
	lower := strings.ToLower(part)
	for _, keyword := range []string{"primary ", "constraint ", "watermark ", "unique ", "foreign "} {
		if strings.HasPrefix(lower, keyword) {
			return "", "", false
		}
	}

	name, rest, ok := readColumnNameAndRest(part)
	if !ok {
		return "", "", false
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(rest)), "as ") {
		return "", "", false
	}
	rest = stripColumnCommentClause(rest)
	if rest == "" {
		return "", "", false
	}
	return name, rest, true
}

func readColumnNameAndRest(part string) (string, string, bool) {
	part = strings.TrimSpace(part)
	if part == "" {
		return "", "", false
	}
	if part[0] == '`' {
		var builder strings.Builder
		for i := 1; i < len(part); i++ {
			if part[i] == '`' {
				if i+1 < len(part) && part[i+1] == '`' {
					builder.WriteByte('`')
					i++
					continue
				}
				return builder.String(), strings.TrimSpace(part[i+1:]), true
			}
			builder.WriteByte(part[i])
		}
		return "", "", false
	}

	match := regexp.MustCompile(`^([a-zA-Z_][\w$-]*)\s+([\s\S]+)$`).FindStringSubmatch(part)
	if len(match) != 3 {
		return "", "", false
	}
	return match[1], strings.TrimSpace(match[2]), true
}

func splitTopLevelSQLList(value string) []string {
	parts := make([]string, 0)
	var builder strings.Builder
	depth := 0
	inSingleQuote := false
	inBacktick := false
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if inSingleQuote {
			builder.WriteByte(ch)
			if ch == '\'' {
				if i+1 < len(value) && value[i+1] == '\'' {
					i++
					builder.WriteByte(value[i])
					continue
				}
				inSingleQuote = false
			}
			continue
		}
		if inBacktick {
			builder.WriteByte(ch)
			if ch == '`' {
				if i+1 < len(value) && value[i+1] == '`' {
					i++
					builder.WriteByte(value[i])
					continue
				}
				inBacktick = false
			}
			continue
		}
		switch ch {
		case '\'':
			inSingleQuote = true
			builder.WriteByte(ch)
		case '`':
			inBacktick = true
			builder.WriteByte(ch)
		case '(':
			depth++
			builder.WriteByte(ch)
		case ')':
			if depth > 0 {
				depth--
			}
			builder.WriteByte(ch)
		case ',':
			if depth == 0 {
				if part := strings.TrimSpace(builder.String()); part != "" {
					parts = append(parts, part)
				}
				builder.Reset()
				continue
			}
			builder.WriteByte(ch)
		default:
			builder.WriteByte(ch)
		}
	}
	if part := strings.TrimSpace(builder.String()); part != "" {
		parts = append(parts, part)
	}
	return parts
}

func stripColumnCommentClause(value string) string {
	if index := findTopLevelKeyword(value, "comment"); index >= 0 {
		return strings.TrimSpace(value[:index])
	}
	return strings.TrimSpace(value)
}

func findTopLevelKeyword(value string, keyword string) int {
	depth := 0
	inSingleQuote := false
	inBacktick := false
	lower := strings.ToLower(value)
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if inSingleQuote {
			if ch == '\'' {
				if i+1 < len(value) && value[i+1] == '\'' {
					i++
					continue
				}
				inSingleQuote = false
			}
			continue
		}
		if inBacktick {
			if ch == '`' {
				if i+1 < len(value) && value[i+1] == '`' {
					i++
					continue
				}
				inBacktick = false
			}
			continue
		}
		switch ch {
		case '\'':
			inSingleQuote = true
		case '`':
			inBacktick = true
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && strings.HasPrefix(lower[i:], keyword) && isKeywordBoundary(lower, i, len(keyword)) {
				return i
			}
		}
	}
	return -1
}

func isKeywordBoundary(value string, start int, length int) bool {
	beforeOK := start == 0 || !isIdentifierChar(value[start-1])
	after := start + length
	afterOK := after >= len(value) || !isIdentifierChar(value[after])
	return beforeOK && afterOK
}

func isIdentifierChar(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_'
}

func buildManagedColumnCommentMetadataSQL(tableRef string, targetColumns []targetColumnDefinition, sourceColumns []domain.SourceColumn) string {
	comments := make(map[string]string, len(sourceColumns))
	for _, column := range sourceColumns {
		comment := normalizeColumnComment(column.Comment)
		if comment != "" {
			comments[normalizedColumnKey(column.Name)] = comment
		}
	}

	defs := make([]string, 0, len(targetColumns))
	for _, column := range targetColumns {
		comment := comments[normalizedColumnKey(column.Name)]
		if comment == "" {
			continue
		}
		defs = append(defs, fmt.Sprintf("  %s %s COMMENT '%s'", quoteColumn(column.Name), column.Body, escapeSQLString(comment)))
	}
	if len(defs) == 0 {
		return ""
	}
	return "-- lakehouse-platform metadata:start\n" +
		"ALTER TABLE " + tableRef + " MODIFY (\n" +
		strings.Join(defs, ",\n") +
		"\n);\n-- lakehouse-platform metadata:end"
}

func normalizedColumnKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func normalizeColumnComment(comment string) string {
	comment = strings.TrimSpace(comment)
	if comment == "" {
		return ""
	}
	return strings.Join(strings.Fields(comment), " ")
}

package service

import "strings"

// projectManagedDorisInsert fixes the source projection to the Doris column
// order without replacing WHERE, ORDER BY, comments, or other query clauses.
// The managed statement must project columns explicitly because Stream Load's
// column list is positional for its JSON batches.
func projectManagedDorisInsert(sql, sourcePath, projection string) string {
	insertAt := findDorisKeyword(sql, "INSERT INTO", 0)
	if insertAt < 0 {
		return sql
	}
	selectAt := findDorisKeyword(sql, "SELECT", insertAt)
	if selectAt < 0 {
		return sql
	}
	fromAt := findDorisKeyword(sql, "FROM", selectAt+len("SELECT"))
	if fromAt < 0 {
		return sql
	}
	sourceStart := fromAt + len("FROM")
	for sourceStart < len(sql) && isDorisSQLSpace(sql[sourceStart]) {
		sourceStart++
	}
	if !strings.HasPrefix(sql[sourceStart:], sourcePath) {
		return sql
	}
	sourceEnd := sourceStart + len(sourcePath)
	if sourceEnd < len(sql) && (isDorisSQLIdentifierByte(sql[sourceEnd]) || sql[sourceEnd] == '_') {
		return sql
	}
	if strings.TrimSpace(sql[selectAt+len("SELECT"):fromAt]) == projection {
		return sql
	}
	return sql[:selectAt] + "SELECT " + projection + "\n" + sql[fromAt:]
}

func findDorisKeyword(sql, keyword string, start int) int {
	upper := strings.ToUpper(sql)
	keyword = strings.ToUpper(keyword)
	for start < len(upper) {
		offset := strings.Index(upper[start:], keyword)
		if offset < 0 {
			return -1
		}
		at := start + offset
		if at > 0 && isDorisSQLIdentifierByte(upper[at-1]) {
			start = at + len(keyword)
			continue
		}
		end := at + len(keyword)
		// SELECT is a prefix of SELECTED, but that is not a query keyword.
		if end == len(upper) || !isDorisSQLIdentifierByte(upper[end]) {
			return at
		}
		start = end
	}
	return -1
}

func isDorisSQLIdentifierByte(value byte) bool {
	return value == '_' || value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z' || value >= '0' && value <= '9'
}

func isDorisSQLSpace(value byte) bool {
	return value == ' ' || value == '\t' || value == '\r' || value == '\n'
}

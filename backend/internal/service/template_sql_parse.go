package service

import "strings"

func splitSQLIdentifierPath(ref string) []string {
	rawParts := strings.Split(ref, ".")
	parts := make([]string, 0, len(rawParts))
	for _, raw := range rawParts {
		part := strings.TrimSpace(raw)
		part = strings.Trim(part, "`")
		if part == "" {
			return nil
		}
		parts = append(parts, part)
	}
	return parts
}

func findMatchingParen(sql string, openParen int) int {
	if openParen < 0 || openParen >= len(sql) || sql[openParen] != '(' {
		return -1
	}
	depth := 0
	inSingleQuote := false
	inBacktick := false
	for i := openParen; i < len(sql); i++ {
		ch := sql[i]
		if inSingleQuote {
			if ch == '\'' {
				if i+1 < len(sql) && sql[i+1] == '\'' {
					i++
					continue
				}
				inSingleQuote = false
			}
			continue
		}
		if inBacktick {
			if ch == '`' {
				inBacktick = false
			}
			continue
		}
		if ch == '-' && i+1 < len(sql) && sql[i+1] == '-' {
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
			continue
		}
		if ch == '/' && i+1 < len(sql) && sql[i+1] == '*' {
			i += 2
			for i+1 < len(sql) && !(sql[i] == '*' && sql[i+1] == '/') {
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
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func findSQLStatementEnd(sql string, start int) int {
	inSingleQuote := false
	inBacktick := false
	for i := start; i < len(sql); i++ {
		ch := sql[i]
		if inSingleQuote {
			if ch == '\'' {
				if i+1 < len(sql) && sql[i+1] == '\'' {
					i++
					continue
				}
				inSingleQuote = false
			}
			continue
		}
		if inBacktick {
			if ch == '`' {
				inBacktick = false
			}
			continue
		}
		if ch == '-' && i+1 < len(sql) && sql[i+1] == '-' {
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
			continue
		}
		if ch == '/' && i+1 < len(sql) && sql[i+1] == '*' {
			i += 2
			for i+1 < len(sql) && !(sql[i] == '*' && sql[i+1] == '/') {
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
		case ';':
			return i + 1
		}
	}
	return len(sql)
}

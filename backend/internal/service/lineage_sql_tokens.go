package service

import "strings"

func tokenizeLineageSQL(sql string) []lineageSQLToken {
	tokens := make([]lineageSQLToken, 0)
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		switch {
		case isLineageSQLSpace(ch):
			continue
		case ch == '-' && i+1 < len(sql) && sql[i+1] == '-':
			i += 2
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
			i--
		case ch == '/' && i+1 < len(sql) && sql[i+1] == '*':
			i += 2
			for i+1 < len(sql) && !(sql[i] == '*' && sql[i+1] == '/') {
				i++
			}
			i++
		case ch == '\'':
			i = skipLineageSQLQuoted(sql, i, '\'')
		case ch == '`' || ch == '"':
			end := skipLineageSQLQuoted(sql, i, ch)
			text := sql[i+1 : end]
			tokens = append(tokens, lineageSQLToken{
				Text:       text,
				Lower:      strings.ToLower(text),
				Identifier: true,
				Quoted:     true,
			})
			i = end
		case isLineageSQLIdentifierStart(ch):
			start := i
			for i+1 < len(sql) && isLineageSQLIdentifierPart(sql[i+1]) {
				i++
			}
			text := sql[start : i+1]
			tokens = append(tokens, lineageSQLToken{
				Text:       text,
				Lower:      strings.ToLower(text),
				Identifier: true,
			})
		case isLineageSQLDigit(ch):
			start := i
			for i+1 < len(sql) && isLineageSQLDigit(sql[i+1]) {
				i++
			}
			text := sql[start : i+1]
			tokens = append(tokens, lineageSQLToken{
				Text:       text,
				Lower:      text,
				Identifier: true,
			})
		default:
			text := string(ch)
			tokens = append(tokens, lineageSQLToken{
				Text:  text,
				Lower: text,
			})
		}
	}
	return tokens
}

func splitLineageSQLStatements(tokens []lineageSQLToken) [][]lineageSQLToken {
	statements := make([][]lineageSQLToken, 0)
	start := 0
	depth := 0
	for index, token := range tokens {
		switch token.Text {
		case "(":
			depth++
		case ")":
			if depth > 0 {
				depth--
			}
		case ";":
			if depth == 0 {
				if start < index {
					statements = append(statements, tokens[start:index])
				}
				start = index + 1
			}
		}
	}
	if start < len(tokens) {
		statements = append(statements, tokens[start:])
	}
	return statements
}

func readLineageSQLTableName(tokens []lineageSQLToken, start int, end int) (lineageSQLTableName, int, bool) {
	parts := make([]string, 0, 3)
	cursor := start
	for cursor < end {
		token := tokens[cursor]
		if !token.Identifier || (len(parts) == 0 && isLineageSQLTableNameBoundaryToken(token)) {
			break
		}
		parts = append(parts, token.Text)
		cursor++
		if cursor+1 >= end || tokens[cursor].Text != "." {
			break
		}
		cursor++
	}
	if len(parts) == 0 {
		return lineageSQLTableName{}, start, false
	}
	return lineageSQLTableName{
		Parts: parts,
		Raw:   strings.Join(parts, "."),
	}, cursor, true
}

func readLineageSQLSingleIdentifier(tokens []lineageSQLToken, start int) (lineageSQLTableName, int, bool) {
	if start >= len(tokens) || !tokens[start].Identifier || isLineageSQLTableNameBoundaryToken(tokens[start]) {
		return lineageSQLTableName{}, start, false
	}
	return lineageSQLTableName{
		Parts: []string{tokens[start].Text},
		Raw:   tokens[start].Text,
	}, start + 1, true
}

func findLineageSQLQueryStart(tokens []lineageSQLToken, start int, end int) int {
	depth := 0
	for i := start; i < end; i++ {
		switch tokens[i].Text {
		case "(":
			depth++
		case ")":
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && (isLineageSQLKeywordToken(tokens[i], "select") || isLineageSQLKeywordToken(tokens[i], "with")) {
				return i
			}
		}
	}
	return -1
}

func findLineageSQLKeyword(tokens []lineageSQLToken, start int, end int, keyword string) int {
	depth := 0
	for i := start; i < end; i++ {
		switch tokens[i].Text {
		case "(":
			depth++
		case ")":
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && isLineageSQLKeywordToken(tokens[i], keyword) {
				return i
			}
		}
	}
	return -1
}

func findLineageSQLCloseParen(tokens []lineageSQLToken, openParen int, end int) int {
	depth := 0
	for i := openParen; i < end; i++ {
		switch tokens[i].Text {
		case "(":
			depth++
		case ")":
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func skipLineageSQLIfNotExists(tokens []lineageSQLToken, start int) int {
	if start+2 < len(tokens) &&
		isLineageSQLKeywordToken(tokens[start], "if") &&
		isLineageSQLKeywordToken(tokens[start+1], "not") &&
		isLineageSQLKeywordToken(tokens[start+2], "exists") {
		return start + 3
	}
	return start
}

func skipLineageSQLJoinModifiers(tokens []lineageSQLToken, start int, end int) int {
	cursor := start
	for cursor < end {
		if isLineageSQLKeywordToken(tokens[cursor], "lateral") {
			cursor++
			continue
		}
		if !isLineageSQLKeywordToken(tokens[cursor], "table") {
			return cursor
		}
		if cursor+1 < end && tokens[cursor+1].Text == "(" {
			closeParen := findLineageSQLCloseParen(tokens, cursor+1, end)
			if closeParen < 0 {
				return cursor
			}
			cursor = closeParen + 1
		} else {
			return cursor
		}
	}
	return cursor
}

func skipLineageSQLAlias(tokens []lineageSQLToken, start int, end int) int {
	cursor := start
	if cursor < end && isLineageSQLKeywordToken(tokens[cursor], "as") {
		cursor++
	}
	if cursor < end && tokens[cursor].Identifier && !isLineageSQLClauseBoundaryToken(tokens[cursor]) && tokens[cursor].Text != "," {
		cursor++
	}
	return cursor
}

func lineageSQLTableKeys(table lineageSQLTableName) []string {
	key := lineageSQLTableKey(table)
	if len(table.Parts) <= 1 {
		return []string{key}
	}
	last := strings.ToLower(strings.TrimSpace(table.Parts[len(table.Parts)-1]))
	return []string{key, last}
}

func lineageSQLTableKey(table lineageSQLTableName) string {
	parts := make([]string, 0, len(table.Parts))
	for _, part := range table.Parts {
		part = strings.ToLower(strings.TrimSpace(part))
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, ".")
}

func isLineageSQLClauseBoundary(value string) bool {
	switch value {
	case "where", "on", "join", "left", "right", "full", "inner", "outer", "cross", "group", "order", "having", "limit", "union", "except", "intersect", "qualify", "window", "partition":
		return true
	default:
		return false
	}
}

func isLineageSQLKeywordToken(token lineageSQLToken, keyword string) bool {
	return !token.Quoted && token.Lower == keyword
}

func isLineageSQLClauseBoundaryToken(token lineageSQLToken) bool {
	return !token.Quoted && isLineageSQLClauseBoundary(token.Lower)
}

func isLineageSQLTableNameBoundaryToken(token lineageSQLToken) bool {
	return !token.Quoted && isLineageSQLTableNameBoundary(token.Lower)
}

func isLineageSQLTableNameBoundary(value string) bool {
	if isLineageSQLClauseBoundary(value) {
		return true
	}
	switch value {
	case "select", "from", "with", "as", "insert", "into", "overwrite", "create", "table", "view", "values", "unnest":
		return true
	default:
		return false
	}
}

func skipLineageSQLQuoted(sql string, start int, quote byte) int {
	for i := start + 1; i < len(sql); i++ {
		if sql[i] != quote {
			continue
		}
		if quote == '\'' && i+1 < len(sql) && sql[i+1] == quote {
			i++
			continue
		}
		return i
	}
	return len(sql) - 1
}

func isLineageSQLSpace(ch byte) bool {
	return ch == ' ' || ch == '\n' || ch == '\r' || ch == '\t' || ch == '\f'
}

func isLineageSQLIdentifierStart(ch byte) bool {
	return ch == '_' || ch >= 0x80 || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

func isLineageSQLIdentifierPart(ch byte) bool {
	return isLineageSQLIdentifierStart(ch) || isLineageSQLDigit(ch) || ch == '$'
}

func isLineageSQLDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

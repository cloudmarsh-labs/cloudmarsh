package service

import "strings"

type lineageSQLRelation struct {
	Target  lineageSQLTableName
	Sources []lineageSQLTableName
}

type lineageSQLTableName struct {
	Parts []string
	Raw   string
}

type lineageSQLToken struct {
	Text       string
	Lower      string
	Identifier bool
	Quoted     bool
}

type lineageSQLPhysicalTablePredicate func(lineageSQLTableName) bool

func parseLineageSQL(sql string) []lineageSQLRelation {
	return parseLineageSQLWithPhysicalTables(sql, nil)
}

func parseLineageSQLWithPhysicalTables(sql string, isPhysical lineageSQLPhysicalTablePredicate) []lineageSQLRelation {
	tokens := tokenizeLineageSQL(sql)
	if len(tokens) == 0 {
		return nil
	}

	statements := splitLineageSQLStatements(tokens)
	views := make(map[string][]lineageSQLTableName)
	for _, statement := range statements {
		collectLineageSQLViews(statement, views, isPhysical)
	}

	relations := make([]lineageSQLRelation, 0)
	for _, statement := range statements {
		relations = append(relations, collectLineageSQLInserts(statement, views, isPhysical)...)
	}
	return dedupeLineageSQLRelations(relations)
}

func collectLineageSQLViews(
	tokens []lineageSQLToken,
	views map[string][]lineageSQLTableName,
	isPhysical lineageSQLPhysicalTablePredicate,
) {
	for i := 0; i < len(tokens); i++ {
		if !isLineageSQLKeywordToken(tokens[i], "create") {
			continue
		}

		cursor := i + 1
		for cursor < len(tokens) && (isLineageSQLKeywordToken(tokens[cursor], "temporary") || isLineageSQLKeywordToken(tokens[cursor], "temp")) {
			cursor++
		}
		if cursor >= len(tokens) || !isLineageSQLKeywordToken(tokens[cursor], "view") {
			continue
		}
		cursor++
		cursor = skipLineageSQLIfNotExists(tokens, cursor)

		view, next, ok := readLineageSQLTableName(tokens, cursor, len(tokens))
		if !ok {
			continue
		}
		asIndex := findLineageSQLKeyword(tokens, next, len(tokens), "as")
		if asIndex < 0 {
			continue
		}

		scopedViews := copyLineageSQLViews(views)
		sources := collectLineageSQLSelectSources(tokens, asIndex+1, len(tokens), scopedViews, isPhysical)
		if len(sources) == 0 {
			continue
		}
		for _, key := range lineageSQLTemporaryObjectKeys(view) {
			views[key] = sources
		}
	}
}

func collectLineageSQLInserts(
	tokens []lineageSQLToken,
	views map[string][]lineageSQLTableName,
	isPhysical lineageSQLPhysicalTablePredicate,
) []lineageSQLRelation {
	relations := make([]lineageSQLRelation, 0)
	for i := 0; i < len(tokens); i++ {
		if !isLineageSQLKeywordToken(tokens[i], "insert") {
			continue
		}

		cursor := i + 1
		if cursor >= len(tokens) || (!isLineageSQLKeywordToken(tokens[cursor], "into") && !isLineageSQLKeywordToken(tokens[cursor], "overwrite")) {
			continue
		}
		cursor++
		if cursor < len(tokens) && isLineageSQLKeywordToken(tokens[cursor], "table") {
			cursor++
		}

		target, next, ok := readLineageSQLTableName(tokens, cursor, len(tokens))
		if !ok {
			continue
		}
		queryStart := findLineageSQLQueryStart(tokens, next, len(tokens))
		if queryStart < 0 {
			continue
		}

		scopedViews := copyLineageSQLViews(views)
		if len(tokens) > 0 && isLineageSQLKeywordToken(tokens[0], "with") && i > 0 {
			parseLineageSQLCTEs(tokens, 1, i, scopedViews, isPhysical)
		}
		sources := collectLineageSQLSelectSources(tokens, queryStart, len(tokens), scopedViews, isPhysical)
		sources = dedupeLineageSQLTables(sources)
		if len(sources) == 0 {
			continue
		}
		relations = append(relations, lineageSQLRelation{
			Target:  target,
			Sources: sources,
		})
	}
	return relations
}

func collectLineageSQLSelectSources(
	tokens []lineageSQLToken,
	start int,
	end int,
	views map[string][]lineageSQLTableName,
	isPhysical lineageSQLPhysicalTablePredicate,
) []lineageSQLTableName {
	sources := make([]lineageSQLTableName, 0)
	for i := start; i < end; i++ {
		if tokens[i].Text == "(" {
			closeParen := findLineageSQLCloseParen(tokens, i, end)
			if closeParen < 0 {
				continue
			}
			if isLineageSQLSubquery(tokens, i+1, closeParen) {
				sources = append(sources, collectLineageSQLSelectSources(tokens, i+1, closeParen, copyLineageSQLViews(views), isPhysical)...)
			}
			i = closeParen
			continue
		}
		if isLineageSQLKeywordToken(tokens[i], "with") {
			i = parseLineageSQLCTEs(tokens, i+1, end, views, isPhysical)
			continue
		}
		if !isLineageSQLKeywordToken(tokens[i], "from") && !isLineageSQLKeywordToken(tokens[i], "join") {
			continue
		}

		nextSources, next := collectLineageSQLTableFactors(tokens, i+1, end, views, isPhysical)
		sources = append(sources, nextSources...)
		if next > i {
			i = next - 1
		}
	}
	return dedupeLineageSQLTables(sources)
}

func parseLineageSQLCTEs(
	tokens []lineageSQLToken,
	start int,
	end int,
	views map[string][]lineageSQLTableName,
	isPhysical lineageSQLPhysicalTablePredicate,
) int {
	cursor := start
	for cursor < end {
		name, next, ok := readLineageSQLSingleIdentifier(tokens, cursor)
		if !ok {
			return cursor
		}
		cursor = next
		if cursor < end && tokens[cursor].Text == "(" {
			closeParen := findLineageSQLCloseParen(tokens, cursor, end)
			if closeParen < 0 {
				return cursor
			}
			cursor = closeParen + 1
		}
		if cursor >= end || !isLineageSQLKeywordToken(tokens[cursor], "as") {
			return cursor
		}
		cursor++
		if cursor >= end || tokens[cursor].Text != "(" {
			return cursor
		}
		closeParen := findLineageSQLCloseParen(tokens, cursor, end)
		if closeParen < 0 {
			return cursor
		}

		cteSources := collectLineageSQLSelectSources(tokens, cursor+1, closeParen, copyLineageSQLViews(views), isPhysical)
		if len(cteSources) > 0 {
			for _, key := range lineageSQLTemporaryObjectKeys(name) {
				views[key] = cteSources
			}
		}
		cursor = closeParen + 1
		if cursor < end && tokens[cursor].Text == "," {
			cursor++
			continue
		}
		return cursor
	}
	return cursor
}

func collectLineageSQLTableFactors(
	tokens []lineageSQLToken,
	start int,
	end int,
	views map[string][]lineageSQLTableName,
	isPhysical lineageSQLPhysicalTablePredicate,
) ([]lineageSQLTableName, int) {
	sources := make([]lineageSQLTableName, 0)
	cursor := start
	for cursor < end {
		cursor = skipLineageSQLJoinModifiers(tokens, cursor, end)
		if cursor >= end {
			break
		}
		if isLineageSQLClauseBoundaryToken(tokens[cursor]) {
			break
		}

		if tokens[cursor].Text == "(" {
			closeParen := findLineageSQLCloseParen(tokens, cursor, end)
			if closeParen < 0 {
				return sources, cursor + 1
			}
			sources = append(sources, collectLineageSQLSelectSources(tokens, cursor+1, closeParen, copyLineageSQLViews(views), isPhysical)...)
			cursor = skipLineageSQLAlias(tokens, closeParen+1, end)
		} else {
			table, next, ok := readLineageSQLTableName(tokens, cursor, end)
			if !ok {
				return sources, cursor
			}
			sources = append(sources, expandLineageSQLTable(table, views, isPhysical)...)
			cursor = skipLineageSQLAlias(tokens, next, end)
		}

		if cursor < end && tokens[cursor].Text == "," {
			cursor++
			continue
		}
		break
	}
	return dedupeLineageSQLTables(sources), cursor
}

func isLineageSQLSubquery(tokens []lineageSQLToken, start int, end int) bool {
	for i := start; i < end; i++ {
		if tokens[i].Text == "(" {
			closeParen := findLineageSQLCloseParen(tokens, i, end)
			if closeParen < 0 {
				return false
			}
			i = closeParen
			continue
		}
		if isLineageSQLKeywordToken(tokens[i], "select") || isLineageSQLKeywordToken(tokens[i], "with") {
			return true
		}
	}
	return false
}

func expandLineageSQLTable(
	table lineageSQLTableName,
	views map[string][]lineageSQLTableName,
	isPhysical lineageSQLPhysicalTablePredicate,
) []lineageSQLTableName {
	if len(table.Parts) == 1 {
		if sources, ok := views[lineageSQLTableKey(table)]; ok {
			return sources
		}
	}
	if isPhysical != nil && isPhysical(table) {
		return []lineageSQLTableName{table}
	}
	return []lineageSQLTableName{table}
}

func lineageSQLTemporaryObjectKeys(table lineageSQLTableName) []string {
	key := lineageSQLTableKey(table)
	if key == "" {
		return nil
	}
	return []string{key}
}

func copyLineageSQLViews(views map[string][]lineageSQLTableName) map[string][]lineageSQLTableName {
	copied := make(map[string][]lineageSQLTableName, len(views))
	for key, sources := range views {
		copied[key] = sources
	}
	return copied
}

func dedupeLineageSQLRelations(relations []lineageSQLRelation) []lineageSQLRelation {
	seen := make(map[string]struct{}, len(relations))
	result := make([]lineageSQLRelation, 0, len(relations))
	for _, relation := range relations {
		sourceKeys := make([]string, 0, len(relation.Sources))
		for _, source := range relation.Sources {
			sourceKeys = append(sourceKeys, lineageSQLTableKey(source))
		}
		key := lineageSQLTableKey(relation.Target) + " <- " + strings.Join(sourceKeys, ",")
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, relation)
	}
	return result
}

func dedupeLineageSQLTables(tables []lineageSQLTableName) []lineageSQLTableName {
	seen := make(map[string]struct{}, len(tables))
	result := make([]lineageSQLTableName, 0, len(tables))
	for _, table := range tables {
		key := lineageSQLTableKey(table)
		if key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, table)
	}
	return result
}

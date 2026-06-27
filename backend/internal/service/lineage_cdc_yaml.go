package service

import (
	"strings"

	"gopkg.in/yaml.v3"

	"lakehouse-platform/backend/internal/domain"
)

type lineageCDCYAMLPipeline struct {
	Route []lineageCDCYAMLRoute `yaml:"route"`
}

type lineageCDCYAMLRoute struct {
	SourceTable   string `yaml:"source-table"`
	SinkTable     string `yaml:"sink-table"`
	ReplaceSymbol string `yaml:"replace-symbol"`
}

func lineageRelationsForCDCYAMLJob(job domain.SyncJob, pipelineYAML string) []lineageResolvedRelation {
	configured := lineageConfiguredRelation(job)
	if lineageShouldExpandCDCYAMLRoutes(job) {
		if relations := lineageRelationsFromCDCYAMLRoutes(job, pipelineYAML); len(relations) > 0 {
			return relations
		}
	}
	if lineageRelationHasTables(configured) {
		return []lineageResolvedRelation{configured}
	}

	if relations := lineageRelationsFromCDCYAMLRoutes(job, pipelineYAML); len(relations) > 0 {
		return relations
	}
	return []lineageResolvedRelation{configured}
}

func lineageShouldExpandCDCYAMLRoutes(job domain.SyncJob) bool {
	if job.CDCYAMLConfig == nil {
		return false
	}
	return len(job.CDCYAMLConfig.SourceTableIDs) > 1
}

func lineageConfiguredRelation(job domain.SyncJob) lineageResolvedRelation {
	return lineageResolvedRelation{
		Source: sourceLineageRef(job),
		Target: targetLineageRefForCDCYAML(job),
	}
}

func targetLineageRefForCDCYAML(job domain.SyncJob) lineageTableRef {
	targetTable := strings.TrimSpace(job.TargetTable)
	if job.CDCYAMLConfig != nil && job.CDCYAMLConfig.RouteMode == domain.CDCYAMLRouteDatabasePrefix {
		sourceDatabase := strings.TrimSpace(job.SourceDatabase)
		sourceTable := strings.TrimSpace(job.SourceTable)
		if sourceDatabase != "" && sourceTable != "" {
			targetTable = sqlIdentifier(strings.Join(nonEmptyStrings(sourceDatabase, sourceTable), "_"))
		}
	}

	if isLakehouseEndpoint(job.TargetSourceID) {
		catalog := valueOrDefault(job.TargetCatalog, "lakehouse")
		return tableRef("lakehouse", catalog, job.TargetDatabase, targetTable, job.TargetSourceID, job.TenantID, "lakehouse")
	}
	return tableRef("source", job.TargetSourceID, job.TargetDatabase, targetTable, job.TargetSourceID, job.TenantID, "external")
}

func lineageRelationHasTables(relation lineageResolvedRelation) bool {
	return strings.TrimSpace(relation.Source.Table) != "" &&
		strings.TrimSpace(relation.Target.Table) != ""
}

func lineageRelationsFromCDCYAMLRoutes(job domain.SyncJob, pipelineYAML string) []lineageResolvedRelation {
	pipelineYAML = strings.TrimSpace(pipelineYAML)
	if pipelineYAML == "" {
		return nil
	}

	var pipeline lineageCDCYAMLPipeline
	if err := yaml.Unmarshal([]byte(pipelineYAML), &pipeline); err != nil {
		return nil
	}

	relations := make([]lineageResolvedRelation, 0, len(pipeline.Route))
	for _, route := range pipeline.Route {
		if expanded := lineageRelationsFromExpandedCDCYAMLRoute(job, route); len(expanded) > 0 {
			relations = append(relations, expanded...)
			continue
		}

		source, ok := lineageCDCYAMLSourceRef(job, route.SourceTable)
		if !ok {
			continue
		}
		target, ok := lineageCDCYAMLTargetRef(job, route.SinkTable)
		if !ok || source.ID == target.ID {
			continue
		}
		relations = append(relations, lineageResolvedRelation{
			Source: source,
			Target: target,
		})
	}
	return dedupeLineageResolvedRelations(relations)
}

func lineageRelationsFromExpandedCDCYAMLRoute(job domain.SyncJob, route lineageCDCYAMLRoute) []lineageResolvedRelation {
	if !lineageCDCYAMLRouteUsesSameNameExpansion(job, route) {
		return nil
	}

	database, tables, ok := lineageCDCYAMLPatternTables(route.SourceTable)
	if !ok {
		return nil
	}

	relations := make([]lineageResolvedRelation, 0, len(tables))
	for _, table := range tables {
		source := lineageCDCYAMLRefForDatabaseTable(job.SourceID, job.SourceCatalog, database, table, job.TenantID)
		targetTable := strings.ReplaceAll(strings.TrimSpace(route.SinkTable), route.ReplaceSymbol, table)
		target, ok := lineageCDCYAMLTargetRef(job, targetTable)
		if !ok || source.ID == target.ID {
			continue
		}
		relations = append(relations, lineageResolvedRelation{
			Source: source,
			Target: target,
		})
	}
	return relations
}

func lineageCDCYAMLRouteUsesSameNameExpansion(job domain.SyncJob, route lineageCDCYAMLRoute) bool {
	if !lineageShouldExpandCDCYAMLRoutes(job) {
		return false
	}
	if job.CDCYAMLConfig == nil || job.CDCYAMLConfig.RouteMode != domain.CDCYAMLRouteSameName {
		return false
	}
	replaceSymbol := strings.TrimSpace(route.ReplaceSymbol)
	if replaceSymbol == "" {
		return false
	}
	return strings.Contains(strings.TrimSpace(route.SinkTable), replaceSymbol)
}

func lineageCDCYAMLPatternTables(value string) (string, []string, bool) {
	database, tablePattern, ok := lineageCDCYAMLTablePath(value)
	if !ok {
		return "", nil, false
	}
	tablePattern = strings.TrimSpace(tablePattern)
	if len(tablePattern) < 3 || tablePattern[0] != '(' || tablePattern[len(tablePattern)-1] != ')' {
		return "", nil, false
	}

	rawTables := lineageSplitEscapedCDCYAMLPattern(tablePattern[1 : len(tablePattern)-1])
	tables := make([]string, 0, len(rawTables))
	seen := make(map[string]bool, len(rawTables))
	for _, rawTable := range rawTables {
		table := strings.TrimSpace(lineageUnescapeCDCYAMLPattern(rawTable))
		if table == "" || seen[strings.ToLower(table)] {
			continue
		}
		seen[strings.ToLower(table)] = true
		tables = append(tables, table)
	}
	if len(tables) == 0 {
		return "", nil, false
	}
	return database, tables, true
}

func lineageSplitEscapedCDCYAMLPattern(value string) []string {
	if value == "" {
		return nil
	}

	parts := make([]string, 0, strings.Count(value, "|")+1)
	var builder strings.Builder
	builder.Grow(len(value))
	escaped := false
	for _, r := range value {
		if escaped {
			builder.WriteRune('\\')
			builder.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if r == '|' {
			parts = append(parts, builder.String())
			builder.Reset()
			continue
		}
		builder.WriteRune(r)
	}
	if escaped {
		builder.WriteRune('\\')
	}
	parts = append(parts, builder.String())
	return parts
}

func lineageUnescapeCDCYAMLPattern(value string) string {
	if !strings.Contains(value, `\`) {
		return value
	}
	var builder strings.Builder
	builder.Grow(len(value))
	escaped := false
	for _, r := range value {
		if escaped {
			builder.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		builder.WriteRune(r)
	}
	if escaped {
		builder.WriteRune('\\')
	}
	return builder.String()
}

func lineageCDCYAMLRefForDatabaseTable(sourceID string, catalog string, database string, table string, tenantID string) lineageTableRef {
	if isLakehouseEndpoint(sourceID) {
		return tableRef("lakehouse", valueOrDefault(catalog, "lakehouse"), database, table, sourceID, tenantID, "lakehouse")
	}
	return tableRef("source", sourceID, database, table, sourceID, tenantID, "external")
}

func lineageCDCYAMLSourceRef(job domain.SyncJob, tablePath string) (lineageTableRef, bool) {
	database, table, ok := lineageCDCYAMLTablePath(tablePath)
	if !ok {
		return lineageTableRef{}, false
	}
	if isLakehouseEndpoint(job.SourceID) {
		return tableRef("lakehouse", valueOrDefault(job.SourceCatalog, "lakehouse"), database, table, job.SourceID, job.TenantID, "lakehouse"), true
	}
	return tableRef("source", job.SourceID, database, table, job.SourceID, job.TenantID, "external"), true
}

func lineageCDCYAMLTargetRef(job domain.SyncJob, tablePath string) (lineageTableRef, bool) {
	database, table, ok := lineageCDCYAMLTablePath(tablePath)
	if !ok {
		return lineageTableRef{}, false
	}
	if isLakehouseEndpoint(job.TargetSourceID) {
		return tableRef("lakehouse", valueOrDefault(job.TargetCatalog, "lakehouse"), database, table, job.TargetSourceID, job.TenantID, "lakehouse"), true
	}
	return tableRef("source", job.TargetSourceID, database, table, job.TargetSourceID, job.TenantID, "external"), true
}

func lineageCDCYAMLTablePath(value string) (string, string, bool) {
	value = strings.TrimSpace(strings.Trim(value, "`"))
	if value == "" || strings.Contains(value, "*") {
		return "", "", false
	}

	parts := strings.Split(value, ".")
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(strings.Trim(part, "`"))
		if part != "" {
			cleaned = append(cleaned, part)
		}
	}
	if len(cleaned) < 2 {
		return "", "", false
	}
	return cleaned[len(cleaned)-2], cleaned[len(cleaned)-1], true
}

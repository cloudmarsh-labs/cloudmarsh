package service

import (
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

type lineageResolvedRelation struct {
	Source lineageTableRef
	Target lineageTableRef
}

type lineageSQLTableRole string

const (
	lineageSQLSourceRole lineageSQLTableRole = "source"
	lineageSQLTargetRole lineageSQLTableRole = "target"
)

func (s *LineageService) lineageSQLForJob(
	auth AuthContext,
	job domain.SyncJob,
	release domain.JobRelease,
	hasRelease bool,
	tableIndex lineageTableIndex,
) string {
	if hasRelease && strings.TrimSpace(release.SQL) != "" {
		return release.SQL
	}
	if job.SQLMode == domain.SQLModeCustom && strings.TrimSpace(job.SQLOverride) != "" {
		return job.SQLOverride
	}
	if s.templates == nil {
		return ""
	}
	preview, err := s.buildLineagePreview(auth, job, tableIndex)
	if err != nil {
		return ""
	}
	return preview.SQL
}

func (s *LineageService) lineageCurrentSQLForJob(
	auth AuthContext,
	job domain.SyncJob,
	tableIndex lineageTableIndex,
) string {
	if job.SQLMode == domain.SQLModeCustom && strings.TrimSpace(job.SQLOverride) != "" {
		return job.SQLOverride
	}
	if s.templates == nil {
		return ""
	}
	preview, err := s.buildLineagePreview(auth, job, tableIndex)
	if err != nil {
		return ""
	}
	return preview.SQL
}

func (s *LineageService) buildLineagePreview(auth AuthContext, job domain.SyncJob, tableIndex lineageTableIndex) (domain.ArtifactPreview, error) {
	tenantID := lineageJobTenantID(auth, job)
	if isLakehouseEndpoint(job.TargetSourceID) {
		if isLakehouseEndpoint(job.SourceID) {
			return s.templates.Build(job, domain.SourceInstance{}, domain.SourceTable{})
		}
		source, err := s.store.GetUsableSource(tenantID, job.SourceID)
		if err != nil {
			return domain.ArtifactPreview{}, err
		}
		table, ok := lineageSourceTable(job, tableIndex)
		if !ok {
			table, err = s.store.GetUsableTable(tenantID, job.SourceID, job.SourceTableID)
			if err != nil {
				return domain.ArtifactPreview{}, err
			}
		}
		return s.templates.Build(job, source, table)
	}

	target, err := s.store.GetUsableSource(tenantID, job.TargetSourceID)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	targetTable, ok := tableIndex.byName[lineageTableNameKey(job.TargetSourceID, job.TargetDatabase, job.TargetTable)]
	if !ok {
		targetTable, err = s.store.GetUsableTableByName(tenantID, job.TargetSourceID, job.TargetDatabase, job.TargetTable)
		if err != nil {
			return domain.ArtifactPreview{}, err
		}
	}
	return s.templates.Build(job, target, targetTable)
}

func lineageJobTenantID(auth AuthContext, job domain.SyncJob) string {
	if strings.TrimSpace(job.TenantID) != "" {
		return job.TenantID
	}
	return auth.CurrentTenantID
}

func lineageRelationsFromSQL(job domain.SyncJob, sql string, tableIndex lineageTableIndex) []lineageResolvedRelation {
	parsedRelations := parseLineageSQLWithPhysicalTables(sql, func(table lineageSQLTableName) bool {
		return isLineageSQLPhysicalTableReference(job, table, tableIndex)
	})
	if len(parsedRelations) == 0 {
		return nil
	}

	relations := make([]lineageResolvedRelation, 0)
	for _, parsed := range parsedRelations {
		target, ok := resolveLineageSQLTableRef(job, parsed.Target, lineageSQLTargetRole, tableIndex)
		if !ok {
			continue
		}
		for _, parsedSource := range parsed.Sources {
			source, ok := resolveLineageSQLTableRef(job, parsedSource, lineageSQLSourceRole, tableIndex)
			if !ok || source.ID == target.ID {
				continue
			}
			relations = append(relations, lineageResolvedRelation{
				Source: source,
				Target: target,
			})
		}
	}
	return dedupeLineageResolvedRelations(relations)
}

func lineageRelationsForJob(job domain.SyncJob, sql string, tableIndex lineageTableIndex) []lineageResolvedRelation {
	if isCDCYAMLJob(job) {
		return lineageRelationsForCDCYAMLJob(job, sql)
	}

	relations := lineageRelationsFromSQL(job, sql, tableIndex)
	if len(relations) > 0 {
		return relations
	}
	return []lineageResolvedRelation{{
		Source: sourceLineageRef(job),
		Target: targetLineageRef(job),
	}}
}

func resolveLineageSQLTableRef(
	job domain.SyncJob,
	table lineageSQLTableName,
	role lineageSQLTableRole,
	tableIndex lineageTableIndex,
) (lineageTableRef, bool) {
	parts := cleanLineageSQLTableParts(table.Parts)
	if len(parts) == 0 {
		return lineageTableRef{}, false
	}

	if role == lineageSQLSourceRole {
		if ref, ok := resolveLineageSQLSnapshotSource(job, parts, tableIndex); ok {
			return ref, true
		}
		if lineageSQLTableMatchesJobSource(job, parts) {
			return sourceLineageRef(job), true
		}
	}

	if role == lineageSQLTargetRole {
		if !isLakehouseEndpoint(job.TargetSourceID) {
			if lineageSQLTableMatchesClickHouseSink(job, parts) || lineageSQLTableIsExternalSinkFallback(job, parts) {
				return targetLineageRef(job), true
			}
			return lineageTableRef{}, false
		}
		if lineageSQLTableMatchesJobTarget(job, parts) {
			return targetLineageRef(job), true
		}
	}

	if isLineageSQLDefaultCatalogTable(parts) {
		return lineageTableRef{}, false
	}
	return lineageRefFromSQLPath(job, parts, role, tableIndex)
}

func resolveLineageSQLSnapshotSource(job domain.SyncJob, parts []string, tableIndex lineageTableIndex) (lineageTableRef, bool) {
	if isLakehouseEndpoint(job.SourceID) {
		return lineageTableRef{}, false
	}
	table, ok := lineageSourceTable(job, tableIndex)
	if !ok {
		return lineageTableRef{}, false
	}
	snapshotName := sourceSnapshotTableName(job, table)
	if snapshotName == "" || !strings.EqualFold(lineageSQLLastPart(parts), snapshotName) {
		return lineageTableRef{}, false
	}
	return sourceLineageRef(job), true
}

func lineageRefFromSQLPath(
	job domain.SyncJob,
	parts []string,
	role lineageSQLTableRole,
	tableIndex lineageTableIndex,
) (lineageTableRef, bool) {
	switch {
	case len(parts) >= 3:
		catalog := parts[len(parts)-3]
		database := parts[len(parts)-2]
		table := parts[len(parts)-1]
		if isLineageSQLDefaultCatalog(catalog, database) {
			return lineageTableRef{}, false
		}
		return tableRef("lakehouse", catalog, database, table, domain.LakehouseSourceID, job.TenantID, "lakehouse"), true
	case len(parts) == 2:
		catalog, database, table, ok := tableIndex.resolveLakehouseTable(parts)
		if !ok {
			return lineageTableRef{}, false
		}
		if catalog == "" {
			catalog = lineageSQLContextCatalog(job, role)
		}
		return tableRef("lakehouse", catalog, database, table, domain.LakehouseSourceID, job.TenantID, "lakehouse"), true
	case len(parts) == 1:
		catalog, database, table, ok := tableIndex.resolveLakehouseTable(parts)
		if !ok {
			return lineageTableRef{}, false
		}
		if catalog == "" {
			catalog = lineageSQLContextCatalog(job, role)
		}
		return tableRef("lakehouse", catalog, database, table, domain.LakehouseSourceID, job.TenantID, "lakehouse"), true
	default:
		return lineageTableRef{}, false
	}
}

func isLineageSQLPhysicalTableReference(job domain.SyncJob, table lineageSQLTableName, tableIndex lineageTableIndex) bool {
	parts := cleanLineageSQLTableParts(table.Parts)
	if len(parts) == 0 || isLineageSQLDefaultCatalogTable(parts) {
		return false
	}
	if lineageSQLTableMatchesJobSource(job, parts) ||
		lineageSQLTableMatchesJobTarget(job, parts) ||
		lineageSQLTableMatchesClickHouseSink(job, parts) ||
		tableIndex.hasLakehouseTable(parts) {
		return true
	}
	return len(parts) >= 3
}

func lineageSQLContextCatalog(job domain.SyncJob, role lineageSQLTableRole) string {
	if role == lineageSQLTargetRole && strings.TrimSpace(job.TargetCatalog) != "" {
		return job.TargetCatalog
	}
	if strings.TrimSpace(job.SourceCatalog) != "" {
		return job.SourceCatalog
	}
	if strings.TrimSpace(job.TargetCatalog) != "" {
		return job.TargetCatalog
	}
	return "lakehouse"
}

func lineageSourceTable(job domain.SyncJob, tableIndex lineageTableIndex) (domain.SourceTable, bool) {
	if isLakehouseEndpoint(job.SourceID) {
		return domain.SourceTable{}, false
	}
	table, ok := tableIndex.byID[lineageTableIDKey(job.SourceID, job.SourceTableID)]
	return table, ok
}

func lineageSQLTableMatchesJobSource(job domain.SyncJob, parts []string) bool {
	if isLakehouseEndpoint(job.SourceID) {
		return lineageSQLPathMatches(parts, job.SourceCatalog, job.SourceDatabase, job.SourceTable)
	}
	return lineageSQLPathMatches(parts, "", job.SourceDatabase, job.SourceTable)
}

func lineageSQLTableMatchesJobTarget(job domain.SyncJob, parts []string) bool {
	if isLakehouseEndpoint(job.TargetSourceID) {
		return lineageSQLPathMatches(parts, job.TargetCatalog, job.TargetDatabase, job.TargetTable)
	}
	return lineageSQLPathMatches(parts, "", job.TargetDatabase, job.TargetTable)
}

func lineageSQLTableMatchesClickHouseSink(job domain.SyncJob, parts []string) bool {
	if isLakehouseEndpoint(job.TargetSourceID) {
		return false
	}
	table := lineageSQLLastPart(parts)
	targetTable := strings.TrimSpace(job.TargetTable)
	if table == "" || targetTable == "" {
		return false
	}
	if len(parts) >= 2 && !isLineageSQLDefaultCatalogTable(parts) {
		return false
	}
	return strings.EqualFold(table, clickHouseSinkTableName(job)) ||
		strings.EqualFold(table, targetTable) ||
		strings.HasSuffix(strings.ToLower(table), "_"+strings.ToLower(targetTable)+"_sink")
}

func lineageSQLTableIsExternalSinkFallback(job domain.SyncJob, parts []string) bool {
	if isLakehouseEndpoint(job.TargetSourceID) {
		return false
	}
	return lineageSQLPathMatches(parts, "", job.TargetDatabase, job.TargetTable)
}

func lineageSQLPathMatches(parts []string, catalog string, database string, table string) bool {
	table = strings.TrimSpace(table)
	if table == "" || !strings.EqualFold(lineageSQLLastPart(parts), table) {
		return false
	}

	switch len(parts) {
	case 1:
		return true
	case 2:
		return strings.TrimSpace(database) == "" || strings.EqualFold(parts[0], database)
	default:
		return (strings.TrimSpace(catalog) == "" || strings.EqualFold(parts[len(parts)-3], catalog)) &&
			(strings.TrimSpace(database) == "" || strings.EqualFold(parts[len(parts)-2], database))
	}
}

func cleanLineageSQLTableParts(parts []string) []string {
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(strings.Trim(part, "`"))
		if part != "" {
			cleaned = append(cleaned, part)
		}
	}
	return cleaned
}

func lineageSQLLastPart(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	return strings.TrimSpace(parts[len(parts)-1])
}

func isLineageSQLDefaultCatalogTable(parts []string) bool {
	return len(parts) >= 3 && isLineageSQLDefaultCatalog(parts[len(parts)-3], parts[len(parts)-2])
}

func isLineageSQLDefaultCatalog(catalog string, database string) bool {
	return strings.EqualFold(catalog, "default_catalog") && strings.EqualFold(database, "default_database")
}

func dedupeLineageResolvedRelations(relations []lineageResolvedRelation) []lineageResolvedRelation {
	seen := make(map[string]struct{}, len(relations))
	result := make([]lineageResolvedRelation, 0, len(relations))
	for _, relation := range relations {
		key := relation.Source.ID + "\x00" + relation.Target.ID
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, relation)
	}
	return result
}

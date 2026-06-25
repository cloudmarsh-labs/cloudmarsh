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
	SourceTable string `yaml:"source-table"`
	SinkTable   string `yaml:"sink-table"`
}

func lineageRelationsForCDCYAMLJob(job domain.SyncJob, pipelineYAML string) []lineageResolvedRelation {
	configured := lineageConfiguredRelation(job)
	if lineageRelationHasTables(configured) {
		return []lineageResolvedRelation{configured}
	}

	relations := lineageRelationsFromCDCYAMLRoutes(job, pipelineYAML)
	if len(relations) > 0 {
		return relations
	}
	return []lineageResolvedRelation{configured}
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

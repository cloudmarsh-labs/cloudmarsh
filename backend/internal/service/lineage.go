package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type LineageService struct {
	store     *store.Repository
	templates *ArtifactTemplateService
}

type LineageMap struct {
	Nodes []LineageNode `json:"nodes"`
	Edges []LineageEdge `json:"edges"`
	Stats LineageStats  `json:"stats"`
}

type LineageNode struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	FullName   string `json:"fullName"`
	Catalog    string `json:"catalog,omitempty"`
	Database   string `json:"database"`
	Table      string `json:"table"`
	SourceID   string `json:"sourceId,omitempty"`
	TenantID   string `json:"tenantId,omitempty"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
	Upstream   int    `json:"upstream"`
	Downstream int    `json:"downstream"`
	SearchText string `json:"searchText"`
}

type LineageEdge struct {
	ID            string              `json:"id"`
	Source        string              `json:"source"`
	Target        string              `json:"target"`
	Label         string              `json:"label"`
	JobID         string              `json:"jobId"`
	JobName       string              `json:"jobName"`
	TenantID      string              `json:"tenantId,omitempty"`
	LineageType   string              `json:"lineageType"`
	Status        string              `json:"status"`
	LastRunStatus domain.JobRunStatus `json:"lastRunStatus,omitempty"`
	ErrorSummary  string              `json:"errorSummary,omitempty"`
	UpdatedAt     time.Time           `json:"updatedAt"`
}

type LineageStats struct {
	NodeCount         int `json:"nodeCount"`
	EdgeCount         int `json:"edgeCount"`
	FailedEdgeCount   int `json:"failedEdgeCount"`
	ImpactedEdgeCount int `json:"impactedEdgeCount"`
	TenantCount       int `json:"tenantCount"`
}

type lineageTableRef struct {
	ID       string
	Label    string
	FullName string
	Catalog  string
	Database string
	Table    string
	SourceID string
	Kind     string
	TenantID string
}

func NewLineageService(store *store.Repository, templates ...*ArtifactTemplateService) *LineageService {
	var templateService *ArtifactTemplateService
	if len(templates) > 0 {
		templateService = templates[0]
	}
	return &LineageService{store: store, templates: templateService}
}

func (s *LineageService) Map(auth AuthContext) (LineageMap, error) {
	includeAllTenants := auth.GlobalRole == domain.GlobalRoleSuperAdmin
	jobs, err := s.store.ListLineageJobs(auth.CurrentTenantID, includeAllTenants)
	if err != nil {
		return LineageMap{}, err
	}

	jobIDs := make([]string, 0, len(jobs))
	for _, job := range jobs {
		jobIDs = append(jobIDs, job.ID)
	}
	latestRuns, err := s.store.LatestLineageJobRuns(jobIDs, includeAllTenants, auth.CurrentTenantID)
	if err != nil {
		return LineageMap{}, err
	}
	latestReleases, err := s.store.LatestLineageJobReleases(jobIDs, includeAllTenants, auth.CurrentTenantID)
	if err != nil {
		return LineageMap{}, err
	}
	tableIndex, err := s.lineageTableIndex(jobs, auth.CurrentTenantID, includeAllTenants)
	if err != nil {
		return LineageMap{}, err
	}

	nodesByID := make(map[string]*LineageNode)
	edges := make([]LineageEdge, 0, len(jobs)*2)
	downstream := make(map[string][]int)
	tenantIDs := make(map[string]struct{})

	for _, job := range jobs {
		job = hydrateLineageJobTables(job, tableIndex)
		if job.TenantID != "" {
			tenantIDs[job.TenantID] = struct{}{}
		}

		status := "normal"
		var lastRunStatus domain.JobRunStatus
		var errorSummary string
		if run, ok := latestRuns[job.ID]; ok {
			lastRunStatus = run.Status
			errorSummary = run.ErrorSummary
			if run.Status == domain.JobRunStatusFailed {
				status = "failed"
			}
		}

		release, hasRelease := latestReleases[job.ID]
		sql := s.lineageSQLForJob(auth, job, release, hasRelease, tableIndex)
		relations := lineageRelationsFromSQL(job, sql, tableIndex)
		if len(relations) == 0 {
			relations = []lineageResolvedRelation{{
				Source: sourceLineageRef(job),
				Target: targetLineageRef(job),
			}}
		}

		for index, relation := range relations {
			source := relation.Source
			target := relation.Target
			ensureLineageNode(nodesByID, source)
			ensureLineageNode(nodesByID, target)
			nodesByID[source.ID].Downstream++
			nodesByID[target.ID].Upstream++
			if status == "failed" {
				nodesByID[target.ID].Status = "failed"
			}

			edge := LineageEdge{
				ID:            lineageEdgeID(job.ID, index, len(relations)),
				Source:        source.ID,
				Target:        target.ID,
				Label:         job.Name,
				JobID:         job.ID,
				JobName:       job.Name,
				TenantID:      job.TenantID,
				LineageType:   lineageEdgeType(source, target),
				Status:        status,
				LastRunStatus: lastRunStatus,
				ErrorSummary:  errorSummary,
				UpdatedAt:     job.UpdatedAt,
			}
			downstream[source.ID] = append(downstream[source.ID], len(edges))
			edges = append(edges, edge)
		}
	}

	markImpactedLineage(nodesByID, edges, downstream)
	nodes := sortedLineageNodes(nodesByID)

	stats := LineageStats{
		NodeCount:   len(nodes),
		EdgeCount:   len(edges),
		TenantCount: len(tenantIDs),
	}
	for _, edge := range edges {
		switch edge.Status {
		case "failed":
			stats.FailedEdgeCount++
		case "impacted":
			stats.ImpactedEdgeCount++
		}
	}

	return LineageMap{Nodes: nodes, Edges: edges, Stats: stats}, nil
}

func lineageEdgeID(jobID string, index int, total int) string {
	if total <= 1 {
		return jobID
	}
	return fmt.Sprintf("%s:%d", jobID, index+1)
}

func lineageEdgeType(source lineageTableRef, target lineageTableRef) string {
	switch {
	case source.Kind == "external" && target.Kind == "lakehouse":
		return "ingest"
	case source.Kind == "lakehouse" && target.Kind == "lakehouse":
		return "model"
	case source.Kind == "lakehouse" && target.Kind == "external":
		return "export"
	case source.Kind == "external" && target.Kind == "external":
		return "external"
	default:
		return "unknown"
	}
}

func sourceLineageRef(job domain.SyncJob) lineageTableRef {
	if isLakehouseEndpoint(job.SourceID) {
		catalog := valueOrDefault(job.SourceCatalog, "lakehouse")
		return tableRef("lakehouse", catalog, job.SourceDatabase, job.SourceTable, job.SourceID, job.TenantID, "lakehouse")
	}
	return tableRef("source", job.SourceID, job.SourceDatabase, job.SourceTable, job.SourceID, job.TenantID, "external")
}

func targetLineageRef(job domain.SyncJob) lineageTableRef {
	if isLakehouseEndpoint(job.TargetSourceID) {
		catalog := valueOrDefault(job.TargetCatalog, "lakehouse")
		return tableRef("lakehouse", catalog, job.TargetDatabase, job.TargetTable, job.TargetSourceID, job.TenantID, "lakehouse")
	}
	return tableRef("source", job.TargetSourceID, job.TargetDatabase, job.TargetTable, job.TargetSourceID, job.TenantID, "external")
}

func tableRef(namespace string, catalog string, database string, table string, sourceID string, tenantID string, kind string) lineageTableRef {
	catalog = strings.TrimSpace(catalog)
	database = strings.TrimSpace(database)
	table = strings.TrimSpace(table)
	fullName := strings.Join(nonEmptyStrings(catalog, database, table), ".")
	if fullName == "" {
		fullName = "未命名表"
	}
	label := tableLabel(table)
	if label == "未命名表" && fullName != "未命名表" {
		label = fullName
	}
	idParts := []string{namespace, catalog, database, table}
	id := strings.ToLower(strings.Join(idParts, ":"))
	return lineageTableRef{
		ID:       id,
		Label:    label,
		FullName: fullName,
		Catalog:  catalog,
		Database: database,
		Table:    table,
		SourceID: sourceID,
		Kind:     kind,
		TenantID: tenantID,
	}
}

func (s *LineageService) lineageTableIndex(jobs []domain.SyncJob, tenantID string, includeAllTenants bool) (lineageTableIndex, error) {
	sourceIDs := make([]string, 0, len(jobs)*2)
	for _, job := range jobs {
		if !isLakehouseEndpoint(job.SourceID) {
			sourceIDs = append(sourceIDs, job.SourceID)
		}
		if !isLakehouseEndpoint(job.TargetSourceID) {
			sourceIDs = append(sourceIDs, job.TargetSourceID)
		}
	}

	tables, err := s.store.ListLineageTables(sourceIDs, tenantID, includeAllTenants)
	if err != nil {
		return lineageTableIndex{}, err
	}

	index := lineageTableIndex{
		byID:             make(map[string]domain.SourceTable, len(tables)),
		byName:           make(map[string]domain.SourceTable, len(tables)),
		lakehouseByPath:  make(map[string]struct{}),
		lakehouseByTable: make(map[string]lineageKnownLakehouseTable),
	}
	for _, job := range jobs {
		index.addLakehouseTable(job.SourceID, valueOrDefault(job.SourceCatalog, "lakehouse"), job.SourceDatabase, job.SourceTable)
		index.addLakehouseTable(job.TargetSourceID, valueOrDefault(job.TargetCatalog, "lakehouse"), job.TargetDatabase, job.TargetTable)
	}
	for _, table := range tables {
		index.byID[lineageTableIDKey(table.SourceID, table.ID)] = table
		index.byName[lineageTableNameKey(table.SourceID, table.DatabaseName, table.TableName)] = table
	}
	return index, nil
}

func tableLabel(table string) string {
	table = strings.TrimSpace(table)
	if table == "" {
		return "未命名表"
	}
	return table
}

func ensureLineageNode(nodes map[string]*LineageNode, ref lineageTableRef) {
	if existing, ok := nodes[ref.ID]; ok {
		if existing.TenantID == "" {
			existing.TenantID = ref.TenantID
		}
		return
	}
	searchText := strings.ToLower(strings.Join(nonEmptyStrings(ref.FullName, ref.Label, ref.SourceID, ref.TenantID), " "))
	nodes[ref.ID] = &LineageNode{
		ID:         ref.ID,
		Label:      ref.Label,
		FullName:   ref.FullName,
		Catalog:    ref.Catalog,
		Database:   ref.Database,
		Table:      ref.Table,
		SourceID:   ref.SourceID,
		TenantID:   ref.TenantID,
		Kind:       ref.Kind,
		Status:     "normal",
		SearchText: searchText,
	}
}

func markImpactedLineage(nodes map[string]*LineageNode, edges []LineageEdge, downstream map[string][]int) {
	queue := make([]string, 0)
	seenNodes := make(map[string]struct{})
	for _, edge := range edges {
		if edge.Status != "failed" {
			continue
		}
		queue = append(queue, edge.Target)
		seenNodes[edge.Target] = struct{}{}
	}

	for len(queue) > 0 {
		nodeID := queue[0]
		queue = queue[1:]
		for _, edgeIndex := range downstream[nodeID] {
			if edges[edgeIndex].Status == "normal" {
				edges[edgeIndex].Status = "impacted"
			}
			targetID := edges[edgeIndex].Target
			if node, ok := nodes[targetID]; ok && node.Status == "normal" {
				node.Status = "impacted"
			}
			if _, seen := seenNodes[targetID]; seen {
				continue
			}
			seenNodes[targetID] = struct{}{}
			queue = append(queue, targetID)
		}
	}
}

func sortedLineageNodes(nodesByID map[string]*LineageNode) []LineageNode {
	nodes := make([]LineageNode, 0, len(nodesByID))
	for _, node := range nodesByID {
		nodes = append(nodes, *node)
	}
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Kind != nodes[j].Kind {
			return nodes[i].Kind < nodes[j].Kind
		}
		return nodes[i].FullName < nodes[j].FullName
	})
	return nodes
}

func valueOrDefault(value string, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func nonEmptyStrings(values ...string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}

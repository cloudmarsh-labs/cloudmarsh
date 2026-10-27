package service

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

const (
	lineageMapCacheTTL          = 30 * time.Second
	defaultLineageMapDepth      = 2
	lineageParserVersion        = 6
	lineageCDCYAMLParserVersion = 8
)

func (s *LineageService) RebuildJob(auth AuthContext, job domain.SyncJob, sqlOverride string) error {
	if s == nil {
		return nil
	}

	tableIndex, err := s.lineageTableIndex([]domain.SyncJob{job}, auth.CurrentTenantID, auth.GlobalRole == domain.GlobalRoleSuperAdmin)
	if err != nil {
		return err
	}
	job = hydrateLineageJobTables(job, tableIndex)

	sql := strings.TrimSpace(sqlOverride)
	if sql == "" {
		sql = s.lineageCurrentSQLForJob(auth, job, tableIndex)
	}
	relations := lineageRelationsForJob(job, sql, tableIndex)
	nodes, edges := lineageRecordsForJob(job, relations)
	if err := s.store.ReplaceLineageForJob(lineageBuildRecord(job, sql, len(edges)), nodes, edges); err != nil {
		return err
	}
	s.invalidateCache()
	return nil
}

func (s *LineageService) DeleteJob(jobID string) {
	if s == nil {
		return
	}
	_ = s.store.DeleteLineageForJob(jobID)
	s.invalidateCache()
}

func (s *LineageService) UpdateJobRunStatus(job domain.SyncJob, run domain.JobRun) {
	if s == nil {
		return
	}
	_ = s.store.UpdateLineageJobRunStatus(job, run)
	s.invalidateCache()
}

func (s *LineageService) persistedMap(auth AuthContext, query LineageMapQuery) (LineageMap, error) {
	query = normalizeLineageMapQuery(query)
	cacheKey := lineageCacheKey(auth, query)
	if !query.ForceRefresh {
		if cached, ok := s.cachedMap(cacheKey); ok {
			return cached, nil
		}
	}

	includeAllTenants := lineageQueryIncludesAllTenants(query)
	if query.ForceRefresh {
		if err := s.rebuildVisibleLineage(auth, includeAllTenants); err != nil {
			return LineageMap{}, err
		}
	} else if err := s.ensureVisibleLineageBuilt(auth, includeAllTenants); err != nil {
		return LineageMap{}, err
	}
	nodes, edges, err := s.store.ListLineageGraphRecords(auth.CurrentTenantID, includeAllTenants)
	if err != nil {
		return LineageMap{}, err
	}

	tenantByID, err := s.lineageTenantLookup(edges)
	if err != nil {
		return LineageMap{}, err
	}
	fullMap := buildPersistedLineageMap(nodes, edges, tenantByID)
	var result LineageMap
	if query.Mode == "neighborhood" {
		result = buildLineageNeighborhoodMap(fullMap, query)
	} else {
		result = fullMap
	}
	s.storeCachedMap(cacheKey, result)
	return result, nil
}

func (s *LineageService) ensureVisibleLineageBuilt(auth AuthContext, includeAllTenants bool) error {
	jobs, err := s.store.ListLineageJobs(auth.CurrentTenantID, includeAllTenants)
	if err != nil {
		return err
	}
	if len(jobs) == 0 {
		return nil
	}
	builds, err := s.store.ListLineageBuildRecords(auth.CurrentTenantID, includeAllTenants)
	if err != nil {
		return err
	}
	buildByJobID := make(map[string]domain.LineageJobBuildRecord, len(builds))
	for _, build := range builds {
		buildByJobID[build.JobID] = build
	}
	missing := make([]domain.SyncJob, 0)
	for _, job := range jobs {
		build, ok := buildByJobID[job.ID]
		if lineageBuildNeedsRefresh(job, build, ok) {
			missing = append(missing, job)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return s.rebuildLineageJobs(auth, jobs, missing, includeAllTenants)
}

func (s *LineageService) rebuildVisibleLineage(auth AuthContext, includeAllTenants bool) error {
	jobs, err := s.store.ListLineageJobs(auth.CurrentTenantID, includeAllTenants)
	if err != nil {
		return err
	}
	if len(jobs) == 0 {
		return nil
	}
	return s.rebuildLineageJobs(auth, jobs, jobs, includeAllTenants)
}

func (s *LineageService) rebuildLineageJobs(auth AuthContext, allJobs []domain.SyncJob, targetJobs []domain.SyncJob, includeAllTenants bool) error {
	tableIndex, err := s.lineageTableIndex(allJobs, auth.CurrentTenantID, includeAllTenants)
	if err != nil {
		return err
	}
	latestReleases, err := s.store.LatestLineageJobReleases(jobIDsForLineage(targetJobs), includeAllTenants, auth.CurrentTenantID)
	if err != nil {
		return err
	}
	latestRuns, err := s.store.LatestLineageJobRuns(jobIDsForLineage(targetJobs), includeAllTenants, auth.CurrentTenantID)
	if err != nil {
		return err
	}

	for _, job := range targetJobs {
		job = hydrateLineageJobTables(job, tableIndex)
		release, hasRelease := latestReleases[job.ID]
		sql := s.lineageSQLForJob(auth, job, release, hasRelease, tableIndex)
		relations := lineageRelationsForJob(job, sql, tableIndex)
		nodes, edges := lineageRecordsForJob(job, relations)
		for index := range edges {
			// Rebuild is a full status refresh: a previously failed edge must not stay failed
			// after a later successful run. Only the latest run may mark an edge failed.
			edges[index].Status = "normal"
			edges[index].LastRunStatus = ""
			edges[index].ErrorSummary = ""
		}
		if run, ok := latestRuns[job.ID]; ok {
			for index := range edges {
				edges[index].LastRunStatus = run.Status
				edges[index].ErrorSummary = strings.TrimSpace(run.ErrorSummary)
				if run.Status == domain.JobRunStatusFailed {
					edges[index].Status = "failed"
				}
			}
		}
		if err := s.store.ReplaceLineageForJob(lineageBuildRecord(job, sql, len(edges)), nodes, edges); err != nil {
			return err
		}
	}
	s.invalidateCache()
	return nil
}

func lineageBuildRecord(job domain.SyncJob, sql string, edgeCount int) domain.LineageJobBuildRecord {
	now := time.Now()
	return domain.LineageJobBuildRecord{
		JobID:         job.ID,
		TenantID:      job.TenantID,
		ResourceScope: job.ResourceScope,
		SQLHash:       lineageSQLHash(sql),
		ParserVersion: lineageParserVersionForJob(job),
		EdgeCount:     edgeCount,
		BuiltAt:       now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
}

func lineageBuildNeedsRefresh(job domain.SyncJob, build domain.LineageJobBuildRecord, exists bool) bool {
	if !exists {
		return true
	}
	if build.ParserVersion != lineageParserVersionForJob(job) {
		return true
	}
	return build.UpdatedAt.Before(job.UpdatedAt)
}

func lineageParserVersionForJob(job domain.SyncJob) int {
	if isCDCYAMLJob(job) {
		return lineageCDCYAMLParserVersion
	}
	return lineageParserVersion
}

func lineageSQLHash(sql string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(sql)))
	return hex.EncodeToString(sum[:])
}

func lineageRecordsForJob(job domain.SyncJob, relations []lineageResolvedRelation) ([]domain.LineageNodeRecord, []domain.LineageEdgeRecord) {
	now := time.Now()
	nodesByID := make(map[string]domain.LineageNodeRecord)
	edges := make([]domain.LineageEdgeRecord, 0, len(relations))
	for index, relation := range relations {
		source := lineageNodeRecord(job, relation.Source, now)
		target := lineageNodeRecord(job, relation.Target, now)
		nodesByID[source.ID] = source
		nodesByID[target.ID] = target
		edges = append(edges, domain.LineageEdgeRecord{
			ID:            lineageEdgeID(job.ID, index, len(relations)),
			JobID:         job.ID,
			JobName:       job.Name,
			TenantID:      job.TenantID,
			ResourceScope: job.ResourceScope,
			SourceNodeID:  source.ID,
			TargetNodeID:  target.ID,
			LineageType:   lineageEdgeType(relation.Source, relation.Target),
			Status:        "normal",
			CreatedAt:     now,
			UpdatedAt:     now,
		})
	}

	nodes := make([]domain.LineageNodeRecord, 0, len(nodesByID))
	for _, node := range nodesByID {
		nodes = append(nodes, node)
	}
	return nodes, edges
}

func lineageNodeRecord(job domain.SyncJob, ref lineageTableRef, now time.Time) domain.LineageNodeRecord {
	searchText := strings.ToLower(strings.Join(nonEmptyStrings(ref.FullName, ref.Label, ref.SourceID, ref.TenantID), " "))
	return domain.LineageNodeRecord{
		ID:            ref.ID,
		TenantID:      job.TenantID,
		ResourceScope: job.ResourceScope,
		Label:         ref.Label,
		FullName:      ref.FullName,
		Catalog:       ref.Catalog,
		Database:      ref.Database,
		Table:         ref.Table,
		SourceID:      ref.SourceID,
		Kind:          ref.Kind,
		SearchText:    searchText,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
}

func (s *LineageService) lineageTenantLookup(edges []domain.LineageEdgeRecord) (map[string]domain.Tenant, error) {
	tenantIDs := make([]string, 0, len(edges))
	seen := make(map[string]struct{})
	for _, edge := range edges {
		tenantID := strings.TrimSpace(edge.TenantID)
		if tenantID == "" {
			continue
		}
		if _, ok := seen[tenantID]; ok {
			continue
		}
		seen[tenantID] = struct{}{}
		tenantIDs = append(tenantIDs, tenantID)
	}
	tenants, err := s.store.ListTenantsByIDs(tenantIDs)
	if err != nil {
		return nil, err
	}
	tenantByID := make(map[string]domain.Tenant, len(tenants))
	for _, tenant := range tenants {
		tenantByID[tenant.ID] = tenant
	}
	return tenantByID, nil
}

func buildPersistedLineageMap(records []domain.LineageNodeRecord, edgeRecords []domain.LineageEdgeRecord, tenantByID map[string]domain.Tenant) LineageMap {
	nodesByID := make(map[string]*LineageNode, len(records))
	for _, record := range records {
		nodesByID[record.ID] = &LineageNode{
			ID:         record.ID,
			Label:      record.Label,
			FullName:   record.FullName,
			Catalog:    record.Catalog,
			Database:   record.Database,
			Table:      record.Table,
			SourceID:   record.SourceID,
			TenantID:   record.TenantID,
			Kind:       record.Kind,
			Status:     "normal",
			SearchText: record.SearchText,
		}
	}

	edges := make([]LineageEdge, 0, len(edgeRecords))
	downstream := make(map[string][]int)
	tenantIDs := make(map[string]struct{})
	for _, record := range edgeRecords {
		source, sourceOK := nodesByID[record.SourceNodeID]
		target, targetOK := nodesByID[record.TargetNodeID]
		if !sourceOK || !targetOK {
			continue
		}
		source.Downstream++
		target.Upstream++
		if record.TenantID != "" {
			tenantIDs[record.TenantID] = struct{}{}
		}
		status := strings.TrimSpace(record.Status)
		if status == "" {
			status = "normal"
		}
		if status == "failed" {
			target.Status = "failed"
		}
		tenant := tenantByID[record.TenantID]
		edge := LineageEdge{
			ID:            record.ID,
			Source:        record.SourceNodeID,
			Target:        record.TargetNodeID,
			Label:         record.JobName,
			JobID:         record.JobID,
			JobName:       record.JobName,
			TenantID:      record.TenantID,
			TenantCode:    tenant.Code,
			TenantName:    tenant.Name,
			LineageType:   record.LineageType,
			Status:        status,
			LastRunStatus: record.LastRunStatus,
			ErrorSummary:  record.ErrorSummary,
			UpdatedAt:     record.UpdatedAt,
		}
		downstream[edge.Source] = append(downstream[edge.Source], len(edges))
		edges = append(edges, edge)
	}
	markImpactedLineage(nodesByID, edges, downstream)

	nodes := sortedLineageNodes(nodesByID)
	stats := lineageStats(nodes, edges, tenantIDs)
	return LineageMap{Nodes: nodes, Edges: edges, Stats: stats}
}

func buildLineageOverviewMap(full LineageMap) LineageMap {
	groupNodes := make(map[string]*LineageNode)
	groupEdges := make(map[string]LineageEdge)
	tenantIDs := make(map[string]struct{})

	for _, node := range full.Nodes {
		groupID := lineageOverviewGroupID(node)
		if existing, ok := groupNodes[groupID]; ok {
			existing.SearchText += " " + node.SearchText
			if node.Status == "failed" || (node.Status == "impacted" && existing.Status == "normal") {
				existing.Status = node.Status
			}
			continue
		}
		groupNodes[groupID] = lineageOverviewNode(node, groupID)
	}

	for _, edge := range full.Edges {
		sourceNode, sourceOK := findLineageNode(full.Nodes, edge.Source)
		targetNode, targetOK := findLineageNode(full.Nodes, edge.Target)
		if !sourceOK || !targetOK {
			continue
		}
		sourceGroupID := lineageOverviewGroupID(sourceNode)
		targetGroupID := lineageOverviewGroupID(targetNode)
		if sourceGroupID == targetGroupID {
			continue
		}
		if edge.TenantID != "" {
			tenantIDs[edge.TenantID] = struct{}{}
		}
		key := sourceGroupID + "->" + targetGroupID
		groupEdge, exists := groupEdges[key]
		if !exists {
			groupEdge = LineageEdge{
				ID:            "overview:" + key,
				Source:        sourceGroupID,
				Target:        targetGroupID,
				Label:         lineageOverviewEdgeLabel(edge.LineageType),
				JobID:         edge.JobID,
				JobName:       edge.JobName,
				TenantID:      edge.TenantID,
				TenantCode:    edge.TenantCode,
				TenantName:    edge.TenantName,
				LineageType:   edge.LineageType,
				Status:        "normal",
				LastRunStatus: edge.LastRunStatus,
				ErrorSummary:  edge.ErrorSummary,
				UpdatedAt:     edge.UpdatedAt,
			}
		}
		if edge.Status == "failed" || (edge.Status == "impacted" && groupEdge.Status == "normal") {
			groupEdge.Status = edge.Status
			groupEdge.JobID = edge.JobID
			groupEdge.JobName = edge.JobName
			groupEdge.TenantID = edge.TenantID
			groupEdge.TenantCode = edge.TenantCode
			groupEdge.TenantName = edge.TenantName
			groupEdge.ErrorSummary = edge.ErrorSummary
		}
		if edge.UpdatedAt.After(groupEdge.UpdatedAt) {
			groupEdge.UpdatedAt = edge.UpdatedAt
		}
		groupEdges[key] = groupEdge
	}

	nodesByID := make(map[string]*LineageNode, len(groupNodes))
	for id, node := range groupNodes {
		node.Upstream = 0
		node.Downstream = 0
		nodesByID[id] = node
	}
	edges := make([]LineageEdge, 0, len(groupEdges))
	downstream := make(map[string][]int)
	for _, edge := range groupEdges {
		if source := nodesByID[edge.Source]; source != nil {
			source.Downstream++
		}
		if target := nodesByID[edge.Target]; target != nil {
			target.Upstream++
			if edge.Status == "failed" {
				target.Status = "failed"
			}
		}
		downstream[edge.Source] = append(downstream[edge.Source], len(edges))
		edges = append(edges, edge)
	}
	markImpactedLineage(nodesByID, edges, downstream)
	nodes := sortedLineageNodes(nodesByID)
	stats := full.Stats
	stats.FailedEdgeCount = 0
	stats.ImpactedEdgeCount = 0
	for _, edge := range edges {
		if edge.Status == "failed" {
			stats.FailedEdgeCount++
		}
		if edge.Status == "impacted" {
			stats.ImpactedEdgeCount++
		}
	}
	if stats.TenantCount == 0 {
		stats.TenantCount = len(tenantIDs)
	}
	return LineageMap{Nodes: nodes, Edges: edges, Stats: stats}
}

func buildLineageNeighborhoodMap(full LineageMap, query LineageMapQuery) LineageMap {
	centerID := strings.TrimSpace(query.NodeID)
	if centerID == "" {
		if matched, ok := matchLineageNode(full.Nodes, query.Query); ok {
			centerID = matched.ID
		}
	}
	if centerID == "" {
		return LineageMap{Nodes: []LineageNode{}, Edges: []LineageEdge{}, Stats: full.Stats}
	}

	edgeByNode := make(map[string][]LineageEdge)
	for _, edge := range full.Edges {
		edgeByNode[edge.Source] = append(edgeByNode[edge.Source], edge)
		edgeByNode[edge.Target] = append(edgeByNode[edge.Target], edge)
	}

	selectedNodeIDs := map[string]struct{}{centerID: {}}
	selectedEdgeIDs := make(map[string]struct{})
	frontier := []string{centerID}
	for depth := 0; depth < query.Depth; depth++ {
		next := make([]string, 0)
		for _, nodeID := range frontier {
			for _, edge := range edgeByNode[nodeID] {
				selectedEdgeIDs[edge.ID] = struct{}{}
				other := edge.Target
				if other == nodeID {
					other = edge.Source
				}
				if _, exists := selectedNodeIDs[other]; exists {
					continue
				}
				selectedNodeIDs[other] = struct{}{}
				next = append(next, other)
			}
		}
		frontier = next
		if len(frontier) == 0 {
			break
		}
	}

	nodesByID := make(map[string]*LineageNode)
	for _, node := range full.Nodes {
		if _, ok := selectedNodeIDs[node.ID]; !ok {
			continue
		}
		nodeCopy := node
		nodeCopy.Upstream = 0
		nodeCopy.Downstream = 0
		nodesByID[node.ID] = &nodeCopy
	}

	edges := make([]LineageEdge, 0, len(selectedEdgeIDs))
	downstream := make(map[string][]int)
	tenantIDs := make(map[string]struct{})
	for _, edge := range full.Edges {
		if _, ok := selectedEdgeIDs[edge.ID]; !ok {
			continue
		}
		if nodesByID[edge.Source] == nil || nodesByID[edge.Target] == nil {
			continue
		}
		nodesByID[edge.Source].Downstream++
		nodesByID[edge.Target].Upstream++
		if edge.Status == "failed" {
			nodesByID[edge.Target].Status = "failed"
		}
		if edge.TenantID != "" {
			tenantIDs[edge.TenantID] = struct{}{}
		}
		downstream[edge.Source] = append(downstream[edge.Source], len(edges))
		edges = append(edges, edge)
	}
	markImpactedLineage(nodesByID, edges, downstream)
	nodes := sortedLineageNodes(nodesByID)
	stats := lineageStats(nodes, edges, tenantIDs)
	return LineageMap{Nodes: nodes, Edges: edges, Stats: stats}
}

func normalizeLineageMapQuery(query LineageMapQuery) LineageMapQuery {
	query.Mode = strings.TrimSpace(query.Mode)
	query.Scope = strings.TrimSpace(strings.ToLower(query.Scope))
	if query.Scope != "current" {
		query.Scope = "global"
	}
	query.NodeID = strings.TrimSpace(query.NodeID)
	query.Query = strings.TrimSpace(query.Query)
	if query.Depth <= 0 {
		query.Depth = defaultLineageMapDepth
	}
	if query.Depth > 5 {
		query.Depth = 5
	}
	if query.Mode != "neighborhood" {
		query.Mode = "full"
	}
	return query
}

func lineageQueryIncludesAllTenants(query LineageMapQuery) bool {
	return query.Scope == "global"
}

func lineageStats(nodes []LineageNode, edges []LineageEdge, tenantIDs map[string]struct{}) LineageStats {
	stats := LineageStats{
		NodeCount:   len(nodes),
		EdgeCount:   len(edges),
		TenantCount: len(tenantIDs),
	}
	for _, edge := range edges {
		if edge.Status == "failed" {
			stats.FailedEdgeCount++
		}
		if edge.Status == "impacted" {
			stats.ImpactedEdgeCount++
		}
	}
	return stats
}

func jobIDsForLineage(jobs []domain.SyncJob) []string {
	ids := make([]string, 0, len(jobs))
	for _, job := range jobs {
		ids = append(ids, job.ID)
	}
	return ids
}

func matchLineageNode(nodes []LineageNode, keyword string) (LineageNode, bool) {
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	if keyword == "" {
		return LineageNode{}, false
	}
	for _, node := range nodes {
		if strings.EqualFold(node.ID, keyword) || strings.EqualFold(node.FullName, keyword) || strings.EqualFold(node.Table, keyword) {
			return node, true
		}
	}
	for _, node := range nodes {
		if strings.Contains(strings.ToLower(node.SearchText), keyword) {
			return node, true
		}
	}
	return LineageNode{}, false
}

func findLineageNode(nodes []LineageNode, id string) (LineageNode, bool) {
	for _, node := range nodes {
		if node.ID == id {
			return node, true
		}
	}
	return LineageNode{}, false
}

func lineageOverviewGroupID(node LineageNode) string {
	if node.Kind == "external" {
		return strings.ToLower(strings.Join(nonEmptyStrings("overview", "external", valueOrDefault(node.SourceID, node.Catalog), node.Database), ":"))
	}
	return strings.ToLower(strings.Join(nonEmptyStrings("overview", "lakehouse", valueOrDefault(node.Catalog, "lakehouse"), node.Database), ":"))
}

func lineageOverviewNode(node LineageNode, id string) *LineageNode {
	label := node.Database
	fullName := strings.Join(nonEmptyStrings(node.Catalog, node.Database), ".")
	if node.Kind == "external" {
		label = valueOrDefault(node.Database, valueOrDefault(node.SourceID, "外部数据源"))
		fullName = strings.Join(nonEmptyStrings(node.SourceID, node.Database), ".")
	}
	if label == "" {
		label = node.Label
	}
	if fullName == "" {
		fullName = label
	}
	return &LineageNode{
		ID:         id,
		Label:      label,
		FullName:   fullName,
		Catalog:    node.Catalog,
		Database:   node.Database,
		SourceID:   node.SourceID,
		Kind:       node.Kind,
		Status:     node.Status,
		SearchText: node.SearchText,
	}
}

func lineageOverviewEdgeLabel(edgeType string) string {
	switch edgeType {
	case "ingest":
		return "入湖"
	case "model":
		return "建模"
	case "export":
		return "出湖"
	case "external":
		return "外部"
	default:
		return "依赖"
	}
}

func lineageCacheKey(auth AuthContext, query LineageMapQuery) string {
	scope := auth.CurrentTenantID
	if lineageQueryIncludesAllTenants(query) {
		scope = "all"
	}
	return fmt.Sprintf("%s|%s|%s|%s|%s|%d", scope, query.Scope, query.Mode, query.NodeID, strings.ToLower(query.Query), query.Depth)
}

func (s *LineageService) cachedMap(key string) (LineageMap, bool) {
	s.cache.mu.Lock()
	defer s.cache.mu.Unlock()
	if s.cache.entries == nil {
		return LineageMap{}, false
	}
	entry, ok := s.cache.entries[key]
	if !ok || time.Now().After(entry.expiresAt) {
		return LineageMap{}, false
	}
	return entry.value, true
}

func (s *LineageService) storeCachedMap(key string, value LineageMap) {
	s.cache.mu.Lock()
	defer s.cache.mu.Unlock()
	if s.cache.entries == nil {
		s.cache.entries = make(map[string]lineageMapCacheEntry)
	}
	s.cache.entries[key] = lineageMapCacheEntry{
		value:     value,
		expiresAt: time.Now().Add(lineageMapCacheTTL),
	}
}

func (s *LineageService) invalidateCache() {
	s.cache.mu.Lock()
	defer s.cache.mu.Unlock()
	s.cache.entries = make(map[string]lineageMapCacheEntry)
}

func rebuildLineageBestEffort(lineage *LineageService, auth AuthContext, job domain.SyncJob, sql string) {
	if lineage == nil {
		return
	}
	_ = lineage.RebuildJob(auth, job, sql)
}

func deleteLineageBestEffort(lineage *LineageService, jobID string) {
	if lineage == nil {
		return
	}
	lineage.DeleteJob(jobID)
}

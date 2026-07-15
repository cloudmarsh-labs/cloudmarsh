package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func (s *ManualBackfillService) ListTargets(
	auth AuthContext,
	targetType domain.ManualBackfillTargetType,
	page int,
	pageSize int,
	filter ManualBackfillTargetFilter,
) (ManualBackfillTargetPage, error) {
	page, pageSize = normalizeManualBackfillTargetPage(page, pageSize)
	switch targetType {
	case domain.ManualBackfillTargetJob:
		rows, total, err := s.store.ListManualBackfillJobTargets(auth.CurrentTenantID, page, pageSize, filter.Query)
		if err != nil {
			return ManualBackfillTargetPage{}, err
		}
		items := make([]ManualBackfillTargetSummary, 0, len(rows))
		for _, row := range rows {
			items = append(items, manualBackfillJobTargetFromRow(row))
		}
		return ManualBackfillTargetPage{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
	case domain.ManualBackfillTargetDAG:
		rows, total, err := s.store.ListManualBackfillDAGTargets(auth.CurrentTenantID, page, pageSize, filter.Query)
		if err != nil {
			return ManualBackfillTargetPage{}, err
		}
		items := make([]ManualBackfillTargetSummary, 0, len(rows))
		for _, row := range rows {
			items = append(items, manualBackfillDAGTargetFromRow(row))
		}
		return ManualBackfillTargetPage{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
	default:
		return ManualBackfillTargetPage{}, errors.New("补数执行对象类型不合法")
	}
}

func (s *ManualBackfillService) GetTarget(
	auth AuthContext,
	targetType domain.ManualBackfillTargetType,
	id string,
) (ManualBackfillTargetView, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ManualBackfillTargetView{}, errors.New("请选择补数执行对象")
	}
	switch targetType {
	case domain.ManualBackfillTargetJob:
		job, err := s.store.GetJob(auth.CurrentTenantID, id)
		if err != nil {
			return ManualBackfillTargetView{}, err
		}
		if err := validateManualBackfillJob(job); err != nil {
			return ManualBackfillTargetView{}, err
		}
		return manualBackfillJobTarget(job, s.location), nil
	case domain.ManualBackfillTargetDAG:
		if s.dags == nil {
			return ManualBackfillTargetView{}, errors.New("DAG 服务未初始化")
		}
		workflow, err := s.dags.Get(auth, id)
		if err != nil {
			return ManualBackfillTargetView{}, err
		}
		if err := validateManualBackfillDAG(workflow); err != nil {
			return ManualBackfillTargetView{}, err
		}
		return manualBackfillDAGTarget(workflow, s.location), nil
	default:
		return ManualBackfillTargetView{}, errors.New("补数执行对象类型不合法")
	}
}

func validateManualBackfillJob(job domain.SyncJob) error {
	if job.Status != domain.JobStatusDraft &&
		job.Status != domain.JobStatusPublished &&
		job.Status != domain.JobStatusPaused {
		return fmt.Errorf("任务“%s”的状态不支持补数", job.Name)
	}
	if job.JobType != domain.JobTypeSQLSync {
		return fmt.Errorf("任务“%s”不是 Flink SQL 同步任务，不能用于补数", job.Name)
	}
	if job.SyncMode == domain.SyncModeCDC {
		return fmt.Errorf("任务“%s”为 CDC 常驻任务，不能用于手动补数", job.Name)
	}
	return nil
}

func validateManualBackfillDAG(workflow domain.DAGWorkflow) error {
	if workflow.Status != domain.DAGStatusActive {
		return errors.New("DAG 只有启用状态才允许补数")
	}
	if len(workflow.Nodes) == 0 {
		return errors.New("DAG 至少需要一个同步任务节点才能补数")
	}
	if len(workflow.Nodes)*manualBackfillMaxInstances > manualBackfillMaxDAGExecutions {
		return fmt.Errorf("DAG 节点数过多，单批次最多允许 %d 次节点运行", manualBackfillMaxDAGExecutions)
	}
	for _, node := range workflow.Nodes {
		if node.Job == nil {
			return errors.New("DAG 节点引用的同步任务不存在")
		}
		if err := validateManualBackfillJob(*node.Job); err != nil {
			return err
		}
	}
	_, err := topologicalDAGNodes(workflow.Nodes, workflow.Edges)
	return err
}

func manualBackfillJobTargetFromRow(row store.ManualBackfillJobTargetRow) ManualBackfillTargetSummary {
	return ManualBackfillTargetSummary{
		ID:          row.ID,
		Type:        domain.ManualBackfillTargetJob,
		Name:        row.Name,
		Description: manualBackfillJobDescription(row.SourceDatabase, row.SourceTable, row.TargetCatalog, row.TargetDatabase, row.TargetTable),
		TargetLabel: joinManualBackfillPath(row.TargetCatalog, row.TargetDatabase, row.TargetTable),
		NodeCount:   1,
	}
}

func manualBackfillDAGTargetFromRow(row store.ManualBackfillDAGTargetRow) ManualBackfillTargetSummary {
	return ManualBackfillTargetSummary{
		ID:          row.ID,
		Type:        domain.ManualBackfillTargetDAG,
		Name:        row.Name,
		Description: row.Description,
		TargetLabel: fmt.Sprintf("%d 个节点", row.NodeCount),
		NodeCount:   row.NodeCount,
	}
}

func manualBackfillJobTarget(job domain.SyncJob, location *time.Location) ManualBackfillTargetView {
	summary := ManualBackfillTargetSummary{
		ID:          job.ID,
		Type:        domain.ManualBackfillTargetJob,
		Name:        job.Name,
		Description: manualBackfillJobDescription(job.SourceDatabase, job.SourceTable, job.TargetCatalog, job.TargetDatabase, job.TargetTable),
		TargetLabel: joinManualBackfillPath(job.TargetCatalog, job.TargetDatabase, job.TargetTable),
		NodeCount:   1,
	}
	return ManualBackfillTargetView{
		ManualBackfillTargetSummary: summary,
		RuntimeVariables:            defaultManualBackfillRuntimeVariables(location),
	}
}

func manualBackfillDAGTarget(workflow domain.DAGWorkflow, location *time.Location) ManualBackfillTargetView {
	summary := ManualBackfillTargetSummary{
		ID:          workflow.ID,
		Type:        domain.ManualBackfillTargetDAG,
		Name:        workflow.Name,
		Description: workflow.Description,
		TargetLabel: fmt.Sprintf("%d 个节点", len(workflow.Nodes)),
		NodeCount:   len(workflow.Nodes),
	}
	return ManualBackfillTargetView{
		ManualBackfillTargetSummary: summary,
		RuntimeVariables:            defaultManualBackfillRuntimeVariables(location),
	}
}

func defaultManualBackfillRuntimeVariables(location *time.Location) map[string]string {
	if location == nil {
		location = currentBackfillTimeLocation()
	}
	now := time.Now().In(location)
	return buildBackfillRuntimeVariableSet(domain.BackfillSensorGranularityDay, now, now, location)
}

func manualBackfillTargetSnapshotForDAG(workflow domain.DAGWorkflow, location *time.Location) domain.ManualBackfillTargetSnapshot {
	return withManualBackfillDAGGraphSnapshot(
		manualBackfillTargetSnapshot(manualBackfillDAGTarget(workflow, location)),
		workflow,
	)
}

func withManualBackfillDAGGraphSnapshot(
	snapshot domain.ManualBackfillTargetSnapshot,
	workflow domain.DAGWorkflow,
) domain.ManualBackfillTargetSnapshot {
	snapshot.DAGNodes = snapshot.DAGNodes[:0]
	for _, node := range workflow.Nodes {
		snapshot.DAGNodes = append(snapshot.DAGNodes, domain.ManualBackfillDAGNodeSnapshot{ID: node.ID, JobID: node.JobID})
	}
	snapshot.DAGEdges = snapshot.DAGEdges[:0]
	for _, edge := range workflow.Edges {
		snapshot.DAGEdges = append(snapshot.DAGEdges, domain.ManualBackfillDAGEdgeSnapshot{
			ID:               edge.ID,
			UpstreamNodeID:   edge.UpstreamNodeID,
			DownstreamNodeID: edge.DownstreamNodeID,
		})
	}
	return snapshot
}

func manualBackfillTargetSnapshot(target ManualBackfillTargetView) domain.ManualBackfillTargetSnapshot {
	return domain.ManualBackfillTargetSnapshot{
		Name:        target.Name,
		Description: target.Description,
		TargetLabel: target.TargetLabel,
		NodeCount:   target.NodeCount,
	}
}

func normalizeManualBackfillTargetPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	return page, pageSize
}

func manualBackfillJobDescription(sourceDatabase, sourceTable, targetCatalog, targetDatabase, targetTable string) string {
	source := joinManualBackfillPath(sourceDatabase, sourceTable)
	target := joinManualBackfillPath(targetCatalog, targetDatabase, targetTable)
	if source == "" {
		return target
	}
	if target == "" {
		return source
	}
	return source + " -> " + target
}

func joinManualBackfillPath(values ...string) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	return strings.Join(parts, ".")
}

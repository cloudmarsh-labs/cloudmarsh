package store

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lakehouse-platform/backend/internal/domain"
)

var ErrDAGRunAlreadyRunning = errors.New("DAG 已有运行中的实例，请等待完成后再触发")

var dagWorkflowListColumns = []string{
	"id",
	"tenant_id",
	"resource_scope",
	"created_by",
	"name",
	"description",
	"status",
	"schedule",
	"created_at",
	"updated_at",
}

var dagRunSummaryColumns = []string{
	"id",
	"dag_id",
	"tenant_id",
	"resource_scope",
	"run_key",
	"status",
	"triggered_at",
	"started_at",
	"finished_at",
	"error_summary",
	"created_at",
	"updated_at",
}

func (r *Repository) ListDAGs(tenantID string) ([]domain.DAGWorkflow, error) {
	var workflows []domain.DAGWorkflow
	if err := applyResourceScope(r.db.Model(&domain.DAGWorkflow{}), tenantID).
		Where("clone_kind = ''").
		Select(dagWorkflowListColumns).
		Order("created_at desc").
		Find(&workflows).Error; err != nil {
		return nil, err
	}
	return workflows, nil
}

func (r *Repository) DAGSummariesByIDs(tenantID string, ids []string) (map[string]domain.DAGWorkflow, error) {
	result := make(map[string]domain.DAGWorkflow)
	if len(ids) == 0 {
		return result, nil
	}

	var workflows []domain.DAGWorkflow
	if err := applyResourceScope(r.db.Model(&domain.DAGWorkflow{}), tenantID).
		Select("id", "name", "status").
		Where("id IN ?", ids).
		Find(&workflows).Error; err != nil {
		return nil, err
	}
	for _, workflow := range workflows {
		result[workflow.ID] = workflow
	}
	return result, nil
}

func (r *Repository) ListDAGsPage(tenantID string, page int, pageSize int, query string) ([]domain.DAGWorkflow, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	base := applyDAGListFilter(applyResourceScope(r.db.Model(&domain.DAGWorkflow{}), tenantID), query)
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var workflows []domain.DAGWorkflow
	if err := applyDAGListFilter(applyResourceScope(r.db.Model(&domain.DAGWorkflow{}), tenantID), query).
		Select(dagWorkflowListColumns).
		Order("created_at desc").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&workflows).Error; err != nil {
		return nil, 0, err
	}
	return workflows, total, nil
}

func applyDAGListFilter(db *gorm.DB, query string) *gorm.DB {
	db = db.Where("clone_kind = ''")
	keyword := strings.TrimSpace(query)
	if keyword == "" {
		return db
	}
	like := "%" + keyword + "%"
	return db.Where(`(
		id ILIKE ? OR
		name ILIKE ? OR
		description ILIKE ? OR
		status ILIKE ? OR
		schedule::text ILIKE ? OR
		EXISTS (
			SELECT 1
			FROM dag_nodes
			WHERE dag_nodes.dag_id = dag_workflows.id
			  AND dag_nodes.job_id ILIKE ?
		)
	)`, like, like, like, like, like, like)
}

func (r *Repository) CreateDAG(workflow domain.DAGWorkflow) (domain.DAGWorkflow, error) {
	if err := r.db.Create(&workflow).Error; err != nil {
		return domain.DAGWorkflow{}, err
	}
	return workflow, nil
}

func (r *Repository) GetDAG(tenantID, id string) (domain.DAGWorkflow, error) {
	var workflow domain.DAGWorkflow
	if err := applyResourceScope(r.db.Model(&domain.DAGWorkflow{}), tenantID).
		First(&workflow, "id = ?", id).Error; err != nil {
		return domain.DAGWorkflow{}, normalizeNotFound(err, "dag")
	}
	return workflow, nil
}

func (r *Repository) FindDAGClone(
	tenantID string,
	sourceDAGID string,
	cloneKind string,
	name string,
) (*domain.DAGWorkflow, error) {
	var workflow domain.DAGWorkflow
	err := applyResourceScope(r.db.Model(&domain.DAGWorkflow{}), tenantID).
		Where("clone_source_dag_id = ? AND clone_kind = ? AND name = ?", strings.TrimSpace(sourceDAGID), strings.TrimSpace(cloneKind), strings.TrimSpace(name)).
		Order("updated_at DESC, created_at DESC, id DESC").
		First(&workflow).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &workflow, nil
}

func (r *Repository) UpdateDAG(workflow domain.DAGWorkflow) error {
	return normalizeNotFound(r.db.Save(&workflow).Error, "dag")
}

func (r *Repository) DeleteDAG(id string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("dag_id = ?", id).Delete(&domain.DAGEdge{}).Error; err != nil {
			return err
		}
		if err := tx.Where("dag_id = ?", id).Delete(&domain.DAGNode{}).Error; err != nil {
			return err
		}

		var runs []domain.DAGRun
		if err := tx.Where("dag_id = ?", id).Find(&runs).Error; err != nil {
			return err
		}
		runIDs := make([]string, 0, len(runs))
		for _, run := range runs {
			runIDs = append(runIDs, run.ID)
		}
		if len(runIDs) > 0 {
			if err := tx.Where("dag_run_id IN ?", runIDs).Delete(&domain.DAGNodeRun{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("dag_id = ?", id).Delete(&domain.DAGRun{}).Error; err != nil {
			return err
		}

		result := tx.Delete(&domain.DAGWorkflow{}, "id = ?", id)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (r *Repository) ListDAGNodes(tenantID, dagID string) ([]domain.DAGNode, error) {
	var nodes []domain.DAGNode
	if err := applyResourceScope(r.db.Model(&domain.DAGNode{}), tenantID).
		Where("dag_id = ?", dagID).
		Order("created_at asc").
		Find(&nodes).Error; err != nil {
		return nil, err
	}
	return nodes, nil
}

func (r *Repository) ListDAGEdges(tenantID, dagID string) ([]domain.DAGEdge, error) {
	var edges []domain.DAGEdge
	if err := applyResourceScope(r.db.Model(&domain.DAGEdge{}), tenantID).
		Where("dag_id = ?", dagID).
		Order("created_at asc").
		Find(&edges).Error; err != nil {
		return nil, err
	}
	return edges, nil
}

func (r *Repository) ReplaceDAGGraph(dagID string, nodes []domain.DAGNode, edges []domain.DAGEdge) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("dag_id = ?", dagID).Delete(&domain.DAGEdge{}).Error; err != nil {
			return err
		}
		if err := tx.Where("dag_id = ?", dagID).Delete(&domain.DAGNode{}).Error; err != nil {
			return err
		}
		if len(nodes) > 0 {
			if err := tx.Create(&nodes).Error; err != nil {
				return err
			}
		}
		if len(edges) > 0 {
			if err := tx.Create(&edges).Error; err != nil {
				return err
			}
		}
		return tx.Model(&domain.DAGWorkflow{}).Where("id = ?", dagID).Update("updated_at", gorm.Expr("NOW()")).Error
	})
}

func (r *Repository) SaveDAGRun(run domain.DAGRun) (domain.DAGRun, error) {
	if err := r.db.Save(&run).Error; err != nil {
		return domain.DAGRun{}, err
	}
	return run, nil
}

func (r *Repository) CreateDAGRunWithNodeRuns(run domain.DAGRun, nodeRuns []domain.DAGNodeRun) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var workflow domain.DAGWorkflow
		if err := applyResourceScope(tx.Clauses(clause.Locking{Strength: "UPDATE"}).Model(&domain.DAGWorkflow{}), run.TenantID).
			First(&workflow, "id = ?", run.DAGID).Error; err != nil {
			return err
		}
		var runningCount int64
		if err := applyResourceScope(tx.Model(&domain.DAGRun{}), run.TenantID).
			Where("dag_id = ? AND status = ?", run.DAGID, domain.DAGRunStatusRunning).
			Count(&runningCount).Error; err != nil {
			return err
		}
		if runningCount > 0 {
			return ErrDAGRunAlreadyRunning
		}
		if err := tx.Create(&run).Error; err != nil {
			return err
		}
		if len(nodeRuns) > 0 {
			if err := tx.Create(&nodeRuns).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repository) HasRunningDAGRunForDAG(tenantID, dagID string) (bool, error) {
	var count int64
	if err := applyResourceScope(r.db.Model(&domain.DAGRun{}), tenantID).
		Where("dag_id = ? AND status = ?", dagID, domain.DAGRunStatusRunning).
		Limit(1).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *Repository) GetRunningDAGRunForDAG(tenantID, dagID string) (*domain.DAGRun, error) {
	var run domain.DAGRun
	if err := applyResourceScope(r.db.Model(&domain.DAGRun{}), tenantID).
		Where("dag_id = ? AND status = ?", dagID, domain.DAGRunStatusRunning).
		Order("updated_at desc").
		Order("created_at desc").
		First(&run).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &run, nil
}

func (r *Repository) RestartDAGNodeRuns(tenantID, dagRunID string, nodeIDs []string, now time.Time, variables map[string]string) (domain.DAGRun, error) {
	if len(nodeIDs) == 0 {
		return domain.DAGRun{}, nil
	}
	var run domain.DAGRun
	if err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := applyResourceScope(tx.Clauses(clause.Locking{Strength: "UPDATE"}).Model(&domain.DAGRun{}), tenantID).
			Where("id = ? AND status = ?", dagRunID, domain.DAGRunStatusRunning).
			First(&run).Error; err != nil {
			return err
		}

		result := applyResourceScope(tx.Model(&domain.DAGNodeRun{}), tenantID).
			Where("dag_run_id = ? AND dag_node_id IN ?", run.ID, nodeIDs).
			Updates(map[string]any{
				"status":        domain.DAGNodeRunStatusPending,
				"job_run_id":    "",
				"started_at":    nil,
				"finished_at":   nil,
				"error_summary": "",
				"updated_at":    now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != int64(len(nodeIDs)) {
			return errors.New("DAG 运行记录缺少需要重跑的节点，请刷新后重试")
		}

		run.UpdatedAt = now
		runUpdates := map[string]any{
			"updated_at": now,
		}
		if len(variables) > 0 {
			runUpdates["run_variables"] = variables
			run.RunVariables = variables
		}
		return tx.Model(&domain.DAGRun{}).
			Where("id = ? AND status = ?", run.ID, domain.DAGRunStatusRunning).
			Updates(runUpdates).Error
	}); err != nil {
		return domain.DAGRun{}, err
	}
	return run, nil
}

func (r *Repository) FinishRunningDAGRun(run domain.DAGRun) (domain.DAGRun, bool, error) {
	tx := applyResourceScope(r.db.Model(&domain.DAGRun{}), run.TenantID).
		Where("id = ? AND status = ?", run.ID, domain.DAGRunStatusRunning).
		Updates(map[string]any{
			"status":        run.Status,
			"finished_at":   run.FinishedAt,
			"error_summary": run.ErrorSummary,
			"updated_at":    run.UpdatedAt,
		})
	if tx.Error != nil {
		return domain.DAGRun{}, false, tx.Error
	}
	if tx.RowsAffected == 0 {
		return domain.DAGRun{}, false, nil
	}

	var saved domain.DAGRun
	if err := applyResourceScope(r.db.Model(&domain.DAGRun{}), run.TenantID).
		First(&saved, "id = ?", run.ID).Error; err != nil {
		return domain.DAGRun{}, false, err
	}
	return saved, true, nil
}

func (r *Repository) ListRunningDAGRuns(limit int) ([]domain.DAGRun, error) {
	if limit <= 0 {
		limit = 50
	}
	var runs []domain.DAGRun
	if err := r.db.Model(&domain.DAGRun{}).
		Where("status = ?", domain.DAGRunStatusRunning).
		Order("updated_at asc").
		Limit(limit).
		Find(&runs).Error; err != nil {
		return nil, err
	}
	return runs, nil
}

func (r *Repository) ListRunningDAGRunsAfterID(afterID string, limit int) ([]domain.DAGRun, error) {
	if limit <= 0 {
		limit = 100
	}
	query := r.db.Model(&domain.DAGRun{}).
		Where("status = ?", domain.DAGRunStatusRunning)
	if strings.TrimSpace(afterID) != "" {
		query = query.Where("id > ?", afterID)
	}

	var runs []domain.DAGRun
	if err := query.Order("id ASC").Limit(limit).Find(&runs).Error; err != nil {
		return nil, err
	}
	return runs, nil
}

func (r *Repository) TouchRunningDAGRun(tenantID, id string, now time.Time) error {
	return applyResourceScope(r.db.Model(&domain.DAGRun{}), tenantID).
		Where("id = ? AND status = ?", id, domain.DAGRunStatusRunning).
		Update("updated_at", now).Error
}

func (r *Repository) ListRunningDAGRunsByJobID(tenantID, jobID string) ([]domain.DAGRun, error) {
	var runs []domain.DAGRun
	query := r.db.Model(&domain.DAGRun{}).
		Select("DISTINCT dag_runs.*").
		Joins("JOIN dag_node_runs ON dag_node_runs.dag_run_id = dag_runs.id").
		Where("dag_runs.status = ?", domain.DAGRunStatusRunning).
		Where("dag_node_runs.job_id = ?", jobID).
		Where("dag_node_runs.status IN ?", []domain.DAGNodeRunStatus{
			domain.DAGNodeRunStatusPending,
			domain.DAGNodeRunStatusRunning,
		})
	query = applyQualifiedResourceScope(query, "dag_runs", tenantID)
	query = applyQualifiedResourceScope(query, "dag_node_runs", tenantID)
	if err := query.Order("dag_runs.updated_at asc").Find(&runs).Error; err != nil {
		return nil, err
	}
	return runs, nil
}

func (r *Repository) SaveDAGNodeRun(run domain.DAGNodeRun) (domain.DAGNodeRun, error) {
	if err := r.db.Save(&run).Error; err != nil {
		return domain.DAGNodeRun{}, err
	}
	return run, nil
}

func (r *Repository) FailActiveDAGNodeRunsForJob(tenantID, dagRunID, jobID, reason string, now time.Time) (int64, error) {
	tx := applyResourceScope(r.db.Model(&domain.DAGNodeRun{}), tenantID).
		Where("dag_run_id = ? AND job_id = ?", dagRunID, jobID).
		Where("status IN ?", []domain.DAGNodeRunStatus{
			domain.DAGNodeRunStatusPending,
			domain.DAGNodeRunStatusRunning,
		}).
		Updates(map[string]any{
			"status":        domain.DAGNodeRunStatusFailed,
			"finished_at":   now,
			"error_summary": reason,
			"updated_at":    now,
		})
	if tx.Error != nil {
		return 0, tx.Error
	}
	return tx.RowsAffected, nil
}

func (r *Repository) ClaimPendingDAGNodeRun(tenantID, id string, now time.Time) (domain.DAGNodeRun, bool, error) {
	tx := applyResourceScope(r.db.Model(&domain.DAGNodeRun{}), tenantID).
		Where("id = ? AND status = ?", id, domain.DAGNodeRunStatusPending).
		Updates(map[string]any{
			"status":     domain.DAGNodeRunStatusRunning,
			"started_at": now,
			"updated_at": now,
		})
	if tx.Error != nil {
		return domain.DAGNodeRun{}, false, tx.Error
	}
	if tx.RowsAffected == 0 {
		return domain.DAGNodeRun{}, false, nil
	}

	var run domain.DAGNodeRun
	if err := applyResourceScope(r.db.Model(&domain.DAGNodeRun{}), tenantID).
		First(&run, "id = ?", id).Error; err != nil {
		return domain.DAGNodeRun{}, false, err
	}
	return run, true, nil
}

func (r *Repository) BindRunningDAGNodeRun(
	tenantID string,
	id string,
	jobRunID string,
	now time.Time,
) (domain.DAGNodeRun, bool, error) {
	tx := applyResourceScope(r.db.Model(&domain.DAGNodeRun{}), tenantID).
		Where("id = ? AND status = ? AND COALESCE(job_run_id, '') = ''", id, domain.DAGNodeRunStatusRunning).
		Updates(map[string]any{
			"job_run_id": jobRunID,
			"updated_at": now,
		})
	if tx.Error != nil {
		return domain.DAGNodeRun{}, false, tx.Error
	}
	if tx.RowsAffected == 0 {
		return domain.DAGNodeRun{}, false, nil
	}

	var run domain.DAGNodeRun
	if err := applyResourceScope(r.db.Model(&domain.DAGNodeRun{}), tenantID).
		First(&run, "id = ?", id).Error; err != nil {
		return domain.DAGNodeRun{}, false, err
	}
	return run, true, nil
}

func (r *Repository) ResetRunningDAGNodeRunForRetry(
	tenantID string,
	id string,
	expectedJobRunID string,
	now time.Time,
) (domain.DAGNodeRun, bool, error) {
	tx := applyResourceScope(r.db.Model(&domain.DAGNodeRun{}), tenantID).
		Where("id = ? AND status = ? AND COALESCE(job_run_id, '') = ?", id, domain.DAGNodeRunStatusRunning, strings.TrimSpace(expectedJobRunID)).
		Updates(map[string]any{
			"status":        domain.DAGNodeRunStatusPending,
			"job_run_id":    "",
			"started_at":    nil,
			"finished_at":   nil,
			"error_summary": "",
			"updated_at":    now,
		})
	if tx.Error != nil {
		return domain.DAGNodeRun{}, false, tx.Error
	}
	if tx.RowsAffected == 0 {
		return domain.DAGNodeRun{}, false, nil
	}

	var run domain.DAGNodeRun
	if err := applyResourceScope(r.db.Model(&domain.DAGNodeRun{}), tenantID).
		First(&run, "id = ?", id).Error; err != nil {
		return domain.DAGNodeRun{}, false, err
	}
	return run, true, nil
}

func (r *Repository) LatestDAGRunsByDAGIDs(tenantID string, dagIDs []string) (map[string]domain.DAGRun, error) {
	result := make(map[string]domain.DAGRun)
	if len(dagIDs) == 0 {
		return result, nil
	}

	var runs []domain.DAGRun
	if err := applyResourceScope(r.db.Model(&domain.DAGRun{}), tenantID).
		Select(dagRunSummaryColumns).
		Where("dag_id IN ?", dagIDs).
		Order("dag_id asc").
		Order("triggered_at desc").
		Order("created_at desc").
		Find(&runs).Error; err != nil {
		return nil, err
	}
	for _, run := range runs {
		if _, exists := result[run.DAGID]; exists {
			continue
		}
		result[run.DAGID] = run
	}
	return result, nil
}

func (r *Repository) GetDAGRunByID(tenantID, id string) (*domain.DAGRun, error) {
	var run domain.DAGRun
	if err := applyResourceScope(r.db.Model(&domain.DAGRun{}), tenantID).
		First(&run, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &run, nil
}

func (r *Repository) ListDAGNodeRuns(tenantID, dagRunID string) ([]domain.DAGNodeRun, error) {
	var runs []domain.DAGNodeRun
	if err := applyResourceScope(r.db.Model(&domain.DAGNodeRun{}), tenantID).
		Where("dag_run_id = ?", dagRunID).
		Order("created_at asc").
		Find(&runs).Error; err != nil {
		return nil, err
	}
	return runs, nil
}

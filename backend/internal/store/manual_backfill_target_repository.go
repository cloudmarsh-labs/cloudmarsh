package store

import (
	"strings"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

var manualBackfillSelectableJobStatuses = []domain.JobStatus{
	domain.JobStatusDraft,
	domain.JobStatusPublished,
	domain.JobStatusPaused,
}

type ManualBackfillJobTargetRow struct {
	ID             string
	Name           string
	SourceDatabase string
	SourceTable    string
	TargetCatalog  string
	TargetDatabase string
	TargetTable    string
}

type ManualBackfillDAGTargetRow struct {
	ID          string
	Name        string
	Description string
	NodeCount   int
}

func (r *Repository) ListManualBackfillJobTargets(
	tenantID string,
	page int,
	pageSize int,
	query string,
) ([]ManualBackfillJobTargetRow, int64, error) {
	base := applyManualBackfillJobTargetFilter(
		applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID),
		query,
	)
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []ManualBackfillJobTargetRow
	if err := applyManualBackfillJobTargetFilter(
		applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID),
		query,
	).
		Select("id, name, source_database, source_table, target_catalog, target_database, target_table").
		Order("updated_at DESC, id DESC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func applyManualBackfillJobTargetFilter(db *gorm.DB, query string) *gorm.DB {
	db = db.
		Where("status IN ?", manualBackfillSelectableJobStatuses).
		Where("clone_kind = ''").
		Where("job_type = ?", domain.JobTypeSQLSync).
		Where("sync_mode <> ?", domain.SyncModeCDC)
	if keyword := strings.TrimSpace(query); keyword != "" {
		like := "%" + keyword + "%"
		db = db.Where(`(
			id ILIKE ? OR name ILIKE ? OR source_database ILIKE ? OR source_table ILIKE ? OR
			target_catalog ILIKE ? OR target_database ILIKE ? OR target_table ILIKE ?
		)`, like, like, like, like, like, like, like)
	}
	return db
}

func (r *Repository) ListManualBackfillDAGTargets(
	tenantID string,
	page int,
	pageSize int,
	query string,
) ([]ManualBackfillDAGTargetRow, int64, error) {
	base := applyManualBackfillDAGTargetFilter(
		applyResourceScope(r.db.Model(&domain.DAGWorkflow{}), tenantID),
		query,
	)
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []ManualBackfillDAGTargetRow
	if err := applyManualBackfillDAGTargetFilter(
		applyResourceScope(r.db.Model(&domain.DAGWorkflow{}), tenantID),
		query,
	).
		Select(`dag_workflows.id, dag_workflows.name, dag_workflows.description,
				(SELECT COUNT(*) FROM dag_nodes WHERE dag_nodes.dag_id = dag_workflows.id) AS node_count`).
		Order("dag_workflows.updated_at DESC, dag_workflows.id DESC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func applyManualBackfillDAGTargetFilter(db *gorm.DB, query string) *gorm.DB {
	db = db.
		Where("dag_workflows.clone_kind = ''").
		Where("dag_workflows.status = ?", domain.DAGStatusActive).
		Where("EXISTS (SELECT 1 FROM dag_nodes WHERE dag_nodes.dag_id = dag_workflows.id)").
		Where(`NOT EXISTS (
			SELECT 1
			FROM dag_nodes
			LEFT JOIN sync_jobs ON sync_jobs.id = dag_nodes.job_id
			WHERE dag_nodes.dag_id = dag_workflows.id
			  AND (
				sync_jobs.id IS NULL OR
				sync_jobs.clone_kind <> '' OR
				sync_jobs.status NOT IN ? OR
				sync_jobs.job_type <> ? OR
					sync_jobs.sync_mode = ?
			  )
		)`, manualBackfillSelectableJobStatuses, domain.JobTypeSQLSync, domain.SyncModeCDC)
	if keyword := strings.TrimSpace(query); keyword != "" {
		like := "%" + keyword + "%"
		db = db.Where("(dag_workflows.id ILIKE ? OR dag_workflows.name ILIKE ? OR dag_workflows.description ILIKE ?)", like, like, like)
	}
	return db
}

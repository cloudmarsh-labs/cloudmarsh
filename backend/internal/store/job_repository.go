package store

import (
	"errors"
	"strings"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

type JobListFilter struct {
	Query                 string
	SyncMode              domain.SyncMode
	LastRunStatus         domain.JobRunStatus
	IncludeBackfillClones bool
}

var jobListColumns = []string{
	"id",
	"tenant_id",
	"resource_scope",
	"created_by",
	"job_type",
	"creation_purpose",
	"name",
	"runtime_name",
	"clone_source_job_id",
	"clone_kind",
	"source_id",
	"source_table_id",
	"source_catalog",
	"source_database",
	"source_table",
	"target_source_id",
	"target_catalog",
	"target_database",
	"target_table",
	"sync_mode",
	"sql_mode",
	"status",
	"schedule",
	"resources",
	"incremental",
	"cdc",
	"component_metrics_enabled",
	"created_at",
	"updated_at",
}

// Keep list projections lightweight. Only the metrics bit is exposed, never
// the deployment override that determines it.
func jobListColumnsWithCDCMetrics(defaults []bool) []string {
	if len(defaults) == 0 {
		return jobListColumns
	}
	fallback := "FALSE"
	if defaults[0] {
		fallback = "TRUE"
	}
	columns := append([]string(nil), jobListColumns...)
	for i, col := range columns {
		if col == "component_metrics_enabled" {
			columns[i] = "CASE WHEN job_type <> 'cdc_yaml' THEN component_metrics_enabled " +
				"WHEN COALESCE(flink_deployment_override, '') !~ '[^[:space:]]' THEN " + fallback +
				" ELSE strpos(flink_deployment_override, 'metrics.reporter.prom.factory.class') > 0 END AS component_metrics_enabled"
			break
		}
	}
	return columns
}

func (r *Repository) ListJobs(tenantID string, cdcMetricsDefault ...bool) ([]domain.SyncJob, error) {
	var jobs []domain.SyncJob
	if err := applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID).
		Where("clone_kind = ''").
		Select(jobListColumnsWithCDCMetrics(cdcMetricsDefault)).
		Order("created_at desc").
		Find(&jobs).Error; err != nil {
		return nil, err
	}
	return jobs, nil
}

func (r *Repository) JobSummariesByIDs(tenantID string, ids []string) (map[string]domain.SyncJob, error) {
	result := make(map[string]domain.SyncJob)
	if len(ids) == 0 {
		return result, nil
	}

	var jobs []domain.SyncJob
	if err := applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID).
		Select("id", "name", "runtime_name", "status").
		Where("id IN ?", ids).
		Find(&jobs).Error; err != nil {
		return nil, err
	}
	for _, job := range jobs {
		result[job.ID] = job
	}
	return result, nil
}

func (r *Repository) ListJobsPage(tenantID string, page int, pageSize int, filter JobListFilter, cdcMetricsDefault ...bool) ([]domain.SyncJob, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	query := applyJobListFilter(applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID), filter)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var jobs []domain.SyncJob
	if err := applyJobListFilter(applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID), filter).
		Select(jobListColumnsWithCDCMetrics(cdcMetricsDefault)).
		Order("created_at desc").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&jobs).Error; err != nil {
		return nil, 0, err
	}
	return jobs, total, nil
}

func (r *Repository) GetJobForRunSync(jobID string) (*domain.SyncJob, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return nil, nil
	}
	var job domain.SyncJob
	err := r.db.Model(&domain.SyncJob{}).
		Preload("CDCYAMLConfig").
		Where("id = ?", jobID).
		First(&job).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (r *Repository) FindJobClone(
	tenantID string,
	sourceJobID string,
	cloneKind string,
	name string,
) (*domain.SyncJob, error) {
	var job domain.SyncJob
	err := applyResourceScope(r.db.Model(&domain.SyncJob{}).Preload("CDCYAMLConfig"), tenantID).
		Where("clone_source_job_id = ? AND clone_kind = ? AND name = ?", strings.TrimSpace(sourceJobID), strings.TrimSpace(cloneKind), strings.TrimSpace(name)).
		Order("updated_at DESC, created_at DESC, id DESC").
		First(&job).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (r *Repository) ListPublishedJobsWithAcceleration() ([]domain.SyncJob, error) {
	var jobs []domain.SyncJob
	if err := r.db.Model(&domain.SyncJob{}).
		Preload("CDCYAMLConfig").
		Joins("JOIN job_acceleration_configs ON job_acceleration_configs.job_id = sync_jobs.id").
		Where("sync_jobs.status = ?", domain.JobStatusPublished).
		Where("job_acceleration_configs.enabled = ?", true).
		Order("sync_jobs.updated_at desc").
		Find(&jobs).Error; err != nil {
		return nil, err
	}
	return jobs, nil
}

func (r *Repository) FindAccelerationJobBySourceTable(tenantID string, catalog string, database string, table string) (domain.SyncJob, error) {
	var job domain.SyncJob
	err := applyResourceScope(r.db.Model(&domain.SyncJob{}).Preload("CDCYAMLConfig"), tenantID).
		Where("job_type = ?", domain.JobTypeAcceleration).
		Where("source_id = ?", domain.LakehouseSourceID).
		Where("source_catalog = ? AND source_database = ? AND source_table = ?", catalog, database, table).
		Order("updated_at DESC").
		Order("created_at DESC").
		First(&job).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return domain.SyncJob{}, normalizeNotFound(err, "job")
		}
		return domain.SyncJob{}, err
	}
	return job, nil
}

func (r *Repository) ListAccelerationJobsBySourceTableOrEmptyCatalog(tenantID string, catalog string, database string, table string) ([]domain.SyncJob, error) {
	var jobs []domain.SyncJob
	query := applyResourceScope(r.db.Model(&domain.SyncJob{}).Preload("CDCYAMLConfig"), tenantID).
		Where("job_type = ?", domain.JobTypeAcceleration).
		Where("source_id = ?", domain.LakehouseSourceID).
		Where("source_database = ? AND source_table = ?", database, table)
	if strings.TrimSpace(catalog) != "" {
		query = query.Where("(source_catalog = ? OR COALESCE(source_catalog, '') = '')", catalog)
	}
	if err := query.
		Order("updated_at DESC").
		Order("created_at DESC").
		Find(&jobs).Error; err != nil {
		return nil, err
	}
	return jobs, nil
}

func (r *Repository) FindPrimaryJobByLakehouseTarget(tenantID string, catalog string, database string, table string) (domain.SyncJob, error) {
	var job domain.SyncJob
	err := applyResourceScope(r.db.Model(&domain.SyncJob{}).Preload("CDCYAMLConfig"), tenantID).
		Where("clone_kind = ''").
		Where("job_type <> ?", domain.JobTypeAcceleration).
		Where("target_source_id = ?", domain.LakehouseSourceID).
		Where("target_catalog = ? AND target_database = ? AND target_table = ?", catalog, database, table).
		Order("CASE WHEN status = 'published' THEN 0 WHEN status = 'deploying' THEN 1 ELSE 2 END").
		Order("updated_at DESC").
		Order("created_at DESC").
		First(&job).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return domain.SyncJob{}, normalizeNotFound(err, "job")
		}
		return domain.SyncJob{}, err
	}
	return job, nil
}

func applyJobListFilter(db *gorm.DB, filter JobListFilter) *gorm.DB {
	if !filter.IncludeBackfillClones {
		db = db.Where("clone_kind = ''")
	}
	keyword := strings.TrimSpace(filter.Query)
	if keyword != "" {
		like := "%" + keyword + "%"
		db = db.Where(
			`(id ILIKE ? OR name ILIKE ? OR job_type ILIKE ? OR source_catalog ILIKE ? OR source_database ILIKE ? OR source_table ILIKE ? OR target_catalog ILIKE ? OR target_database ILIKE ? OR target_table ILIKE ?)`,
			like, like, like, like, like, like, like, like, like,
		)
	}

	if filter.LastRunStatus != "" {
		db = db.Where(
			`EXISTS (
				SELECT 1
				FROM job_runs latest_run
				WHERE latest_run.job_id = sync_jobs.id
				  AND latest_run.status = ?
				  AND latest_run.id = (
					SELECT candidate.id
					FROM job_runs candidate
					WHERE candidate.job_id = sync_jobs.id
					ORDER BY candidate.triggered_at DESC, candidate.updated_at DESC, candidate.created_at DESC, candidate.id DESC
					LIMIT 1
				  )
			)`,
			filter.LastRunStatus,
		)
	}

	if filter.SyncMode != "" {
		db = db.Where("sync_mode = ?", filter.SyncMode)
	}

	return db
}

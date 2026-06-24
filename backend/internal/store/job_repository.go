package store

import (
	"strings"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

type JobListFilter struct {
	Query         string
	LastRunStatus domain.JobRunStatus
}

func (r *Repository) ListJobs(tenantID string) ([]domain.SyncJob, error) {
	var jobs []domain.SyncJob
	if err := applyResourceScope(r.db.Model(&domain.SyncJob{}).Preload("CDCYAMLConfig"), tenantID).
		Order("created_at desc").
		Find(&jobs).Error; err != nil {
		return nil, err
	}
	return jobs, nil
}

func (r *Repository) ListJobsPage(tenantID string, page int, pageSize int, filter JobListFilter) ([]domain.SyncJob, int64, error) {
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
	if err := applyJobListFilter(applyResourceScope(r.db.Model(&domain.SyncJob{}).Preload("CDCYAMLConfig"), tenantID), filter).
		Order("created_at desc").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&jobs).Error; err != nil {
		return nil, 0, err
	}
	return jobs, total, nil
}

func (r *Repository) ListJobsForRunSync() ([]domain.SyncJob, error) {
	var jobs []domain.SyncJob
	if err := r.db.Model(&domain.SyncJob{}).Preload("CDCYAMLConfig").
		Where("status = ?", domain.JobStatusPublished).
		Order("updated_at desc").
		Find(&jobs).Error; err != nil {
		return nil, err
	}
	return jobs, nil
}

func applyJobListFilter(db *gorm.DB, filter JobListFilter) *gorm.DB {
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
					ORDER BY candidate.triggered_at DESC, candidate.created_at DESC
					LIMIT 1
				  )
			)`,
			filter.LastRunStatus,
		)
	}

	return db
}

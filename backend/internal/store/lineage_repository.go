package store

import (
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (r *Repository) ListLineageJobs(tenantID string, includeAllTenants bool) ([]domain.SyncJob, error) {
	var jobs []domain.SyncJob
	query := r.db.Model(&domain.SyncJob{})
	if !includeAllTenants {
		query = applyResourceScope(query, tenantID)
	}
	if err := query.Order("tenant_id asc").Order("created_at desc").Find(&jobs).Error; err != nil {
		return nil, err
	}
	return jobs, nil
}

func (r *Repository) LatestLineageJobRuns(jobIDs []string, includeAllTenants bool, tenantID string) (map[string]domain.JobRun, error) {
	result := make(map[string]domain.JobRun)
	if len(jobIDs) == 0 {
		return result, nil
	}

	query := r.db.Model(&domain.JobRun{}).Where("job_id IN ?", jobIDs)
	if !includeAllTenants {
		query = applyResourceScope(query, tenantID)
	}

	var runs []domain.JobRun
	if err := query.
		Order("job_id asc").
		Order("triggered_at desc").
		Order("created_at desc").
		Find(&runs).Error; err != nil {
		return nil, err
	}

	for _, run := range runs {
		if _, exists := result[run.JobID]; exists {
			continue
		}
		result[run.JobID] = run
	}
	return result, nil
}

func (r *Repository) LatestLineageJobReleases(jobIDs []string, includeAllTenants bool, tenantID string) (map[string]domain.JobRelease, error) {
	result := make(map[string]domain.JobRelease)
	if len(jobIDs) == 0 {
		return result, nil
	}

	query := r.db.Model(&domain.JobRelease{}).Where("job_id IN ?", jobIDs)
	if !includeAllTenants {
		query = applyResourceScope(query, tenantID)
	}

	var releases []domain.JobRelease
	if err := query.
		Order("job_id asc").
		Order("version desc").
		Order("created_at desc").
		Find(&releases).Error; err != nil {
		return nil, err
	}

	for _, release := range releases {
		if _, exists := result[release.JobID]; exists {
			continue
		}
		result[release.JobID] = release
	}
	return result, nil
}

func (r *Repository) ListLineageTables(sourceIDs []string, tenantID string, includeAllTenants bool) ([]domain.SourceTable, error) {
	sourceIDs = uniqueNonEmptyStrings(sourceIDs)
	if len(sourceIDs) == 0 {
		return []domain.SourceTable{}, nil
	}

	var tables []domain.SourceTable
	query := r.db.Model(&domain.SourceTable{}).Where("source_id IN ?", sourceIDs)
	if !includeAllTenants {
		query = applyUsableSourceScope(query, tenantID)
	}
	if err := query.
		Order("source_id asc").
		Order("database_name asc").
		Order("table_name asc").
		Find(&tables).Error; err != nil {
		return nil, err
	}
	return tables, nil
}

func uniqueNonEmptyStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

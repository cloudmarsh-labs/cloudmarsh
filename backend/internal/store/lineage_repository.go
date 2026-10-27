package store

import (
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lakehouse-platform/backend/internal/domain"
)

var lineageJobColumns = []string{
	"id",
	"tenant_id",
	"resource_scope",
	"created_by",
	"job_type",
	"name",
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
	"sql_override",
	"created_at",
	"updated_at",
}

var lineageReleaseColumns = []string{
	"id",
	"job_id",
	"tenant_id",
	"resource_scope",
	"version",
	"sql",
	"created_at",
}

func (r *Repository) ListLineageJobs(tenantID string, includeAllTenants bool) ([]domain.SyncJob, error) {
	var jobs []domain.SyncJob
	query := r.db.Model(&domain.SyncJob{}).Where("clone_kind = ''")
	if !includeAllTenants {
		query = applyResourceScope(query, tenantID)
	}
	if err := query.Select(lineageJobColumns).Order("tenant_id asc").Order("created_at desc").Find(&jobs).Error; err != nil {
		return nil, err
	}
	return jobs, nil
}

func (r *Repository) ReplaceLineageForJob(build domain.LineageJobBuildRecord, nodes []domain.LineageNodeRecord, edges []domain.LineageEdgeRecord) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("job_id = ?", build.JobID).Delete(&domain.LineageEdgeRecord{}).Error; err != nil {
			return err
		}
		if len(nodes) > 0 {
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "id"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"tenant_id",
					"resource_scope",
					"label",
					"full_name",
					"catalog",
					"database",
					"table",
					"source_id",
					"kind",
					"search_text",
					"updated_at",
				}),
			}).Create(&nodes).Error; err != nil {
				return err
			}
		}
		if len(edges) > 0 {
			if err := tx.Create(&edges).Error; err != nil {
				return err
			}
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "job_id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"tenant_id",
				"resource_scope",
				"sql_hash",
				"parser_version",
				"edge_count",
				"built_at",
				"updated_at",
			}),
		}).Create(&build).Error; err != nil {
			return err
		}
		return deleteOrphanLineageNodes(tx)
	})
}

func (r *Repository) DeleteLineageForJob(jobID string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("job_id = ?", jobID).Delete(&domain.LineageEdgeRecord{}).Error; err != nil {
			return err
		}
		if err := tx.Where("job_id = ?", jobID).Delete(&domain.LineageJobBuildRecord{}).Error; err != nil {
			return err
		}
		return deleteOrphanLineageNodes(tx)
	})
}

func (r *Repository) ListLineageBuildRecords(tenantID string, includeAllTenants bool) ([]domain.LineageJobBuildRecord, error) {
	var builds []domain.LineageJobBuildRecord
	query := r.db.Model(&domain.LineageJobBuildRecord{})
	if !includeAllTenants {
		query = applyResourceScope(query, tenantID)
	}
	if err := query.Find(&builds).Error; err != nil {
		return nil, err
	}
	return builds, nil
}

func (r *Repository) UpdateLineageJobRunStatus(job domain.SyncJob, run domain.JobRun) error {
	// A run status can be reconciled after a newer run already finished.
	// Only the latest run is allowed to change the job's lineage status.
	latest, err := r.GetLatestJobRunForJob(job.ID)
	if err != nil {
		return err
	}
	if latest == nil || latest.ID != run.ID {
		return nil
	}

	status := "normal"
	if run.Status == domain.JobRunStatusFailed {
		status = "failed"
	}
	return r.db.Model(&domain.LineageEdgeRecord{}).
		Where("job_id = ?", job.ID).
		Updates(map[string]any{
			"status":          status,
			"last_run_status": run.Status,
			"error_summary":   strings.TrimSpace(run.ErrorSummary),
			"updated_at":      run.UpdatedAt,
		}).Error
}

func (r *Repository) ListLineageGraphRecords(tenantID string, includeAllTenants bool) ([]domain.LineageNodeRecord, []domain.LineageEdgeRecord, error) {
	var edges []domain.LineageEdgeRecord
	edgeQuery := r.db.Model(&domain.LineageEdgeRecord{})
	if !includeAllTenants {
		edgeQuery = applyResourceScope(edgeQuery, tenantID)
	}
	if err := edgeQuery.Order("updated_at desc").Find(&edges).Error; err != nil {
		return nil, nil, err
	}

	nodeIDs := make([]string, 0, len(edges)*2)
	for _, edge := range edges {
		nodeIDs = append(nodeIDs, edge.SourceNodeID, edge.TargetNodeID)
	}
	nodeIDs = uniqueNonEmptyStrings(nodeIDs)
	if len(nodeIDs) == 0 {
		return []domain.LineageNodeRecord{}, edges, nil
	}

	var nodes []domain.LineageNodeRecord
	if err := r.db.Model(&domain.LineageNodeRecord{}).
		Where("id IN ?", nodeIDs).
		Find(&nodes).Error; err != nil {
		return nil, nil, err
	}
	return nodes, edges, nil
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
		Select(lineageReleaseColumns).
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

func deleteOrphanLineageNodes(tx *gorm.DB) error {
	return tx.Where(
		"NOT EXISTS (?) AND NOT EXISTS (?)",
		tx.Model(&domain.LineageEdgeRecord{}).
			Select("1").
			Where("lineage_edge_records.source_node_id = lineage_node_records.id"),
		tx.Model(&domain.LineageEdgeRecord{}).
			Select("1").
			Where("lineage_edge_records.target_node_id = lineage_node_records.id"),
	).Delete(&domain.LineageNodeRecord{}).Error
}

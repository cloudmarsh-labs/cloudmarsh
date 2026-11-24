package store

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lakehouse-platform/backend/internal/domain"
)

const (
	maxJobReleaseHistory = 10
	maxJobRunHistory     = 20
)

var jobReleaseListColumns = []string{
	"id",
	"job_id",
	"tenant_id",
	"resource_scope",
	"created_by",
	"version",
	"created_at",
}

var jobRunSummaryColumns = []string{
	"id",
	"job_id",
	"tenant_id",
	"resource_scope",
	"run_key",
	"status",
	"triggered_at",
	"started_at",
	"finished_at",
	"flink_job_id",
	"flink_job_name",
	"kubernetes_job_name",
	"error_summary",
	"created_at",
	"updated_at",
}

var sourceListColumns = []string{
	"id",
	"tenant_id",
	"resource_scope",
	"created_by",
	"name",
	"type",
	"protocol",
	"host",
	"port",
	"database_name",
	"discovered_databases",
	"brokers",
	"topic",
	"consumer_group",
	"security_protocol",
	"status",
	"last_tested_at",
	"created_at",
	"updated_at",
}

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateUser(user domain.AppUser) (domain.AppUser, error) {
	if err := r.db.Create(&user).Error; err != nil {
		return domain.AppUser{}, err
	}
	return user, nil
}

func (r *Repository) UpdateUser(user domain.AppUser) error {
	return normalizeNotFound(r.db.Save(&user).Error, "user")
}

func (r *Repository) DeleteUser(userID string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&domain.UserTenantMembership{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&domain.UserPermissionGroup{}).Error; err != nil {
			return err
		}

		result := tx.Delete(&domain.AppUser{}, "id = ?", userID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (r *Repository) GetUserByUsername(username string) (domain.AppUser, error) {
	var user domain.AppUser
	if err := r.db.First(&user, "username = ?", username).Error; err != nil {
		return domain.AppUser{}, normalizeNotFound(err, "user")
	}
	return user, nil
}

func (r *Repository) GetUserByID(id string) (domain.AppUser, error) {
	var user domain.AppUser
	if err := r.db.First(&user, "id = ?", id).Error; err != nil {
		return domain.AppUser{}, normalizeNotFound(err, "user")
	}
	return user, nil
}

func (r *Repository) EnsureTenant(tenant domain.Tenant) (domain.Tenant, error) {
	existing, err := r.GetTenant(tenant.ID)
	if err == nil {
		existing.Code = tenant.Code
		existing.Name = tenant.Name
		existing.Description = tenant.Description
		existing.BuiltIn = tenant.BuiltIn
		existing.UpdatedAt = time.Now()
		return existing, r.db.Save(&existing).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) && err.Error() != "tenant not found" {
		return domain.Tenant{}, err
	}
	if err := r.db.Create(&tenant).Error; err != nil {
		return domain.Tenant{}, err
	}
	return tenant, nil
}

func (r *Repository) GetTenant(id string) (domain.Tenant, error) {
	var tenant domain.Tenant
	if err := r.db.First(&tenant, "id = ?", id).Error; err != nil {
		return domain.Tenant{}, normalizeNotFound(err, "tenant")
	}
	return tenant, nil
}

func (r *Repository) ListUserMemberships(userID string) ([]domain.UserTenantMembership, error) {
	var memberships []domain.UserTenantMembership
	if err := r.db.Where("user_id = ?", userID).Order("created_at asc").Find(&memberships).Error; err != nil {
		return nil, err
	}
	return memberships, nil
}

func (r *Repository) ListTenantsByIDs(ids []string) ([]domain.Tenant, error) {
	if len(ids) == 0 {
		return []domain.Tenant{}, nil
	}

	var tenants []domain.Tenant
	if err := r.db.Where("id IN ?", ids).Order("built_in desc, created_at asc").Find(&tenants).Error; err != nil {
		return nil, err
	}
	return tenants, nil
}

func (r *Repository) EnsureMembership(userID, tenantID string, role domain.TenantRole) error {
	var membership domain.UserTenantMembership
	err := r.db.First(&membership, "user_id = ? AND tenant_id = ?", userID, tenantID).Error
	switch {
	case err == nil:
		membership.Role = role
		membership.UpdatedAt = time.Now()
		return r.db.Save(&membership).Error
	case errors.Is(err, gorm.ErrRecordNotFound):
		now := time.Now()
		return r.db.Create(&domain.UserTenantMembership{
			ID:        NewID("utm"),
			UserID:    userID,
			TenantID:  tenantID,
			Role:      role,
			CreatedAt: now,
			UpdatedAt: now,
		}).Error
	default:
		return err
	}
}

func (r *Repository) ListSources(tenantID string) ([]domain.SourceInstance, error) {
	var sources []domain.SourceInstance
	if err := applyResourceScope(r.db.Model(&domain.SourceInstance{}), tenantID).
		Select(sourceListColumns).
		Order("created_at desc").
		Find(&sources).Error; err != nil {
		return nil, err
	}
	return sources, nil
}

func (r *Repository) CreateSource(source domain.SourceInstance) (domain.SourceInstance, error) {
	if err := r.db.Create(&source).Error; err != nil {
		return domain.SourceInstance{}, err
	}
	return source, nil
}

// EnsureSource creates a platform-managed source once and leaves an existing
// source untouched. Bootstrap calls this on every API start, so it must be
// safe to repeat and must never overwrite credentials or user edits.
func (r *Repository) EnsureSource(source domain.SourceInstance) (domain.SourceInstance, error) {
	var existing domain.SourceInstance
	err := r.db.First(&existing, "id = ?", source.ID).Error
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.SourceInstance{}, err
	}
	if err := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&source).Error; err != nil {
		return domain.SourceInstance{}, err
	}
	if err := r.db.First(&existing, "id = ?", source.ID).Error; err != nil {
		return domain.SourceInstance{}, err
	}
	return existing, nil
}

func (r *Repository) ListUsableSources(tenantID string) ([]domain.SourceInstance, error) {
	var sources []domain.SourceInstance
	if err := applyUsableSourceScope(r.db.Model(&domain.SourceInstance{}), tenantID).
		Order("resource_scope asc, created_at desc").
		Find(&sources).Error; err != nil {
		return nil, err
	}
	return sources, nil
}

func (r *Repository) ListSourceDatabases(tenantID string, sourceIDs []string) (map[string][]string, error) {
	result := make(map[string][]string, len(sourceIDs))
	if len(sourceIDs) == 0 {
		return result, nil
	}

	type row struct {
		SourceID     string
		DatabaseName string
	}
	var rows []row
	if err := applyUsableSourceScope(r.db.Model(&domain.SourceTable{}), tenantID).
		Select("source_id, database_name").
		Where("source_id IN ?", sourceIDs).
		Where("database_name <> ''").
		Group("source_id, database_name").
		Order("source_id asc, database_name asc").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, item := range rows {
		result[item.SourceID] = append(result[item.SourceID], item.DatabaseName)
	}
	return result, nil
}

func (r *Repository) GetUsableSource(tenantID, id string) (domain.SourceInstance, error) {
	var source domain.SourceInstance
	if err := applyUsableSourceScope(r.db.Model(&domain.SourceInstance{}), tenantID).
		First(&source, "id = ?", id).Error; err != nil {
		return domain.SourceInstance{}, normalizeNotFound(err, "source")
	}
	return source, nil
}

func (r *Repository) GetSource(tenantID, id string) (domain.SourceInstance, error) {
	var source domain.SourceInstance
	if err := applyResourceScope(r.db.Model(&domain.SourceInstance{}), tenantID).
		First(&source, "id = ?", id).Error; err != nil {
		return domain.SourceInstance{}, normalizeNotFound(err, "source")
	}
	return source, nil
}

func (r *Repository) UpdateSource(source domain.SourceInstance) error {
	return normalizeNotFound(r.db.Save(&source).Error, "source")
}

func (r *Repository) SourceJobCount(tenantID, sourceID string) (int64, error) {
	var count int64
	if err := applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID).
		Where("(source_id = ? OR target_source_id = ?)", sourceID, sourceID).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *Repository) DeleteSource(sourceID string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("source_id = ?", sourceID).Delete(&domain.ExcelSheetData{}).Error; err != nil {
			return err
		}
		if err := tx.Where("source_id = ?", sourceID).Delete(&domain.SourceTable{}).Error; err != nil {
			return err
		}
		result := tx.Delete(&domain.SourceInstance{}, "id = ?", sourceID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (r *Repository) UpsertTables(sourceID string, tables []domain.SourceTable) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("source_id = ?", sourceID).Delete(&domain.SourceTable{}).Error; err != nil {
			return err
		}
		if len(tables) == 0 {
			return nil
		}
		return tx.Create(&tables).Error
	})
}

func (r *Repository) ReplaceTablesForDatabases(sourceID string, databaseNames []string, tables []domain.SourceTable) error {
	names := normalizeDatabaseNamesForReplace(databaseNames, tables)
	if len(names) == 0 {
		return nil
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("source_id = ? AND database_name IN ?", sourceID, names).Delete(&domain.SourceTable{}).Error; err != nil {
			return err
		}
		if len(tables) == 0 {
			return nil
		}
		return tx.Create(&tables).Error
	})
}

func (r *Repository) ListTables(tenantID, sourceID string) ([]domain.SourceTable, error) {
	var tables []domain.SourceTable
	if err := applyResourceScope(r.db.Model(&domain.SourceTable{}), tenantID).
		Where("source_id = ?", sourceID).
		Order("database_name asc, table_name asc").
		Find(&tables).Error; err != nil {
		return nil, err
	}
	return tables, nil
}

func normalizeDatabaseNamesForReplace(databaseNames []string, tables []domain.SourceTable) []string {
	seen := make(map[string]bool, len(databaseNames)+len(tables))
	result := make([]string, 0, len(databaseNames)+len(tables))
	add := func(value string) {
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		result = append(result, value)
	}
	for _, databaseName := range databaseNames {
		add(databaseName)
	}
	for _, table := range tables {
		add(table.DatabaseName)
	}
	return result
}

func (r *Repository) GetTable(tenantID, sourceID, tableID string) (domain.SourceTable, error) {
	var table domain.SourceTable
	if err := applyResourceScope(r.db.Model(&domain.SourceTable{}), tenantID).
		First(&table, "source_id = ? AND id = ?", sourceID, tableID).Error; err != nil {
		return domain.SourceTable{}, normalizeNotFound(err, "table")
	}
	return table, nil
}

func (r *Repository) ListUsableTables(tenantID, sourceID string) ([]domain.SourceTable, error) {
	var tables []domain.SourceTable
	if err := applyUsableSourceScope(r.db.Model(&domain.SourceTable{}), tenantID).
		Where("source_id = ?", sourceID).
		Order("database_name asc, table_name asc").
		Find(&tables).Error; err != nil {
		return nil, err
	}
	return tables, nil
}

func (r *Repository) ListUsableTableSummaries(tenantID, sourceID string) ([]domain.SourceTable, error) {
	var tables []domain.SourceTable
	if err := applyUsableSourceScope(r.db.Model(&domain.SourceTable{}), tenantID).
		Select("id", "source_id", "database_name", "table_name", "primary_key", "update_column", "resource_scope").
		Where("source_id = ?", sourceID).
		Order("database_name asc, table_name asc").
		Find(&tables).Error; err != nil {
		return nil, err
	}
	return tables, nil
}

func (r *Repository) GetUsableTable(tenantID, sourceID, tableID string) (domain.SourceTable, error) {
	var table domain.SourceTable
	if err := applyUsableSourceScope(r.db.Model(&domain.SourceTable{}), tenantID).
		First(&table, "source_id = ? AND id = ?", sourceID, tableID).Error; err != nil {
		return domain.SourceTable{}, normalizeNotFound(err, "table")
	}
	return table, nil
}

func (r *Repository) GetUsableTableByName(tenantID, sourceID, databaseName, tableName string) (domain.SourceTable, error) {
	var table domain.SourceTable
	if err := applyUsableSourceScope(r.db.Model(&domain.SourceTable{}), tenantID).
		First(&table, "source_id = ? AND database_name = ? AND table_name = ?", sourceID, databaseName, tableName).Error; err != nil {
		return domain.SourceTable{}, normalizeNotFound(err, "table")
	}
	return table, nil
}

func (r *Repository) CreateJob(job domain.SyncJob) (domain.SyncJob, error) {
	config := job.CDCYAMLConfig
	job.CDCYAMLConfig = nil
	if err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("CDCYAMLConfig").Create(&job).Error; err != nil {
			return err
		}
		if config != nil {
			config.JobID = job.ID
			if err := tx.Create(config).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return domain.SyncJob{}, err
	}
	job.CDCYAMLConfig = config
	return job, nil
}

func (r *Repository) GetJob(tenantID, id string) (domain.SyncJob, error) {
	var job domain.SyncJob
	if err := applyResourceScope(r.db.Model(&domain.SyncJob{}).Preload("CDCYAMLConfig"), tenantID).
		First(&job, "id = ?", id).Error; err != nil {
		return domain.SyncJob{}, normalizeNotFound(err, "job")
	}
	return job, nil
}

func (r *Repository) UpdateJob(job domain.SyncJob) error {
	config := job.CDCYAMLConfig
	job.CDCYAMLConfig = nil
	return normalizeNotFound(r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("CDCYAMLConfig").Save(&job).Error; err != nil {
			return err
		}
		if config != nil {
			config.JobID = job.ID
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "job_id"}},
				UpdateAll: true,
			}).Create(config).Error; err != nil {
				return err
			}
		}
		return nil
	}), "job")
}

func (r *Repository) DeleteJob(jobID string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("job_id = ?", jobID).Delete(&domain.CDCServerIDAllocation{}).Error; err != nil {
			return err
		}
		if err := tx.Where("job_id = ?", jobID).Delete(&domain.CDCYAMLJobConfig{}).Error; err != nil {
			return err
		}
		if err := tx.Where("job_id = ?", jobID).Delete(&domain.JobAccelerationStatus{}).Error; err != nil {
			return err
		}
		if err := tx.Where("job_id = ?", jobID).Delete(&domain.JobAccelerationConfig{}).Error; err != nil {
			return err
		}
		if err := tx.Where("job_id = ?", jobID).Delete(&domain.LineageEdgeRecord{}).Error; err != nil {
			return err
		}
		if err := tx.Where("job_id = ?", jobID).Delete(&domain.LineageJobBuildRecord{}).Error; err != nil {
			return err
		}
		if err := tx.Where("job_id = ?", jobID).Delete(&domain.JobRunEvent{}).Error; err != nil {
			return err
		}
		if err := tx.Where("job_id = ?", jobID).Delete(&domain.JobRuntimeLog{}).Error; err != nil {
			return err
		}
		if err := tx.Where("job_id = ?", jobID).Delete(&domain.JobRun{}).Error; err != nil {
			return err
		}
		if err := tx.Where("job_id = ?", jobID).Delete(&domain.JobRelease{}).Error; err != nil {
			return err
		}
		result := tx.Delete(&domain.SyncJob{}, "id = ?", jobID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return deleteOrphanLineageNodes(tx)
	})
}

func (r *Repository) AddRelease(release domain.JobRelease) (domain.JobRelease, error) {
	if err := r.db.Create(&release).Error; err != nil {
		return domain.JobRelease{}, err
	}
	return release, nil
}

func (r *Repository) SaveJobRun(run domain.JobRun) (domain.JobRun, error) {
	if err := r.db.Transaction(func(tx *gorm.DB) error {
		var existing domain.JobRun
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("job_id = ? AND run_key = ?", run.JobID, run.RunKey).
			First(&existing).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			if err := tx.Create(&run).Error; err != nil {
				return err
			}
			if err := recordJobRunEvent(tx, domain.JobRunEvent{
				ID:                NewID("runevt"),
				JobRunID:          run.ID,
				JobID:             run.JobID,
				TenantID:          run.TenantID,
				ResourceScope:     run.ResourceScope,
				RunKey:            run.RunKey,
				ToStatus:          run.Status,
				Source:            inferJobRunEventSource(run),
				Message:           run.ErrorSummary,
				FlinkJobID:        run.FlinkJobID,
				FlinkJobName:      run.FlinkJobName,
				KubernetesJobName: run.KubernetesJobName,
				ObservedAt:        jobRunEventObservedAt(run),
				CreatedAt:         time.Now(),
			}); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			if isTerminalJobRunStatus(existing.Status) && isActiveJobRunStatus(run.Status) {
				run = existing
				return nil
			}
			previousStatus := existing.Status
			existing.Status = run.Status
			existing.TriggeredAt = earliestNonZeroTime(existing.TriggeredAt, run.TriggeredAt)
			existing.StartedAt = run.StartedAt
			existing.FinishedAt = run.FinishedAt
			existing.FlinkJobID = run.FlinkJobID
			existing.FlinkJobName = run.FlinkJobName
			existing.KubernetesJobName = run.KubernetesJobName
			existing.ErrorSummary = run.ErrorSummary
			existing.UpdatedAt = run.UpdatedAt
			if err := tx.Save(&existing).Error; err != nil {
				return err
			}
			run = existing
			if previousStatus != run.Status {
				if err := recordJobRunEvent(tx, domain.JobRunEvent{
					ID:                NewID("runevt"),
					JobRunID:          run.ID,
					JobID:             run.JobID,
					TenantID:          run.TenantID,
					ResourceScope:     run.ResourceScope,
					RunKey:            run.RunKey,
					FromStatus:        previousStatus,
					ToStatus:          run.Status,
					Source:            inferJobRunEventSource(run),
					Message:           run.ErrorSummary,
					FlinkJobID:        run.FlinkJobID,
					FlinkJobName:      run.FlinkJobName,
					KubernetesJobName: run.KubernetesJobName,
					ObservedAt:        jobRunEventObservedAt(run),
					CreatedAt:         time.Now(),
				}); err != nil {
					return err
				}
			}
		}
		return trimJobRunHistory(tx, run.JobID, maxJobRunHistory)
	}); err != nil {
		return domain.JobRun{}, err
	}
	return run, nil
}

func isTerminalJobRunStatus(status domain.JobRunStatus) bool {
	return status == domain.JobRunStatusSuccess ||
		status == domain.JobRunStatusFailed ||
		status == domain.JobRunStatusCanceled ||
		status == domain.JobRunStatusOffline
}

func isActiveJobRunStatus(status domain.JobRunStatus) bool {
	return status == domain.JobRunStatusDeploying || status == domain.JobRunStatusRunning
}

func earliestNonZeroTime(left, right time.Time) time.Time {
	if left.IsZero() {
		return right
	}
	if right.IsZero() || left.Before(right) {
		return left
	}
	return right
}

func (r *Repository) ListJobRuns(tenantID, jobID string, limit int) ([]domain.JobRun, error) {
	if limit <= 0 {
		limit = 20
	}

	var runs []domain.JobRun
	if err := applyResourceScope(r.db.Model(&domain.JobRun{}), tenantID).
		Where("job_id = ?", jobID).
		Order("triggered_at desc").
		Order("updated_at desc").
		Order("created_at desc").
		Order("id desc").
		Limit(limit).
		Find(&runs).Error; err != nil {
		return nil, err
	}
	return runs, nil
}

func (r *Repository) GetLatestJobRunForJob(jobID string) (*domain.JobRun, error) {
	var run domain.JobRun
	if err := r.db.Model(&domain.JobRun{}).
		Where("job_id = ?", jobID).
		Order("triggered_at desc").
		Order("updated_at desc").
		Order("created_at desc").
		Order("id desc").
		First(&run).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &run, nil
}

func (r *Repository) GetJobRunByKey(tenantID, jobID, runKey string) (*domain.JobRun, error) {
	var run domain.JobRun
	if err := applyResourceScope(r.db.Model(&domain.JobRun{}), tenantID).
		Where("job_id = ? AND run_key = ?", jobID, runKey).
		First(&run).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &run, nil
}

func (r *Repository) GetJobRunByID(tenantID, id string) (*domain.JobRun, error) {
	var run domain.JobRun
	if err := applyResourceScope(r.db.Model(&domain.JobRun{}), tenantID).
		First(&run, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &run, nil
}

func (r *Repository) LatestJobRunsByJobIDs(tenantID string, jobIDs []string) (map[string]domain.JobRun, error) {
	result := make(map[string]domain.JobRun)
	if len(jobIDs) == 0 {
		return result, nil
	}

	var runs []domain.JobRun
	if err := applyResourceScope(r.db.Model(&domain.JobRun{}), tenantID).
		Select(jobRunSummaryColumns).
		Where("job_id IN ?", jobIDs).
		Order("job_id asc").
		Order("triggered_at desc").
		Order("updated_at desc").
		Order("created_at desc").
		Order("id desc").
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

func (r *Repository) RecordRelease(job domain.SyncJob, release domain.JobRelease) (domain.JobRelease, error) {
	if err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&job).Error; err != nil {
			return normalizeNotFound(err, "job")
		}
		if err := tx.Create(&release).Error; err != nil {
			return err
		}
		if err := trimReleaseHistory(tx, job.ID, maxJobReleaseHistory); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return domain.JobRelease{}, err
	}
	return release, nil
}

func (r *Repository) ListReleases(tenantID, jobID string) ([]domain.JobRelease, error) {
	var releases []domain.JobRelease
	if err := applyResourceScope(r.db.Model(&domain.JobRelease{}), tenantID).
		Select(jobReleaseListColumns).
		Where("job_id = ?", jobID).
		Order("version desc").
		Find(&releases).Error; err != nil {
		return nil, err
	}
	return releases, nil
}

func (r *Repository) GetRelease(tenantID, jobID, releaseID string) (domain.JobRelease, error) {
	var release domain.JobRelease
	if err := applyResourceScope(r.db.Model(&domain.JobRelease{}), tenantID).
		First(&release, "job_id = ? AND id = ?", jobID, releaseID).Error; err != nil {
		return domain.JobRelease{}, normalizeNotFound(err, "release")
	}
	return release, nil
}

func (r *Repository) DeleteRelease(jobID, releaseID string) error {
	result := r.db.Delete(&domain.JobRelease{}, "job_id = ? AND id = ?", jobID, releaseID)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func trimJobRunHistory(tx *gorm.DB, jobID string, keep int) error {
	if keep <= 0 {
		return nil
	}

	var staleIDs []string
	if err := tx.Model(&domain.JobRun{}).
		Where("job_id = ?", jobID).
		Order("triggered_at desc").
		Order("updated_at desc").
		Order("created_at desc").
		Order("id desc").
		Offset(keep).
		Pluck("id", &staleIDs).Error; err != nil {
		return err
	}
	if len(staleIDs) == 0 {
		return nil
	}
	if err := tx.Delete(&domain.JobRunEvent{}, "job_run_id IN ?", staleIDs).Error; err != nil {
		return err
	}
	return tx.Delete(&domain.JobRun{}, "id IN ?", staleIDs).Error
}

func (r *Repository) NextReleaseVersion(jobID string) (int, error) {
	type result struct {
		MaxVersion int
	}
	var value result
	if err := r.db.Model(&domain.JobRelease{}).
		Select("COALESCE(MAX(version), 0) AS max_version").
		Where("job_id = ?", jobID).
		Scan(&value).Error; err != nil {
		return 0, err
	}
	return value.MaxVersion + 1, nil
}

func (r *Repository) DashboardSummary(tenantID string) (domain.DashboardSummary, error) {
	var sourceCount, tableCount, jobCount, releaseCount int64
	if err := applyResourceScope(r.db.Model(&domain.SourceInstance{}), tenantID).Count(&sourceCount).Error; err != nil {
		return domain.DashboardSummary{}, err
	}
	if err := applyResourceScope(r.db.Model(&domain.SourceTable{}), tenantID).Count(&tableCount).Error; err != nil {
		return domain.DashboardSummary{}, err
	}
	if err := applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID).
		Where("clone_kind = ''").
		Count(&jobCount).Error; err != nil {
		return domain.DashboardSummary{}, err
	}
	if err := applyResourceScope(r.db.Model(&domain.JobRelease{}), tenantID).Count(&releaseCount).Error; err != nil {
		return domain.DashboardSummary{}, err
	}
	aiUsageCount, err := r.AIUsageCount(tenantID)
	if err != nil {
		return domain.DashboardSummary{}, err
	}

	jobs, err := r.ListJobs(tenantID)
	if err != nil {
		return domain.DashboardSummary{}, err
	}

	publishedJobs := 0
	scheduledJobs := 0
	for _, job := range jobs {
		if job.Status == domain.JobStatusPublished {
			publishedJobs++
		}
		if job.Schedule.Enabled {
			scheduledJobs++
		}
	}

	return domain.DashboardSummary{
		SourceCount:   int(sourceCount),
		TableCount:    int(tableCount),
		JobCount:      int(jobCount),
		PublishedJobs: publishedJobs,
		ScheduledJobs: scheduledJobs,
		ReleaseCount:  int(releaseCount),
		AIUsageCount:  int(aiUsageCount),
	}, nil
}

// DashboardRunTrend aggregates the bounded recent run window on demand. The
// result is intentionally not persisted: job_runs remains the source of truth.
func (r *Repository) DashboardRunTrend(tenantID string, days int) (domain.DashboardRunTrend, error) {
	if days < 1 {
		days = 7
	}
	if days > 31 {
		days = 31
	}

	location := time.Local
	today := time.Now().In(location)
	startOfToday := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, location)
	start := startOfToday.AddDate(0, 0, -(days - 1))

	points := make([]domain.DashboardRunTrendPoint, days)
	byDate := make(map[string]int)
	for index := range points {
		date := start.AddDate(0, 0, index)
		points[index].Date = date.Format("2006-01-02")
		byDate[points[index].Date] = index
	}

	var runs []domain.JobRun
	if err := applyResourceScope(r.db.Model(&domain.JobRun{}), tenantID).
		Where("triggered_at >= ?", start).
		Select("status", "triggered_at").
		Find(&runs).Error; err != nil {
		return domain.DashboardRunTrend{}, err
	}
	for _, run := range runs {
		index, ok := byDate[run.TriggeredAt.In(location).Format("2006-01-02")]
		if !ok {
			continue
		}
		switch run.Status {
		case domain.JobRunStatusSuccess:
			points[index].Success++
		case domain.JobRunStatusDeploying, domain.JobRunStatusRunning:
			points[index].Running++
		case domain.JobRunStatusFailed, domain.JobRunStatusCanceled, domain.JobRunStatusOffline:
			points[index].Failed++
		}
	}

	return domain.DashboardRunTrend{Points: points, RefreshedAt: time.Now()}, nil
}

func NewID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

func normalizeNotFound(err error, entity string) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("%s not found", entity)
	}
	return err
}

func trimReleaseHistory(tx *gorm.DB, jobID string, keep int) error {
	if keep <= 0 {
		return nil
	}

	var staleIDs []string
	if err := tx.Model(&domain.JobRelease{}).
		Where("job_id = ?", jobID).
		Order("version desc").
		Offset(keep).
		Pluck("id", &staleIDs).Error; err != nil {
		return err
	}
	if len(staleIDs) == 0 {
		return nil
	}
	return tx.Delete(&domain.JobRelease{}, "id IN ?", staleIDs).Error
}

func applyResourceScope(db *gorm.DB, tenantID string) *gorm.DB {
	if tenantID == "" || tenantID == domain.PlatformTenantID {
		return db.Where("resource_scope = ?", domain.ResourceScopePlatformInternal)
	}
	return db.Where("resource_scope = ? AND tenant_id = ?", domain.ResourceScopeTenantPrivate, tenantID)
}

func applyQualifiedResourceScope(db *gorm.DB, tableName, tenantID string) *gorm.DB {
	if tenantID == "" || tenantID == domain.PlatformTenantID {
		return db.Where(tableName+".resource_scope = ?", domain.ResourceScopePlatformInternal)
	}
	return db.Where(tableName+".resource_scope = ? AND "+tableName+".tenant_id = ?", domain.ResourceScopeTenantPrivate, tenantID)
}

func applyUsableSourceScope(db *gorm.DB, tenantID string) *gorm.DB {
	if tenantID == "" || tenantID == domain.PlatformTenantID {
		return db.Where("resource_scope = ?", domain.ResourceScopePlatformInternal)
	}
	return db.Where(
		"(resource_scope = ?) OR (resource_scope = ? AND tenant_id = ?)",
		domain.ResourceScopePlatformInternal,
		domain.ResourceScopeTenantPrivate,
		tenantID,
	)
}

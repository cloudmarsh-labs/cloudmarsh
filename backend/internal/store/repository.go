package store

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

const (
	maxJobReleaseHistory = 10
	maxJobRunHistory     = 20
)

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

func (r *Repository) CreateExcelSource(source domain.SourceInstance, tables []domain.SourceTable, sheets []domain.ExcelSheetData) (domain.SourceInstance, error) {
	if err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&source).Error; err != nil {
			return err
		}
		if len(tables) > 0 {
			if err := tx.Create(&tables).Error; err != nil {
				return err
			}
		}
		if len(sheets) > 0 {
			if err := tx.Create(&sheets).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return domain.SourceInstance{}, err
	}
	return source, nil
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
		Where("source_id = ?", sourceID).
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

func (r *Repository) ListTables(tenantID, sourceID string) ([]domain.SourceTable, error) {
	var tables []domain.SourceTable
	if err := applyResourceScope(r.db.Model(&domain.SourceTable{}), tenantID).
		Where("source_id = ?", sourceID).
		Order("table_name asc").
		Find(&tables).Error; err != nil {
		return nil, err
	}
	return tables, nil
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
		Order("table_name asc").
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

func (r *Repository) GetUsableExcelSheetData(tenantID, sourceID, tableID string) (domain.ExcelSheetData, error) {
	var sheet domain.ExcelSheetData
	if err := applyUsableSourceScope(r.db.Model(&domain.ExcelSheetData{}), tenantID).
		First(&sheet, "source_id = ? AND table_id = ?", sourceID, tableID).Error; err != nil {
		return domain.ExcelSheetData{}, normalizeNotFound(err, "excel sheet")
	}
	return sheet, nil
}

func (r *Repository) ListJobs(tenantID string) ([]domain.SyncJob, error) {
	var jobs []domain.SyncJob
	if err := applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID).
		Order("created_at desc").
		Find(&jobs).Error; err != nil {
		return nil, err
	}
	return jobs, nil
}

func (r *Repository) ListJobsPage(tenantID string, page int, pageSize int) ([]domain.SyncJob, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	query := applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var jobs []domain.SyncJob
	if err := applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID).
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
	if err := r.db.Model(&domain.SyncJob{}).
		Where("status = ?", domain.JobStatusPublished).
		Order("updated_at desc").
		Find(&jobs).Error; err != nil {
		return nil, err
	}
	return jobs, nil
}

func (r *Repository) CreateJob(job domain.SyncJob) (domain.SyncJob, error) {
	if err := r.db.Create(&job).Error; err != nil {
		return domain.SyncJob{}, err
	}
	return job, nil
}

func (r *Repository) GetJob(tenantID, id string) (domain.SyncJob, error) {
	var job domain.SyncJob
	if err := applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID).
		First(&job, "id = ?", id).Error; err != nil {
		return domain.SyncJob{}, normalizeNotFound(err, "job")
	}
	return job, nil
}

func (r *Repository) UpdateJob(job domain.SyncJob) error {
	return normalizeNotFound(r.db.Save(&job).Error, "job")
}

func (r *Repository) DeleteJob(jobID string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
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
		return nil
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
		err := tx.Where("job_id = ? AND run_key = ?", run.JobID, run.RunKey).First(&existing).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			if err := tx.Create(&run).Error; err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			existing.Status = run.Status
			existing.TriggeredAt = run.TriggeredAt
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
		}
		return trimJobRunHistory(tx, run.JobID, maxJobRunHistory)
	}); err != nil {
		return domain.JobRun{}, err
	}
	return run, nil
}

func (r *Repository) ListJobRuns(tenantID, jobID string, limit int) ([]domain.JobRun, error) {
	if limit <= 0 {
		limit = 20
	}

	var runs []domain.JobRun
	if err := applyResourceScope(r.db.Model(&domain.JobRun{}), tenantID).
		Where("job_id = ?", jobID).
		Order("triggered_at desc").
		Order("created_at desc").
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
		Order("created_at desc").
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

func (r *Repository) LatestJobRunsByJobIDs(tenantID string, jobIDs []string) (map[string]domain.JobRun, error) {
	result := make(map[string]domain.JobRun)
	if len(jobIDs) == 0 {
		return result, nil
	}

	var runs []domain.JobRun
	if err := applyResourceScope(r.db.Model(&domain.JobRun{}), tenantID).
		Where("job_id IN ?", jobIDs).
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
		Order("created_at desc").
		Offset(keep).
		Pluck("id", &staleIDs).Error; err != nil {
		return err
	}
	if len(staleIDs) == 0 {
		return nil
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
	if err := applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID).Count(&jobCount).Error; err != nil {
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

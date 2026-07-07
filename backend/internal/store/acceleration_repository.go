package store

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lakehouse-platform/backend/internal/domain"
)

type JobAccelerationTableKey struct {
	Catalog      string
	DatabaseName string
	TableName    string
}

var jobAccelerationConfigUpsertColumns = []string{
	"tenant_id",
	"resource_scope",
	"created_by",
	"catalog",
	"database_name",
	"table_name",
	"enabled",
	"target_source_id",
	"target_cluster",
	"engine_mode",
	"version_field",
	"partition_enabled",
	"partition_expression",
	"ttl_days",
	"updated_at",
}

var jobAccelerationStatusUpsertColumns = []string{
	"tenant_id",
	"resource_scope",
	"catalog",
	"database_name",
	"table_name",
	"enabled",
	"state",
	"status_message",
	"last_sync_at",
	"last_snapshot_id",
	"pending_snapshot_id",
	"lag_seconds",
	"last_run_id",
	"last_run_status",
	"last_rows_synced",
	"last_error",
	"recent_runs",
	"updated_at",
}

func (r *Repository) CreateJobAccelerationConfig(config domain.JobAccelerationConfig) (domain.JobAccelerationConfig, error) {
	config, err := normalizeJobAccelerationConfig(config)
	if err != nil {
		return domain.JobAccelerationConfig{}, err
	}
	if err := r.db.Create(&config).Error; err != nil {
		return domain.JobAccelerationConfig{}, err
	}
	return config, nil
}

func (r *Repository) UpsertJobAccelerationConfig(config domain.JobAccelerationConfig) (domain.JobAccelerationConfig, error) {
	config, err := normalizeJobAccelerationConfig(config)
	if err != nil {
		return domain.JobAccelerationConfig{}, err
	}
	if err := r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "job_id"}},
		DoUpdates: clause.AssignmentColumns(jobAccelerationConfigUpsertColumns),
	}).Create(&config).Error; err != nil {
		return domain.JobAccelerationConfig{}, err
	}
	return config, nil
}

func (r *Repository) GetJobAccelerationConfig(tenantID, jobID string) (domain.JobAccelerationConfig, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return domain.JobAccelerationConfig{}, fmt.Errorf("job acceleration config job id is required")
	}

	var config domain.JobAccelerationConfig
	if err := applyResourceScope(r.db.Model(&domain.JobAccelerationConfig{}), tenantID).
		First(&config, "job_id = ?", jobID).Error; err != nil {
		return domain.JobAccelerationConfig{}, normalizeNotFound(err, "job acceleration config")
	}
	return config, nil
}

func (r *Repository) ListJobAccelerationConfigs(tenantID string, jobIDs []string) ([]domain.JobAccelerationConfig, error) {
	jobIDs = uniqueNonEmptyStrings(jobIDs)
	if len(jobIDs) == 0 {
		return []domain.JobAccelerationConfig{}, nil
	}

	var configs []domain.JobAccelerationConfig
	if err := applyResourceScope(r.db.Model(&domain.JobAccelerationConfig{}), tenantID).
		Where("job_id IN ?", jobIDs).
		Order("updated_at desc").
		Find(&configs).Error; err != nil {
		return nil, err
	}
	return configs, nil
}

func (r *Repository) ListJobAccelerationConfigsByTable(tenantID string, key JobAccelerationTableKey) ([]domain.JobAccelerationConfig, error) {
	key = normalizeJobAccelerationTableKey(key)
	if key.DatabaseName == "" || key.TableName == "" {
		return []domain.JobAccelerationConfig{}, nil
	}

	var configs []domain.JobAccelerationConfig
	if err := applyResourceScope(r.db.Model(&domain.JobAccelerationConfig{}), tenantID).
		Where("catalog = ? AND database_name = ? AND table_name = ?", key.Catalog, key.DatabaseName, key.TableName).
		Order("updated_at desc").
		Find(&configs).Error; err != nil {
		return nil, err
	}
	return configs, nil
}

func (r *Repository) ListJobAccelerationConfigsByTables(tenantID string, keys []JobAccelerationTableKey) ([]domain.JobAccelerationConfig, error) {
	keys = normalizeUniqueJobAccelerationTableKeys(keys)
	if len(keys) == 0 {
		return []domain.JobAccelerationConfig{}, nil
	}

	var configs []domain.JobAccelerationConfig
	if err := applyJobAccelerationTableKeys(applyResourceScope(r.db.Model(&domain.JobAccelerationConfig{}), tenantID), keys).
		Order("updated_at desc").
		Find(&configs).Error; err != nil {
		return nil, err
	}
	return configs, nil
}

func (r *Repository) UpdateJobAccelerationConfig(config domain.JobAccelerationConfig) error {
	config, err := normalizeJobAccelerationConfig(config)
	if err != nil {
		return err
	}

	result := r.db.Model(&domain.JobAccelerationConfig{}).
		Where("job_id = ?", config.JobID).
		Select("*").
		Omit("created_at").
		Updates(&config)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return normalizeNotFound(gorm.ErrRecordNotFound, "job acceleration config")
	}
	return nil
}

func (r *Repository) DeleteJobAccelerationConfig(tenantID, jobID string) error {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return fmt.Errorf("job acceleration config job id is required")
	}

	result := applyResourceScope(r.db.Model(&domain.JobAccelerationConfig{}), tenantID).
		Where("job_id = ?", jobID).
		Delete(&domain.JobAccelerationConfig{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *Repository) CreateJobAccelerationStatus(status domain.JobAccelerationStatus) (domain.JobAccelerationStatus, error) {
	status, err := normalizeJobAccelerationStatus(status)
	if err != nil {
		return domain.JobAccelerationStatus{}, err
	}
	if err := r.db.Create(&status).Error; err != nil {
		return domain.JobAccelerationStatus{}, err
	}
	return status, nil
}

func (r *Repository) UpsertJobAccelerationStatus(status domain.JobAccelerationStatus) (domain.JobAccelerationStatus, error) {
	status, err := normalizeJobAccelerationStatus(status)
	if err != nil {
		return domain.JobAccelerationStatus{}, err
	}
	if err := r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "job_id"}},
		DoUpdates: clause.AssignmentColumns(jobAccelerationStatusUpsertColumns),
	}).Create(&status).Error; err != nil {
		return domain.JobAccelerationStatus{}, err
	}
	return status, nil
}

func (r *Repository) GetJobAccelerationStatus(tenantID, jobID string) (domain.JobAccelerationStatus, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return domain.JobAccelerationStatus{}, fmt.Errorf("job acceleration status job id is required")
	}

	var status domain.JobAccelerationStatus
	if err := applyResourceScope(r.db.Model(&domain.JobAccelerationStatus{}), tenantID).
		First(&status, "job_id = ?", jobID).Error; err != nil {
		return domain.JobAccelerationStatus{}, normalizeNotFound(err, "job acceleration status")
	}
	return status, nil
}

func (r *Repository) ListJobAccelerationStatuses(tenantID string, jobIDs []string) ([]domain.JobAccelerationStatus, error) {
	jobIDs = uniqueNonEmptyStrings(jobIDs)
	if len(jobIDs) == 0 {
		return []domain.JobAccelerationStatus{}, nil
	}

	var statuses []domain.JobAccelerationStatus
	if err := applyResourceScope(r.db.Model(&domain.JobAccelerationStatus{}), tenantID).
		Where("job_id IN ?", jobIDs).
		Order("updated_at desc").
		Find(&statuses).Error; err != nil {
		return nil, err
	}
	return statuses, nil
}

func (r *Repository) ListJobAccelerationStatusesByTable(tenantID string, key JobAccelerationTableKey) ([]domain.JobAccelerationStatus, error) {
	key = normalizeJobAccelerationTableKey(key)
	if key.DatabaseName == "" || key.TableName == "" {
		return []domain.JobAccelerationStatus{}, nil
	}

	var statuses []domain.JobAccelerationStatus
	if err := applyResourceScope(r.db.Model(&domain.JobAccelerationStatus{}), tenantID).
		Where("catalog = ? AND database_name = ? AND table_name = ?", key.Catalog, key.DatabaseName, key.TableName).
		Order("updated_at desc").
		Find(&statuses).Error; err != nil {
		return nil, err
	}
	return statuses, nil
}

func (r *Repository) ListJobAccelerationStatusesByTables(tenantID string, keys []JobAccelerationTableKey) ([]domain.JobAccelerationStatus, error) {
	keys = normalizeUniqueJobAccelerationTableKeys(keys)
	if len(keys) == 0 {
		return []domain.JobAccelerationStatus{}, nil
	}

	var statuses []domain.JobAccelerationStatus
	if err := applyJobAccelerationTableKeys(applyResourceScope(r.db.Model(&domain.JobAccelerationStatus{}), tenantID), keys).
		Order("updated_at desc").
		Find(&statuses).Error; err != nil {
		return nil, err
	}
	return statuses, nil
}

func (r *Repository) UpdateJobAccelerationStatus(status domain.JobAccelerationStatus) error {
	status, err := normalizeJobAccelerationStatus(status)
	if err != nil {
		return err
	}

	result := r.db.Model(&domain.JobAccelerationStatus{}).
		Where("job_id = ?", status.JobID).
		Select("*").
		Omit("created_at").
		Updates(&status)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return normalizeNotFound(gorm.ErrRecordNotFound, "job acceleration status")
	}
	return nil
}

func (r *Repository) DeleteJobAccelerationStatus(tenantID, jobID string) error {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return fmt.Errorf("job acceleration status job id is required")
	}

	result := applyResourceScope(r.db.Model(&domain.JobAccelerationStatus{}), tenantID).
		Where("job_id = ?", jobID).
		Delete(&domain.JobAccelerationStatus{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func normalizeJobAccelerationConfig(config domain.JobAccelerationConfig) (domain.JobAccelerationConfig, error) {
	config.JobID = strings.TrimSpace(config.JobID)
	if config.JobID == "" {
		return domain.JobAccelerationConfig{}, fmt.Errorf("job acceleration config job id is required")
	}
	if strings.TrimSpace(config.TenantID) == "" {
		config.TenantID = domain.PlatformTenantID
	}
	if config.ResourceScope == "" {
		config.ResourceScope = domain.ResourceScopePlatformInternal
	}
	config.CreatedBy = strings.TrimSpace(config.CreatedBy)
	config.Catalog = normalizeJobAccelerationCatalog(config.Catalog)
	config.DatabaseName = strings.TrimSpace(config.DatabaseName)
	config.Table = strings.TrimSpace(config.Table)
	config.TargetSourceID = strings.TrimSpace(config.TargetSourceID)
	config.TargetCluster = strings.TrimSpace(config.TargetCluster)
	config.VersionField = strings.TrimSpace(config.VersionField)
	config.PartitionExpression = strings.TrimSpace(config.PartitionExpression)
	if !config.PartitionEnabled {
		config.PartitionExpression = ""
	}
	if config.TTLDays < 0 {
		config.TTLDays = 0
	}
	config.EngineMode = normalizeJobAccelerationEngineMode(config.EngineMode)
	return config, nil
}

func normalizeJobAccelerationStatus(status domain.JobAccelerationStatus) (domain.JobAccelerationStatus, error) {
	status.JobID = strings.TrimSpace(status.JobID)
	if status.JobID == "" {
		return domain.JobAccelerationStatus{}, fmt.Errorf("job acceleration status job id is required")
	}
	if strings.TrimSpace(status.TenantID) == "" {
		status.TenantID = domain.PlatformTenantID
	}
	if status.ResourceScope == "" {
		status.ResourceScope = domain.ResourceScopePlatformInternal
	}
	status.Catalog = normalizeJobAccelerationCatalog(status.Catalog)
	status.DatabaseName = strings.TrimSpace(status.DatabaseName)
	status.Table = strings.TrimSpace(status.Table)
	status.StatusMessage = strings.TrimSpace(status.StatusMessage)
	status.LastSnapshotID = strings.TrimSpace(status.LastSnapshotID)
	status.PendingSnapshotID = strings.TrimSpace(status.PendingSnapshotID)
	status.LastRunID = strings.TrimSpace(status.LastRunID)
	status.LastError = strings.TrimSpace(status.LastError)
	if status.LagSeconds < 0 {
		status.LagSeconds = 0
	}
	if status.LastRowsSynced < 0 {
		status.LastRowsSynced = 0
	}
	status.State = normalizeJobAccelerationState(status.State, status.Enabled)
	for i := range status.RecentRuns {
		status.RecentRuns[i].ID = strings.TrimSpace(status.RecentRuns[i].ID)
		status.RecentRuns[i].Label = strings.TrimSpace(status.RecentRuns[i].Label)
		status.RecentRuns[i].SnapshotID = strings.TrimSpace(status.RecentRuns[i].SnapshotID)
		status.RecentRuns[i].ErrorSummary = strings.TrimSpace(status.RecentRuns[i].ErrorSummary)
		status.RecentRuns[i].State = normalizeJobAccelerationState(status.RecentRuns[i].State, true)
		if status.RecentRuns[i].LagSeconds < 0 {
			status.RecentRuns[i].LagSeconds = 0
		}
		if status.RecentRuns[i].RowsSynced < 0 {
			status.RecentRuns[i].RowsSynced = 0
		}
	}
	return status, nil
}

func normalizeJobAccelerationCatalog(catalog string) string {
	catalog = strings.TrimSpace(catalog)
	if catalog == "" {
		return "lakehouse"
	}
	return catalog
}

func normalizeJobAccelerationEngineMode(mode domain.JobAccelerationEngineMode) domain.JobAccelerationEngineMode {
	switch mode {
	case domain.JobAccelerationEngineModeReplacingMergeTree:
		return mode
	default:
		return domain.JobAccelerationEngineModeMergeTree
	}
}

func normalizeJobAccelerationState(state domain.JobAccelerationState, enabled bool) domain.JobAccelerationState {
	switch state {
	case domain.JobAccelerationStatePending,
		domain.JobAccelerationStateRunning,
		domain.JobAccelerationStateHealthy,
		domain.JobAccelerationStateFailed,
		domain.JobAccelerationStateDisabled,
		domain.JobAccelerationStateUnknown:
		return state
	default:
		if !enabled {
			return domain.JobAccelerationStateDisabled
		}
		return domain.JobAccelerationStateUnknown
	}
}

func normalizeJobAccelerationTableKey(key JobAccelerationTableKey) JobAccelerationTableKey {
	key.Catalog = normalizeJobAccelerationCatalog(key.Catalog)
	key.DatabaseName = strings.TrimSpace(key.DatabaseName)
	key.TableName = strings.TrimSpace(key.TableName)
	return key
}

func normalizeUniqueJobAccelerationTableKeys(keys []JobAccelerationTableKey) []JobAccelerationTableKey {
	if len(keys) == 0 {
		return nil
	}

	result := make([]JobAccelerationTableKey, 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		key = normalizeJobAccelerationTableKey(key)
		if key.DatabaseName == "" || key.TableName == "" {
			continue
		}
		mapKey := strings.ToLower(key.Catalog) + "\x00" + strings.ToLower(key.DatabaseName) + "\x00" + strings.ToLower(key.TableName)
		if _, ok := seen[mapKey]; ok {
			continue
		}
		seen[mapKey] = struct{}{}
		result = append(result, key)
	}
	return result
}

func applyJobAccelerationTableKeys(db *gorm.DB, keys []JobAccelerationTableKey) *gorm.DB {
	keys = normalizeUniqueJobAccelerationTableKeys(keys)
	if len(keys) == 0 {
		return db.Where("1 = 0")
	}

	clauses := make([]string, 0, len(keys))
	args := make([]any, 0, len(keys)*3)
	for _, key := range keys {
		clauses = append(clauses, "(catalog = ? AND database_name = ? AND table_name = ?)")
		args = append(args, key.Catalog, key.DatabaseName, key.TableName)
	}
	return db.Where(strings.Join(clauses, " OR "), args...)
}

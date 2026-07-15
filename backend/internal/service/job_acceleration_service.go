package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type JobAccelerationService struct {
	store           *store.Repository
	lakehouseAssets *LakehouseAssetService
	templates       *ArtifactTemplateService
	runs            *JobRunTrackerService
	asyncMu         sync.Mutex
	asyncWG         sync.WaitGroup
	stopping        bool
}

var jobAccelerationQuotedSecretPattern = regexp.MustCompile(
	`(?i)('(?:username|password|access-key-id|secret-access-key|rest\.auth\.basic\.username|rest\.auth\.basic\.password|s3\.access-key-id|s3\.secret-access-key)'\s*=\s*)'[^']*'`,
)
var jobAccelerationYAMLSecretPattern = regexp.MustCompile(
	`(?i)((?:username|password|access-key-id|secret-access-key|rest\.auth\.basic\.username|rest\.auth\.basic\.password|s3\.access-key-id|s3\.secret-access-key):\s*)[^\s]+`,
)

type JobAccelerationDetail struct {
	JobID             string                    `json:"jobId"`
	JobName           string                    `json:"jobName"`
	AssetID           string                    `json:"assetId"`
	Catalog           string                    `json:"catalog"`
	Database          string                    `json:"database"`
	Table             string                    `json:"table"`
	SourceName        string                    `json:"sourceName"`
	Fields            []LakehouseAssetField     `json:"fields"`
	Config            JobAccelerationConfig     `json:"config"`
	RecommendedConfig JobAccelerationConfig     `json:"recommendedConfig"`
	Preview           JobAccelerationPreview    `json:"preview"`
	Status            JobAccelerationStatusView `json:"status"`
	TargetSource      *JobAccelerationTargetRef `json:"targetSource,omitempty"`
	Runtime           JobAccelerationRuntime    `json:"-"`
	Warnings          []string                  `json:"warnings,omitempty"`
	UpdatedAt         *time.Time                `json:"updatedAt,omitempty"`
}

type JobAccelerationTargetRef struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Type         domain.SourceType `json:"type"`
	Protocol     string            `json:"protocol,omitempty"`
	Host         string            `json:"host,omitempty"`
	Port         int               `json:"port,omitempty"`
	DatabaseName string            `json:"databaseName,omitempty"`
}

type JobAccelerationStatusView struct {
	Enabled             bool                                     `json:"enabled"`
	Status              string                                   `json:"status"`
	StatusTone          string                                   `json:"statusTone,omitempty"`
	StatusLabel         string                                   `json:"statusLabel"`
	Mode                LakehouseAssetAccelerationMode           `json:"mode"`
	ModeLabel           string                                   `json:"modeLabel"`
	TargetCluster       string                                   `json:"targetCluster"`
	TargetDatabase      string                                   `json:"targetDatabase"`
	TargetTable         string                                   `json:"targetTable"`
	BusinessTimeField   string                                   `json:"businessTimeField,omitempty"`
	EngineStrategy      LakehouseAssetAccelerationEngineStrategy `json:"engineStrategy"`
	EngineStrategyLabel string                                   `json:"engineStrategyLabel"`
	EnginePreview       string                                   `json:"enginePreview"`
	SyncMethod          string                                   `json:"syncMethod"`
	SyncIntervalValue   int                                      `json:"syncIntervalValue"`
	SyncIntervalUnit    string                                   `json:"syncIntervalUnit"`
	InitialLoadValue    int                                      `json:"initialLoadValue"`
	InitialLoadUnit     string                                   `json:"initialLoadUnit"`
	HotRetentionValue   int                                      `json:"hotRetentionValue"`
	HotRetentionUnit    string                                   `json:"hotRetentionUnit"`
	PartitionBy         string                                   `json:"partitionBy"`
	OrderBy             string                                   `json:"orderBy"`
	TTLExpression       string                                   `json:"ttlExpression"`
	LastSyncAt          *time.Time                               `json:"lastSyncAt,omitempty"`
	LastSyncDisplay     string                                   `json:"lastSyncDisplay"`
	LagDisplay          string                                   `json:"lagDisplay"`
	LastSnapshotID      string                                   `json:"lastSnapshotId"`
	LastRunID           string                                   `json:"lastRunId,omitempty"`
	LastRunStatus       domain.JobRunStatus                      `json:"lastRunStatus,omitempty"`
	LastRowsSynced      int64                                    `json:"lastRowsSynced,omitempty"`
	LastError           string                                   `json:"lastError,omitempty"`
	DDLPreview          string                                   `json:"ddlPreview"`
	RecentRuns          []JobAccelerationStatusRun               `json:"recentRuns"`
}

type JobAccelerationStatusRun struct {
	ID           string     `json:"id"`
	Label        string     `json:"label,omitempty"`
	Status       string     `json:"status"`
	StatusLabel  string     `json:"statusLabel"`
	StatusTone   string     `json:"statusTone"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
	SnapshotID   string     `json:"snapshotId,omitempty"`
	RowsDisplay  string     `json:"rowsDisplay"`
	LagDisplay   string     `json:"lagDisplay"`
	ErrorSummary string     `json:"errorSummary,omitempty"`
}

type JobAccelerationRuntime struct {
	Enabled         bool                        `json:"enabled"`
	State           domain.JobAccelerationState `json:"state"`
	StateLabel      string                      `json:"stateLabel"`
	StatusMessage   string                      `json:"statusMessage,omitempty"`
	LastSyncAt      *time.Time                  `json:"lastSyncAt,omitempty"`
	LastSyncDisplay string                      `json:"lastSyncDisplay"`
	LagDisplay      string                      `json:"lagDisplay"`
	LastSnapshotID  string                      `json:"lastSnapshotId,omitempty"`
	LastRunID       string                      `json:"lastRunId,omitempty"`
	LastRunStatus   domain.JobRunStatus         `json:"lastRunStatus,omitempty"`
	LastRowsSynced  int64                       `json:"lastRowsSynced,omitempty"`
	LastError       string                      `json:"lastError,omitempty"`
	RecentRuns      []JobAccelerationRuntimeRun `json:"recentRuns,omitempty"`
}

type JobAccelerationRuntimeRun struct {
	ID           string                      `json:"id"`
	Label        string                      `json:"label,omitempty"`
	State        domain.JobAccelerationState `json:"state"`
	StateLabel   string                      `json:"stateLabel"`
	StatusTone   string                      `json:"statusTone"`
	FinishedAt   *time.Time                  `json:"finishedAt,omitempty"`
	SnapshotID   string                      `json:"snapshotId,omitempty"`
	RowsDisplay  string                      `json:"rowsDisplay"`
	LagDisplay   string                      `json:"lagDisplay"`
	ErrorSummary string                      `json:"errorSummary,omitempty"`
}

type jobAccelerationDetailContext struct {
	job           domain.SyncJob
	asset         LakehouseAssetDetail
	recommended   JobAccelerationConfig
	config        JobAccelerationConfig
	storedConfig  *domain.JobAccelerationConfig
	status        *domain.JobAccelerationStatus
	target        *domain.SourceInstance
	assetWarning  string
	targetWarning string
	updatedAt     *time.Time
}

func NewJobAccelerationService(
	store *store.Repository,
	lakehouseAssets *LakehouseAssetService,
	templates *ArtifactTemplateService,
) *JobAccelerationService {
	return &JobAccelerationService{
		store:           store,
		lakehouseAssets: lakehouseAssets,
		templates:       templates,
	}
}

func (s *JobAccelerationService) SetRunTrackerService(runs *JobRunTrackerService) {
	if s == nil {
		return
	}
	s.runs = runs
}

func (s *JobAccelerationService) Get(auth AuthContext, jobID string) (JobAccelerationDetail, error) {
	resolved, err := s.resolveDetailContext(auth, jobID)
	if err != nil {
		return JobAccelerationDetail{}, err
	}

	preview, previewWarnings, err := s.buildPreview(resolved.asset, resolved.config, resolved.target)
	if err != nil {
		return JobAccelerationDetail{}, err
	}
	preview = s.withAccelerationRuntimeResources(preview, resolved)
	preview = applyJobAccelerationArtifactOverrides(resolved.job, preview)

	return s.buildDetail(resolved, redactJobAccelerationPreview(preview), previewWarnings), nil
}

func (s *JobAccelerationService) Preview(
	auth AuthContext,
	jobID string,
	input JobAccelerationConfig,
) (JobAccelerationPreview, error) {
	resolved, err := s.resolveDetailContext(auth, jobID)
	if err != nil {
		return JobAccelerationPreview{}, err
	}

	config, err := validateJobAccelerationConfigInput(resolved.asset, input)
	if err != nil {
		return JobAccelerationPreview{}, err
	}

	target, _, err := s.resolveClickHouseTargetSource(auth.CurrentTenantID, config)
	if err != nil {
		return JobAccelerationPreview{}, err
	}
	config = withResolvedJobAccelerationTargetSource(config, target)

	preview, _, err := s.buildPreview(resolved.asset, config, target)
	if err != nil {
		return JobAccelerationPreview{}, err
	}
	preview = s.withAccelerationRuntimeResources(preview, jobAccelerationDetailContext{
		job:    resolved.job,
		asset:  resolved.asset,
		config: config,
		target: target,
	})
	preview = applyJobAccelerationArtifactOverrides(resolved.job, preview)
	return redactJobAccelerationPreview(preview), nil
}

func (s *JobAccelerationService) Update(
	auth AuthContext,
	jobID string,
	input JobAccelerationConfig,
) (JobAccelerationDetail, error) {
	resolved, err := s.resolveDetailContext(auth, jobID)
	if err != nil {
		return JobAccelerationDetail{}, err
	}

	config, err := validateJobAccelerationConfigInput(resolved.asset, input)
	if err != nil {
		return JobAccelerationDetail{}, err
	}

	if !config.Enabled {
		return s.disableJobAcceleration(auth, resolved, config)
	}

	target, targetWarning, err := s.resolveClickHouseTargetSource(auth.CurrentTenantID, config)
	if err != nil {
		return JobAccelerationDetail{}, err
	}
	if target == nil {
		return JobAccelerationDetail{}, jobAccelerationTargetResolveError(targetWarning)
	}
	config = withResolvedJobAccelerationTargetSource(config, target)
	preview, previewWarnings, err := s.buildPreview(resolved.asset, config, target)
	if err != nil {
		return JobAccelerationDetail{}, err
	}

	record := s.jobAccelerationRecordFromConfig(auth, resolved.job, config)
	if _, err := s.store.UpsertJobAccelerationConfig(record); err != nil {
		return JobAccelerationDetail{}, err
	}

	stored, err := s.store.GetJobAccelerationConfig(auth.CurrentTenantID, resolved.job.ID)
	if err != nil {
		return JobAccelerationDetail{}, err
	}
	resolved.storedConfig = &stored
	resolved.config = jobAccelerationConfigFromRecord(resolved.asset, stored)
	resolved.config = withResolvedJobAccelerationTargetSource(resolved.config, target)
	resolved.updatedAt = timePointer(stored.UpdatedAt)
	resolved.target = target
	resolved.targetWarning = targetWarning
	if err := s.syncAccelerationMirrorToPrimary(auth, resolved.job, config); err != nil {
		return JobAccelerationDetail{}, err
	}
	s.invalidateLakehouseAssetCaches(auth.CurrentTenantID)

	if config.Enabled && (isAccelerationJob(resolved.job) || resolved.job.Status == domain.JobStatusPublished) {
		if isAccelerationJob(resolved.job) && resolved.job.Status != domain.JobStatusPublished {
			if err := s.persistAccelerationJobStatus(resolved.job, domain.JobStatusPublished); err != nil {
				return JobAccelerationDetail{}, err
			}
			resolved.job.Status = domain.JobStatusPublished
		}
		pendingStatus, err := s.enqueueAccelerationApply(auth, resolved.job, resolved.config)
		if err != nil {
			return JobAccelerationDetail{}, err
		}
		resolved.status = pendingStatus
	}

	preview = s.withAccelerationRuntimeResources(preview, resolved)
	preview = applyJobAccelerationArtifactOverrides(resolved.job, preview)
	return s.buildDetail(resolved, redactJobAccelerationPreview(preview), previewWarnings), nil
}

func (s *JobAccelerationService) UpsertForAsset(
	auth AuthContext,
	assetID string,
	input JobAccelerationConfig,
) (JobAccelerationDetail, error) {
	if s == nil || s.store == nil || s.lakehouseAssets == nil {
		return JobAccelerationDetail{}, errors.New("任务加速服务未初始化")
	}

	asset, err := s.lakehouseAssets.Get(auth, strings.TrimSpace(assetID))
	if err != nil {
		return JobAccelerationDetail{}, err
	}
	config, err := validateJobAccelerationConfigInput(asset, input)
	if err != nil {
		return JobAccelerationDetail{}, err
	}
	if !config.Enabled {
		jobs, findErr := s.findAccelerationJobsForAsset(auth.CurrentTenantID, asset)
		switch {
		case findErr == nil:
			for _, job := range jobs {
				if err := s.deletePrimaryAccelerationMirror(auth, job); err != nil {
					return JobAccelerationDetail{}, err
				}
				if err := s.DeleteForJob(context.Background(), job); err != nil {
					return JobAccelerationDetail{}, err
				}
			}
			s.invalidateLakehouseAssetCaches(auth.CurrentTenantID)
			return s.buildDetachedAssetAccelerationDetail(auth, jobs[len(jobs)-1], asset, config, nil), nil
		case isJobAccelerationJobNotFound(findErr):
			_, scope := auth.TenantScope()
			s.invalidateLakehouseAssetCaches(auth.CurrentTenantID)
			detachedJob := domain.SyncJob{
				TenantID:       auth.CurrentTenantID,
				ResourceScope:  scope,
				CreatedBy:      strings.TrimSpace(auth.User.ID),
				JobType:        domain.JobTypeAcceleration,
				Name:           buildAssetAccelerationJobName(asset),
				SourceID:       domain.LakehouseSourceID,
				SourceCatalog:  firstNonEmpty(strings.TrimSpace(asset.Catalog), jobAccelerationDefaultCatalog),
				SourceDatabase: strings.TrimSpace(asset.Database),
				SourceTable:    strings.TrimSpace(asset.Table),
			}
			return s.buildDetachedAssetAccelerationDetail(auth, detachedJob, asset, config, nil), nil
		default:
			return JobAccelerationDetail{}, findErr
		}
	}

	target, targetWarning, err := s.resolveClickHouseTargetSource(auth.CurrentTenantID, config)
	if err != nil {
		return JobAccelerationDetail{}, err
	}
	if config.Enabled && target == nil {
		return JobAccelerationDetail{}, jobAccelerationTargetResolveError(targetWarning)
	}
	config = withResolvedJobAccelerationTargetSource(config, target)

	preview, _, err := s.buildPreview(asset, config, target)
	if err != nil {
		return JobAccelerationDetail{}, err
	}

	job, created, err := s.ensureAssetAccelerationJob(auth, asset, preview, config)
	if err != nil {
		return JobAccelerationDetail{}, err
	}

	detail, err := s.Update(auth, job.ID, config)
	if err != nil {
		return JobAccelerationDetail{}, err
	}

	if created {
		s.invalidateLakehouseAssetCaches(auth.CurrentTenantID)
	}
	if err := s.deletePrimaryAccelerationMirror(auth, job); err != nil {
		return JobAccelerationDetail{}, err
	}
	return detail, nil
}

func (s *JobAccelerationService) invalidateLakehouseAssetCaches(tenantID string) {
	if s == nil || s.lakehouseAssets == nil {
		return
	}
	s.lakehouseAssets.invalidateTenantCache(tenantID)
}

func (s *JobAccelerationService) disableJobAcceleration(
	auth AuthContext,
	resolved jobAccelerationDetailContext,
	config JobAccelerationConfig,
) (JobAccelerationDetail, error) {
	if isAccelerationJob(resolved.job) {
		if err := s.deleteGeneratedAccelerationJobsForAsset(auth, resolved.asset, true); err != nil {
			return JobAccelerationDetail{}, err
		}
		return s.buildDetachedAssetAccelerationDetail(auth, resolved.job, resolved.asset, config, nil), nil
	}

	record := s.jobAccelerationRecordFromConfig(auth, resolved.job, config)
	if _, err := s.store.UpsertJobAccelerationConfig(record); err != nil {
		return JobAccelerationDetail{}, err
	}
	if err := s.cleanupAccelerationRuntimeForJob(resolved.job); err != nil {
		return JobAccelerationDetail{}, err
	}
	status := jobAccelerationDefaultStatus(auth, resolved.job, config)
	if _, err := s.store.UpsertJobAccelerationStatus(status); err != nil {
		return JobAccelerationDetail{}, fmt.Errorf("save disabled job acceleration status: %w", err)
	}
	if err := s.syncAccelerationMirrorToPrimary(auth, resolved.job, config); err != nil {
		return JobAccelerationDetail{}, err
	}
	if err := s.deleteGeneratedAccelerationJobsForAsset(auth, resolved.asset, false); err != nil {
		return JobAccelerationDetail{}, err
	}
	s.invalidateLakehouseAssetCaches(auth.CurrentTenantID)
	if s.templates == nil {
		resolved.config = config
		resolved.storedConfig = &record
		resolved.status = &status
		resolved.updatedAt = timePointer(record.UpdatedAt)
		return s.buildDetail(resolved, JobAccelerationPreview{}, nil), nil
	}
	return s.Get(auth, resolved.job.ID)
}

func (s *JobAccelerationService) ensureAssetAccelerationJob(
	auth AuthContext,
	asset LakehouseAssetDetail,
	preview JobAccelerationPreview,
	config JobAccelerationConfig,
) (domain.SyncJob, bool, error) {
	jobs, err := s.findAccelerationJobsForAsset(auth.CurrentTenantID, asset)
	if err == nil && len(jobs) > 0 {
		return jobs[0], false, nil
	}
	if !isJobAccelerationJobNotFound(err) {
		return domain.SyncJob{}, false, err
	}

	now := time.Now()
	tenantID, scope := auth.TenantScope()
	jobID := store.NewID("job")
	job := domain.SyncJob{
		ID:             jobID,
		TenantID:       tenantID,
		ResourceScope:  scope,
		CreatedBy:      strings.TrimSpace(auth.User.ID),
		JobType:        domain.JobTypeAcceleration,
		Name:           buildAssetAccelerationJobName(asset),
		RuntimeName:    newJobRuntimeName(jobID),
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  firstNonEmpty(strings.TrimSpace(asset.Catalog), jobAccelerationDefaultCatalog),
		SourceDatabase: strings.TrimSpace(asset.Database),
		SourceTable:    strings.TrimSpace(asset.Table),
		TargetSourceID: strings.TrimSpace(config.TargetSourceID),
		TargetDatabase: strings.TrimSpace(preview.TargetDatabase),
		TargetTable:    strings.TrimSpace(preview.TargetTable),
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeCustom,
		Status:         domain.JobStatusDraft,
		Schedule: domain.ScheduleSpec{
			Enabled: false,
			Cron:    "",
		},
		Resources: buildAccelerationRuntimeResources(domain.ResourceSpec{}),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if _, err := s.store.CreateJob(job); err != nil {
		return domain.SyncJob{}, false, err
	}
	return job, true, nil
}

func (s *JobAccelerationService) findAccelerationJobsForAsset(tenantID string, asset LakehouseAssetDetail) ([]domain.SyncJob, error) {
	jobs, err := s.store.ListAccelerationJobsBySourceTableOrEmptyCatalog(
		tenantID,
		firstNonEmpty(strings.TrimSpace(asset.Catalog), jobAccelerationDefaultCatalog),
		strings.TrimSpace(asset.Database),
		strings.TrimSpace(asset.Table),
	)
	if err != nil {
		return nil, err
	}
	if len(jobs) == 0 {
		return nil, errors.New("job not found")
	}
	return jobs, nil
}

func (s *JobAccelerationService) deleteGeneratedAccelerationJobsForAsset(
	auth AuthContext,
	asset LakehouseAssetDetail,
	cleanPrimaryMirror bool,
) error {
	jobs, err := s.findAccelerationJobsForAsset(auth.CurrentTenantID, asset)
	if isJobAccelerationJobNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if cleanPrimaryMirror {
			if err := s.deletePrimaryAccelerationMirror(auth, job); err != nil {
				return err
			}
		}
		if err := s.DeleteForJob(context.Background(), job); err != nil {
			return err
		}
	}
	return nil
}

func isJobAccelerationJobNotFound(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(strings.TrimSpace(err.Error())), "job not found")
}

func (s *JobAccelerationService) syncAccelerationMirrorToPrimary(
	auth AuthContext,
	job domain.SyncJob,
	config JobAccelerationConfig,
) error {
	if !isAccelerationJob(job) || s == nil || s.store == nil {
		return nil
	}
	_ = config
	if err := s.deletePrimaryAccelerationMirror(auth, job); err != nil {
		return err
	}
	s.invalidateLakehouseAssetCaches(auth.CurrentTenantID)
	return nil
}

func buildAssetAccelerationJobName(asset LakehouseAssetDetail) string {
	path := strings.Trim(strings.Join([]string{
		strings.TrimSpace(asset.Database),
		strings.TrimSpace(asset.Table),
	}, "."), ".")
	if path == "" {
		path = strings.TrimSpace(asset.Path)
	}
	if path == "" {
		return "湖仓加速任务"
	}
	return trimDisplayText(path+" 加速", 120)
}

func trimDisplayText(value string, max int) string {
	value = strings.TrimSpace(value)
	if max <= 0 || len(value) <= max {
		return value
	}
	return strings.TrimSpace(value[:max])
}

func (s *JobAccelerationService) SyncForJob(_ context.Context, job domain.SyncJob) error {
	if strings.TrimSpace(job.ID) == "" || s == nil || s.store == nil {
		return nil
	}
	if isAccelerationJob(job) {
		if job.Status == domain.JobStatusPublished {
			return s.applyAccelerationForPublishedJob(job)
		}
		if err := s.cleanupAccelerationRuntimeForJob(job); err != nil {
			return err
		}
		s.invalidateLakehouseAssetCaches(job.TenantID)
		return nil
	}
	if job.TargetSourceID != domain.LakehouseSourceID {
		return s.DeleteForJob(context.Background(), job)
	}

	config, err := s.store.GetJobAccelerationConfig(job.TenantID, job.ID)
	if isJobAccelerationNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	config.TenantID = job.TenantID
	config.ResourceScope = job.ResourceScope
	catalog, database, table := jobAccelerationAssetTable(job)
	config.Catalog = catalog
	config.DatabaseName = database
	config.Table = table
	if _, err := s.store.UpsertJobAccelerationConfig(config); err != nil {
		return err
	}

	status, err := s.store.GetJobAccelerationStatus(job.TenantID, job.ID)
	if isJobAccelerationNotFound(err) {
		if config.Enabled && job.Status == domain.JobStatusPublished {
			return s.applyAccelerationForPublishedJob(job)
		}
		if err := s.cleanupAccelerationRuntimeForJob(job); err != nil {
			return err
		}
		s.invalidateLakehouseAssetCaches(job.TenantID)
		return nil
	}
	if err != nil {
		return err
	}

	status.TenantID = job.TenantID
	status.ResourceScope = job.ResourceScope
	status.Catalog = catalog
	status.DatabaseName = database
	status.Table = table
	if _, err := s.store.UpsertJobAccelerationStatus(status); err != nil {
		return err
	}

	if config.Enabled && job.Status == domain.JobStatusPublished {
		return s.applyAccelerationForPublishedJob(job)
	}
	if err := s.cleanupAccelerationRuntimeForJob(job); err != nil {
		return err
	}
	s.invalidateLakehouseAssetCaches(job.TenantID)
	return nil
}

func (s *JobAccelerationService) DeleteForJob(_ context.Context, job domain.SyncJob) error {
	if strings.TrimSpace(job.ID) == "" || s == nil || s.store == nil {
		return nil
	}

	if err := s.cleanupAccelerationRuntimeForJob(job); err != nil {
		return err
	}

	configErr := s.store.DeleteJobAccelerationConfig(job.TenantID, job.ID)
	if configErr != nil && !isJobAccelerationNotFound(configErr) {
		return configErr
	}
	statusErr := s.store.DeleteJobAccelerationStatus(job.TenantID, job.ID)
	if statusErr != nil && !isJobAccelerationNotFound(statusErr) {
		return statusErr
	}
	if isAccelerationJob(job) {
		if err := normalizeStoreNotFound(s.store.DeleteJob(job.ID), "job"); err != nil {
			return err
		}
	}
	s.invalidateLakehouseAssetCaches(job.TenantID)
	return nil
}

func (s *JobAccelerationService) applyAccelerationForPublishedJob(job domain.SyncJob) error {
	_, err := s.Apply(syntheticJobAccelerationAuth(job), job.ID)
	if err != nil {
		return err
	}
	s.invalidateLakehouseAssetCaches(job.TenantID)
	return nil
}

func (s *JobAccelerationService) cleanupAccelerationRuntimeForJob(job domain.SyncJob) error {
	if s == nil || s.store == nil || s.templates == nil {
		return nil
	}

	record, err := s.store.GetJobAccelerationConfig(job.TenantID, job.ID)
	if isJobAccelerationNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	asset := LakehouseAssetDetail{
		LakehouseAssetListItem: LakehouseAssetListItem{
			Catalog:  firstNonEmpty(strings.TrimSpace(record.Catalog), jobAccelerationDefaultCatalog),
			Database: strings.TrimSpace(record.DatabaseName),
			Table:    strings.TrimSpace(record.Table),
		},
	}
	config := jobAccelerationConfigFromRecord(asset, record)
	target, _, _ := s.resolveClickHouseTargetSource(job.TenantID, config)
	config = withResolvedJobAccelerationTargetSource(config, target)
	preview, _, err := s.buildPreview(asset, config, target)
	if err != nil {
		return err
	}
	runtimeJob := s.buildAccelerationRuntimeJob(syntheticJobAccelerationAuth(job), job, preview, target)
	if err := s.deleteAccelerationRuntime(context.Background(), preview, runtimeJob); err != nil {
		return err
	}
	return nil
}

func syntheticJobAccelerationAuth(job domain.SyncJob) AuthContext {
	return AuthContext{
		User:            AuthUser{ID: strings.TrimSpace(job.CreatedBy)},
		CurrentTenantID: strings.TrimSpace(job.TenantID),
	}
}

func (s *JobAccelerationService) resolveDetailContext(auth AuthContext, jobID string) (jobAccelerationDetailContext, error) {
	job, err := s.loadAcceleratableJob(auth.CurrentTenantID, jobID)
	if err != nil {
		return jobAccelerationDetailContext{}, err
	}

	asset, assetWarning := s.resolveAssetDetail(auth, job)
	recommended := buildDefaultJobAccelerationConfig(asset)
	config := buildCurrentJobAccelerationConfig(asset)

	var storedConfig *domain.JobAccelerationConfig
	if s.store != nil {
		record, getErr := s.store.GetJobAccelerationConfig(auth.CurrentTenantID, job.ID)
		switch {
		case getErr == nil:
			storedConfig = &record
			config = jobAccelerationConfigFromRecord(asset, record)
		case isAccelerationJob(job) && isJobAccelerationNotFound(getErr):
			record, fallbackErr := s.loadFallbackJobAccelerationConfig(auth.CurrentTenantID, asset)
			switch {
			case fallbackErr == nil:
				storedConfig = &record
				config = jobAccelerationConfigFromRecord(asset, record)
			case !isJobAccelerationNotFound(fallbackErr):
				return jobAccelerationDetailContext{}, fallbackErr
			}
		case !isJobAccelerationNotFound(getErr):
			return jobAccelerationDetailContext{}, getErr
		}
	}

	var status *domain.JobAccelerationStatus
	if s.store != nil {
		if isAccelerationJob(job) {
			record, getErr := s.loadFallbackJobAccelerationStatus(auth.CurrentTenantID, asset)
			switch {
			case getErr == nil:
				status = &record
			case !isJobAccelerationNotFound(getErr):
				return jobAccelerationDetailContext{}, getErr
			}
		} else {
			record, getErr := s.store.GetJobAccelerationStatus(auth.CurrentTenantID, job.ID)
			switch {
			case getErr == nil:
				status = &record
			case !isJobAccelerationNotFound(getErr):
				return jobAccelerationDetailContext{}, getErr
			}
		}
	}

	target, targetWarning, err := s.resolveClickHouseTargetSource(auth.CurrentTenantID, config)
	if err != nil {
		return jobAccelerationDetailContext{}, err
	}
	config = withResolvedJobAccelerationTargetSource(config, target)

	return jobAccelerationDetailContext{
		job:           job,
		asset:         asset,
		recommended:   recommended,
		config:        config,
		storedConfig:  storedConfig,
		status:        status,
		target:        target,
		assetWarning:  assetWarning,
		targetWarning: targetWarning,
		updatedAt:     pickJobAccelerationUpdatedAt(storedConfig, asset, job),
	}, nil
}

func (s *JobAccelerationService) loadAcceleratableJob(tenantID, jobID string) (domain.SyncJob, error) {
	if s == nil || s.store == nil {
		return domain.SyncJob{}, errors.New("任务加速服务未初始化")
	}
	job, err := s.store.GetJob(tenantID, strings.TrimSpace(jobID))
	if err != nil {
		return domain.SyncJob{}, err
	}
	if isAccelerationJob(job) {
		if !isLakehouseEndpoint(job.SourceID) {
			return domain.SyncJob{}, errors.New("数据加速任务的同步源必须是湖仓表")
		}
		if isLakehouseEndpoint(job.TargetSourceID) {
			return domain.SyncJob{}, errors.New("数据加速任务的同步目标必须是 ClickHouse 数据源")
		}
		return job, nil
	}
	if job.TargetSourceID != domain.LakehouseSourceID {
		return domain.SyncJob{}, errors.New("只有目标写入湖仓的任务才支持任务加速")
	}
	return job, nil
}

func (s *JobAccelerationService) resolveAssetDetail(auth AuthContext, job domain.SyncJob) (LakehouseAssetDetail, string) {
	catalog, database, table := jobAccelerationAssetTable(job)
	if s != nil && s.lakehouseAssets != nil {
		asset, err := s.lakehouseAssets.GetByTable(auth, catalog, database, table)
		if err == nil {
			return asset, ""
		}
	}
	return s.buildFallbackAssetDetail(auth.CurrentTenantID, job), "湖仓资产元数据尚未就绪，当前使用任务兜底视图生成加速配置。"
}

func (s *JobAccelerationService) buildFallbackAssetDetail(tenantID string, job domain.SyncJob) LakehouseAssetDetail {
	catalog, database, table := jobAccelerationAssetTable(job)
	path := strings.Trim(strings.Join([]string{
		database,
		table,
	}, "."), ".")
	fields := s.loadFallbackAssetFields(tenantID, job)
	latestWriteAt := timePointer(job.UpdatedAt)

	return LakehouseAssetDetail{
		LakehouseAssetListItem: LakehouseAssetListItem{
			ID:                 EncodeLakehouseAssetID(catalog, database, table),
			Catalog:            catalog,
			Database:           database,
			Table:              table,
			Path:               path,
			FullName:           composeLakehouseAssetFullName(catalog, database, table),
			SourceName:         firstNonEmpty(strings.TrimSpace(job.Name), path),
			SourceModeLabel:    lakehouseAssetModeLabel(job.SyncMode),
			LatestWriteAt:      latestWriteAt,
			LatestWriteDisplay: formatLakehouseAssetRelativeTime(latestWriteAt),
			RowCountDisplay:    "未知",
			SizeDisplay:        "未知",
			PartitionDisplay:   "未配置",
			Quality:            LakehouseAssetQualityUnknown,
			QualityLabel:       lakehouseAssetQualityLabel(LakehouseAssetQualityUnknown),
			CreatedAt:          job.CreatedAt,
			UpdatedAt:          job.UpdatedAt,
		},
		Owner:       lakehouseAssetDefaultOwner,
		Domain:      database,
		Description: "用于任务加速配置的兜底资产视图。",
		Checks:      []LakehouseAssetCheck{},
		Fields:      fields,
	}
}

func (s *JobAccelerationService) loadFallbackAssetFields(tenantID string, job domain.SyncJob) []LakehouseAssetField {
	if isAccelerationJob(job) {
		return nil
	}
	if s == nil || s.store == nil || strings.TrimSpace(job.SourceID) == "" || job.SourceID == domain.LakehouseSourceID {
		return nil
	}

	if strings.TrimSpace(job.SourceTableID) != "" {
		table, err := s.store.GetUsableTable(tenantID, job.SourceID, job.SourceTableID)
		if err == nil {
			return sourceColumnsToLakehouseAssetFields(table.Columns)
		}
	}

	if strings.TrimSpace(job.SourceDatabase) == "" || strings.TrimSpace(job.SourceTable) == "" {
		return nil
	}
	table, err := s.store.GetUsableTableByName(tenantID, job.SourceID, job.SourceDatabase, job.SourceTable)
	if err != nil {
		return nil
	}
	return sourceColumnsToLakehouseAssetFields(table.Columns)
}

func sourceColumnsToLakehouseAssetFields(columns []domain.SourceColumn) []LakehouseAssetField {
	fields := make([]LakehouseAssetField, 0, len(columns))
	for _, column := range columns {
		fields = append(fields, LakehouseAssetField{
			Name:         column.Name,
			Type:         column.DataType,
			DataType:     column.DataType,
			Nullable:     column.Nullable,
			IsPrimaryKey: column.IsPrimaryKey,
			Comment:      column.Comment,
		})
	}
	return fields
}

func jobAccelerationAssetTable(job domain.SyncJob) (string, string, string) {
	if isAccelerationJob(job) {
		return firstNonEmpty(strings.TrimSpace(job.SourceCatalog), jobAccelerationDefaultCatalog),
			strings.TrimSpace(job.SourceDatabase),
			strings.TrimSpace(job.SourceTable)
	}
	return firstNonEmpty(strings.TrimSpace(job.TargetCatalog), jobAccelerationDefaultCatalog),
		strings.TrimSpace(job.TargetDatabase),
		strings.TrimSpace(job.TargetTable)
}

func (s *JobAccelerationService) resolveClickHouseTargetSource(
	tenantID string,
	config JobAccelerationConfig,
) (*domain.SourceInstance, string, error) {
	if s == nil || s.store == nil {
		return nil, "", nil
	}

	sources, err := s.store.ListUsableSources(tenantID)
	if err != nil {
		return nil, "", err
	}

	clickhouseSources := make([]domain.SourceInstance, 0, len(sources))
	for _, source := range sources {
		if source.Type == domain.SourceTypeClickHouse {
			clickhouseSources = append(clickhouseSources, source)
		}
	}
	if len(clickhouseSources) == 0 {
		return nil, "当前租户下没有可用的 ClickHouse 目标源，当前仅返回 DDL 预览。", nil
	}

	targetSourceID := strings.TrimSpace(config.TargetSourceID)
	if targetSourceID != "" {
		for i := range clickhouseSources {
			if strings.EqualFold(strings.TrimSpace(clickhouseSources[i].ID), targetSourceID) {
				return &clickhouseSources[i], "", nil
			}
		}
		return nil, fmt.Sprintf("任务加速目标 ClickHouse 数据源 `%s` 不存在或不可用。", targetSourceID), nil
	}

	legacyKey := strings.TrimSpace(config.TargetCluster)
	if legacyKey == "" {
		if len(clickhouseSources) == 1 {
			return &clickhouseSources[0], "", nil
		}
		return nil, "请选择 ClickHouse 目标数据源，当前仅返回 DDL 预览。", nil
	}
	if source := exactMatchLegacyClickHouseTargetSource(clickhouseSources, legacyKey); source != nil {
		return source, "", nil
	}

	return nil, fmt.Sprintf("未找到与 `%s` 完全匹配的 ClickHouse 目标数据源，当前仅返回 DDL 预览。", legacyKey), nil
}

func exactMatchLegacyClickHouseTargetSource(sources []domain.SourceInstance, legacyKey string) *domain.SourceInstance {
	key := strings.TrimSpace(legacyKey)
	for i := range sources {
		if strings.EqualFold(strings.TrimSpace(sources[i].ID), key) ||
			strings.EqualFold(strings.TrimSpace(sources[i].Name), key) {
			return &sources[i]
		}
	}
	return nil
}

func jobAccelerationTargetResolveError(warning string) error {
	message := strings.TrimSpace(warning)
	if message == "" {
		message = "请选择可用的 ClickHouse 目标数据源"
	}
	message = strings.TrimSuffix(message, "，当前仅返回 DDL 预览。")
	message = strings.TrimSuffix(message, "。")
	return errors.New(message)
}

func withResolvedJobAccelerationTargetSource(config JobAccelerationConfig, target *domain.SourceInstance) JobAccelerationConfig {
	if target == nil {
		return config
	}
	config.TargetSourceID = strings.TrimSpace(target.ID)
	return config
}

func (s *JobAccelerationService) buildPreview(
	asset LakehouseAssetDetail,
	config JobAccelerationConfig,
	target *domain.SourceInstance,
) (JobAccelerationPreview, []string, error) {
	if s == nil || s.templates == nil {
		return JobAccelerationPreview{}, nil, errors.New("任务加速模板服务未初始化")
	}

	basePreview, err := s.templates.buildJobAccelerationPreview(asset, config, nil)
	if err != nil {
		return JobAccelerationPreview{}, nil, err
	}
	if target == nil {
		return basePreview, nil, nil
	}

	fullPreview, err := s.templates.buildJobAccelerationPreview(asset, config, target)
	if err != nil {
		return basePreview, []string{err.Error()}, nil
	}
	return fullPreview, nil, nil
}

func (s *JobAccelerationService) withAccelerationRuntimeResources(
	preview JobAccelerationPreview,
	resolved jobAccelerationDetailContext,
) JobAccelerationPreview {
	if s == nil || s.templates == nil || strings.TrimSpace(resolved.job.ID) == "" {
		return preview
	}
	runtimeJob := s.buildAccelerationRuntimeJob(syntheticJobAccelerationAuth(resolved.job), resolved.job, preview, resolved.target)
	preview.Resources = s.templates.buildJobAccelerationResourceRefsForRuntime(resolved.asset, resolved.config, runtimeJob)
	preview.FlinkDeploymentYAML = s.templates.buildGeneratedAccelerationFlinkDeployment(runtimeJob)
	preview = applyJobAccelerationArtifactOverrides(resolved.job, preview)
	return preview
}

func buildJobAccelerationPreviewArtifacts(preview JobAccelerationPreview) []JobAccelerationArtifact {
	artifacts := make([]JobAccelerationArtifact, 0, 3)
	if strings.TrimSpace(preview.DDL) != "" {
		artifacts = append(artifacts, JobAccelerationArtifact{
			Key:         "ck-ddl",
			Label:       "ClickHouse DDL",
			Language:    "sql",
			Content:     preview.DDL,
			Description: "平台将先创建 ClickHouse 库表，再启动加速任务写入。",
		})
	}
	if strings.TrimSpace(preview.FlinkSQL) != "" {
		artifacts = append(artifacts, JobAccelerationArtifact{
			Key:         "flink-sql",
			Label:       "Flink SQL",
			Language:    "sql",
			Content:     preview.FlinkSQL,
			Description: "长跑 Flink 任务持续读取湖仓表 snapshot 变化并写入 ClickHouse。",
		})
	}
	if strings.TrimSpace(preview.RunnerConfigYAML) != "" {
		artifacts = append(artifacts, JobAccelerationArtifact{
			Key:         "runner-config",
			Label:       "加速运行配置",
			Language:    "yaml",
			Content:     preview.RunnerConfigYAML,
			Description: "平台发布 Flink 加速任务时挂载给 runner 的结构化配置。",
		})
	}
	if strings.TrimSpace(preview.FlinkDeploymentYAML) != "" {
		artifacts = append(artifacts, JobAccelerationArtifact{
			Key:         "flink-deployment",
			Label:       "FlinkDeployment",
			Language:    "yaml",
			Content:     preview.FlinkDeploymentYAML,
			Description: "加速任务使用独立 FlinkDeployment，不创建调度 CronJob。",
		})
	}
	return artifacts
}

func (s *JobAccelerationService) buildDetail(
	resolved jobAccelerationDetailContext,
	preview JobAccelerationPreview,
	previewWarnings []string,
) JobAccelerationDetail {
	runtime := buildJobAccelerationRuntime(resolved.config, resolved.status, resolved.asset.Acceleration)
	warnings := compactJobAccelerationWarnings(
		resolved.assetWarning,
		resolved.targetWarning,
		joinJobAccelerationWarnings(previewWarnings),
	)

	return JobAccelerationDetail{
		JobID:             resolved.job.ID,
		JobName:           resolved.job.Name,
		AssetID:           resolved.asset.ID,
		Catalog:           resolved.asset.Catalog,
		Database:          resolved.asset.Database,
		Table:             resolved.asset.Table,
		SourceName:        firstNonEmpty(resolved.asset.SourceName, resolved.job.Name, resolved.asset.Path),
		Fields:            cloneLakehouseAssetFields(resolved.asset.Fields),
		Config:            cloneJobAccelerationConfig(resolved.config),
		RecommendedConfig: cloneJobAccelerationConfig(resolved.recommended),
		Preview:           preview,
		Status:            buildJobAccelerationStatusView(resolved.config, preview, runtime),
		TargetSource:      buildJobAccelerationTargetRef(resolved.target),
		Runtime:           runtime,
		Warnings:          warnings,
		UpdatedAt:         resolved.updatedAt,
	}
}

func buildJobAccelerationTargetRef(source *domain.SourceInstance) *JobAccelerationTargetRef {
	if source == nil {
		return nil
	}
	return &JobAccelerationTargetRef{
		ID:           source.ID,
		Name:         source.Name,
		Type:         source.Type,
		Protocol:     source.Protocol,
		Host:         source.Host,
		Port:         source.Port,
		DatabaseName: source.DatabaseName,
	}
}

func cloneJobAccelerationConfig(config JobAccelerationConfig) JobAccelerationConfig {
	return JobAccelerationConfig{
		Enabled:             config.Enabled,
		TargetSourceID:      config.TargetSourceID,
		TargetCluster:       config.TargetCluster,
		EngineMode:          config.EngineMode,
		VersionField:        config.VersionField,
		PartitionEnabled:    config.PartitionEnabled,
		PartitionExpression: config.PartitionExpression,
		TTLDays:             config.TTLDays,
	}
}

func redactJobAccelerationPreview(preview JobAccelerationPreview) JobAccelerationPreview {
	preview.DDL = redactJobAccelerationSecrets(preview.DDL)
	preview.FlinkSQL = redactJobAccelerationSecrets(preview.FlinkSQL)
	preview.FlinkDeploymentYAML = redactJobAccelerationSecrets(preview.FlinkDeploymentYAML)
	for index := range preview.Artifacts {
		preview.Artifacts[index].Content = redactJobAccelerationSecrets(preview.Artifacts[index].Content)
	}
	return preview
}

func redactJobAccelerationSecrets(text string) string {
	redacted := jobAccelerationQuotedSecretPattern.ReplaceAllString(text, `${1}'***'`)
	redacted = jobAccelerationYAMLSecretPattern.ReplaceAllString(redacted, `${1}***`)
	return redacted
}

func buildCurrentJobAccelerationConfig(asset LakehouseAssetDetail) JobAccelerationConfig {
	config := buildDefaultJobAccelerationConfig(asset)
	if asset.Acceleration == nil {
		return config
	}

	config.Enabled = asset.Acceleration.Enabled
	if strings.TrimSpace(asset.Acceleration.TargetSourceID) != "" {
		config.TargetSourceID = strings.TrimSpace(asset.Acceleration.TargetSourceID)
	}
	if strings.TrimSpace(asset.Acceleration.TargetCluster) != "" {
		config.TargetCluster = strings.TrimSpace(asset.Acceleration.TargetCluster)
	}
	if strings.TrimSpace(asset.Acceleration.BusinessTimeField) != "" {
		config.VersionField = jobAccelerationResolveFieldName(jobAccelerationFields(asset), asset.Acceleration.BusinessTimeField)
	}
	if asset.Acceleration.EngineStrategy == LakehouseAssetAccelerationEngineStrategyLatest {
		config.EngineMode = JobAccelerationEngineReplacingMergeTree
	}
	return normalizeJobAccelerationConfig(asset, config)
}

func validateJobAccelerationConfigInput(asset LakehouseAssetDetail, input JobAccelerationConfig) (JobAccelerationConfig, error) {
	fields := jobAccelerationFields(asset)
	engineMode := strings.TrimSpace(string(input.EngineMode))
	switch engineMode {
	case "", string(JobAccelerationEngineMergeTree), string(JobAccelerationEngineReplacingMergeTree):
	default:
		return JobAccelerationConfig{}, fmt.Errorf("任务加速引擎模式 `%s` 不合法", engineMode)
	}

	rawVersionField := strings.TrimSpace(input.VersionField)
	if rawVersionField != "" && len(fields) > 0 && jobAccelerationResolveFieldName(fields, rawVersionField) == "" {
		return JobAccelerationConfig{}, fmt.Errorf("任务加速版本字段 `%s` 不存在", rawVersionField)
	}
	if input.TTLDays < 0 {
		return JobAccelerationConfig{}, errors.New("任务加速 TTL 天数不能小于 0")
	}
	if input.TTLDays > 3650 {
		return JobAccelerationConfig{}, errors.New("任务加速 TTL 天数不能超过 3650")
	}
	if input.Enabled && strings.TrimSpace(input.TargetSourceID) == "" {
		return JobAccelerationConfig{}, errors.New("请选择 ClickHouse 目标数据源")
	}

	config := normalizeJobAccelerationConfig(asset, input)
	if config.PartitionEnabled {
		expr := strings.TrimSpace(config.PartitionExpression)
		switch {
		case expr == "":
			return JobAccelerationConfig{}, errors.New("任务加速分区表达式不能为空")
		case strings.Contains(expr, ";"),
			strings.Contains(expr, "--"),
			strings.Contains(expr, "/*"),
			strings.Contains(expr, "*/"):
			return JobAccelerationConfig{}, errors.New("任务加速分区表达式包含不安全字符")
		}
	}
	if !config.PartitionEnabled {
		config.PartitionExpression = ""
	}
	return config, nil
}

func jobAccelerationConfigFromRecord(asset LakehouseAssetDetail, record domain.JobAccelerationConfig) JobAccelerationConfig {
	return normalizeJobAccelerationConfig(asset, JobAccelerationConfig{
		Enabled:             record.Enabled,
		TargetSourceID:      record.TargetSourceID,
		TargetCluster:       record.TargetCluster,
		EngineMode:          JobAccelerationEngineMode(record.EngineMode),
		VersionField:        record.VersionField,
		PartitionEnabled:    record.PartitionEnabled,
		PartitionExpression: record.PartitionExpression,
		TTLDays:             record.TTLDays,
	})
}

func (s *JobAccelerationService) jobAccelerationRecordFromConfig(
	auth AuthContext,
	job domain.SyncJob,
	config JobAccelerationConfig,
) domain.JobAccelerationConfig {
	tenantID, scope := auth.TenantScope()
	catalog, database, table := jobAccelerationAssetTable(job)
	return domain.JobAccelerationConfig{
		JobID:               job.ID,
		TenantID:            tenantID,
		ResourceScope:       scope,
		CreatedBy:           auth.User.ID,
		Catalog:             catalog,
		DatabaseName:        database,
		Table:               table,
		Enabled:             config.Enabled,
		TargetSourceID:      strings.TrimSpace(config.TargetSourceID),
		TargetCluster:       strings.TrimSpace(config.TargetCluster),
		EngineMode:          domain.JobAccelerationEngineMode(config.EngineMode),
		VersionField:        strings.TrimSpace(config.VersionField),
		PartitionEnabled:    config.PartitionEnabled,
		PartitionExpression: strings.TrimSpace(config.PartitionExpression),
		TTLDays:             config.TTLDays,
	}
}

func jobAccelerationDefaultStatus(
	auth AuthContext,
	job domain.SyncJob,
	config JobAccelerationConfig,
) domain.JobAccelerationStatus {
	tenantID, scope := auth.TenantScope()
	if strings.TrimSpace(tenantID) == "" {
		tenantID = job.TenantID
	}
	if scope == "" {
		scope = tenantScopeForJob(job)
	}
	return domain.JobAccelerationStatus{
		JobID:         job.ID,
		TenantID:      tenantID,
		ResourceScope: scope,
		Catalog:       firstNonEmpty(strings.TrimSpace(job.TargetCatalog), jobAccelerationDefaultCatalog),
		DatabaseName:  strings.TrimSpace(job.TargetDatabase),
		Table:         strings.TrimSpace(job.TargetTable),
		Enabled:       config.Enabled,
		State:         defaultJobAccelerationState(config.Enabled),
		StatusMessage: defaultJobAccelerationStatusMessage(config.Enabled),
		UpdatedAt:     time.Now(),
	}
}

func tenantScopeForJob(job domain.SyncJob) domain.ResourceScope {
	if job.ResourceScope != "" {
		return job.ResourceScope
	}
	return domain.ResourceScopePlatformInternal
}

func pickJobAccelerationUpdatedAt(
	storedConfig *domain.JobAccelerationConfig,
	asset LakehouseAssetDetail,
	job domain.SyncJob,
) *time.Time {
	switch {
	case storedConfig != nil && !storedConfig.UpdatedAt.IsZero():
		return timePointer(storedConfig.UpdatedAt)
	case asset.LatestWriteAt != nil && !asset.LatestWriteAt.IsZero():
		return timePointer(*asset.LatestWriteAt)
	case !asset.UpdatedAt.IsZero():
		return timePointer(asset.UpdatedAt)
	case !job.UpdatedAt.IsZero():
		return timePointer(job.UpdatedAt)
	default:
		return nil
	}
}

func timePointer(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	copyValue := value
	return &copyValue
}

func isJobAccelerationNotFound(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(strings.TrimSpace(err.Error())), "not found")
}

func buildJobAccelerationRuntime(
	config JobAccelerationConfig,
	status *domain.JobAccelerationStatus,
	fallback *LakehouseAssetAcceleration,
) JobAccelerationRuntime {
	switch {
	case status != nil:
		return buildJobAccelerationRuntimeFromStatus(config, *status)
	case fallback != nil:
		return buildJobAccelerationRuntimeFromAssetAcceleration(config, *fallback)
	default:
		return buildDefaultJobAccelerationRuntime(config)
	}
}

func buildJobAccelerationRuntimeFromStatus(
	config JobAccelerationConfig,
	status domain.JobAccelerationStatus,
) JobAccelerationRuntime {
	state := status.State
	if state == "" {
		state = defaultJobAccelerationState(config.Enabled)
	}
	statusMessage := strings.TrimSpace(status.StatusMessage)
	if statusMessage == "" {
		statusMessage = jobAccelerationStateLabel(state)
	}

	return JobAccelerationRuntime{
		Enabled:         config.Enabled,
		State:           state,
		StateLabel:      jobAccelerationStateLabel(state),
		StatusMessage:   statusMessage,
		LastSyncAt:      status.LastSyncAt,
		LastSyncDisplay: formatJobAccelerationLastSyncDisplay(config.Enabled, status.LastSyncAt),
		LagDisplay:      formatJobAccelerationLagDisplay(config.Enabled, status.LagSeconds, status.LastSyncAt),
		LastSnapshotID:  strings.TrimSpace(status.LastSnapshotID),
		LastRunID:       strings.TrimSpace(status.LastRunID),
		LastRunStatus:   status.LastRunStatus,
		LastRowsSynced:  status.LastRowsSynced,
		LastError:       strings.TrimSpace(status.LastError),
		RecentRuns:      buildJobAccelerationRuntimeRuns(status.RecentRuns),
	}
}

func buildJobAccelerationRuntimeFromAssetAcceleration(
	config JobAccelerationConfig,
	acceleration LakehouseAssetAcceleration,
) JobAccelerationRuntime {
	state := mapLakehouseAssetAccelerationState(acceleration.Status, acceleration.Enabled)
	statusMessage := strings.TrimSpace(acceleration.StatusLabel)
	if statusMessage == "" {
		statusMessage = jobAccelerationStateLabel(state)
	}

	runs := make([]JobAccelerationRuntimeRun, 0, len(acceleration.RecentRuns))
	for _, run := range acceleration.RecentRuns {
		runState := mapLakehouseAssetAccelerationState(run.StatusTone, true)
		runs = append(runs, JobAccelerationRuntimeRun{
			ID:          strings.TrimSpace(run.ID),
			Label:       strings.TrimSpace(run.Label),
			State:       runState,
			StateLabel:  firstNonEmpty(strings.TrimSpace(run.StatusLabel), jobAccelerationStateLabel(runState)),
			StatusTone:  string(run.StatusTone),
			FinishedAt:  run.FinishedAt,
			RowsDisplay: firstNonEmpty(strings.TrimSpace(run.RowsDisplay), "未知"),
			LagDisplay:  firstNonEmpty(strings.TrimSpace(run.LagDisplay), "未知"),
			SnapshotID:  strings.TrimSpace(run.SnapshotID),
		})
	}

	return JobAccelerationRuntime{
		Enabled:         config.Enabled,
		State:           state,
		StateLabel:      jobAccelerationStateLabel(state),
		StatusMessage:   statusMessage,
		LastSyncAt:      acceleration.LastSyncAt,
		LastSyncDisplay: firstNonEmpty(strings.TrimSpace(acceleration.LastSyncDisplay), formatJobAccelerationLastSyncDisplay(config.Enabled, acceleration.LastSyncAt)),
		LagDisplay:      firstNonEmpty(strings.TrimSpace(acceleration.LagDisplay), "未知"),
		LastSnapshotID:  strings.TrimSpace(acceleration.LastSnapshotID),
		RecentRuns:      runs,
	}
}

func buildDefaultJobAccelerationRuntime(config JobAccelerationConfig) JobAccelerationRuntime {
	state := defaultJobAccelerationState(config.Enabled)
	return JobAccelerationRuntime{
		Enabled:         config.Enabled,
		State:           state,
		StateLabel:      jobAccelerationStateLabel(state),
		StatusMessage:   defaultJobAccelerationStatusMessage(config.Enabled),
		LastSyncDisplay: formatJobAccelerationLastSyncDisplay(config.Enabled, nil),
		LagDisplay:      formatJobAccelerationLagDisplay(config.Enabled, 0, nil),
		RecentRuns:      []JobAccelerationRuntimeRun{},
	}
}

func defaultJobAccelerationState(enabled bool) domain.JobAccelerationState {
	if !enabled {
		return domain.JobAccelerationStateDisabled
	}
	return domain.JobAccelerationStatePending
}

func defaultJobAccelerationStatusMessage(enabled bool) string {
	if !enabled {
		return "任务加速未启用"
	}
	return "任务加速配置已保存，等待实际加速链路部署。"
}

func buildJobAccelerationRuntimeRuns(runs []domain.JobAccelerationRun) []JobAccelerationRuntimeRun {
	items := make([]JobAccelerationRuntimeRun, 0, len(runs))
	for _, run := range runs {
		state := run.State
		if state == "" {
			state = domain.JobAccelerationStateUnknown
		}
		items = append(items, JobAccelerationRuntimeRun{
			ID:           strings.TrimSpace(run.ID),
			Label:        strings.TrimSpace(run.Label),
			State:        state,
			StateLabel:   jobAccelerationStateLabel(state),
			StatusTone:   string(jobAccelerationQualityFromState(state)),
			FinishedAt:   run.FinishedAt,
			SnapshotID:   strings.TrimSpace(run.SnapshotID),
			RowsDisplay:  formatJobAccelerationRowsDisplay(run.RowsSynced),
			LagDisplay:   formatJobAccelerationLagDisplay(true, run.LagSeconds, run.FinishedAt),
			ErrorSummary: strings.TrimSpace(run.ErrorSummary),
		})
	}
	return items
}

func buildJobAccelerationStatusView(
	config JobAccelerationConfig,
	preview JobAccelerationPreview,
	runtime JobAccelerationRuntime,
) JobAccelerationStatusView {
	mode := jobAccelerationModeFromConfig(config)
	engineStrategy := jobAccelerationEngineStrategyFromConfig(config)
	statusTone := string(jobAccelerationQualityFromState(runtime.State))
	statusLabel := firstNonEmpty(strings.TrimSpace(runtime.StatusMessage), runtime.StateLabel)
	lastSnapshotID := strings.TrimSpace(runtime.LastSnapshotID)
	if lastSnapshotID == "" {
		if config.Enabled {
			lastSnapshotID = "待同步"
		} else {
			lastSnapshotID = "未启用"
		}
	}

	return JobAccelerationStatusView{
		Enabled:             config.Enabled,
		Status:              statusTone,
		StatusTone:          statusTone,
		StatusLabel:         statusLabel,
		Mode:                mode,
		ModeLabel:           lakehouseAssetAccelerationModeLabel(mode),
		TargetCluster:       firstNonEmpty(strings.TrimSpace(preview.TargetCluster), strings.TrimSpace(config.TargetCluster)),
		TargetDatabase:      strings.TrimSpace(preview.TargetDatabase),
		TargetTable:         strings.TrimSpace(preview.TargetTable),
		BusinessTimeField:   strings.TrimSpace(config.VersionField),
		EngineStrategy:      engineStrategy,
		EngineStrategyLabel: firstNonEmpty(strings.TrimSpace(preview.EngineLabel), lakehouseAssetAccelerationEngineStrategyLabel(engineStrategy)),
		EnginePreview:       strings.TrimSpace(preview.EngineExpression),
		SyncMethod:          firstNonEmpty(strings.TrimSpace(preview.SyncModeLabel), jobAccelerationSyncModeLabel),
		SyncIntervalValue:   5,
		SyncIntervalUnit:    "minute",
		InitialLoadValue:    0,
		InitialLoadUnit:     "day",
		HotRetentionValue:   config.TTLDays,
		HotRetentionUnit:    "day",
		PartitionBy:         firstNonEmpty(strings.TrimSpace(preview.PartitionByLabel), strings.TrimSpace(preview.PartitionBySQL)),
		OrderBy:             strings.TrimSpace(preview.OrderByLabel),
		TTLExpression:       strings.TrimSpace(preview.TTLSQL),
		LastSyncAt:          runtime.LastSyncAt,
		LastSyncDisplay:     runtime.LastSyncDisplay,
		LagDisplay:          runtime.LagDisplay,
		LastSnapshotID:      lastSnapshotID,
		LastRunID:           strings.TrimSpace(runtime.LastRunID),
		LastRunStatus:       runtime.LastRunStatus,
		LastRowsSynced:      runtime.LastRowsSynced,
		LastError:           strings.TrimSpace(runtime.LastError),
		DDLPreview:          preview.DDL,
		RecentRuns:          buildJobAccelerationStatusRuns(runtime.RecentRuns),
	}
}

func buildJobAccelerationStatusRuns(runs []JobAccelerationRuntimeRun) []JobAccelerationStatusRun {
	items := make([]JobAccelerationStatusRun, 0, len(runs))
	for _, run := range runs {
		statusTone := firstNonEmpty(strings.TrimSpace(run.StatusTone), string(jobAccelerationQualityFromState(run.State)))
		items = append(items, JobAccelerationStatusRun{
			ID:           strings.TrimSpace(run.ID),
			Label:        strings.TrimSpace(run.Label),
			Status:       statusTone,
			StatusLabel:  firstNonEmpty(strings.TrimSpace(run.StateLabel), jobAccelerationStateLabel(run.State)),
			StatusTone:   statusTone,
			FinishedAt:   run.FinishedAt,
			SnapshotID:   strings.TrimSpace(run.SnapshotID),
			RowsDisplay:  firstNonEmpty(strings.TrimSpace(run.RowsDisplay), "未知"),
			LagDisplay:   firstNonEmpty(strings.TrimSpace(run.LagDisplay), "未知"),
			ErrorSummary: strings.TrimSpace(run.ErrorSummary),
		})
	}
	return items
}

func jobAccelerationModeFromConfig(config JobAccelerationConfig) LakehouseAssetAccelerationMode {
	if config.EngineMode == JobAccelerationEngineReplacingMergeTree {
		return LakehouseAssetAccelerationModeLatest
	}
	return LakehouseAssetAccelerationModeDetail
}

func jobAccelerationEngineStrategyFromConfig(config JobAccelerationConfig) LakehouseAssetAccelerationEngineStrategy {
	if config.EngineMode == JobAccelerationEngineReplacingMergeTree {
		return LakehouseAssetAccelerationEngineStrategyLatest
	}
	return LakehouseAssetAccelerationEngineStrategyAppend
}

func jobAccelerationStateLabel(state domain.JobAccelerationState) string {
	switch state {
	case domain.JobAccelerationStatePending:
		return "待启动"
	case domain.JobAccelerationStateRunning:
		return "同步中"
	case domain.JobAccelerationStateHealthy:
		return "运行正常"
	case domain.JobAccelerationStateFailed:
		return "同步失败"
	case domain.JobAccelerationStateDisabled:
		return "未启用"
	default:
		return "未知"
	}
}

func mapLakehouseAssetAccelerationState(status LakehouseAssetQuality, enabled bool) domain.JobAccelerationState {
	switch status {
	case LakehouseAssetQualityHealthy:
		return domain.JobAccelerationStateHealthy
	case LakehouseAssetQualityObserving:
		if enabled {
			return domain.JobAccelerationStateRunning
		}
		return domain.JobAccelerationStatePending
	case LakehouseAssetQualityError:
		return domain.JobAccelerationStateFailed
	default:
		if !enabled {
			return domain.JobAccelerationStateDisabled
		}
		return domain.JobAccelerationStateUnknown
	}
}

func jobAccelerationQualityFromState(state domain.JobAccelerationState) LakehouseAssetQuality {
	switch state {
	case domain.JobAccelerationStateHealthy:
		return LakehouseAssetQualityHealthy
	case domain.JobAccelerationStatePending, domain.JobAccelerationStateRunning:
		return LakehouseAssetQualityObserving
	case domain.JobAccelerationStateFailed:
		return LakehouseAssetQualityError
	default:
		return LakehouseAssetQualityUnknown
	}
}

func formatJobAccelerationLastSyncDisplay(enabled bool, value *time.Time) string {
	if !enabled {
		return "未启用"
	}
	if value == nil || value.IsZero() {
		return "待同步"
	}
	return formatLakehouseAssetRelativeTime(value)
}

func formatJobAccelerationLagDisplay(enabled bool, lagSeconds int64, lastSyncAt *time.Time) string {
	if !enabled {
		return "未启用"
	}
	if lagSeconds > 0 {
		return formatJobAccelerationDuration(time.Duration(lagSeconds) * time.Second)
	}
	if lastSyncAt == nil || lastSyncAt.IsZero() {
		return "待同步"
	}
	return "已同步"
}

func formatJobAccelerationDuration(value time.Duration) string {
	switch {
	case value < time.Minute:
		seconds := value / time.Second
		if seconds < 1 {
			seconds = 1
		}
		return fmt.Sprintf("%d 秒", seconds)
	case value < time.Hour:
		minutes := value / time.Minute
		if minutes < 1 {
			minutes = 1
		}
		return fmt.Sprintf("%d 分钟", minutes)
	case value < 24*time.Hour:
		hours := value / time.Hour
		if hours < 1 {
			hours = 1
		}
		return fmt.Sprintf("%d 小时", hours)
	default:
		days := value / (24 * time.Hour)
		if days < 1 {
			days = 1
		}
		return fmt.Sprintf("%d 天", days)
	}
}

func formatJobAccelerationRowsDisplay(value int64) string {
	if value <= 0 {
		return "未知"
	}
	copyValue := value
	return formatLakehouseAssetRowCount(&copyValue)
}

func compactJobAccelerationWarnings(values ...string) []string {
	seen := make(map[string]struct{}, len(values))
	items := make([]string, 0, len(values))
	for _, value := range values {
		text := strings.TrimSpace(value)
		if text == "" {
			continue
		}
		if _, ok := seen[text]; ok {
			continue
		}
		seen[text] = struct{}{}
		items = append(items, text)
	}
	return items
}

func joinJobAccelerationWarnings(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return strings.Join(values, "\n")
}

func (s *JobAccelerationService) loadFallbackJobAccelerationConfig(
	tenantID string,
	asset LakehouseAssetDetail,
) (domain.JobAccelerationConfig, error) {
	if s == nil || s.store == nil {
		return domain.JobAccelerationConfig{}, errors.New("job acceleration config not found")
	}

	configs, err := s.store.ListJobAccelerationConfigsByTable(tenantID, lakehouseAssetAccelerationTableKey(asset))
	if err != nil {
		return domain.JobAccelerationConfig{}, err
	}
	for _, config := range configs {
		if strings.TrimSpace(config.JobID) != "" {
			return config, nil
		}
	}
	return domain.JobAccelerationConfig{}, errors.New("job acceleration config not found")
}

func (s *JobAccelerationService) loadFallbackJobAccelerationStatus(
	tenantID string,
	asset LakehouseAssetDetail,
) (domain.JobAccelerationStatus, error) {
	if s == nil || s.store == nil {
		return domain.JobAccelerationStatus{}, errors.New("job acceleration status not found")
	}

	statuses, err := s.store.ListJobAccelerationStatusesByTable(tenantID, lakehouseAssetAccelerationTableKey(asset))
	if err != nil {
		return domain.JobAccelerationStatus{}, err
	}
	for _, status := range statuses {
		if strings.TrimSpace(status.JobID) != "" {
			return status, nil
		}
	}
	return domain.JobAccelerationStatus{}, errors.New("job acceleration status not found")
}

func (s *LakehouseAssetService) loadStoredLakehouseAssetAcceleration(
	tenantID string,
	asset LakehouseAssetDetail,
) *LakehouseAssetAcceleration {
	if s == nil || s.store == nil {
		return nil
	}

	key := lakehouseAssetAccelerationTableKey(asset)
	configs, err := s.store.ListJobAccelerationConfigsByTable(tenantID, key)
	if err != nil || len(configs) == 0 {
		return nil
	}

	sort.SliceStable(configs, func(i, j int) bool {
		if configs[i].Enabled != configs[j].Enabled {
			return configs[i].Enabled
		}
		if !configs[i].UpdatedAt.Equal(configs[j].UpdatedAt) {
			return configs[i].UpdatedAt.After(configs[j].UpdatedAt)
		}
		if !configs[i].CreatedAt.Equal(configs[j].CreatedAt) {
			return configs[i].CreatedAt.After(configs[j].CreatedAt)
		}
		return strings.ToLower(configs[i].JobID) < strings.ToLower(configs[j].JobID)
	})
	config := configs[0]

	statuses, err := s.store.ListJobAccelerationStatusesByTable(tenantID, key)
	if err != nil {
		statuses = nil
	}

	var status *domain.JobAccelerationStatus
	for i := range statuses {
		if strings.EqualFold(strings.TrimSpace(statuses[i].JobID), strings.TrimSpace(config.JobID)) {
			status = &statuses[i]
			break
		}
	}
	return s.buildLakehouseAssetAcceleration(asset, config.JobID, config, status)
}

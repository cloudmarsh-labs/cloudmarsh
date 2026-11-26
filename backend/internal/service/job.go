package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"k8s.io/apimachinery/pkg/runtime/schema"

	"lakehouse-platform/backend/internal/alert"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type JobService struct {
	store      *store.Repository
	templates  *ArtifactTemplateService
	releaser   *KubernetesReleaseService
	ai         *AISQLService
	runs       *JobRunTrackerService
	lineage    *LineageService
	dagRuns    dagRunFailer
	logArchive *RuntimeLogArchiveService
	asyncMu    sync.Mutex
	asyncWG    sync.WaitGroup
	stopping   bool
}

type dagRunFailer interface {
	FailRunningDAGRunsForJob(ctx context.Context, auth AuthContext, job domain.SyncJob, reason string) error
}

type JobPage struct {
	Items    []domain.SyncJob `json:"items"`
	Total    int64            `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
}

type JobPageFilter struct {
	Query                 string
	SyncMode              domain.SyncMode
	LastRunStatus         domain.JobRunStatus
	IncludeBackfillClones bool
}

type CreateJobInput struct {
	JobType        domain.JobType              `json:"jobType"`
	Name           string                      `json:"name"`
	SourceID       string                      `json:"sourceId"`
	SourceTableID  string                      `json:"sourceTableId"`
	SourceCatalog  string                      `json:"sourceCatalog"`
	SourceDatabase string                      `json:"sourceDatabase"`
	SourceTable    string                      `json:"sourceTable"`
	TargetSourceID string                      `json:"targetSourceId"`
	TargetCatalog  string                      `json:"targetCatalog"`
	TargetDatabase string                      `json:"targetDatabase"`
	TargetTable    string                      `json:"targetTable"`
	TargetHTTPPort int                         `json:"targetHttpPort"`
	SyncMode       domain.SyncMode             `json:"syncMode"`
	SQLMode        domain.SQLMode              `json:"sqlMode"`
	Schedule       domain.ScheduleSpec         `json:"schedule"`
	Resources      domain.ResourceSpec         `json:"resources"`
	ClickHouseSink domain.ClickHouseSinkConfig `json:"clickHouseSink"`
	DorisSink      domain.DorisSinkConfig      `json:"dorisSink"`
	Incremental    domain.IncrementalConfig    `json:"incremental"`
	CDC            domain.CDCConfig            `json:"cdc"`
	Kafka          domain.KafkaJobConfig       `json:"kafka,omitempty"`
	CDCYAML        domain.CDCYAMLJobConfig     `json:"cdcYaml"`
	SQLOverride    string                      `json:"sqlOverride"`

	allocateCDCServerID bool
}

type UpdateJobInput struct {
	JobType        domain.JobType              `json:"jobType"`
	Name           string                      `json:"name"`
	SourceID       string                      `json:"sourceId"`
	SourceTableID  string                      `json:"sourceTableId"`
	SourceCatalog  string                      `json:"sourceCatalog"`
	SourceDatabase string                      `json:"sourceDatabase"`
	SourceTable    string                      `json:"sourceTable"`
	TargetSourceID string                      `json:"targetSourceId"`
	TargetCatalog  string                      `json:"targetCatalog"`
	TargetDatabase string                      `json:"targetDatabase"`
	TargetTable    string                      `json:"targetTable"`
	TargetHTTPPort int                         `json:"targetHttpPort"`
	SyncMode       domain.SyncMode             `json:"syncMode"`
	Schedule       domain.ScheduleSpec         `json:"schedule"`
	Resources      domain.ResourceSpec         `json:"resources"`
	ClickHouseSink domain.ClickHouseSinkConfig `json:"clickHouseSink"`
	DorisSink      domain.DorisSinkConfig      `json:"dorisSink"`
	Incremental    domain.IncrementalConfig    `json:"incremental"`
	CDC            domain.CDCConfig            `json:"cdc"`
	Kafka          domain.KafkaJobConfig       `json:"kafka,omitempty"`
	CDCYAML        domain.CDCYAMLJobConfig     `json:"cdcYaml"`
}

type UpdateJobArtifactsInput struct {
	SQL                 string `json:"sql"`
	FlinkDeploymentYAML string `json:"flinkDeploymentYaml"`
	CronJobYAML         string `json:"cronJobYaml"`
}

type ApplyAISQLInput struct {
	SQL string `json:"sql"`
}

type GenerateAISQLInput struct {
	UserPrompt string `json:"userPrompt"`
	CurrentSQL string `json:"currentSql"`
}

type AnalyzeRuntimeLogsInput struct {
	UserPrompt string `json:"userPrompt"`
}

func NewJobService(store *store.Repository, templates *ArtifactTemplateService, releaser *KubernetesReleaseService, ai *AISQLService, alerts ...*alert.Service) *JobService {
	var alertService *alert.Service
	if len(alerts) > 0 {
		alertService = alerts[0]
	}
	runs := NewJobRunTrackerService(store, releaser, templates, ai, alertService)
	return &JobService{store: store, templates: templates, releaser: releaser, ai: ai, runs: runs}
}

// AIEnabled exposes the optional generic AI capability without exposing the
// provider configuration to the API layer.
func (s *JobService) AIEnabled() bool {
	return s != nil && s.ai != nil && s.ai.Enabled()
}

func (s *JobService) SetLineageService(lineage *LineageService) {
	s.lineage = lineage
	if s.runs != nil {
		s.runs.SetLineageService(lineage)
	}
}

func (s *JobService) SetDAGRunFailer(failer dagRunFailer) {
	s.dagRuns = failer
}

func (s *JobService) SetRuntimeLogArchiveService(archive *RuntimeLogArchiveService) {
	s.logArchive = archive
	if s.runs != nil {
		s.runs.SetRuntimeLogArchiveService(archive, s.runtimeResourcesForJob)
	}
}

func (s *JobService) StartRunTracker(ctx context.Context) {
	if s.runs == nil {
		return
	}
	s.runs.StartBackgroundSync(ctx)
}

func (s *JobService) RunTracker() *JobRunTrackerService {
	if s == nil {
		return nil
	}
	return s.runs
}

func (s *JobService) List(auth AuthContext) ([]domain.SyncJob, error) {
	jobs, err := s.store.ListJobs(auth.CurrentTenantID)
	if err != nil {
		return nil, err
	}
	if s.runs == nil {
		return omitCDCYAMLTableTransforms(jobs), nil
	}
	jobs, err = s.runs.AttachLatestRuns(auth.CurrentTenantID, jobs)
	if err != nil {
		return nil, err
	}
	return omitCDCYAMLTableTransforms(jobs), nil
}

func (s *JobService) ListPage(auth AuthContext, page int, pageSize int, filter JobPageFilter) (JobPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	jobs, total, err := s.store.ListJobsPage(auth.CurrentTenantID, page, pageSize, store.JobListFilter{
		Query:                 filter.Query,
		SyncMode:              filter.SyncMode,
		LastRunStatus:         filter.LastRunStatus,
		IncludeBackfillClones: filter.IncludeBackfillClones,
	})
	if err != nil {
		return JobPage{}, err
	}
	if total > 0 && len(jobs) == 0 && page > 1 {
		page = int((total + int64(pageSize) - 1) / int64(pageSize))
		jobs, total, err = s.store.ListJobsPage(auth.CurrentTenantID, page, pageSize, store.JobListFilter{
			Query:                 filter.Query,
			SyncMode:              filter.SyncMode,
			LastRunStatus:         filter.LastRunStatus,
			IncludeBackfillClones: filter.IncludeBackfillClones,
		})
		if err != nil {
			return JobPage{}, err
		}
	}
	if s.runs != nil {
		jobs, err = s.runs.AttachLatestRuns(auth.CurrentTenantID, jobs)
		if err != nil {
			return JobPage{}, err
		}
	}
	jobs = omitCDCYAMLTableTransforms(jobs)
	return JobPage{
		Items:    jobs,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *JobService) Create(auth AuthContext, input CreateJobInput) (domain.SyncJob, error) {
	input = normalizeCreateJobInput(input)
	jobType := normalizeJobType(input.JobType)
	input.DorisSink = normalizeDorisSinkDefaults(jobType, input.DorisSink)
	endpoints, err := normalizeDorisSyncEndpoints(input.DorisSink.MultiEndpointEnabled, input.DorisSink.Endpoints)
	if err != nil {
		return domain.SyncJob{}, err
	}
	input.DorisSink.Endpoints = endpoints
	if jobType == domain.JobTypeAcceleration {
		input.SourceID = domain.LakehouseSourceID
		input.SourceTableID = ""
		input.TargetDatabase = input.SourceDatabase
		input.TargetTable = input.SourceTable
		if input.SyncMode == "" {
			input.SyncMode = domain.SyncModeOverwrite
		}
		input.SQLMode = domain.SQLModeTemplate
		input.Schedule = domain.ScheduleSpec{Enabled: false, Cron: ""}
		input.CDC = domain.CDCConfig{}
	}
	if jobType == domain.JobTypeDorisSync {
		input.Resources = normalizeResourceSpec(input.Resources)
	}
	if jobType == domain.JobTypeCDCYAML {
		var err error
		input, err = s.normalizeCDCYAMLCreateInput(auth, input)
		if err != nil {
			return domain.SyncJob{}, err
		}
	}
	if jobType != domain.JobTypeCDCYAML && !isLakehouseEndpoint(input.SourceID) {
		if table, ok, err := s.resolveExternalSourceTable(auth, input.SourceID, input.SourceTableID, input.TargetSourceID); err != nil {
			return domain.SyncJob{}, err
		} else if ok {
			input.SourceDatabase = table.DatabaseName
			input.SourceTable = table.TableName
		}
	}
	if err := s.validateJobEndpoints(auth, jobType, input.SourceID, input.SourceTableID, input.TargetSourceID, input.SourceCatalog, input.SourceDatabase, input.SourceTable, input.TargetDatabase, input.TargetTable); err != nil {
		return domain.SyncJob{}, err
	}
	if err := s.validateSyncModeForSource(auth, input.SyncMode, input.SourceID, input.TargetSourceID); err != nil {
		return domain.SyncJob{}, err
	}
	var cdc domain.CDCConfig
	if jobType == domain.JobTypeCDCYAML {
		cdc = input.CDC
	} else {
		cdc, err = s.normalizeCDCConfigForJob(auth, input.SyncMode, input.SourceID, input.SourceTableID, input.TargetSourceID, input.CDC)
		if err != nil {
			return domain.SyncJob{}, err
		}
	}
	var incremental domain.IncrementalConfig
	if jobType == domain.JobTypeAcceleration {
		incremental, err = s.normalizeAccelerationIncrementalConfig(domain.SyncJob{
			SourceCatalog:  input.SourceCatalog,
			SourceDatabase: input.SourceDatabase,
			SourceTable:    input.SourceTable,
		}, input.SyncMode, input.Incremental)
	} else {
		incremental, err = s.normalizeIncrementalConfigForJob(auth, input.SyncMode, input.SourceID, input.SourceTableID, input.TargetSourceID, input.Incremental)
	}
	if err != nil {
		return domain.SyncJob{}, err
	}

	now := time.Now()
	tenantID, scope := auth.TenantScope()
	schedule := normalizeSchedule(input.Schedule)
	if input.SyncMode == domain.SyncModeCDC {
		schedule = domain.ScheduleSpec{Enabled: false, Cron: ""}
	}
	if err := validateSchedule(schedule); err != nil {
		return domain.SyncJob{}, err
	}
	jobID := store.NewID("job")
	job := domain.SyncJob{
		ID:                      jobID,
		TenantID:                tenantID,
		ResourceScope:           scope,
		CreatedBy:               auth.User.ID,
		JobType:                 jobType,
		Name:                    input.Name,
		RuntimeName:             newJobRuntimeName(jobID),
		SourceID:                input.SourceID,
		SourceTableID:           input.SourceTableID,
		SourceCatalog:           input.SourceCatalog,
		SourceDatabase:          input.SourceDatabase,
		SourceTable:             input.SourceTable,
		TargetSourceID:          input.TargetSourceID,
		TargetCatalog:           input.TargetCatalog,
		TargetDatabase:          input.TargetDatabase,
		TargetTable:             input.TargetTable,
		SyncMode:                input.SyncMode,
		SQLMode:                 input.SQLMode,
		Status:                  domain.JobStatusDraft,
		Schedule:                schedule,
		Resources:               input.Resources,
		ClickHouseSink:          normalizeClickHouseSinkInput(input.ClickHouseSink),
		DorisSink:               preserveDorisSinkCredentials(normalizeDorisSinkInput(input.DorisSink, input.TargetHTTPPort), domain.DorisSinkConfig{}),
		Incremental:             incremental,
		CDC:                     cdc,
		Kafka:                   cdc.Kafka,
		SQLOverride:             stripManagedBootstrapSQL(input.SQLOverride),
		FlinkDeploymentOverride: "",
		CronJobOverride:         "",
		CreatedAt:               now,
		UpdatedAt:               now,
	}
	if jobType == domain.JobTypeDorisSync {
		applyFirstDorisEndpoint(&job)
		job.Schedule = domain.ScheduleSpec{Enabled: true, Cron: dorisScheduleCron(normalizedDorisScheduleHours(job))}
		job.Resources = normalizeResourceSpec(job.Resources)
	}
	if jobType == domain.JobTypeCDCYAML {
		job.Incremental = domain.IncrementalConfig{Enabled: false, Conditions: []domain.IncrementalCondition{}}
		job.SQLOverride = strings.TrimSpace(input.SQLOverride)
		selection, err := s.loadCDCYAMLSourceSelection(
			auth,
			input.SourceID,
			input.SourceTableID,
			input.SourceDatabase,
			input.CDCYAML,
		)
		if err != nil {
			return domain.SyncJob{}, err
		}
		job.CDCYAMLConfig = normalizeCDCYAMLConfigInput(input.CDCYAML, job, selection.anchorTable(), selection.Tables, now)
		job.CDCYAMLConfig.TableTransforms = cloneCDCYAMLTableTransforms(job.CDC.TableTransforms)
	}
	var created domain.SyncJob
	if jobType == domain.JobTypeCDCYAML {
		if input.allocateCDCServerID {
			created, err = s.store.CreateCDCYAMLJob(job)
		} else {
			created, err = s.store.CreateJob(job)
		}
	} else if input.allocateCDCServerID && job.SyncMode == domain.SyncModeCDC && job.CDC.ServerID != "" {
		job.CDC.ServerID = ""
		created, err = s.store.CreateJobWithAllocatedCDCServerID(job)
	} else {
		created, err = s.store.CreateJob(job)
	}
	if err != nil {
		return domain.SyncJob{}, err
	}
	rebuildLineageBestEffort(s.lineage, auth, created, "")
	attachCDCYAMLTableTransforms(&created)
	return created, nil
}

func (s *JobService) Update(auth AuthContext, id string, input UpdateJobInput) (domain.SyncJob, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.SyncJob{}, err
	}
	if isCDCYAMLJob(job) {
		return s.updateCDCYAMLJob(auth, job, input)
	}
	if isAccelerationJob(job) {
		input.SourceID = domain.LakehouseSourceID
		input.SourceTableID = ""
		input.TargetDatabase = strings.TrimSpace(input.SourceDatabase)
		input.TargetTable = strings.TrimSpace(input.SourceTable)
		if input.SyncMode == "" {
			input.SyncMode = job.SyncMode
		}
		input.Schedule = domain.ScheduleSpec{Enabled: false, Cron: ""}
		input.CDC = domain.CDCConfig{}
	}

	input.JobType = normalizeJobType(job.JobType)
	input.DorisSink = normalizeDorisSinkDefaults(job.JobType, input.DorisSink)
	endpoints, err := normalizeDorisSyncEndpoints(input.DorisSink.MultiEndpointEnabled, input.DorisSink.Endpoints)
	if err != nil {
		return domain.SyncJob{}, err
	}
	input.DorisSink.Endpoints = endpoints
	nextSchedule := normalizeSchedule(input.Schedule)
	if isDorisSyncJob(job) {
		scheduleHours := normalizedDorisScheduleHours(job)
		if input.DorisSink.ScheduleHours != 0 {
			scheduleHours = input.DorisSink.ScheduleHours
		}
		if scheduleHours == 24 || scheduleHours == 12 {
			nextSchedule = domain.ScheduleSpec{Enabled: true, Cron: dorisScheduleCron(scheduleHours)}
		}
	}
	scheduleChanged := job.Schedule.Enabled != nextSchedule.Enabled || job.Schedule.Cron != nextSchedule.Cron
	sourceID := job.SourceID
	sourceTableID := job.SourceTableID
	if job.Status == domain.JobStatusDraft {
		if strings.TrimSpace(input.SourceID) != "" {
			sourceID = normalizeEndpointID(input.SourceID)
		}
		if strings.TrimSpace(input.SourceTableID) != "" || isLakehouseEndpoint(sourceID) {
			sourceTableID = strings.TrimSpace(input.SourceTableID)
		}
		if isLakehouseEndpoint(sourceID) {
			sourceTableID = ""
		}
	}
	targetSourceID := normalizeEndpointID(input.TargetSourceID)
	sourceCatalog := strings.TrimSpace(input.SourceCatalog)
	sourceDatabase := strings.TrimSpace(input.SourceDatabase)
	sourceTable := strings.TrimSpace(input.SourceTable)
	if isLakehouseEndpoint(sourceID) {
		if sourceCatalog == "" {
			sourceCatalog = job.SourceCatalog
		}
		if sourceDatabase == "" {
			sourceDatabase = job.SourceDatabase
		}
		if sourceTable == "" {
			sourceTable = job.SourceTable
		}
	}
	if isAccelerationJob(job) {
		input.TargetDatabase = sourceDatabase
		input.TargetTable = sourceTable
	}
	if table, ok, err := s.resolveExternalSourceTable(auth, sourceID, sourceTableID, targetSourceID); err != nil {
		return domain.SyncJob{}, err
	} else if ok {
		sourceDatabase = table.DatabaseName
		sourceTable = table.TableName
	}
	clickHouseSink := normalizeClickHouseSinkInput(input.ClickHouseSink)
	dorisSink := normalizeDorisSinkInput(input.DorisSink, input.TargetHTTPPort)
	if strings.TrimSpace(dorisSink.IncrementalField) != "" {
		dorisSink.IncrementalField = strings.TrimSpace(dorisSink.IncrementalField)
	}
	if err := s.validateJobEndpoints(auth, normalizeJobType(job.JobType), sourceID, sourceTableID, targetSourceID, sourceCatalog, sourceDatabase, sourceTable, input.TargetDatabase, input.TargetTable); err != nil {
		return domain.SyncJob{}, err
	}
	if err := s.validateSyncModeForSource(auth, input.SyncMode, sourceID, targetSourceID); err != nil {
		return domain.SyncJob{}, err
	}
	input.Kafka = normalizeKafkaJobInput(input.Kafka, input.CDC.Kafka)
	if !isEmptyKafkaJobConfig(input.Kafka) {
		input.CDC.Kafka = &input.Kafka
	}
	cdc, err := s.normalizeCDCConfigForJob(auth, input.SyncMode, sourceID, sourceTableID, targetSourceID, input.CDC)
	if err != nil {
		return domain.SyncJob{}, err
	}
	var incremental domain.IncrementalConfig
	accelerationSourceChanged := false
	if isAccelerationJob(job) {
		candidate := job
		candidate.SourceCatalog = sourceCatalog
		candidate.SourceDatabase = sourceDatabase
		candidate.SourceTable = sourceTable
		candidate.TargetSourceID = targetSourceID
		accelerationSourceChanged = !sameAccelerationSource(job, candidate)
		if accelerationSourceChanged {
			candidate.Incremental = emptyIncrementalConfig()
		}
		incremental, err = s.normalizeAccelerationIncrementalConfig(candidate, input.SyncMode, input.Incremental)
	} else {
		incremental, err = s.normalizeIncrementalConfigForJob(auth, input.SyncMode, sourceID, sourceTableID, targetSourceID, input.Incremental)
	}
	if err != nil {
		return domain.SyncJob{}, err
	}
	if input.SyncMode == domain.SyncModeCDC {
		nextSchedule = domain.ScheduleSpec{Enabled: false, Cron: ""}
	}
	scheduleChanged = job.Schedule.Enabled != nextSchedule.Enabled || job.Schedule.Cron != nextSchedule.Cron

	job.Name = input.Name
	job.SourceID = sourceID
	job.SourceTableID = sourceTableID
	job.SourceCatalog = sourceCatalog
	job.SourceDatabase = sourceDatabase
	job.SourceTable = sourceTable
	job.TargetSourceID = targetSourceID
	job.TargetCatalog = input.TargetCatalog
	job.TargetDatabase = input.TargetDatabase
	job.TargetTable = input.TargetTable
	job.SyncMode = input.SyncMode
	if isAccelerationJob(job) {
		if accelerationSourceChanged || job.SyncMode == domain.SyncModeIncremental {
			job.SQLMode = domain.SQLModeTemplate
			job.SQLOverride = ""
		}
	}
	job.Schedule = nextSchedule
	if isDorisSyncJob(job) && dorisSink.MultiEndpointEnabled {
		job.DorisSink.Endpoints = endpoints
		applyFirstDorisEndpoint(&job)
	}
	job.Resources = input.Resources
	job.ClickHouseSink = clickHouseSink
	job.Incremental = incremental
	if input.SyncMode == domain.SyncModeOverwrite {
		job.SQLMode = domain.SQLModeTemplate
		job.SQLOverride = ""
		job.FlinkDeploymentOverride = ""
		job.CronJobOverride = ""
	}
	if normalizeJobType(job.JobType) == domain.JobTypeDorisSync {
		if input.SyncMode == domain.SyncModeOverwrite {
			job.Schedule = domain.ScheduleSpec{Enabled: false, Cron: ""}
		}
		job.DorisSink = preserveDorisSinkCredentials(dorisSink, job.DorisSink)
	}
	job.CDC = cdc
	job.Kafka = cdc.Kafka
	if scheduleChanged {
		job.CronJobOverride = ""
	}
	job.UpdatedAt = time.Now()

	if err := validateSchedule(job.Schedule); err != nil {
		return domain.SyncJob{}, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.SyncJob{}, err
	}
	rebuildLineageBestEffort(s.lineage, auth, job, "")
	return job, nil
}

func (s *JobService) Get(auth AuthContext, id string) (domain.SyncJob, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.SyncJob{}, err
	}
	if s.runs != nil {
		jobs, err := s.runs.AttachLatestRuns(auth.CurrentTenantID, []domain.SyncJob{job})
		if err != nil {
			return domain.SyncJob{}, err
		}
		if len(jobs) > 0 {
			job = jobs[0]
		}
	}
	attachCDCYAMLTableTransforms(&job)
	return job, nil
}

func (s *JobService) Preview(auth AuthContext, id string) (domain.ArtifactPreview, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	return s.buildPreview(auth, job)
}

type templateSourceTableLoader func(AuthContext, string, string) (domain.SourceInstance, domain.SourceTable, error)

func (s *JobService) buildPreview(auth AuthContext, job domain.SyncJob) (domain.ArtifactPreview, error) {
	return s.buildPreviewContext(context.Background(), auth, job)
}

func (s *JobService) buildPreviewContext(ctx context.Context, auth AuthContext, job domain.SyncJob) (domain.ArtifactPreview, error) {
	return s.buildPreviewWithSourceTableLoaderContext(ctx, auth, job, s.loadUsableSourceTableForTemplate)
}

func (s *JobService) buildPreviewWithSourceTableLoader(auth AuthContext, job domain.SyncJob, loadSourceTable templateSourceTableLoader) (domain.ArtifactPreview, error) {
	return s.buildPreviewWithSourceTableLoaderContext(context.Background(), auth, job, loadSourceTable)
}

func (s *JobService) buildPreviewWithSourceTableLoaderContext(ctx context.Context, auth AuthContext, job domain.SyncJob, loadSourceTable templateSourceTableLoader) (domain.ArtifactPreview, error) {
	if isCDCYAMLJob(job) {
		return s.buildCDCYAMLPreview(auth, job)
	}
	if isDorisSyncJob(job) {
		return s.buildDorisPreviewForRuntime(auth, job)
	}
	if isAccelerationJob(job) {
		target, sourceTable, _, err := s.loadAccelerationTemplateInputs(auth.CurrentTenantID, job)
		if err != nil {
			return domain.ArtifactPreview{}, err
		}
		if err := s.prepareIcebergWriteTargetForPreview(ctx, job, sourceTable); err != nil {
			return domain.ArtifactPreview{}, err
		}
		return s.templates.Build(job, target, sourceTable)
	}
	if isLakehouseEndpoint(job.TargetSourceID) {
		if isLakehouseEndpoint(job.SourceID) {
			return s.templates.Build(job, domain.SourceInstance{}, domain.SourceTable{})
		}
		source, table, err := loadSourceTable(auth, job.SourceID, job.SourceTableID)
		if err != nil {
			return domain.ArtifactPreview{}, err
		}
		if err := s.prepareIcebergWriteTargetForPreview(ctx, job, table); err != nil {
			return domain.ArtifactPreview{}, err
		}
		return s.templates.Build(job, source, table)
	}
	target, err := s.store.GetUsableSource(auth.CurrentTenantID, job.TargetSourceID)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	targetTable, err := s.resolveClickHouseTargetTable(auth, target, job.TargetDatabase, job.TargetTable)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	return s.templates.Build(job, target, targetTable)
}

func (s *JobService) prepareIcebergWriteTargetForPreview(ctx context.Context, job domain.SyncJob, table domain.SourceTable) error {
	if !requiresIcebergKeyedWrite(job, table) {
		return nil
	}
	scope, ok := ctx.Value(icebergKeyedWriteScopeKey{}).(*icebergKeyedWriteScope)
	if !ok || scope == nil {
		scope = &icebergKeyedWriteScope{checked: make(map[string]bool)}
		ctx = withIcebergKeyedWriteScope(ctx, scope)
	}
	if isIcebergKeyedWriteTargetChecked(ctx, job) {
		return nil
	}
	return prepareIcebergKeyedWriteTarget(ctx, s.templates.cfg, job, table, func(ctx context.Context, _, database, table string) (LakehouseTableStructure, error) {
		return InspectIcebergTarget(ctx, s.templates.cfg, domain.SyncJob{TargetDatabase: database, TargetTable: table})
	})
}

func (s *JobService) UpdateArtifacts(auth AuthContext, id string, input UpdateJobArtifactsInput) (domain.ArtifactPreview, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if isAccelerationJob(job) && job.SyncMode == domain.SyncModeIncremental {
		return domain.ArtifactPreview{}, errors.New("字段增量加速任务的 SQL 由平台根据已提交游标生成，不能手动覆盖")
	}
	cleanSQL := stripManagedBootstrapSQL(input.SQL)
	if isCDCYAMLJob(job) {
		cleanSQL = strings.TrimSpace(input.SQL)
	}
	if isDorisSyncJob(job) {
		prepared, prepareErr := s.prepareDorisJobForArtifact(auth, job)
		if prepareErr != nil {
			return domain.ArtifactPreview{}, prepareErr
		}
		job.DorisSink = prepared.DorisSink
	}
	job.SQLMode = domain.SQLModeCustom
	job.SQLOverride = cleanSQL
	job.FlinkDeploymentOverride = input.FlinkDeploymentYAML
	job.CronJobOverride = input.CronJobYAML
	job.ComponentMetricsEnabled = jobHasComponentMetrics(input.FlinkDeploymentYAML)
	job.UpdatedAt = time.Now()
	if err := validateSchedule(job.Schedule); err != nil {
		return domain.ArtifactPreview{}, err
	}
	previewCtx := withIcebergKeyedWriteScope(context.Background(), &icebergKeyedWriteScope{checked: make(map[string]bool)})
	preview, err := s.buildPreviewContext(previewCtx, auth, job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if err := s.templates.ValidateRuntimeArtifactNames(job, preview.FlinkDeploymentYAML, preview.CronJobYAML); err != nil {
		return domain.ArtifactPreview{}, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.ArtifactPreview{}, err
	}
	rebuildLineageBestEffort(s.lineage, auth, job, preview.SQL)

	return preview, nil
}

func (s *JobService) ResetArtifacts(auth AuthContext, id string) (domain.ArtifactPreview, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}

	job.SQLMode = domain.SQLModeTemplate
	job.SQLOverride = ""
	job.FlinkDeploymentOverride = ""
	job.CronJobOverride = ""
	job.ComponentMetricsEnabled = false
	job.UpdatedAt = time.Now()
	if err := validateSchedule(job.Schedule); err != nil {
		return domain.ArtifactPreview{}, err
	}
	previewCtx := withIcebergKeyedWriteScope(context.Background(), &icebergKeyedWriteScope{checked: make(map[string]bool)})
	preview, err := s.buildPreviewContext(previewCtx, auth, job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.ArtifactPreview{}, err
	}
	rebuildLineageBestEffort(s.lineage, auth, job, preview.SQL)

	return preview, nil
}

func (s *JobService) PublishFlinkSQL(auth AuthContext, id, sql string) (domain.JobRelease, error) {
	sql = strings.TrimSpace(sql)
	if sql == "" {
		return domain.JobRelease{}, errors.New("SQL 不能为空")
	}
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.JobRelease{}, err
	}
	if isCDCYAMLJob(job) || isAccelerationJob(job) {
		return domain.JobRelease{}, errors.New("当前任务不支持直接发布 Flink SQL")
	}
	job.SQLMode = domain.SQLModeCustom
	job.SQLOverride = stripManagedBootstrapSQL(sql)
	job.UpdatedAt = time.Now()
	if err := validateSchedule(job.Schedule); err != nil {
		return domain.JobRelease{}, err
	}
	previewCtx := withIcebergKeyedWriteScope(context.Background(), &icebergKeyedWriteScope{checked: make(map[string]bool)})
	preview, err := s.buildPreviewContext(previewCtx, auth, job)
	if err != nil {
		return domain.JobRelease{}, err
	}
	if err := s.templates.ValidateRuntimeArtifactNames(job, preview.FlinkDeploymentYAML, preview.CronJobYAML); err != nil {
		return domain.JobRelease{}, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.JobRelease{}, err
	}
	rebuildLineageBestEffort(s.lineage, auth, job, preview.SQL)
	return s.Release(auth, id)
}

func (s *JobService) Release(auth AuthContext, id string) (domain.JobRelease, error) {
	return s.release(auth, id, false)
}

func (s *JobService) ReleaseSync(auth AuthContext, id string) (domain.JobRelease, error) {
	return s.release(auth, id, true)
}

func (s *JobService) ReleaseSyncWithVariables(auth AuthContext, id string, variables map[string]string) (domain.JobRelease, error) {
	variables = normalizeRuntimeVariables(variables)
	if len(variables) == 0 {
		return s.ReleaseSync(auth, id)
	}
	return s.releaseSyncWithRuntimeVariables(auth, id, variables)
}

func (s *JobService) release(auth AuthContext, id string, applySync bool) (domain.JobRelease, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.JobRelease{}, err
	}
	if isAccelerationJob(job) && job.SyncMode == domain.SyncModeIncremental {
		if err := s.commitAccelerationCursor(context.Background(), job); err != nil {
			return domain.JobRelease{}, err
		}
		job, err = s.store.GetJob(auth.CurrentTenantID, id)
		if err != nil {
			return domain.JobRelease{}, err
		}
	}
	if isAccelerationJob(job) {
		job, err = s.prepareAccelerationJobForRelease(context.Background(), job)
		if err != nil {
			return domain.JobRelease{}, err
		}
	}
	if isDorisSyncJob(job) {
		return s.createDorisRelease(auth, job, applySync)
	}
	releaseCtx := withIcebergKeyedWriteScope(context.Background(), &icebergKeyedWriteScope{checked: make(map[string]bool)})
	preview, err := s.buildPreviewContext(releaseCtx, auth, job)
	if err != nil {
		return domain.JobRelease{}, err
	}
	if err := s.templates.ValidateRuntimeArtifactNames(job, preview.FlinkDeploymentYAML, preview.CronJobYAML); err != nil {
		return domain.JobRelease{}, err
	}
	configMapYAML := s.templates.BuildConfigMapYAML(job, preview)

	version, err := s.store.NextReleaseVersion(job.ID)
	if err != nil {
		return domain.JobRelease{}, err
	}

	release := domain.JobRelease{
		ID:                  store.NewID("rel"),
		JobID:               job.ID,
		TenantID:            job.TenantID,
		ResourceScope:       job.ResourceScope,
		CreatedBy:           auth.User.ID,
		Version:             version,
		SQL:                 preview.SQL,
		FlinkDeploymentYAML: preview.FlinkDeploymentYAML,
		CronJobYAML:         preview.CronJobYAML,
		CreatedAt:           time.Now(),
	}
	job.Status = domain.JobStatusPublished
	job.UpdatedAt = time.Now()
	savedRelease, err := s.store.RecordRelease(job, release)
	if err != nil {
		return domain.JobRelease{}, err
	}
	rebuildLineageBestEffort(s.lineage, auth, job, savedRelease.SQL)
	if s.runs != nil {
		if err := s.runs.RecordManualRelease(job, savedRelease.ID); err != nil {
			return domain.JobRelease{}, err
		}
	}
	if applySync {
		if err := s.applyRuntime(job, savedRelease.ID, configMapYAML, preview); err != nil {
			return domain.JobRelease{}, err
		}
	} else {
		s.applyRuntimeAsync(job, savedRelease.ID, configMapYAML, preview)
	}
	return savedRelease, nil
}

func (s *JobService) buildDorisPreviewForRuntime(auth AuthContext, job domain.SyncJob) (domain.ArtifactPreview, error) {
	prepared, err := s.prepareDorisJobForArtifact(auth, job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	preview, err := s.templates.Build(prepared, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	preview.SecretYAML = buildDorisSecretYAML(prepared, s.templates.cfg.KubernetesNamespace)
	return preview, nil
}

func (s *JobService) releaseSyncWithRuntimeVariables(auth AuthContext, id string, variables map[string]string) (domain.JobRelease, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.JobRelease{}, err
	}
	if isDorisSyncJob(job) {
		return domain.JobRelease{}, errors.New("Doris 增量任务由完成感知的 Cron 独立调度，不能作为回溯感知触发对象")
	}
	if isAccelerationJob(job) && job.SyncMode == domain.SyncModeIncremental {
		if err := s.commitAccelerationCursor(context.Background(), job); err != nil {
			return domain.JobRelease{}, err
		}
		job, err = s.store.GetJob(auth.CurrentTenantID, id)
		if err != nil {
			return domain.JobRelease{}, err
		}
	}
	if isAccelerationJob(job) {
		job, err = s.prepareAccelerationJobForRelease(context.Background(), job)
		if err != nil {
			return domain.JobRelease{}, err
		}
	}
	if job.Schedule.Enabled && !isAccelerationJob(job) {
		return domain.JobRelease{}, errors.New("启用独立调度的任务不能直接作为回溯感知触发对象，请关闭任务调度或通过 DAG 触发")
	}

	if err != nil {
		return domain.JobRelease{}, err
	}
	releaseCtx := withIcebergKeyedWriteScope(context.Background(), &icebergKeyedWriteScope{checked: make(map[string]bool)})
	preview, err := s.buildPreviewContext(releaseCtx, auth, job)
	if err != nil {
		return domain.JobRelease{}, err
	}
	preview.FlinkDeploymentYAML, err = injectFlinkDeploymentRuntimeVariableEnv(preview.FlinkDeploymentYAML, variables)
	if err != nil {
		return domain.JobRelease{}, err
	}
	if err := s.templates.ValidateRuntimeArtifactNames(job, preview.FlinkDeploymentYAML, preview.CronJobYAML); err != nil {
		return domain.JobRelease{}, err
	}

	release := domain.JobRelease{
		ID:                  store.NewID("rel"),
		JobID:               job.ID,
		TenantID:            job.TenantID,
		ResourceScope:       job.ResourceScope,
		CreatedBy:           auth.User.ID,
		SQL:                 preview.SQL,
		FlinkDeploymentYAML: preview.FlinkDeploymentYAML,
		CronJobYAML:         preview.CronJobYAML,
		CreatedAt:           time.Now(),
	}
	if s.runs != nil {
		if err := s.runs.RecordManualRelease(job, release.ID); err != nil {
			return domain.JobRelease{}, err
		}
	}
	configMapYAML := s.templates.BuildConfigMapYAML(job, preview)
	if err := s.applyRuntime(job, release.ID, configMapYAML, preview); err != nil {
		return domain.JobRelease{}, err
	}
	return release, nil
}

func (s *JobService) SyncSchedule(auth AuthContext, id string) (domain.ArtifactPreview, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	preview, err := s.buildPreview(auth, job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}

	if err := s.releaser.ApplySchedule(context.Background(), s.templates.BuildConfigMapYAML(job, preview), preview); err != nil {
		return domain.ArtifactPreview{}, err
	}

	return preview, nil
}

func (s *JobService) RunOverview(auth AuthContext, id string) (domain.JobRunOverview, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.JobRunOverview{}, err
	}
	if s.runs != nil {
		s.runs.SyncJobBestEffort(context.Background(), job)
		return s.runs.BuildOverview(auth.CurrentTenantID, job)
	}

	runs, err := s.store.ListJobRuns(auth.CurrentTenantID, job.ID, 20)
	if err != nil {
		return domain.JobRunOverview{}, err
	}
	runs, err = s.store.AttachJobRunEvents(auth.CurrentTenantID, runs, 20)
	if err != nil {
		return domain.JobRunOverview{}, err
	}
	return domain.JobRunOverview{
		RecentRuns:  runs,
		RefreshedAt: time.Now(),
	}, nil
}

func (s *JobService) GenerateAISQLSuggestion(auth AuthContext, id string, input GenerateAISQLInput) (domain.AISQLSuggestion, error) {
	if s.ai == nil {
		return domain.AISQLSuggestion{}, errors.New("AI SQL 服务未启用")
	}

	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.AISQLSuggestion{}, err
	}
	if isCDCYAMLJob(job) {
		return domain.AISQLSuggestion{}, errors.New("CDC YAML 任务暂不支持 AI 生成 Flink SQL")
	}
	source := domain.SourceInstance{}
	table := domain.SourceTable{}
	if isLakehouseEndpoint(job.TargetSourceID) {
		if !isLakehouseEndpoint(job.SourceID) {
			var err error
			source, table, err = s.loadUsableSourceTableForTemplate(auth, job.SourceID, job.SourceTableID)
			if err != nil {
				return domain.AISQLSuggestion{}, err
			}
		}
	} else {
		var err error
		source, err = s.store.GetUsableSource(auth.CurrentTenantID, job.TargetSourceID)
		if err != nil {
			return domain.AISQLSuggestion{}, err
		}
		table, err = s.resolveClickHouseTargetTable(auth, source, job.TargetDatabase, job.TargetTable)
		if err != nil {
			return domain.AISQLSuggestion{}, err
		}
	}

	baselineSQL, err := s.baselineSQLForAI(job, source, table)
	if err != nil {
		return domain.AISQLSuggestion{}, err
	}
	if strings.TrimSpace(input.CurrentSQL) != "" {
		baselineSQL = stripManagedBootstrapSQL(input.CurrentSQL)
	}

	generatedSQL, err := s.ai.Generate(job, source, table, baselineSQL, input.UserPrompt)
	if err != nil {
		return domain.AISQLSuggestion{}, err
	}

	return domain.AISQLSuggestion{
		CurrentSQL:   baselineSQL,
		GeneratedSQL: generatedSQL,
	}, nil
}

func (s *JobService) ApplyAISQL(auth AuthContext, id string, input ApplyAISQLInput) (domain.ArtifactPreview, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if isCDCYAMLJob(job) {
		return domain.ArtifactPreview{}, errors.New("CDC YAML 任务暂不支持 AI 应用 Flink SQL")
	}
	if input.SQL == "" {
		return domain.ArtifactPreview{}, errors.New("AI SQL 草稿为空，无法应用")
	}

	cleanSQL := stripManagedBootstrapSQL(input.SQL)
	job.SQLMode = domain.SQLModeCustom
	job.SQLOverride = cleanSQL
	job.UpdatedAt = time.Now()
	previewCtx := withIcebergKeyedWriteScope(context.Background(), &icebergKeyedWriteScope{checked: make(map[string]bool)})
	preview, err := s.buildPreviewContext(previewCtx, auth, job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.ArtifactPreview{}, err
	}
	rebuildLineageBestEffort(s.lineage, auth, job, preview.SQL)
	return preview, nil
}

func stripManagedBootstrapSQL(sql string) string {
	cleaned := stripManagedMetadataSQL(sql)
	cleaned = regexp.MustCompile(`(?is)-- lakehouse-platform bootstrap:start[\s\S]*?-- lakehouse-platform bootstrap:end\s*`).ReplaceAllString(cleaned, "")
	cleaned = regexp.MustCompile(`(?im)^\s*-- lakehouse-platform bootstrap:(?:start|end)\s*$`).ReplaceAllString(cleaned, "")
	return strings.TrimSpace(cleaned)
}

func (s *JobService) baselineSQLForAI(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	if job.SQLMode == domain.SQLModeCustom && strings.TrimSpace(job.SQLOverride) != "" {
		return stripManagedBootstrapSQL(job.SQLOverride), nil
	}

	baselinePreview, err := s.templates.Build(job, source, table)
	if err != nil {
		return "", err
	}
	return stripManagedBootstrapSQL(baselinePreview.SQL), nil
}

func (s *JobService) DeleteRuntime(auth AuthContext, id string) error {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return err
	}

	if err := s.releaser.Delete(context.Background(), s.templates.ResourceRefs(job)); err != nil {
		return err
	}

	job.Status = domain.JobStatusPaused
	job.UpdatedAt = time.Now()
	if err := s.store.UpdateJob(job); err != nil {
		return err
	}
	if s.runs != nil {
		if err := s.runs.RecordOffline(job, "已下线并清理 Kubernetes 运行资源"); err != nil {
			return err
		}
	}
	if s.dagRuns != nil {
		if err := s.dagRuns.FailRunningDAGRunsForJob(context.Background(), auth, job, "同步任务已下线，DAG 运行终止"); err != nil {
			return err
		}
	}
	return nil
}

func (s *JobService) RollbackRelease(auth AuthContext, id, releaseID string) (domain.JobRelease, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.JobRelease{}, err
	}
	release, err := s.store.GetRelease(auth.CurrentTenantID, id, releaseID)
	if err != nil {
		return domain.JobRelease{}, err
	}
	if isAccelerationJob(job) &&
		(job.SyncMode == domain.SyncModeIncremental || strings.Contains(release.SQL, managedAccelerationIncrementalMarker)) {
		return domain.JobRelease{}, errors.New("字段增量加速任务的历史 SQL 包含当时游标，不能直接回滚发布；请使用当前配置重新发布")
	}
	if isAccelerationJob(job) &&
		(shouldApplyJobAccelerationRunnerOverride(release.SQL) || isLegacyAccelerationFlinkDeployment(release.FlinkDeploymentYAML)) {
		return domain.JobRelease{}, errors.New("旧版数据加速发布使用了已下线的专用 Runner，不能直接回滚；请重新生成预览后发布")
	}

	job.SQLMode = domain.SQLModeCustom
	job.SQLOverride = release.SQL
	job.FlinkDeploymentOverride = release.FlinkDeploymentYAML
	job.CronJobOverride = release.CronJobYAML
	job.Status = domain.JobStatusPublished
	job.UpdatedAt = time.Now()

	preview := domain.ArtifactPreview{
		SQL:                 release.SQL,
		FlinkDeploymentYAML: release.FlinkDeploymentYAML,
		CronJobYAML:         release.CronJobYAML,
		Resources:           s.templates.ResourceRefs(job),
	}
	if err := s.templates.ValidateRuntimeArtifactNames(job, preview.FlinkDeploymentYAML, preview.CronJobYAML); err != nil {
		return domain.JobRelease{}, err
	}
	configMapYAML := s.templates.BuildConfigMapYAML(job, preview)

	version, err := s.store.NextReleaseVersion(job.ID)
	if err != nil {
		return domain.JobRelease{}, err
	}

	rollbackRelease := domain.JobRelease{
		ID:                  store.NewID("rel"),
		JobID:               job.ID,
		TenantID:            job.TenantID,
		ResourceScope:       job.ResourceScope,
		CreatedBy:           auth.User.ID,
		Version:             version,
		SQL:                 preview.SQL,
		FlinkDeploymentYAML: preview.FlinkDeploymentYAML,
		CronJobYAML:         preview.CronJobYAML,
		CreatedAt:           time.Now(),
	}

	savedRelease, err := s.store.RecordRelease(job, rollbackRelease)
	if err != nil {
		return domain.JobRelease{}, err
	}
	rebuildLineageBestEffort(s.lineage, auth, job, savedRelease.SQL)
	if s.runs != nil {
		if err := s.runs.RecordManualRelease(job, savedRelease.ID); err != nil {
			return domain.JobRelease{}, err
		}
	}
	s.applyRuntimeAsync(job, savedRelease.ID, configMapYAML, preview)
	return savedRelease, nil
}

func (s *JobService) applyRuntimeAsync(job domain.SyncJob, releaseID string, configMapYAML string, preview domain.ArtifactPreview) {
	s.startAsync(func() {
		_ = s.applyRuntime(job, releaseID, configMapYAML, preview)
	})
}

func (s *JobService) applyRuntime(job domain.SyncJob, releaseID string, configMapYAML string, preview domain.ArtifactPreview) error {
	if _, err := s.store.GetJob(job.TenantID, job.ID); err != nil {
		return err
	}

	runtimePreview := preview
	flinkDeploymentYAML, err := patchFlinkDeploymentForRelease(preview.FlinkDeploymentYAML, releaseID)
	if err != nil {
		if s.runs != nil {
			_ = s.runs.RecordManualReleaseFailure(job, releaseID, err.Error())
		}
		return err
	}
	runtimePreview.FlinkDeploymentYAML = flinkDeploymentYAML
	if isAccelerationJob(job) {
		if err := s.prepareAccelerationTarget(context.Background(), job); err != nil {
			if s.runs != nil {
				_ = s.runs.RecordManualReleaseFailure(job, releaseID, err.Error())
			}
			return err
		}
	}

	if err := s.releaser.Apply(context.Background(), configMapYAML, runtimePreview); err != nil {
		if s.runs != nil {
			_ = s.runs.RecordManualReleaseFailure(job, releaseID, err.Error())
		}
		return err
	}
	if s.runs != nil {
		if err := s.runs.RecordManualReleaseRunning(job, releaseID); err != nil {
			return err
		}
		s.runs.SyncJobBestEffort(context.Background(), job)
	}
	return nil
}

func (s *JobService) Releases(auth AuthContext, id string) ([]domain.JobRelease, error) {
	if _, err := s.store.GetJob(auth.CurrentTenantID, id); err != nil {
		return nil, err
	}
	return s.store.ListReleases(auth.CurrentTenantID, id)
}

func (s *JobService) DeleteRelease(auth AuthContext, id, releaseID string) error {
	if _, err := s.store.GetJob(auth.CurrentTenantID, id); err != nil {
		return err
	}
	return normalizeStoreNotFound(s.store.DeleteRelease(id, releaseID), "release")
}

func (s *JobService) Delete(auth AuthContext, id string) error {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return err
	}

	if err := s.releaser.Delete(context.Background(), s.templates.ResourceRefs(job)); err != nil {
		return err
	}
	if isDorisSyncJob(job) {
		if err := s.releaser.deleteIfExists(
			context.Background(),
			schema.GroupVersionResource{Group: "", Version: "v1", Resource: "secrets"},
			s.templates.cfg.KubernetesNamespace,
			buildDorisSecretName(job.ID),
		); err != nil {
			return fmt.Errorf("delete Doris connection secret: %w", err)
		}
	}

	if err := normalizeStoreNotFound(s.store.DeleteJob(id), "job"); err != nil {
		return err
	}
	deleteLineageBestEffort(s.lineage, id)
	return nil
}

func (s *JobService) Monitors(auth AuthContext) ([]domain.JobMonitor, error) {
	jobs, err := s.store.ListJobs(auth.CurrentTenantID)
	if err != nil {
		return nil, err
	}

	monitors := make([]domain.JobMonitor, 0, len(jobs))
	for _, job := range jobs {
		resources := s.templates.ResourceRefs(job)
		serviceName := k8sJoinedName(resources.FlinkDeploymentName, "rest", 63)
		serviceURL := fmt.Sprintf("http://%s.%s.svc.cluster.local:8081", serviceName, resources.Namespace)
		available, err := s.releaser.ServiceExists(context.Background(), resources.Namespace, serviceName)
		if err != nil {
			return nil, err
		}

		monitors = append(monitors, domain.JobMonitor{
			JobID:       job.ID,
			JobName:     job.Name,
			Status:      job.Status,
			Namespace:   resources.Namespace,
			ServiceName: serviceName,
			ServiceURL:  serviceURL,
			Available:   available,
			Schedule:    job.Schedule,
			UpdatedAt:   job.UpdatedAt,
		})
	}

	return monitors, nil
}

func (s *JobService) Monitor(auth AuthContext, id string) (domain.JobMonitor, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.JobMonitor{}, err
	}

	resources := s.templates.ResourceRefs(job)
	serviceName := k8sJoinedName(resources.FlinkDeploymentName, "rest", 63)
	available, err := s.releaser.ServiceExists(context.Background(), resources.Namespace, serviceName)
	if err != nil {
		return domain.JobMonitor{}, err
	}

	return domain.JobMonitor{
		JobID:       job.ID,
		JobName:     job.Name,
		Status:      job.Status,
		Namespace:   resources.Namespace,
		ServiceName: serviceName,
		ServiceURL:  fmt.Sprintf("http://%s.%s.svc.cluster.local:8081", serviceName, resources.Namespace),
		Available:   available,
		Schedule:    job.Schedule,
		UpdatedAt:   job.UpdatedAt,
	}, nil
}

func (s *JobService) ProxyDashboard(auth AuthContext, id string, path string, writer http.ResponseWriter, request *http.Request) error {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return err
	}

	resources := s.templates.ResourceRefs(job)
	serviceName := k8sJoinedName(resources.FlinkDeploymentName, "rest", 63)
	available, err := s.releaser.ServiceExists(request.Context(), resources.Namespace, serviceName)
	if err != nil {
		return err
	}
	if !available {
		return errors.New("当前任务还没有可用的 Flink Dashboard 服务")
	}

	return s.releaser.ProxyServiceHTTP(request.Context(), resources.Namespace, serviceName, path, writer, request)
}

func normalizeSchedule(schedule domain.ScheduleSpec) domain.ScheduleSpec {
	if !schedule.Enabled {
		return domain.ScheduleSpec{
			Enabled: false,
			Cron:    "",
		}
	}
	schedule.Cron = strings.TrimSpace(schedule.Cron)
	return schedule
}

func (s *JobService) loadUsableSourceTableForTemplate(auth AuthContext, sourceID string, tableID string) (domain.SourceInstance, domain.SourceTable, error) {
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, sourceID)
	if err != nil {
		return domain.SourceInstance{}, domain.SourceTable{}, err
	}
	table, err := s.store.GetUsableTable(auth.CurrentTenantID, sourceID, tableID)
	if err != nil {
		return domain.SourceInstance{}, domain.SourceTable{}, err
	}
	if source.Type == domain.SourceTypeExcel {
		sheet, err := s.store.GetUsableExcelSheetData(auth.CurrentTenantID, sourceID, tableID)
		if err != nil {
			return domain.SourceInstance{}, domain.SourceTable{}, err
		}
		stagingTenantID := sheet.TenantID
		if strings.TrimSpace(stagingTenantID) == "" {
			stagingTenantID = auth.CurrentTenantID
		}
		stagingObject, err := excelStagingObjectLocation(s.templates.cfg, stagingTenantID, sourceID, tableID)
		if err != nil {
			return domain.SourceInstance{}, domain.SourceTable{}, err
		}
		if strings.TrimSpace(sheet.StagingURI) == "" || strings.TrimSpace(sheet.StagingURI) != stagingObject.URI {
			stagingURI, err := stageExcelSheetData(context.Background(), s.templates.cfg, stagingTenantID, sourceID, tableID, table.Columns, sheet.Rows)
			if err != nil {
				return domain.SourceInstance{}, domain.SourceTable{}, err
			}
			if err := s.store.UpdateExcelSheetStaging(sheet.ID, stagingURI, excelStagingFormatParquet); err != nil {
				return domain.SourceInstance{}, domain.SourceTable{}, err
			}
			sheet.StagingURI = stagingURI
			sheet.StagingFormat = excelStagingFormatParquet
		}
		table.ExcelRows = sheet.Rows
		table.ExcelStagingURI = sheet.StagingURI
		table.ExcelStagingFormat = sheet.StagingFormat
	}
	return source, table, nil
}

func (s *JobService) resolveExternalSourceTable(auth AuthContext, sourceID string, tableID string, targetSourceID string) (domain.SourceTable, bool, error) {
	if isLakehouseEndpoint(sourceID) || !isLakehouseEndpoint(targetSourceID) {
		return domain.SourceTable{}, false, nil
	}
	table, err := s.store.GetUsableTable(auth.CurrentTenantID, sourceID, tableID)
	if err != nil {
		return domain.SourceTable{}, true, err
	}
	return table, true, nil
}

func validateSchedule(schedule domain.ScheduleSpec) error {
	if !schedule.Enabled {
		return nil
	}
	cron := strings.TrimSpace(schedule.Cron)
	if cron == "" {
		return errors.New("启用调度后必须填写 Cron 表达式")
	}
	if err := validateKubernetesCron(cron); err != nil {
		return err
	}
	return nil
}

func validateKubernetesCron(cron string) error {
	if strings.Contains(cron, "?") {
		return errors.New("Kubernetes CronJob 使用 5 段 cron 表达式，不支持 Quartz 的 ? 占位符")
	}

	if strings.HasPrefix(cron, "@") {
		switch cron {
		case "@yearly", "@annually", "@monthly", "@weekly", "@daily", "@midnight", "@hourly":
			return nil
		default:
			return errors.New("Kubernetes CronJob 仅支持标准 5 段 cron 或 @hourly/@daily 等内置宏")
		}
	}

	parts := strings.Fields(cron)
	if len(parts) != 5 {
		return errors.New("Kubernetes CronJob Cron 表达式必须是 5 段：分钟 小时 日期 月份 星期，例如 */30 * * * *")
	}
	return nil
}

func normalizeCreateJobInput(input CreateJobInput) CreateJobInput {
	input.JobType = normalizeJobType(input.JobType)
	input.Kafka = normalizeKafkaJobInput(input.Kafka, input.CDC.Kafka)
	if !isEmptyKafkaJobConfig(input.Kafka) {
		input.CDC.Kafka = &input.Kafka
	}
	input.Name = strings.TrimSpace(input.Name)
	input.SourceID = normalizeEndpointID(input.SourceID)
	input.SourceTableID = strings.TrimSpace(input.SourceTableID)
	input.SourceCatalog = strings.TrimSpace(input.SourceCatalog)
	input.SourceDatabase = strings.TrimSpace(input.SourceDatabase)
	input.SourceTable = strings.TrimSpace(input.SourceTable)
	input.TargetSourceID = normalizeEndpointID(input.TargetSourceID)
	input.TargetCatalog = strings.TrimSpace(input.TargetCatalog)
	input.TargetDatabase = strings.TrimSpace(input.TargetDatabase)
	input.TargetTable = strings.TrimSpace(input.TargetTable)
	input.ClickHouseSink = normalizeClickHouseSinkInput(input.ClickHouseSink)
	if strings.TrimSpace(input.DorisSink.IncrementalField) != "" {
		input.DorisSink.IncrementalField = strings.TrimSpace(input.DorisSink.IncrementalField)
	}
	input.Resources = normalizeResourceSpec(input.Resources)
	if isLakehouseEndpoint(input.SourceID) {
		input.SourceTableID = ""
		if input.SourceCatalog == "" {
			input.SourceCatalog = "lakehouse"
		}
	}
	if isLakehouseEndpoint(input.TargetSourceID) && input.TargetCatalog == "" {
		input.TargetCatalog = "lakehouse"
	}
	return input
}

func normalizeKafkaJobInput(topLevel domain.KafkaJobConfig, nested *domain.KafkaJobConfig) domain.KafkaJobConfig {
	if isEmptyKafkaJobConfig(topLevel) && nested != nil {
		return *nested
	}
	return topLevel
}

func isEmptyKafkaJobConfig(config domain.KafkaJobConfig) bool {
	return strings.TrimSpace(config.ConsumerGroup) == "" &&
		strings.TrimSpace(config.StartupMode) == "" &&
		strings.TrimSpace(config.JSONSchema) == "" &&
		len(config.Fields) == 0
}

func normalizeEndpointID(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return domain.LakehouseSourceID
	}
	return value
}

func isLakehouseEndpoint(value string) bool {
	return normalizeEndpointID(value) == domain.LakehouseSourceID
}

func normalizeClickHouseSinkInput(sink domain.ClickHouseSinkConfig) domain.ClickHouseSinkConfig {
	sink.ColumnsSQL = strings.TrimSpace(sink.ColumnsSQL)
	return sink
}

func (s *JobService) normalizeIncrementalConfigForJob(auth AuthContext, syncMode domain.SyncMode, sourceID string, sourceTableID string, targetSourceID string, input domain.IncrementalConfig) (domain.IncrementalConfig, error) {
	if syncMode != domain.SyncModeIncremental || !input.Enabled || isLakehouseEndpoint(sourceID) || !isLakehouseEndpoint(targetSourceID) {
		return domain.IncrementalConfig{Enabled: false, Conditions: []domain.IncrementalCondition{}}, nil
	}

	table, err := s.store.GetUsableTable(auth.CurrentTenantID, sourceID, sourceTableID)
	if err != nil {
		return domain.IncrementalConfig{}, err
	}
	columns := make(map[string]domain.SourceColumn, len(table.Columns))
	for _, column := range table.Columns {
		columns[normalizedColumnKey(column.Name)] = column
	}

	conditions := make([]domain.IncrementalCondition, 0, len(input.Conditions))
	for index, condition := range input.Conditions {
		field := strings.TrimSpace(condition.Field)
		if field == "" {
			continue
		}
		if _, ok := columns[normalizedColumnKey(field)]; !ok {
			return domain.IncrementalConfig{}, fmt.Errorf("增量字段 %q 不存在于源表 %s", field, table.TableName)
		}
		logic := domain.IncrementalLogicAnd
		if index > 0 && condition.Logic == domain.IncrementalLogicOr {
			logic = domain.IncrementalLogicOr
		}
		if len(conditions) == 0 {
			logic = ""
		}
		conditions = append(conditions, domain.IncrementalCondition{
			Field: field,
			Logic: logic,
		})
	}
	if len(conditions) == 0 {
		return domain.IncrementalConfig{Enabled: false, Conditions: []domain.IncrementalCondition{}}, nil
	}

	return domain.IncrementalConfig{
		Enabled:    true,
		Conditions: conditions,
	}, nil
}

func (s *JobService) validateJobEndpoints(auth AuthContext, jobType domain.JobType, sourceID string, sourceTableID string, targetSourceID string, sourceCatalog string, sourceDatabase string, sourceTable string, targetDatabase string, targetTable string) error {
	sourceIsLakehouse := isLakehouseEndpoint(sourceID)
	targetIsLakehouse := isLakehouseEndpoint(targetSourceID)
	if normalizeJobType(jobType) == domain.JobTypeCDCYAML {
		if sourceIsLakehouse {
			return errors.New("CDC YAML 的同步源必须是外部数据库")
		}
		if sourceDatabase == "" || sourceTable == "" {
			return errors.New("CDC YAML 请选择源库和同步范围")
		}
		if _, err := s.store.GetUsableSource(auth.CurrentTenantID, sourceID); err != nil {
			return err
		}
		if targetDatabase == "" || targetTable == "" {
			return errors.New("CDC YAML 请填写目标库和目标表或集合")
		}
		if targetIsLakehouse {
			return nil
		}
		_, err := s.store.GetUsableSource(auth.CurrentTenantID, targetSourceID)
		return err
	}
	if normalizeJobType(jobType) == domain.JobTypeDorisSync {
		if !sourceIsLakehouse {
			return errors.New("Doris 同步任务的同步源必须是湖仓表")
		}
		if targetIsLakehouse {
			return errors.New("Doris 同步任务的同步目标必须是 Doris 数据源")
		}
		if sourceCatalog == "" || sourceDatabase == "" || sourceTable == "" {
			return errors.New("Doris 同步任务请选择湖仓 Catalog、库和表")
		}
		if !strings.EqualFold(sourceCatalog, lakehouseFlinkCatalogName) {
			return fmt.Errorf("Doris 同步任务当前仅支持湖仓 Catalog %q", lakehouseFlinkCatalogName)
		}
		if auth.GlobalRole != domain.GlobalRoleSuperAdmin && strings.TrimSpace(auth.User.ID) != "" {
			groups, err := s.store.ListPermissionGroupsForUserTenant(auth.User.ID, auth.CurrentTenantID)
			if err != nil {
				return fmt.Errorf("读取 SQL 权限组: %w", err)
			}
			ref := trinoTableReference{Catalog: strings.ToLower(sourceCatalog), Database: strings.ToLower(sourceDatabase), Table: strings.ToLower(sourceTable)}
			if !hasTrinoPermission(groups, ref, domain.DataPermissionActionSelect) {
				return fmt.Errorf("无权同步湖仓表：%s.%s.%s", sourceCatalog, sourceDatabase, sourceTable)
			}
		}
		if targetDatabase == "" || targetTable == "" {
			return errors.New("请填写 Doris 目标库和目标表")
		}
		target, err := s.store.GetUsableSource(auth.CurrentTenantID, targetSourceID)
		if err != nil {
			return err
		}
		if target.Type != domain.SourceTypeDoris {
			return errors.New("Doris 同步任务的同步目标必须是 Doris 数据源")
		}
		if (target.StreamLoadHTTPPort <= 0 || target.StreamLoadHTTPPort > 65535) && (target.Port <= 0 || target.Port > 65535) {
			return errors.New("Doris 数据源请配置有效的 Stream Load HTTP 端口")
		}
		return nil
	}
	if normalizeJobType(jobType) == domain.JobTypeAcceleration {
		if !sourceIsLakehouse {
			return errors.New("数据加速任务的同步源必须是湖仓表")
		}
		if targetIsLakehouse {
			return errors.New("数据加速任务的同步目标必须是 ClickHouse 数据源")
		}
		if sourceCatalog == "" || sourceDatabase == "" || sourceTable == "" {
			return errors.New("数据加速任务请选择湖仓 Catalog、库和表")
		}
		if !strings.EqualFold(sourceCatalog, lakehouseFlinkCatalogName) {
			return fmt.Errorf("数据加速任务当前仅支持湖仓 Catalog %q", lakehouseFlinkCatalogName)
		}
		if targetDatabase != sourceDatabase || targetTable != sourceTable {
			return errors.New("数据加速任务的 ClickHouse 目标库表必须与湖仓源库表同名")
		}
		target, err := s.store.GetUsableSource(auth.CurrentTenantID, targetSourceID)
		if err != nil {
			return err
		}
		if target.Type != domain.SourceTypeClickHouse {
			return errors.New("数据加速任务的同步目标必须是 ClickHouse 数据源")
		}
		return validateJobSourceCompatibility(target)
	}
	if sourceIsLakehouse == targetIsLakehouse {
		if sourceIsLakehouse {
			if sourceCatalog == "" || sourceDatabase == "" || sourceTable == "" {
				return errors.New("同步源选择湖仓时，请填写湖仓 Catalog、库和表")
			}
			if targetDatabase == "" || targetTable == "" {
				return errors.New("请填写目标库和目标表")
			}
			return nil
		}
		return errors.New("不支持外部数据库直接同步到外部数据库，请先入湖再从湖仓同步到目标库")
	}

	if targetIsLakehouse {
		if _, err := s.store.GetUsableSource(auth.CurrentTenantID, sourceID); err != nil {
			return err
		}
		if _, err := s.store.GetUsableTable(auth.CurrentTenantID, sourceID, sourceTableID); err != nil {
			return err
		}
		return nil
	}

	if sourceCatalog == "" || sourceDatabase == "" || sourceTable == "" {
		return errors.New("同步源选择湖仓时，请填写湖仓 Catalog、库和表")
	}
	if targetDatabase == "" || targetTable == "" {
		return errors.New("请填写目标库和目标表")
	}
	target, err := s.store.GetUsableSource(auth.CurrentTenantID, targetSourceID)
	if err != nil {
		return err
	}
	if target.Type != domain.SourceTypeClickHouse {
		return errors.New("湖仓出库当前仅支持同步到 ClickHouse")
	}
	if _, err := s.resolveClickHouseTargetTable(auth, target, targetDatabase, targetTable); err != nil {
		return err
	}
	return validateJobSourceCompatibility(target)
}

func (s *JobService) validateSyncModeForSource(auth AuthContext, syncMode domain.SyncMode, sourceID string, targetSourceID string) error {
	if isLakehouseEndpoint(sourceID) || !isLakehouseEndpoint(targetSourceID) {
		return nil
	}
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, sourceID)
	if err != nil {
		return err
	}
	if source.Type == domain.SourceTypeMongoDB && syncMode != domain.SyncModeCDC {
		return errors.New("MongoDB 数据源当前仅支持 CDC 实时入湖")
	}
	return nil
}

func (s *JobService) resolveClickHouseTargetTable(auth AuthContext, target domain.SourceInstance, databaseName string, tableName string) (domain.SourceTable, error) {
	table, err := s.store.GetUsableTableByName(auth.CurrentTenantID, target.ID, databaseName, tableName)
	if err != nil {
		return domain.SourceTable{}, errors.New("未找到 ClickHouse 目标表字段信息，请先在数据源页面探测目标库表")
	}
	if len(table.Columns) == 0 {
		return domain.SourceTable{}, errors.New("ClickHouse 目标表没有字段信息，请先在数据源页面重新探测目标表")
	}
	return table, nil
}

func normalizeStoreNotFound(err error, entity string) error {
	if err == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "record not found") {
		return errors.New(entity + " not found")
	}
	return err
}

type FlinkSQLPlan struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

// PlanFlinkSQL validates a proposed SQL override without mutating the job or
// creating a release. The AI console uses it to render a diff card before the
// user confirms publication.
func (s *JobService) PlanFlinkSQL(auth AuthContext, id, sql string) (FlinkSQLPlan, error) {
	sql = strings.TrimSpace(sql)
	if sql == "" {
		return FlinkSQLPlan{}, errors.New("SQL 不能为空")
	}
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return FlinkSQLPlan{}, err
	}
	if isCDCYAMLJob(job) || isAccelerationJob(job) {
		return FlinkSQLPlan{}, errors.New("当前任务不支持直接修改 Flink SQL")
	}
	currentPreview, err := s.buildPreview(auth, job)
	if err != nil {
		return FlinkSQLPlan{}, err
	}
	candidate := job
	candidate.SQLMode = domain.SQLModeCustom
	candidate.SQLOverride = stripManagedBootstrapSQL(sql)
	candidatePreview, err := s.buildPreview(auth, candidate)
	if err != nil {
		return FlinkSQLPlan{}, err
	}
	if err := s.templates.ValidateRuntimeArtifactNames(candidate, candidatePreview.FlinkDeploymentYAML, candidatePreview.CronJobYAML); err != nil {
		return FlinkSQLPlan{}, err
	}
	return FlinkSQLPlan{
		Before: stripManagedBootstrapSQL(currentPreview.SQL),
		After:  stripManagedBootstrapSQL(candidatePreview.SQL),
	}, nil
}

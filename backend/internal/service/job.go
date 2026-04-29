package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type JobService struct {
	store     *store.Repository
	templates *ArtifactTemplateService
	releaser  *KubernetesReleaseService
	ai        *AISQLService
	runs      *JobRunTrackerService
}

type CreateJobInput struct {
	Name           string              `json:"name"`
	SourceID       string              `json:"sourceId"`
	SourceTableID  string              `json:"sourceTableId"`
	TargetCatalog  string              `json:"targetCatalog"`
	TargetDatabase string              `json:"targetDatabase"`
	TargetTable    string              `json:"targetTable"`
	SyncMode       domain.SyncMode     `json:"syncMode"`
	SQLMode        domain.SQLMode      `json:"sqlMode"`
	Schedule       domain.ScheduleSpec `json:"schedule"`
	Resources      domain.ResourceSpec `json:"resources"`
	SQLOverride    string              `json:"sqlOverride"`
}

type UpdateJobInput struct {
	Name           string              `json:"name"`
	TargetCatalog  string              `json:"targetCatalog"`
	TargetDatabase string              `json:"targetDatabase"`
	TargetTable    string              `json:"targetTable"`
	SyncMode       domain.SyncMode     `json:"syncMode"`
	Schedule       domain.ScheduleSpec `json:"schedule"`
	Resources      domain.ResourceSpec `json:"resources"`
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

func NewJobService(store *store.Repository, templates *ArtifactTemplateService, releaser *KubernetesReleaseService, ai *AISQLService) *JobService {
	runs := NewJobRunTrackerService(store, releaser, templates)
	return &JobService{store: store, templates: templates, releaser: releaser, ai: ai, runs: runs}
}

func (s *JobService) StartRunTracker(ctx context.Context) {
	if s.runs == nil {
		return
	}
	s.runs.StartBackgroundSync(ctx)
}

func (s *JobService) List(auth AuthContext) ([]domain.SyncJob, error) {
	jobs, err := s.store.ListJobs(auth.CurrentTenantID)
	if err != nil {
		return nil, err
	}
	if s.runs == nil {
		return jobs, nil
	}
	return s.runs.AttachLatestRuns(auth.CurrentTenantID, jobs)
}

func (s *JobService) Create(auth AuthContext, input CreateJobInput) (domain.SyncJob, error) {
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, input.SourceID)
	if err != nil {
		return domain.SyncJob{}, err
	}
	if _, err := s.store.GetUsableTable(auth.CurrentTenantID, input.SourceID, input.SourceTableID); err != nil {
		return domain.SyncJob{}, err
	}

	now := time.Now()
	tenantID, scope := auth.TenantScope()
	schedule := normalizeSchedule(input.Schedule)
	if err := validateSchedule(schedule); err != nil {
		return domain.SyncJob{}, err
	}
	job := domain.SyncJob{
		ID:                      store.NewID("job"),
		TenantID:                tenantID,
		ResourceScope:           scope,
		CreatedBy:               auth.User.ID,
		Name:                    input.Name,
		SourceID:                source.ID,
		SourceTableID:           input.SourceTableID,
		TargetCatalog:           input.TargetCatalog,
		TargetDatabase:          input.TargetDatabase,
		TargetTable:             input.TargetTable,
		SyncMode:                input.SyncMode,
		SQLMode:                 input.SQLMode,
		Status:                  domain.JobStatusDraft,
		Schedule:                schedule,
		Resources:               input.Resources,
		SQLOverride:             stripManagedBootstrapSQL(input.SQLOverride),
		FlinkDeploymentOverride: "",
		CronJobOverride:         "",
		CreatedAt:               now,
		UpdatedAt:               now,
	}
	return s.store.CreateJob(job)
}

func (s *JobService) Update(auth AuthContext, id string, input UpdateJobInput) (domain.SyncJob, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.SyncJob{}, err
	}

	nextSchedule := normalizeSchedule(input.Schedule)
	scheduleChanged := job.Schedule.Enabled != nextSchedule.Enabled || job.Schedule.Cron != nextSchedule.Cron

	job.Name = input.Name
	job.TargetCatalog = input.TargetCatalog
	job.TargetDatabase = input.TargetDatabase
	job.TargetTable = input.TargetTable
	job.SyncMode = input.SyncMode
	job.Schedule = nextSchedule
	job.Resources = input.Resources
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
	return job, nil
}

func (s *JobService) Preview(auth AuthContext, id string) (domain.ArtifactPreview, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	return s.buildPreview(auth, job)
}

func (s *JobService) buildPreview(auth AuthContext, job domain.SyncJob) (domain.ArtifactPreview, error) {
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, job.SourceID)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	table, err := s.store.GetUsableTable(auth.CurrentTenantID, job.SourceID, job.SourceTableID)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	return s.templates.Build(job, source, table)
}

func (s *JobService) UpdateArtifacts(auth AuthContext, id string, input UpdateJobArtifactsInput) (domain.ArtifactPreview, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}

	cleanSQL := stripManagedBootstrapSQL(input.SQL)
	job.SQLMode = domain.SQLModeCustom
	job.SQLOverride = cleanSQL
	job.FlinkDeploymentOverride = input.FlinkDeploymentYAML
	job.CronJobOverride = input.CronJobYAML
	job.UpdatedAt = time.Now()
	if err := validateSchedule(job.Schedule); err != nil {
		return domain.ArtifactPreview{}, err
	}
	preview, err := s.buildPreview(auth, job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.ArtifactPreview{}, err
	}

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
	job.UpdatedAt = time.Now()
	if err := validateSchedule(job.Schedule); err != nil {
		return domain.ArtifactPreview{}, err
	}
	preview, err := s.buildPreview(auth, job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.ArtifactPreview{}, err
	}

	return preview, nil
}

func (s *JobService) Release(auth AuthContext, id string) (domain.JobRelease, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.JobRelease{}, err
	}
	preview, err := s.Preview(auth, id)
	if err != nil {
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
	if s.runs != nil {
		if err := s.runs.RecordManualRelease(job, savedRelease.ID); err != nil {
			return domain.JobRelease{}, err
		}
	}
	s.replaceRuntimeAsync(job, savedRelease.ID, configMapYAML, preview)
	return savedRelease, nil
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
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, job.SourceID)
	if err != nil {
		return domain.AISQLSuggestion{}, err
	}
	table, err := s.store.GetUsableTable(auth.CurrentTenantID, job.SourceID, job.SourceTableID)
	if err != nil {
		return domain.AISQLSuggestion{}, err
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
	if input.SQL == "" {
		return domain.ArtifactPreview{}, errors.New("AI SQL 草稿为空，无法应用")
	}

	cleanSQL := stripManagedBootstrapSQL(input.SQL)
	job.SQLMode = domain.SQLModeCustom
	job.SQLOverride = cleanSQL
	job.UpdatedAt = time.Now()
	preview, err := s.buildPreview(auth, job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.ArtifactPreview{}, err
	}
	return preview, nil
}

func stripManagedBootstrapSQL(sql string) string {
	cleaned := regexp.MustCompile(`(?is)-- lakehouse-platform bootstrap:start[\s\S]*?-- lakehouse-platform bootstrap:end\s*`).ReplaceAllString(sql, "")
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
	if s.runs != nil {
		if err := s.runs.RecordManualRelease(job, savedRelease.ID); err != nil {
			return domain.JobRelease{}, err
		}
	}
	s.replaceRuntimeAsync(job, savedRelease.ID, configMapYAML, preview)
	return savedRelease, nil
}

func (s *JobService) replaceRuntimeAsync(job domain.SyncJob, releaseID string, configMapYAML string, preview domain.ArtifactPreview) {
	go func() {
		if err := s.releaser.Replace(context.Background(), configMapYAML, preview); err != nil {
			if s.runs != nil {
				_ = s.runs.RecordManualReleaseFailure(job, releaseID, err.Error())
			}
			return
		}
		if s.runs != nil {
			_ = s.runs.RecordManualReleaseRunning(job, releaseID)
			s.runs.SyncJobBestEffort(context.Background(), job)
		}
	}()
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

	return normalizeStoreNotFound(s.store.DeleteJob(id), "job")
}

func (s *JobService) RuntimeLogs(auth AuthContext, id string) (domain.RuntimeLogSnapshot, error) {
	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.RuntimeLogSnapshot{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return s.releaser.RuntimeLogs(ctx, s.templates.ResourceRefs(job))
}

func (s *JobService) AnalyzeRuntimeLogs(auth AuthContext, id string, input AnalyzeRuntimeLogsInput) (domain.RuntimeLogAnalysis, error) {
	if s.ai == nil {
		return domain.RuntimeLogAnalysis{}, errors.New("AI SQL 服务未启用")
	}

	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.RuntimeLogAnalysis{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	logs, err := s.releaser.RuntimeLogs(ctx, s.templates.ResourceRefs(job))
	if err != nil {
		return domain.RuntimeLogAnalysis{}, err
	}

	return s.ai.AnalyzeRuntimeLogs(job, logs, input.UserPrompt)
}

func (s *JobService) StreamRuntimeLogAnalysis(
	ctx context.Context,
	auth AuthContext,
	id string,
	input AnalyzeRuntimeLogsInput,
	writer io.Writer,
	flush func(),
) error {
	if s.ai == nil {
		return errors.New("AI SQL 服务未启用")
	}

	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return err
	}

	logs, err := s.releaser.RuntimeLogs(ctx, s.templates.ResourceRefs(job))
	if err != nil {
		return err
	}

	return s.ai.StreamRuntimeLogAnalysis(ctx, job, logs, input.UserPrompt, writer, flush)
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

func validateSchedule(schedule domain.ScheduleSpec) error {
	if !schedule.Enabled {
		return nil
	}
	if strings.TrimSpace(schedule.Cron) == "" {
		return errors.New("启用调度后必须填写 Cron 表达式")
	}
	return nil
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

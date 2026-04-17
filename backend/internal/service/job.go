package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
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

func NewJobService(store *store.Repository, templates *ArtifactTemplateService, releaser *KubernetesReleaseService, ai *AISQLService) *JobService {
	return &JobService{store: store, templates: templates, releaser: releaser, ai: ai}
}

func (s *JobService) List() ([]domain.SyncJob, error) {
	return s.store.ListJobs()
}

func (s *JobService) Create(input CreateJobInput) (domain.SyncJob, error) {
	if _, err := s.store.GetSource(input.SourceID); err != nil {
		return domain.SyncJob{}, err
	}
	if _, err := s.store.GetTable(input.SourceID, input.SourceTableID); err != nil {
		return domain.SyncJob{}, err
	}

	now := time.Now()
	schedule := normalizeSchedule(input.Schedule)
	if err := validateSchedule(schedule); err != nil {
		return domain.SyncJob{}, err
	}
	job := domain.SyncJob{
		ID:                      store.NewID("job"),
		Name:                    input.Name,
		SourceID:                input.SourceID,
		SourceTableID:           input.SourceTableID,
		TargetCatalog:           input.TargetCatalog,
		TargetDatabase:          input.TargetDatabase,
		TargetTable:             input.TargetTable,
		SyncMode:                input.SyncMode,
		SQLMode:                 input.SQLMode,
		Status:                  domain.JobStatusDraft,
		Schedule:                schedule,
		Resources:               input.Resources,
		SQLOverride:             input.SQLOverride,
		FlinkDeploymentOverride: "",
		CronJobOverride:         "",
		CreatedAt:               now,
		UpdatedAt:               now,
	}
	return s.store.CreateJob(job)
}

func (s *JobService) Update(id string, input UpdateJobInput) (domain.SyncJob, error) {
	job, err := s.store.GetJob(id)
	if err != nil {
		return domain.SyncJob{}, err
	}

	job.Name = input.Name
	job.TargetCatalog = input.TargetCatalog
	job.TargetDatabase = input.TargetDatabase
	job.TargetTable = input.TargetTable
	job.SyncMode = input.SyncMode
	job.Schedule = normalizeSchedule(input.Schedule)
	job.Resources = input.Resources
	job.UpdatedAt = time.Now()

	if err := validateSchedule(job.Schedule); err != nil {
		return domain.SyncJob{}, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.SyncJob{}, err
	}
	return job, nil
}

func (s *JobService) Get(id string) (domain.SyncJob, error) {
	return s.store.GetJob(id)
}

func (s *JobService) Preview(id string) (domain.ArtifactPreview, error) {
	job, err := s.store.GetJob(id)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	return s.buildPreview(job)
}

func (s *JobService) buildPreview(job domain.SyncJob) (domain.ArtifactPreview, error) {
	source, err := s.store.GetSource(job.SourceID)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	table, err := s.store.GetTable(job.SourceID, job.SourceTableID)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	return s.templates.Build(job, source, table)
}

func (s *JobService) UpdateArtifacts(id string, input UpdateJobArtifactsInput) (domain.ArtifactPreview, error) {
	job, err := s.store.GetJob(id)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}

	job.SQLMode = domain.SQLModeCustom
	job.SQLOverride = input.SQL
	job.FlinkDeploymentOverride = input.FlinkDeploymentYAML
	job.CronJobOverride = input.CronJobYAML
	job.UpdatedAt = time.Now()
	if err := validateSchedule(job.Schedule); err != nil {
		return domain.ArtifactPreview{}, err
	}
	preview, err := s.buildPreview(job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.ArtifactPreview{}, err
	}

	return preview, nil
}

func (s *JobService) ResetArtifacts(id string) (domain.ArtifactPreview, error) {
	job, err := s.store.GetJob(id)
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
	preview, err := s.buildPreview(job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.ArtifactPreview{}, err
	}

	return preview, nil
}

func (s *JobService) Release(id string) (domain.JobRelease, error) {
	job, err := s.store.GetJob(id)
	if err != nil {
		return domain.JobRelease{}, err
	}
	preview, err := s.Preview(id)
	if err != nil {
		return domain.JobRelease{}, err
	}
	if err := s.releaser.Apply(context.Background(), s.templates.BuildConfigMapYAML(job, preview), preview); err != nil {
		return domain.JobRelease{}, err
	}

	release := domain.JobRelease{
		ID:        store.NewID("rel"),
		JobID:     job.ID,
		CreatedAt: time.Now(),
	}
	version, err := s.store.NextReleaseVersion(job.ID)
	if err != nil {
		return domain.JobRelease{}, err
	}
	release.Version = version
	release.SQL = preview.SQL
	release.FlinkDeploymentYAML = preview.FlinkDeploymentYAML
	release.CronJobYAML = preview.CronJobYAML
	job.Status = domain.JobStatusPublished
	job.UpdatedAt = time.Now()
	return s.store.RecordRelease(job, release)
}

func (s *JobService) SyncSchedule(id string) (domain.ArtifactPreview, error) {
	job, err := s.store.GetJob(id)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}

	preview, err := s.buildPreview(job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}

	if err := s.releaser.ApplySchedule(context.Background(), s.templates.BuildConfigMapYAML(job, preview), preview); err != nil {
		return domain.ArtifactPreview{}, err
	}

	return preview, nil
}

func (s *JobService) GenerateAISQLSuggestion(id string) (domain.AISQLSuggestion, error) {
	if s.ai == nil {
		return domain.AISQLSuggestion{}, errors.New("AI SQL 服务未启用")
	}

	job, err := s.store.GetJob(id)
	if err != nil {
		return domain.AISQLSuggestion{}, err
	}
	source, err := s.store.GetSource(job.SourceID)
	if err != nil {
		return domain.AISQLSuggestion{}, err
	}
	table, err := s.store.GetTable(job.SourceID, job.SourceTableID)
	if err != nil {
		return domain.AISQLSuggestion{}, err
	}

	baselinePreview, err := s.templates.Build(job, source, table)
	if err != nil {
		return domain.AISQLSuggestion{}, err
	}

	generatedSQL, err := s.ai.Generate(job, source, table, baselinePreview.SQL)
	if err != nil {
		return domain.AISQLSuggestion{}, err
	}

	return domain.AISQLSuggestion{
		CurrentSQL:   baselinePreview.SQL,
		GeneratedSQL: generatedSQL,
	}, nil
}

func (s *JobService) ApplyAISQL(id string, input ApplyAISQLInput) (domain.ArtifactPreview, error) {
	job, err := s.store.GetJob(id)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if input.SQL == "" {
		return domain.ArtifactPreview{}, errors.New("AI SQL 草稿为空，无法应用")
	}

	job.SQLMode = domain.SQLModeCustom
	job.SQLOverride = input.SQL
	job.UpdatedAt = time.Now()
	preview, err := s.buildPreview(job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.ArtifactPreview{}, err
	}
	return preview, nil
}

func (s *JobService) DeleteRuntime(id string) error {
	job, err := s.store.GetJob(id)
	if err != nil {
		return err
	}

	if err := s.releaser.Delete(context.Background(), s.templates.ResourceRefs(job)); err != nil {
		return err
	}

	job.Status = domain.JobStatusPaused
	job.UpdatedAt = time.Now()
	return s.store.UpdateJob(job)
}

func (s *JobService) RollbackRelease(id, releaseID string) (domain.JobRelease, error) {
	job, err := s.store.GetJob(id)
	if err != nil {
		return domain.JobRelease{}, err
	}
	release, err := s.store.GetRelease(id, releaseID)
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
	if err := s.releaser.Apply(context.Background(), s.templates.BuildConfigMapYAML(job, preview), preview); err != nil {
		return domain.JobRelease{}, err
	}

	version, err := s.store.NextReleaseVersion(job.ID)
	if err != nil {
		return domain.JobRelease{}, err
	}

	rollbackRelease := domain.JobRelease{
		ID:                  store.NewID("rel"),
		JobID:               job.ID,
		Version:             version,
		SQL:                 preview.SQL,
		FlinkDeploymentYAML: preview.FlinkDeploymentYAML,
		CronJobYAML:         preview.CronJobYAML,
		CreatedAt:           time.Now(),
	}

	return s.store.RecordRelease(job, rollbackRelease)
}

func (s *JobService) Releases(id string) ([]domain.JobRelease, error) {
	if _, err := s.store.GetJob(id); err != nil {
		return nil, err
	}
	return s.store.ListReleases(id)
}

func (s *JobService) DeleteRelease(id, releaseID string) error {
	if _, err := s.store.GetJob(id); err != nil {
		return err
	}
	return normalizeStoreNotFound(s.store.DeleteRelease(id, releaseID), "release")
}

func (s *JobService) Delete(id string) error {
	job, err := s.store.GetJob(id)
	if err != nil {
		return err
	}

	if err := s.releaser.Delete(context.Background(), s.templates.ResourceRefs(job)); err != nil {
		return err
	}

	return normalizeStoreNotFound(s.store.DeleteJob(id), "job")
}

func (s *JobService) RuntimeLogs(id string) (domain.RuntimeLogSnapshot, error) {
	job, err := s.store.GetJob(id)
	if err != nil {
		return domain.RuntimeLogSnapshot{}, err
	}
	return s.releaser.RuntimeLogs(context.Background(), s.templates.ResourceRefs(job))
}

func (s *JobService) Monitors() ([]domain.JobMonitor, error) {
	jobs, err := s.store.ListJobs()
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

func (s *JobService) Monitor(id string) (domain.JobMonitor, error) {
	job, err := s.store.GetJob(id)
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

func (s *JobService) ProxyDashboard(id string, path string, writer http.ResponseWriter, request *http.Request) error {
	job, err := s.store.GetJob(id)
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

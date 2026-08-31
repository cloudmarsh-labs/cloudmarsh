package service

import (
	"context"
	"strings"
	"sync"
	"time"

	"k8s.io/client-go/util/workqueue"

	"lakehouse-platform/backend/internal/alert"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

const observedRunMatchLeeway = 2 * time.Minute
const manualDeployingTimeout = 15 * time.Minute

type JobRunTrackerService struct {
	store        *store.Repository
	releaser     *KubernetesReleaseService
	templates    *ArtifactTemplateService
	ai           *AISQLService
	alerts       *alert.Service
	lineage      *LineageService
	logArchive   *RuntimeLogArchiveService
	logResources func(domain.SyncJob) domain.ArtifactResources
	startOnce    sync.Once
	workers      sync.WaitGroup
	events       workqueue.RateLimitingInterface
	asyncMu      sync.Mutex
	asyncWG      sync.WaitGroup
	stopping     bool
	eventMu      sync.RWMutex
	onEvent      func(context.Context, domain.SyncJob) error
	syncLocks    sync.Map
}

func NewJobRunTrackerService(
	store *store.Repository,
	releaser *KubernetesReleaseService,
	templates *ArtifactTemplateService,
	ai *AISQLService,
	alerts *alert.Service,
) *JobRunTrackerService {
	return &JobRunTrackerService{
		store:     store,
		releaser:  releaser,
		templates: templates,
		ai:        ai,
		alerts:    alerts,
	}
}

func (s *JobRunTrackerService) SetLineageService(lineage *LineageService) {
	s.lineage = lineage
}

func (s *JobRunTrackerService) SetRuntimeLogArchiveService(
	archive *RuntimeLogArchiveService,
	resources func(domain.SyncJob) domain.ArtifactResources,
) {
	s.logArchive = archive
	s.logResources = resources
}

func (s *JobRunTrackerService) SyncJob(ctx context.Context, job domain.SyncJob) error {
	lockValue, _ := s.syncLocks.LoadOrStore(job.ID, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()
	err := s.syncJob(ctx, job)
	s.archiveLatestRuntimeLog(job)
	return err
}

func (s *JobRunTrackerService) archiveLatestRuntimeLog(job domain.SyncJob) {
	if s.logArchive == nil {
		return
	}
	run, err := s.store.GetLatestJobRunForJob(job.ID)
	if err != nil || run == nil || !runtimeLogArchiveEligible(*run, time.Now()) {
		return
	}
	if s.logArchive.Archived(run.ID) {
		return
	}
	resources := s.templates.ResourceRefs(job)
	if s.logResources != nil {
		resources = s.logResources(job)
	}
	runCopy := *run
	s.startAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), runtimeLogsTimeout)
		defer cancel()
		_ = s.logArchive.Archive(ctx, job, runCopy, resources)
	})
}

func (s *JobRunTrackerService) syncJob(ctx context.Context, job domain.SyncJob) error {
	latestRun, err := s.store.GetLatestJobRunForJob(job.ID)
	if err != nil {
		return err
	}

	shouldObserveManualRun := shouldContinueObservingManualRun(latestRun)
	shouldObserveSchedule := job.Status == domain.JobStatusPublished && job.Schedule.Enabled
	if job.Status != domain.JobStatusPublished && !shouldObserveManualRun {
		return nil
	}
	if !shouldObserveSchedule && !shouldObserveManualRun {
		return nil
	}

	resources := s.templates.ResourceRefs(job)
	cronRuns := make([]CronTriggeredJob, 0, 20)
	if shouldObserveSchedule {
		cronRuns, err = s.releaser.ListCronTriggeredJobs(ctx, resources.Namespace, resources.CronJobName, resources.LabelSelector)
		if err != nil {
			return err
		}
	}

	if len(cronRuns) == 0 && !shouldObserveManualRun {
		return nil
	}

	serviceName := k8sJoinedName(resources.FlinkDeploymentName, "rest", 63)
	observed, _ := s.releaser.ObserveLatestFlinkJob(ctx, resources.Namespace, serviceName)
	var deploymentObservation *FlinkDeploymentObservation
	if current, err := s.releaser.ObserveFlinkDeployment(ctx, resources.Namespace, resources.FlinkDeploymentName); err == nil && current != nil {
		deploymentObservation = current
		observed = preferObservedFlinkJob(observed, current.Job)
	}

	manualRunObserved := false
	if shouldObserveManualRun && observed != nil {
		manualRun := *latestRun
		if shouldApplyObservedToManualRun(manualRun, observed, deploymentObservation) {
			manualRunObserved = true
			applyObservedJobToRun(&manualRun, observed)
			saved, err := s.store.SaveJobRun(manualRun)
			if err != nil {
				return err
			}
			s.updateLineageStatus(job, saved)
			if saved.Status == domain.JobRunStatusFailed && latestRun.Status != domain.JobRunStatusFailed {
				s.notifyJobFailure(job, saved)
			}
		}
	}
	if shouldObserveManualRun && !manualRunObserved && latestRun.Status == domain.JobRunStatusDeploying && time.Since(latestRun.TriggeredAt) > manualDeployingTimeout {
		manualRun := *latestRun
		manualRun.Status = domain.JobRunStatusFailed
		now := time.Now()
		manualRun.FinishedAt = &now
		manualRun.ErrorSummary = "发布后长时间未观测到本次发布对应的 Flink Job，请检查 Kubernetes 资源或运行日志"
		manualRun.UpdatedAt = now
		saved, err := s.store.SaveJobRun(manualRun)
		if err != nil {
			return err
		}
		s.updateLineageStatus(job, saved)
		s.notifyJobFailure(job, saved)
	}

	for index, trigger := range cronRuns {
		if index >= 20 {
			break
		}

		now := time.Now()
		run := domain.JobRun{
			ID:                store.NewID("run"),
			JobID:             job.ID,
			TenantID:          job.TenantID,
			ResourceScope:     job.ResourceScope,
			RunKey:            trigger.Name,
			Status:            statusFromCronTrigger(trigger, index == 0),
			TriggeredAt:       trigger.TriggeredAt,
			StartedAt:         trigger.StartedAt,
			FinishedAt:        cronRunFinishedAt(trigger, index == 0),
			KubernetesJobName: trigger.KubernetesJobName,
			ErrorSummary:      trigger.FailureReason,
			CreatedAt:         now,
			UpdatedAt:         now,
		}

		if index == 0 && shouldMergeObservedIntoCronRun(trigger, observed, latestRun) {
			applyObservedJobToRun(&run, observed)
		}

		existing, err := s.store.GetJobRunByKey(job.TenantID, job.ID, run.RunKey)
		if err != nil {
			return err
		}
		saved, err := s.store.SaveJobRun(run)
		if err != nil {
			return err
		}
		s.updateLineageStatus(job, saved)
		if shouldNotifyScheduledFailure(index, saved, existing) {
			s.notifyJobFailure(job, saved)
		}
	}

	return nil
}

func shouldNotifyScheduledFailure(index int, saved domain.JobRun, existing *domain.JobRun) bool {
	return index == 0 &&
		saved.Status == domain.JobRunStatusFailed &&
		(existing == nil || existing.Status != domain.JobRunStatusFailed)
}

func (s *JobRunTrackerService) SyncJobBestEffort(ctx context.Context, job domain.SyncJob) {
	_ = s.SyncJob(ctx, job)
}

func (s *JobRunTrackerService) RecordManualRelease(job domain.SyncJob, releaseID string) error {
	now := time.Now()
	run := domain.JobRun{
		ID:            store.NewID("run"),
		JobID:         job.ID,
		TenantID:      job.TenantID,
		ResourceScope: job.ResourceScope,
		RunKey:        manualRunKey(releaseID),
		Status:        domain.JobRunStatusDeploying,
		TriggeredAt:   now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	saved, err := s.store.SaveJobRun(run)
	if err != nil {
		return err
	}
	s.updateLineageStatus(job, saved)

	return nil
}

func (s *JobRunTrackerService) RecordManualReleaseFailure(job domain.SyncJob, releaseID string, reason string) error {
	now := time.Now()
	run := domain.JobRun{
		ID:            store.NewID("run"),
		JobID:         job.ID,
		TenantID:      job.TenantID,
		ResourceScope: job.ResourceScope,
		RunKey:        manualRunKey(releaseID),
		Status:        domain.JobRunStatusFailed,
		TriggeredAt:   now,
		FinishedAt:    &now,
		ErrorSummary:  strings.TrimSpace(reason),
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	saved, err := s.store.SaveJobRun(run)
	if err == nil {
		s.updateLineageStatus(job, saved)
		s.notifyJobFailure(job, saved)
	}
	return err
}

func (s *JobRunTrackerService) RecordManualReleaseRunning(job domain.SyncJob, releaseID string) error {
	now := time.Now()
	run := domain.JobRun{
		ID:            store.NewID("run"),
		JobID:         job.ID,
		TenantID:      job.TenantID,
		ResourceScope: job.ResourceScope,
		RunKey:        manualRunKey(releaseID),
		Status:        domain.JobRunStatusRunning,
		TriggeredAt:   now,
		StartedAt:     &now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	saved, err := s.store.SaveJobRun(run)
	if err == nil {
		s.updateLineageStatus(job, saved)
	}
	return err
}

func (s *JobRunTrackerService) RecordOffline(job domain.SyncJob, reason string) error {
	now := time.Now()
	run := domain.JobRun{
		ID:            store.NewID("run"),
		JobID:         job.ID,
		TenantID:      job.TenantID,
		ResourceScope: job.ResourceScope,
		RunKey:        offlineRunKey(now),
		Status:        domain.JobRunStatusOffline,
		TriggeredAt:   now,
		FinishedAt:    &now,
		ErrorSummary:  strings.TrimSpace(reason),
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	saved, err := s.store.SaveJobRun(run)
	if err == nil {
		s.updateLineageStatus(job, saved)
	}
	return err
}

func (s *JobRunTrackerService) updateLineageStatus(job domain.SyncJob, run domain.JobRun) {
	if s.lineage == nil {
		return
	}
	s.lineage.UpdateJobRunStatus(job, run)
}

func (s *JobRunTrackerService) notifyJobFailure(job domain.SyncJob, run domain.JobRun) {
	if s.alerts == nil || !s.alerts.Enabled() || run.Status != domain.JobRunStatusFailed {
		return
	}

	s.startAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()

		input := alert.SyncJobFailure{
			Job: job,
			Run: run,
		}
		if s.releaser != nil && s.templates != nil {
			logs, err := s.releaser.RuntimeLogs(ctx, s.templates.ResourceRefs(job))
			if err != nil {
				input.RuntimeLogError = err.Error()
			} else {
				input.RuntimeLog = logs.Content
			}
		}
		if s.ai != nil {
			if rootCause, err := s.ai.SummarizeSyncJobFailureAlert(ctx, input); err == nil {
				input.RootCause = rootCause
			}
		}
		_ = s.alerts.NotifySyncJobFailure(ctx, input)
	})
}

func (s *JobRunTrackerService) AttachLatestRuns(tenantID string, jobs []domain.SyncJob) ([]domain.SyncJob, error) {
	jobIDs := make([]string, 0, len(jobs))
	for _, job := range jobs {
		jobIDs = append(jobIDs, job.ID)
	}

	latestRuns, err := s.store.LatestJobRunsByJobIDs(tenantID, jobIDs)
	if err != nil {
		return nil, err
	}

	for index := range jobs {
		run, exists := latestRuns[jobs[index].ID]
		if !exists {
			continue
		}
		runCopy := run
		jobs[index].LastRun = &runCopy
	}

	return jobs, nil
}

func (s *JobRunTrackerService) BuildOverview(tenantID string, job domain.SyncJob) (domain.JobRunOverview, error) {
	runs, err := s.store.ListJobRuns(tenantID, job.ID, 20)
	if err != nil {
		return domain.JobRunOverview{}, err
	}
	runs, err = s.store.AttachJobRunEvents(tenantID, runs, 20)
	if err != nil {
		return domain.JobRunOverview{}, err
	}

	return domain.JobRunOverview{
		RecentRuns:  runs,
		RefreshedAt: time.Now(),
	}, nil
}

func statusFromCronTrigger(trigger CronTriggeredJob, latest bool) domain.JobRunStatus {
	if trigger.Failed {
		return domain.JobRunStatusFailed
	}
	if latest {
		return domain.JobRunStatusRunning
	}
	if trigger.FinishedAt != nil {
		return domain.JobRunStatusSuccess
	}
	return domain.JobRunStatusRunning
}

func cronRunFinishedAt(trigger CronTriggeredJob, latest bool) *time.Time {
	if latest && !trigger.Failed {
		return nil
	}
	return trigger.FinishedAt
}

func statusFromFlinkState(state string) domain.JobRunStatus {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "FINISHED":
		return domain.JobRunStatusSuccess
	case "FAILED":
		return domain.JobRunStatusFailed
	case "CANCELED":
		return domain.JobRunStatusCanceled
	default:
		return domain.JobRunStatusRunning
	}
}

func isTerminalFlinkState(state string) bool {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "FINISHED", "FAILED", "CANCELED":
		return true
	default:
		return false
	}
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func manualRunKey(releaseID string) string {
	return "manual:" + strings.TrimSpace(releaseID)
}

func scheduledRunKey(cronJobName string, scheduleTime time.Time) string {
	return "schedule:" + strings.TrimSpace(cronJobName) + ":" + scheduleTime.UTC().Format("20060102150405")
}

func isManualRun(run domain.JobRun) bool {
	return strings.HasPrefix(strings.TrimSpace(run.RunKey), "manual:")
}

func offlineRunKey(at time.Time) string {
	return "offline:" + at.UTC().Format("20060102150405.000000000")
}

func isActiveRunStatus(status domain.JobRunStatus) bool {
	return status == domain.JobRunStatusDeploying || status == domain.JobRunStatusRunning
}

func shouldContinueObservingManualRun(run *domain.JobRun) bool {
	if run == nil || !isManualRun(*run) {
		return false
	}
	if isActiveRunStatus(run.Status) {
		return true
	}
	if run.Status == domain.JobRunStatusFailed && time.Since(run.TriggeredAt) <= manualDeployingTimeout {
		return true
	}
	return false
}

func applyObservedJobToRun(run *domain.JobRun, observed *FlinkObservedJob) {
	if run == nil || observed == nil {
		return
	}

	run.Status = statusFromFlinkState(observed.State)
	run.FlinkJobID = observed.JobID
	run.FlinkJobName = observed.JobName
	run.ErrorSummary = firstNonEmptyString(observed.ErrorSummary, run.ErrorSummary)
	if observed.StartedAt != nil {
		run.StartedAt = observed.StartedAt
	}
	if observed.FinishedAt != nil {
		run.FinishedAt = observed.FinishedAt
	}
	run.UpdatedAt = time.Now()
}

func shouldApplyObservedToRun(run domain.JobRun, observed *FlinkObservedJob) bool {
	if observed == nil {
		return false
	}
	if strings.TrimSpace(run.FlinkJobID) != "" && strings.TrimSpace(run.FlinkJobID) == strings.TrimSpace(observed.JobID) {
		return true
	}
	if observed.StartedAt == nil {
		if isTerminalFlinkState(observed.State) && observed.FinishedAt != nil {
			return !observed.FinishedAt.Add(observedRunMatchLeeway).Before(run.TriggeredAt)
		}
		return false
	}
	return !observed.StartedAt.Add(observedRunMatchLeeway).Before(run.TriggeredAt)
}

func shouldApplyObservedToTrigger(trigger CronTriggeredJob, observed *FlinkObservedJob, latestRun *domain.JobRun) bool {
	if observed == nil {
		return false
	}
	if latestRun != nil && isManualRun(*latestRun) && latestRun.TriggeredAt.After(trigger.TriggeredAt) {
		return false
	}
	return shouldApplyObservedToRun(domain.JobRun{TriggeredAt: trigger.TriggeredAt}, observed)
}

func shouldMergeObservedIntoCronRun(trigger CronTriggeredJob, observed *FlinkObservedJob, latestRun *domain.JobRun) bool {
	if observed == nil {
		return false
	}
	return shouldApplyObservedToTrigger(trigger, observed, latestRun)
}

func preferObservedFlinkJob(restObserved *FlinkObservedJob, deploymentObserved *FlinkObservedJob) *FlinkObservedJob {
	switch {
	case restObserved == nil:
		return deploymentObserved
	case deploymentObserved == nil:
		return restObserved
	}

	restJobID := strings.TrimSpace(restObserved.JobID)
	deploymentJobID := strings.TrimSpace(deploymentObserved.JobID)
	if restJobID != "" && deploymentJobID != "" && restJobID == deploymentJobID {
		return mergeObservedFlinkJobs(restObserved, deploymentObserved)
	}

	restTime := observedFlinkJobTime(restObserved)
	deploymentTime := observedFlinkJobTime(deploymentObserved)
	switch {
	case deploymentTime.After(restTime):
		return deploymentObserved
	case restTime.After(deploymentTime):
		return restObserved
	}

	if restJobID != "" {
		return restObserved
	}
	return deploymentObserved
}

func mergeObservedFlinkJobs(primary *FlinkObservedJob, secondary *FlinkObservedJob) *FlinkObservedJob {
	if primary == nil {
		return secondary
	}
	if secondary == nil {
		return primary
	}

	merged := *primary
	if strings.TrimSpace(merged.JobName) == "" {
		merged.JobName = secondary.JobName
	}
	if strings.TrimSpace(merged.State) == "" {
		merged.State = secondary.State
	}
	if merged.StartedAt == nil {
		merged.StartedAt = secondary.StartedAt
	}
	if merged.FinishedAt == nil {
		merged.FinishedAt = secondary.FinishedAt
	}
	if strings.TrimSpace(merged.ErrorSummary) == "" {
		merged.ErrorSummary = secondary.ErrorSummary
	}
	if isTerminalFlinkState(secondary.State) && !isTerminalFlinkState(merged.State) {
		merged.State = secondary.State
		if secondary.FinishedAt != nil {
			merged.FinishedAt = secondary.FinishedAt
		}
		if strings.TrimSpace(secondary.ErrorSummary) != "" {
			merged.ErrorSummary = secondary.ErrorSummary
		}
	}
	return &merged
}

func observedFlinkJobTime(observed *FlinkObservedJob) time.Time {
	if observed == nil {
		return time.Time{}
	}
	if observed.FinishedAt != nil && !observed.FinishedAt.IsZero() {
		return *observed.FinishedAt
	}
	if observed.StartedAt != nil && !observed.StartedAt.IsZero() {
		return *observed.StartedAt
	}
	return time.Time{}
}

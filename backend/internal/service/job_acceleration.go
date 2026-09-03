package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func (s *JobAccelerationService) Upsert(auth AuthContext, jobID string, input JobAccelerationConfig) (JobAccelerationDetail, error) {
	return s.Update(auth, jobID, input)
}

func (s *JobAccelerationService) Apply(auth AuthContext, jobID string) (JobAccelerationDetail, error) {
	resolved, err := s.resolveDetailContext(auth, jobID)
	if err != nil {
		return JobAccelerationDetail{}, err
	}
	if resolved.storedConfig == nil {
		return JobAccelerationDetail{}, errors.New("请先保存任务加速配置")
	}

	preview, runtimeJob, target, err := s.buildAccelerationRuntime(auth, resolved)
	if err != nil {
		return JobAccelerationDetail{}, err
	}

	if !resolved.config.Enabled {
		if err := s.deleteAccelerationRuntime(context.Background(), preview, runtimeJob); err != nil {
			return JobAccelerationDetail{}, err
		}
		if err := s.persistAccelerationJobStatus(resolved.job, domain.JobStatusPaused); err != nil {
			return JobAccelerationDetail{}, err
		}
		status := jobAccelerationDefaultStatus(auth, resolved.job, resolved.config)
		if _, err := s.store.UpsertJobAccelerationStatus(status); err != nil {
			return JobAccelerationDetail{}, fmt.Errorf("save disabled job acceleration status: %w", err)
		}
		return s.Get(auth, jobID)
	}

	if target == nil || strings.TrimSpace(target.ID) == "" {
		return JobAccelerationDetail{}, errors.New("请选择可用的 ClickHouse 目标数据源")
	}
	resolved.job, err = s.persistAccelerationRuntimeJob(
		resolved.job,
		runtimeJob,
		target,
		preview.TargetDatabase,
		preview.TargetTable,
		domain.JobStatusPublished,
	)
	if err != nil {
		return JobAccelerationDetail{}, err
	}
	if err := s.applyAccelerationDDL(context.Background(), preview, *target); err != nil {
		releaseID := store.NewID("rel")
		_ = s.recordAccelerationRun(resolved.job, releaseID, domain.JobRunStatusFailed, err.Error())
		return JobAccelerationDetail{}, err
	}
	releaseID := store.NewID("rel")
	if err := s.applyAccelerationRuntime(context.Background(), preview, runtimeJob); err != nil {
		_ = s.recordAccelerationRun(resolved.job, releaseID, domain.JobRunStatusFailed, err.Error())
		return JobAccelerationDetail{}, err
	}
	if err := s.recordAccelerationRun(resolved.job, releaseID, domain.JobRunStatusDeploying, ""); err != nil {
		return JobAccelerationDetail{}, err
	}

	status := jobAccelerationDefaultStatus(auth, resolved.job, resolved.config)
	status.State = domain.JobAccelerationStatePending
	status.StatusMessage = "已提交加速任务发布，等待状态回传"
	status.UpdatedAt = time.Now()
	if _, err := s.store.UpsertJobAccelerationStatus(status); err != nil {
		return JobAccelerationDetail{}, fmt.Errorf("save pending job acceleration status: %w", err)
	}

	if _, err := s.SyncStatus(auth, jobID); err != nil {
		return JobAccelerationDetail{}, err
	}
	return s.Get(auth, jobID)
}

func (s *JobAccelerationService) enqueueAccelerationApply(
	auth AuthContext,
	job domain.SyncJob,
	config JobAccelerationConfig,
) (*domain.JobAccelerationStatus, error) {
	if s == nil || s.store == nil {
		return nil, nil
	}

	status := jobAccelerationDefaultStatus(auth, job, config)
	status.State = domain.JobAccelerationStatePending
	status.StatusMessage = "已提交加速任务发布，后台执行中"
	status.UpdatedAt = time.Now()
	saved, err := s.store.UpsertJobAccelerationStatus(status)
	if err != nil {
		return nil, fmt.Errorf("save pending job acceleration status: %w", err)
	}
	s.applyAccelerationAsync(auth, job.ID)
	return &saved, nil
}

func (s *JobAccelerationService) applyAccelerationAsync(auth AuthContext, jobID string) {
	jobID = strings.TrimSpace(jobID)
	if s == nil || jobID == "" {
		return
	}
	s.startAsync(func() {
		if _, err := s.Apply(auth, jobID); err != nil {
			if markErr := s.markAccelerationApplyFailed(auth, jobID, err); markErr != nil {
				slog.Error("job acceleration async apply failed and status update failed", "job_id", jobID, "error", err, "status_error", markErr)
			}
			slog.Error("job acceleration async apply failed", "job_id", jobID, "error", err)
		}
	})
}

func (s *JobAccelerationService) markAccelerationApplyFailed(auth AuthContext, jobID string, cause error) error {
	if s == nil || s.store == nil || cause == nil {
		return nil
	}
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return nil
	}
	job, err := s.store.GetJob(auth.CurrentTenantID, jobID)
	if err != nil {
		return err
	}
	if !isAccelerationJob(job) {
		return nil
	}

	message := strings.TrimSpace(cause.Error())
	if message == "" {
		message = "加速任务发布失败"
	}
	releaseID := store.NewID("rel")
	runKey := manualRunKey(releaseID)
	if latest := recentMatchingJobAccelerationFailureRun(s.store, job.ID, message); latest != nil {
		runKey = firstNonEmpty(strings.TrimSpace(latest.RunKey), strings.TrimSpace(latest.ID), runKey)
	} else {
		if err := s.recordAccelerationRun(job, releaseID, domain.JobRunStatusFailed, message); err != nil {
			return err
		}
	}

	config := JobAccelerationConfig{Enabled: true}
	if record, err := s.store.GetJobAccelerationConfig(job.TenantID, job.ID); err == nil {
		config.Enabled = record.Enabled
	}
	status := jobAccelerationDefaultStatus(auth, job, config)
	now := time.Now()
	status.Enabled = true
	status.State = domain.JobAccelerationStateFailed
	status.StatusMessage = "加速任务发布失败"
	status.LastError = message
	status.LastRunID = runKey
	status.LastRunStatus = domain.JobRunStatusFailed
	status.RecentRuns = []domain.JobAccelerationRun{
		{
			ID:           runKey,
			State:        domain.JobAccelerationStateFailed,
			FinishedAt:   &now,
			ErrorSummary: message,
		},
	}
	status.UpdatedAt = now
	_, err = s.store.UpsertJobAccelerationStatus(status)
	return err
}

func recentMatchingJobAccelerationFailureRun(repo *store.Repository, jobID string, message string) *domain.JobRun {
	if repo == nil {
		return nil
	}
	latest, err := repo.GetLatestJobRunForJob(jobID)
	if err != nil || latest == nil {
		return nil
	}
	if latest.Status != domain.JobRunStatusFailed {
		return nil
	}
	if strings.TrimSpace(latest.ErrorSummary) != message {
		return nil
	}
	observedAt := latest.UpdatedAt
	if observedAt.IsZero() {
		observedAt = latest.TriggeredAt
	}
	if observedAt.IsZero() || time.Since(observedAt) > 2*time.Minute {
		return nil
	}
	return latest
}

func (s *JobAccelerationService) persistAccelerationJobStatus(job domain.SyncJob, status domain.JobStatus) error {
	if !isAccelerationJob(job) || s == nil || s.store == nil {
		return nil
	}
	if job.Status == status {
		return nil
	}
	job.Status = status
	job.UpdatedAt = time.Now()
	return s.store.UpdateJob(job)
}

func (s *JobAccelerationService) Delete(auth AuthContext, jobID string) (JobAccelerationDetail, error) {
	resolved, err := s.resolveDetailContext(auth, jobID)
	if err != nil {
		return JobAccelerationDetail{}, err
	}

	preview, runtimeJob, _, err := s.buildAccelerationRuntime(auth, resolved)
	if err != nil {
		return JobAccelerationDetail{}, err
	}

	if err := s.deleteAccelerationRuntime(context.Background(), preview, runtimeJob); err != nil {
		return JobAccelerationDetail{}, err
	}
	if err := s.DeleteForJob(context.Background(), resolved.job); err != nil {
		return JobAccelerationDetail{}, err
	}
	return s.Get(auth, jobID)
}

func (s *JobAccelerationService) SyncStatus(auth AuthContext, jobID string) (JobAccelerationStatusView, error) {
	resolved, err := s.resolveDetailContext(auth, jobID)
	if err != nil {
		return JobAccelerationStatusView{}, err
	}

	preview, runtimeJob, _, err := s.buildAccelerationRuntime(auth, resolved)
	if err != nil {
		return JobAccelerationStatusView{}, err
	}

	status := jobAccelerationDefaultStatus(auth, resolved.job, resolved.config)
	if resolved.status != nil {
		status.LastSnapshotID = strings.TrimSpace(resolved.status.LastSnapshotID)
		status.PendingSnapshotID = strings.TrimSpace(resolved.status.PendingSnapshotID)
	}
	if observed, err := s.observeAccelerationRuntime(context.Background(), preview, runtimeJob); err != nil {
		if !resolved.config.Enabled {
			status.State = domain.JobAccelerationStateDisabled
			status.StatusMessage = "未启用"
		} else {
			status.State = domain.JobAccelerationStateUnknown
			status.StatusMessage = "运行时状态暂不可用"
		}
		status.UpdatedAt = time.Now()
	} else {
		status = observed
		status.JobID = resolved.job.ID
		status.TenantID = auth.CurrentTenantID
		status.ResourceScope = tenantScopeForJob(resolved.job)
		status.Catalog = firstNonEmpty(strings.TrimSpace(resolved.job.TargetCatalog), jobAccelerationDefaultCatalog)
		status.DatabaseName = strings.TrimSpace(resolved.job.TargetDatabase)
		status.Table = strings.TrimSpace(resolved.job.TargetTable)
		status.Enabled = resolved.config.Enabled
		status.UpdatedAt = time.Now()
		if resolved.status != nil {
			if strings.TrimSpace(resolved.status.LastSnapshotID) != "" {
				status.LastSnapshotID = strings.TrimSpace(resolved.status.LastSnapshotID)
			}
		}
	}

	if _, err := s.store.UpsertJobAccelerationStatus(status); err != nil {
		return JobAccelerationStatusView{}, fmt.Errorf("save job acceleration runtime status: %w", err)
	}

	detail, err := s.Get(auth, jobID)
	if err != nil {
		return JobAccelerationStatusView{}, err
	}
	return detail.Status, nil
}

func (s *JobAccelerationService) buildAccelerationRuntime(
	auth AuthContext,
	resolved jobAccelerationDetailContext,
) (JobAccelerationPreview, domain.SyncJob, *domain.SourceInstance, error) {
	preview, _, err := s.buildPreview(resolved.asset, resolved.config, resolved.target)
	if err != nil {
		return JobAccelerationPreview{}, domain.SyncJob{}, nil, err
	}
	runtimeJob := s.buildAccelerationRuntimeJob(auth, resolved.job, preview, resolved.target)
	preview.Resources = s.templates.buildJobAccelerationResourceRefsForRuntime(resolved.asset, resolved.config, runtimeJob)
	preview.FlinkDeploymentYAML = s.templates.buildGeneratedAccelerationFlinkDeployment(runtimeJob)
	preview = applyJobAccelerationArtifactOverrides(resolved.job, preview)
	return preview, runtimeJob, resolved.target, nil
}

func (s *JobAccelerationService) buildAccelerationRuntimeJob(
	auth AuthContext,
	job domain.SyncJob,
	preview JobAccelerationPreview,
	target *domain.SourceInstance,
) domain.SyncJob {
	tenantID, scope := auth.TenantScope()
	targetSourceID := ""
	if target != nil {
		targetSourceID = strings.TrimSpace(target.ID)
	}
	runtimeName := newJobRuntimeName(job.ID)

	return domain.SyncJob{
		ID:             jobAccelerationRuntimeJobID(job.ID),
		TenantID:       tenantID,
		ResourceScope:  scope,
		CreatedBy:      strings.TrimSpace(auth.User.ID),
		JobType:        domain.JobTypeAcceleration,
		Name:           jobAccelerationRuntimeJobName(job.Name),
		RuntimeName:    runtimeName,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  firstNonEmpty(strings.TrimSpace(job.TargetCatalog), jobAccelerationDefaultCatalog),
		SourceDatabase: strings.TrimSpace(job.TargetDatabase),
		SourceTable:    strings.TrimSpace(job.TargetTable),
		TargetSourceID: targetSourceID,
		TargetDatabase: preview.TargetDatabase,
		TargetTable:    preview.TargetTable,
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeCustom,
		Status:         domain.JobStatusPublished,
		Schedule: domain.ScheduleSpec{
			Enabled: false,
		},
		Resources: buildAccelerationRuntimeResources(job.Resources),
		CreatedAt: job.CreatedAt,
		UpdatedAt: time.Now(),
	}
}

func buildAccelerationRuntimeResources(base domain.ResourceSpec) domain.ResourceSpec {
	resources := base
	if strings.TrimSpace(resources.JobManagerCPU) == "" {
		resources.JobManagerCPU = "500m"
	}
	if strings.TrimSpace(resources.JobManagerMemory) == "" {
		resources.JobManagerMemory = "1024m"
	}
	if strings.TrimSpace(resources.TaskManagerCPU) == "" {
		resources.TaskManagerCPU = "500m"
	}
	if strings.TrimSpace(resources.TaskManagerMemory) == "" {
		resources.TaskManagerMemory = "1024m"
	}
	if resources.TaskManagerReplicas <= 0 {
		resources.TaskManagerReplicas = 1
	}
	if resources.Parallelism <= 0 {
		resources.Parallelism = 1
	}
	return resources
}

func jobAccelerationRuntimeJobID(jobID string) string {
	cleaned := k8sName(jobID)
	cleaned = strings.TrimPrefix(cleaned, "job-")
	if cleaned == "" || cleaned == "lakehouse-job" {
		cleaned = shortK8sSuffix(jobID)
	}
	return k8sJoinedName("accel", trimK8sToken(cleaned, 46), 52)
}

func jobAccelerationRuntimeName(baseName string, jobID string) string {
	base := trimK8sToken(k8sName(baseName), 27)
	if base == "" || base == "lakehouse-job" {
		base = "lakehouse-accel"
	}
	suffix := jobAccelerationRuntimeJobID(jobID)
	suffix = strings.TrimPrefix(suffix, "accel-")
	return k8sJoinedName(base, trimK8sToken(suffix, 12), 40)
}

func jobAccelerationRuntimeJobName(jobName string) string {
	name := strings.TrimSpace(jobName)
	if name == "" {
		return "lakehouse-acceleration"
	}
	value := name + "-acceleration"
	if len(value) > 120 {
		return value[:120]
	}
	return value
}

package service

import (
	"context"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func (s *JobAccelerationService) deletePrimaryAccelerationMirror(auth AuthContext, job domain.SyncJob) error {
	if !isAccelerationJob(job) || s == nil || s.store == nil {
		return nil
	}

	primaryJob, err := s.store.FindPrimaryJobByLakehouseTarget(
		auth.CurrentTenantID,
		firstNonEmpty(strings.TrimSpace(job.SourceCatalog), jobAccelerationDefaultCatalog),
		strings.TrimSpace(job.SourceDatabase),
		strings.TrimSpace(job.SourceTable),
	)
	if isJobAccelerationJobNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.EqualFold(strings.TrimSpace(primaryJob.ID), strings.TrimSpace(job.ID)) {
		return nil
	}

	if err := s.cleanupAccelerationRuntimeForJob(primaryJob); err != nil {
		return err
	}
	if err := s.store.DeleteJobAccelerationConfig(primaryJob.TenantID, primaryJob.ID); err != nil && !isJobAccelerationNotFound(err) {
		return err
	}
	if err := s.store.DeleteJobAccelerationStatus(primaryJob.TenantID, primaryJob.ID); err != nil && !isJobAccelerationNotFound(err) {
		return err
	}
	return nil
}

func (s *JobAccelerationService) persistAccelerationRuntimeJob(
	job domain.SyncJob,
	runtimeJob domain.SyncJob,
	target *domain.SourceInstance,
	targetDatabase string,
	targetTable string,
	status domain.JobStatus,
) (domain.SyncJob, error) {
	if s == nil || s.store == nil || !isAccelerationJob(job) {
		return job, nil
	}

	updated := job
	changed := false

	if strings.TrimSpace(updated.RuntimeName) != strings.TrimSpace(runtimeJob.RuntimeName) {
		updated.RuntimeName = strings.TrimSpace(runtimeJob.RuntimeName)
		changed = true
	}
	if strings.TrimSpace(updated.TargetDatabase) != strings.TrimSpace(targetDatabase) {
		updated.TargetDatabase = strings.TrimSpace(targetDatabase)
		changed = true
	}
	if strings.TrimSpace(updated.TargetTable) != strings.TrimSpace(targetTable) {
		updated.TargetTable = strings.TrimSpace(targetTable)
		changed = true
	}
	targetSourceID := ""
	if target != nil {
		targetSourceID = strings.TrimSpace(target.ID)
	}
	if strings.TrimSpace(updated.TargetSourceID) != targetSourceID {
		updated.TargetSourceID = targetSourceID
		changed = true
	}
	if updated.Status != status {
		updated.Status = status
		changed = true
	}

	if !changed {
		return updated, nil
	}

	updated.UpdatedAt = time.Now()
	if err := s.store.UpdateJob(updated); err != nil {
		return job, err
	}
	return updated, nil
}

func (s *JobAccelerationService) recordAccelerationRun(
	job domain.SyncJob,
	releaseID string,
	status domain.JobRunStatus,
	reason string,
) error {
	if s == nil || s.store == nil || !isAccelerationJob(job) || strings.TrimSpace(job.ID) == "" || strings.TrimSpace(releaseID) == "" {
		return nil
	}

	now := time.Now()
	run := domain.JobRun{
		ID:            store.NewID("run"),
		JobID:         job.ID,
		TenantID:      job.TenantID,
		ResourceScope: tenantScopeForJob(job),
		RunKey:        manualRunKey(releaseID),
		Status:        status,
		TriggeredAt:   now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if status == domain.JobRunStatusRunning {
		run.StartedAt = &now
	}
	if status == domain.JobRunStatusFailed {
		run.FinishedAt = &now
		run.ErrorSummary = strings.TrimSpace(reason)
	}

	_, err := s.store.SaveJobRun(run)
	if err != nil {
		return err
	}
	if s.runs != nil && status == domain.JobRunStatusRunning {
		s.runs.SyncJobBestEffort(context.Background(), job)
	}
	return nil
}

func (s *JobAccelerationService) buildDetachedAssetAccelerationDetail(
	auth AuthContext,
	job domain.SyncJob,
	asset LakehouseAssetDetail,
	config JobAccelerationConfig,
	target *domain.SourceInstance,
) JobAccelerationDetail {
	recommended := buildDefaultJobAccelerationConfig(asset)
	preview, previewWarnings, err := s.buildPreview(asset, config, target)
	if err != nil {
		preview = JobAccelerationPreview{}
		previewWarnings = nil
	}

	status := jobAccelerationDefaultStatus(auth, job, config)
	resolved := jobAccelerationDetailContext{
		job:         job,
		asset:       asset,
		recommended: recommended,
		config:      config,
		status:      &status,
		target:      target,
	}
	return s.buildDetail(resolved, redactJobAccelerationPreview(preview), previewWarnings)
}

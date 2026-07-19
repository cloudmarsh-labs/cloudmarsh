package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

const manualBackfillCloneKind = "manual_backfill"

type ManualBackfillJobRuntime struct {
	Run        domain.JobRun
	CloneJobID string
}

func (s *JobService) StartManualBackfillJobExecution(
	auth AuthContext,
	jobID string,
	executionKey string,
	variables map[string]string,
) (ManualBackfillJobRuntime, error) {
	if s == nil || s.store == nil {
		return ManualBackfillJobRuntime{}, errors.New("任务运行服务未初始化")
	}
	variables = normalizeRuntimeVariables(variables)
	if len(variables) == 0 {
		return ManualBackfillJobRuntime{}, errors.New("补数运行变量不能为空")
	}
	sourceJob, err := s.store.GetJob(auth.CurrentTenantID, strings.TrimSpace(jobID))
	if err != nil {
		return ManualBackfillJobRuntime{}, err
	}
	if err := validateManualBackfillJob(sourceJob); err != nil {
		return ManualBackfillJobRuntime{}, err
	}
	executionKey = strings.TrimSpace(executionKey)
	if executionKey == "" {
		return ManualBackfillJobRuntime{}, errors.New("补数执行标识不能为空")
	}

	cloneName := manualBackfillCloneName(sourceJob.Name, executionKey)
	existing, err := s.store.FindJobClone(auth.CurrentTenantID, sourceJob.ID, manualBackfillCloneKind, cloneName)
	if err != nil {
		return ManualBackfillJobRuntime{}, err
	}
	var clone domain.SyncJob
	if existing != nil {
		clone = *existing
	} else {
		clone, err = s.createManualBackfillClone(auth, sourceJob, executionKey)
		if err != nil {
			return ManualBackfillJobRuntime{}, err
		}
	}
	runtime := ManualBackfillJobRuntime{CloneJobID: clone.ID}
	if latest, lookupErr := s.store.GetLatestJobRunForJob(clone.ID); lookupErr != nil {
		return runtime, lookupErr
	} else if latest != nil {
		runtime.Run = *latest
		if isTerminalJobRunStatus(latest.Status) {
			return runtime, nil
		}
		checkCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		exists, existsErr := s.runtimeResourceExists(checkCtx, clone)
		cancel()
		if existsErr != nil {
			return runtime, existsErr
		}
		if exists {
			return runtime, nil
		}
	}
	release, err := s.ReleaseSyncWithVariables(auth, clone.ID, variables)
	if err != nil {
		if latest, lookupErr := s.store.GetLatestJobRunForJob(clone.ID); lookupErr == nil && latest != nil {
			runtime.Run = *latest
		}
		return runtime, err
	}
	run, err := s.store.GetJobRunByKey(auth.CurrentTenantID, clone.ID, manualRunKey(release.ID))
	if err != nil {
		return runtime, err
	}
	if run == nil {
		return runtime, errors.New("补数同步任务已发布，但运行记录未生成")
	}
	runtime.Run = *run
	return runtime, nil
}

func (s *JobService) createManualBackfillClone(
	auth AuthContext,
	sourceJob domain.SyncJob,
	executionKey string,
) (domain.SyncJob, error) {
	clone, err := s.Clone(auth, sourceJob.ID, CloneJobInput{
		Name:                        manualBackfillCloneName(sourceJob.Name, executionKey),
		CopySQLOverride:             true,
		CopyFlinkDeploymentOverride: true,
		CopyCronJobOverride:         true,
	})
	if err != nil {
		return domain.SyncJob{}, err
	}
	clone.CloneSourceJobID = sourceJob.ID
	clone.CloneKind = manualBackfillCloneKind
	clone.Schedule = domain.ScheduleSpec{Enabled: false}
	clone.Status = domain.JobStatusPublished
	clone.UpdatedAt = time.Now()
	if err := s.store.UpdateJob(clone); err != nil {
		_ = s.store.DeleteJob(clone.ID)
		return domain.SyncJob{}, err
	}
	return clone, nil
}

func (s *JobService) SyncManualBackfillJobRun(
	ctx context.Context,
	tenantID string,
	cloneJobID string,
	jobRunID string,
) (*domain.JobRun, error) {
	boundRun, err := s.store.GetJobRunByID(tenantID, strings.TrimSpace(jobRunID))
	if err != nil || boundRun == nil || isTerminalJobRunStatus(boundRun.Status) {
		return boundRun, err
	}
	if s.runs != nil {
		clone, cloneErr := s.store.GetJob(tenantID, strings.TrimSpace(cloneJobID))
		if cloneErr != nil {
			return boundRun, cloneErr
		}
		if err := s.runs.SyncJob(ctx, clone); err != nil {
			return boundRun, err
		}
	}

	boundRun, err = s.store.GetJobRunByID(tenantID, boundRun.ID)
	if err != nil || boundRun == nil || isTerminalJobRunStatus(boundRun.Status) {
		return boundRun, err
	}
	runs, err := s.store.ListJobRuns(tenantID, strings.TrimSpace(cloneJobID), 20)
	if err != nil {
		return boundRun, err
	}
	if replacement := replacementManualBackfillJobRun(*boundRun, runs); replacement != nil {
		return replacement, nil
	}
	return boundRun, nil
}

func replacementManualBackfillJobRun(boundRun domain.JobRun, runs []domain.JobRun) *domain.JobRun {
	for index := range runs {
		candidate := runs[index]
		if strings.TrimSpace(candidate.ID) == strings.TrimSpace(boundRun.ID) {
			if isTerminalJobRunStatus(candidate.Status) {
				return &candidate
			}
			continue
		}
		if !isTerminalJobRunStatus(candidate.Status) || !shouldReplaceBoundManualJobRun(boundRun, candidate) {
			continue
		}
		return &candidate
	}
	return nil
}

func (s *JobService) CleanupManualBackfillJobExecution(
	auth AuthContext,
	cloneJobID string,
) error {
	cloneJobID = strings.TrimSpace(cloneJobID)
	if cloneJobID == "" {
		return nil
	}
	err := s.Delete(auth, cloneJobID)
	if isManualBackfillCleanupNotFound(err) {
		return nil
	}
	return err
}

func isManualBackfillCleanupNotFound(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(strings.TrimSpace(err.Error()))
	return strings.Contains(message, "not found") || strings.Contains(message, "不存在")
}

func manualBackfillCloneName(sourceName string, executionKey string) string {
	sourceName = strings.TrimSpace(sourceName)
	if sourceName == "" {
		sourceName = "sync_job"
	}
	digest := sha256.Sum256([]byte(executionKey))
	suffix := "_补数_" + hex.EncodeToString(digest[:4])
	return truncateRunes(sourceName, maxClonedJobNameLength-len([]rune(suffix))) + suffix
}

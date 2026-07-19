package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

const (
	manualBackfillPollInterval  = 5 * time.Second
	manualBackfillRetryInterval = 10 * time.Second
	manualBackfillDispatchLease = 15 * time.Minute
	manualBackfillClaimLease    = 60 * time.Second
	manualBackfillMaxRuntime    = 7 * 24 * time.Hour
)

func (s *ManualBackfillService) dispatchManualBackfillInstance(
	ctx context.Context,
	instance domain.ManualBackfillInstance,
	claimToken string,
) error {
	batch, err := s.store.GetManualBackfillBatch(instance.TenantID, instance.BatchID)
	if err != nil {
		_, finishErr := s.finishManualBackfillInstance(instance.ID, claimToken, domain.ManualBackfillInstanceFailed, err.Error())
		return firstManualBackfillError(err, finishErr)
	}
	if batch.Status == domain.ManualBackfillBatchCanceled {
		return store.ErrManualBackfillClaimLost
	}
	auth := systemManualBackfillAuth(batch)
	switch batch.TargetType {
	case domain.ManualBackfillTargetJob:
		runtime, runErr := s.jobs.StartManualBackfillJobExecution(
			auth,
			batch.TargetID,
			instance.ExecutionKey,
			instance.RuntimeVariables,
		)
		if runErr != nil {
			if runtime.Run.ID != "" {
				return s.bindManualBackfillJobRuntime(
					auth,
					instance.ID,
					claimToken,
					runtime,
				)
			}
			_, finishErr := s.finishManualBackfillInstance(instance.ID, claimToken, domain.ManualBackfillInstanceFailed, runErr.Error())
			if errors.Is(finishErr, store.ErrManualBackfillClaimLost) {
				cleanupErr := s.jobs.CleanupManualBackfillJobExecution(auth, runtime.CloneJobID)
				if cleanupErr != nil {
					return errors.Join(finishErr, cleanupErr)
				}
			}
			return firstManualBackfillError(runErr, finishErr)
		}
		return s.bindManualBackfillJobRuntime(
			auth,
			instance.ID,
			claimToken,
			runtime,
		)
	case domain.ManualBackfillTargetDAG:
		runtime, runErr := s.dags.StartManualBackfillRun(
			auth,
			batch.TargetID,
			instance.ExecutionKey,
			instance.RuntimeVariables,
			batch.TargetSnapshot,
		)
		if runErr != nil {
			if runtime.Run.ID != "" {
				return s.bindManualBackfillDAGRuntime(
					auth,
					instance.ID,
					claimToken,
					runtime,
				)
			}
			_, finishErr := s.finishManualBackfillInstance(instance.ID, claimToken, domain.ManualBackfillInstanceFailed, runErr.Error())
			if errors.Is(finishErr, store.ErrManualBackfillClaimLost) {
				cleanupErr := s.dags.cleanupManualBackfillDAGRuntime(auth, runtime)
				if cleanupErr != nil {
					return errors.Join(finishErr, cleanupErr)
				}
			}
			return firstManualBackfillError(runErr, finishErr)
		}
		return s.bindManualBackfillDAGRuntime(
			auth,
			instance.ID,
			claimToken,
			runtime,
		)
	default:
		reason := fmt.Sprintf("不支持的补数执行对象类型 %q", batch.TargetType)
		_, finishErr := s.finishManualBackfillInstance(instance.ID, claimToken, domain.ManualBackfillInstanceFailed, reason)
		return finishErr
	}
}

func (s *ManualBackfillService) bindManualBackfillJobRuntime(
	auth AuthContext,
	instanceID string,
	claimToken string,
	runtime ManualBackfillJobRuntime,
) error {
	err := s.store.BindManualBackfillInstanceRun(
		instanceID,
		claimToken,
		runtime.CloneJobID,
		"",
		runtime.Run.ID,
		"",
		manualBackfillPollInterval,
	)
	if err == nil {
		s.enqueueManualBackfillInstance(instanceID)
		return nil
	}
	if cleanupErr := s.jobs.CleanupManualBackfillJobExecution(auth, runtime.CloneJobID); cleanupErr != nil {
		return errors.Join(err, cleanupErr)
	}
	return err
}

func (s *ManualBackfillService) bindManualBackfillDAGRuntime(
	auth AuthContext,
	instanceID string,
	claimToken string,
	runtime ManualBackfillDAGRuntime,
) error {
	err := s.store.BindManualBackfillInstanceRun(
		instanceID,
		claimToken,
		"",
		runtime.CloneDAGID,
		"",
		runtime.Run.ID,
		manualBackfillPollInterval,
	)
	if err == nil {
		s.enqueueManualBackfillInstance(instanceID)
		return nil
	}
	if cleanupErr := s.dags.cleanupManualBackfillDAGRuntime(auth, runtime); cleanupErr != nil {
		return errors.Join(err, cleanupErr)
	}
	return err
}

func (s *ManualBackfillService) reconcileManualBackfillInstance(
	ctx context.Context,
	instance domain.ManualBackfillInstance,
	claimToken string,
) error {
	batch, err := s.store.GetManualBackfillBatch(instance.TenantID, instance.BatchID)
	if err != nil {
		_, finishErr := s.finishManualBackfillInstance(instance.ID, claimToken, domain.ManualBackfillInstanceFailed, err.Error())
		return firstManualBackfillError(err, finishErr)
	}
	auth := systemManualBackfillAuth(batch)
	if instance.StartedAt != nil && time.Since(*instance.StartedAt) > manualBackfillMaxRuntime {
		_, err := s.finishManualBackfillInstance(
			instance.ID,
			claimToken,
			domain.ManualBackfillInstanceFailed,
			"补数实例超过最大运行时长，已停止等待",
		)
		return err
	}
	switch batch.TargetType {
	case domain.ManualBackfillTargetJob:
		if strings.TrimSpace(instance.CloneJobID) == "" || strings.TrimSpace(instance.JobRunID) == "" {
			return s.resetManualBackfillInstanceForRetry(instance.ID, claimToken, "补数实例运行绑定缺失，已重新排队")
		}
		clone, cloneErr := s.store.GetJob(instance.TenantID, instance.CloneJobID)
		if cloneErr != nil {
			if isManualBackfillCleanupNotFound(cloneErr) {
				return s.resetManualBackfillInstanceForRetry(instance.ID, claimToken, "补数克隆任务已不存在，已重新排队")
			}
			releaseErr := s.store.DeferManualBackfillInstancePoll(instance.ID, claimToken, manualBackfillRetryInterval)
			return errors.Join(cloneErr, releaseErr)
		}
		boundRun, loadErr := s.store.GetJobRunByID(instance.TenantID, instance.JobRunID)
		if loadErr != nil {
			releaseErr := s.store.DeferManualBackfillInstancePoll(instance.ID, claimToken, manualBackfillRetryInterval)
			return errors.Join(loadErr, releaseErr)
		}
		if boundRun == nil {
			return s.resetManualBackfillInstanceForRetry(instance.ID, claimToken, "补数任务运行记录已不存在，已重新排队")
		}
		if !isTerminalJobRunStatus(boundRun.Status) {
			exists, existsErr := s.jobs.runtimeResourceExists(ctx, clone)
			if existsErr != nil {
				releaseErr := s.store.DeferManualBackfillInstancePoll(instance.ID, claimToken, manualBackfillRetryInterval)
				return errors.Join(existsErr, releaseErr)
			}
			if !exists {
				return s.resetManualBackfillInstanceForRetry(instance.ID, claimToken, "Kubernetes 运行资源已不存在，已重新排队")
			}
		}
		run, syncErr := s.jobs.SyncManualBackfillJobRun(
			ctx,
			instance.TenantID,
			instance.CloneJobID,
			instance.JobRunID,
		)
		if syncErr != nil {
			releaseErr := s.store.DeferManualBackfillInstancePoll(instance.ID, claimToken, manualBackfillRetryInterval)
			return errors.Join(syncErr, releaseErr)
		}
		if run == nil {
			return s.resetManualBackfillInstanceForRetry(instance.ID, claimToken, "补数任务运行记录已不存在，已重新排队")
		}
		if !isTerminalJobRunStatus(run.Status) {
			return s.store.DeferManualBackfillInstancePoll(instance.ID, claimToken, manualBackfillRemainingRuntime(instance))
		}
		status := domain.ManualBackfillInstanceSuccess
		reason := ""
		if run.Status != domain.JobRunStatusSuccess {
			status = domain.ManualBackfillInstanceFailed
			reason = valueOrDefault(strings.TrimSpace(run.ErrorSummary), "Flink 补数任务执行失败")
		}
		_, finishErr := s.finishManualBackfillInstance(instance.ID, claimToken, status, reason)
		return finishErr
	case domain.ManualBackfillTargetDAG:
		if strings.TrimSpace(instance.CloneDAGID) == "" || strings.TrimSpace(instance.DAGRunID) == "" {
			return s.resetManualBackfillInstanceForRetry(instance.ID, claimToken, "补数 DAG 运行绑定缺失，已重新排队")
		}
		run, syncErr := s.dags.SyncManualBackfillRun(ctx, auth, instance.DAGRunID)
		if syncErr != nil {
			releaseErr := s.store.DeferManualBackfillInstancePoll(instance.ID, claimToken, manualBackfillRetryInterval)
			return errors.Join(syncErr, releaseErr)
		}
		if run == nil {
			return s.resetManualBackfillInstanceForRetry(instance.ID, claimToken, "补数 DAG 运行记录已不存在，已重新排队")
		}
		if run.Status == domain.DAGRunStatusRunning || run.Status == domain.DAGRunStatusPending {
			return s.store.DeferManualBackfillInstancePoll(instance.ID, claimToken, manualBackfillRemainingRuntime(instance))
		}
		status := domain.ManualBackfillInstanceSuccess
		reason := ""
		if run.Status != domain.DAGRunStatusSuccess {
			status = domain.ManualBackfillInstanceFailed
			reason = valueOrDefault(strings.TrimSpace(run.ErrorSummary), "补数 DAG 执行失败")
		}
		_, err = s.finishManualBackfillInstance(instance.ID, claimToken, status, reason)
		return err
	default:
		_, err := s.finishManualBackfillInstance(instance.ID, claimToken, domain.ManualBackfillInstanceFailed, "补数执行对象类型不合法")
		return err
	}
}

func (s *ManualBackfillService) cleanupManualBackfillInstance(
	auth AuthContext,
	batch domain.ManualBackfillBatch,
	instance domain.ManualBackfillInstance,
) error {
	switch batch.TargetType {
	case domain.ManualBackfillTargetJob:
		return s.jobs.CleanupManualBackfillJobExecution(auth, instance.CloneJobID)
	case domain.ManualBackfillTargetDAG:
		return s.dags.CleanupManualBackfillDAGExecution(auth, instance.CloneDAGID)
	default:
		return nil
	}
}

func systemManualBackfillAuth(batch domain.ManualBackfillBatch) AuthContext {
	return AuthContext{
		User: AuthUser{
			ID:          valueOrDefault(strings.TrimSpace(batch.CreatedBy), "system:manual-backfill"),
			Username:    "manual-backfill",
			DisplayName: "Manual Backfill",
		},
		GlobalRole:        domain.GlobalRoleSuperAdmin,
		CurrentTenantID:   valueOrDefault(strings.TrimSpace(batch.TenantID), domain.PlatformTenantID),
		CurrentTenantRole: domain.TenantRoleAdmin,
	}
}

func firstManualBackfillError(primary, secondary error) error {
	if secondary != nil {
		return secondary
	}
	return primary
}

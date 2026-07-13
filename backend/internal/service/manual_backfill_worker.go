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
	manualBackfillWorkerInterval = 3 * time.Second
	manualBackfillPollInterval   = 5 * time.Second
	manualBackfillRetryInterval  = 10 * time.Second
	manualBackfillDispatchLease  = 15 * time.Minute
	manualBackfillClaimLease     = 60 * time.Second
	manualBackfillMaxRuntime     = 7 * 24 * time.Hour
	manualBackfillWorkerBatch    = 100
)

func (s *ManualBackfillService) StartBackgroundWorker(ctx context.Context) {
	if s == nil || s.store == nil || s.jobs == nil || s.dags == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(manualBackfillWorkerInterval)
		defer ticker.Stop()
		_ = s.ProcessOnce(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = s.ProcessOnce(ctx)
			case <-s.wake:
				_ = s.ProcessOnce(ctx)
			}
		}
	}()
}

func (s *ManualBackfillService) ProcessOnce(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.reconcileManualBackfillInstances(ctx); err != nil {
		return err
	}
	batchIDs, err := s.store.ListActiveManualBackfillBatchIDs(50)
	if err != nil {
		return err
	}
	for _, batchID := range batchIDs {
		if err := ctx.Err(); err != nil {
			return err
		}
		claimToken := store.NewID("mbfclaim")
		instances, err := s.store.ClaimManualBackfillDispatches(
			batchID,
			claimToken,
			int(manualBackfillDispatchLease/time.Second),
		)
		if err != nil {
			return err
		}
		for _, instance := range instances {
			if err := s.dispatchManualBackfillInstance(ctx, instance, claimToken); err != nil && !errors.Is(err, store.ErrManualBackfillClaimLost) {
				continue
			}
		}
		if len(instances) > 0 {
			_, _ = s.store.RefreshManualBackfillBatch(batchID)
		}
	}
	return nil
}

func (s *ManualBackfillService) dispatchManualBackfillInstance(
	ctx context.Context,
	instance domain.ManualBackfillInstance,
	claimToken string,
) error {
	batch, err := s.store.GetManualBackfillBatch(instance.TenantID, instance.BatchID)
	if err != nil {
		_, finishErr := s.store.FailClaimedManualBackfillDispatch(instance.ID, claimToken, err.Error())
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
			_, finishErr := s.store.FailClaimedManualBackfillDispatch(instance.ID, claimToken, runErr.Error())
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
			_, finishErr := s.store.FailClaimedManualBackfillDispatch(instance.ID, claimToken, runErr.Error())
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
		_, finishErr := s.store.FailClaimedManualBackfillDispatch(instance.ID, claimToken, reason)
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
		return nil
	}
	if cleanupErr := s.dags.cleanupManualBackfillDAGRuntime(auth, runtime); cleanupErr != nil {
		return errors.Join(err, cleanupErr)
	}
	return err
}

func (s *ManualBackfillService) reconcileManualBackfillInstances(ctx context.Context) error {
	claimToken := store.NewID("mbfpoll")
	instances, err := s.store.ClaimManualBackfillRunning(
		claimToken,
		manualBackfillWorkerBatch,
		int(manualBackfillClaimLease/time.Second),
	)
	if err != nil {
		return err
	}
	for _, instance := range instances {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.reconcileManualBackfillInstance(ctx, instance, claimToken); err != nil && !errors.Is(err, store.ErrManualBackfillClaimLost) {
			continue
		}
	}
	return nil
}

func (s *ManualBackfillService) reconcileManualBackfillInstance(
	ctx context.Context,
	instance domain.ManualBackfillInstance,
	claimToken string,
) error {
	batch, err := s.store.GetManualBackfillBatch(instance.TenantID, instance.BatchID)
	if err != nil {
		_, finishErr := s.store.FinishManualBackfillInstance(instance.ID, claimToken, domain.ManualBackfillInstanceFailed, err.Error())
		return firstManualBackfillError(err, finishErr)
	}
	auth := systemManualBackfillAuth(batch)
	if instance.StartedAt != nil && time.Since(*instance.StartedAt) > manualBackfillMaxRuntime {
		_, err := s.store.FinishManualBackfillInstance(
			instance.ID,
			claimToken,
			domain.ManualBackfillInstanceFailed,
			"补数实例超过最大运行时长，已停止等待",
		)
		return err
	}
	switch batch.TargetType {
	case domain.ManualBackfillTargetJob:
		if strings.TrimSpace(instance.JobRunID) == "" {
			_, err := s.store.FinishManualBackfillInstance(instance.ID, claimToken, domain.ManualBackfillInstanceFailed, "补数实例缺少 JobRun 绑定")
			return err
		}
		run, syncErr := s.jobs.SyncManualBackfillJobRun(
			ctx,
			instance.TenantID,
			instance.CloneJobID,
			instance.JobRunID,
		)
		if syncErr != nil {
			return s.store.DeferManualBackfillInstancePoll(instance.ID, claimToken, manualBackfillRetryInterval)
		}
		if run == nil {
			_, err := s.store.FinishManualBackfillInstance(instance.ID, claimToken, domain.ManualBackfillInstanceFailed, "补数任务运行记录已不存在")
			return err
		}
		if !isTerminalJobRunStatus(run.Status) {
			return s.store.DeferManualBackfillInstancePoll(instance.ID, claimToken, manualBackfillPollInterval)
		}
		status := domain.ManualBackfillInstanceSuccess
		reason := ""
		if run.Status != domain.JobRunStatusSuccess {
			status = domain.ManualBackfillInstanceFailed
			reason = valueOrDefault(strings.TrimSpace(run.ErrorSummary), "Flink 补数任务执行失败")
		}
		_, finishErr := s.store.FinishManualBackfillInstance(instance.ID, claimToken, status, reason)
		if shouldCleanupManualBackfillRuntime(status) {
			_ = s.cleanupManualBackfillInstance(auth, batch, instance)
		}
		return finishErr
	case domain.ManualBackfillTargetDAG:
		if strings.TrimSpace(instance.DAGRunID) == "" {
			_, err := s.store.FinishManualBackfillInstance(instance.ID, claimToken, domain.ManualBackfillInstanceFailed, "补数实例缺少 DAGRun 绑定")
			return err
		}
		run, syncErr := s.dags.SyncManualBackfillRun(ctx, auth, instance.DAGRunID)
		if syncErr != nil {
			return s.store.DeferManualBackfillInstancePoll(instance.ID, claimToken, manualBackfillRetryInterval)
		}
		if run == nil {
			_, err := s.store.FinishManualBackfillInstance(instance.ID, claimToken, domain.ManualBackfillInstanceFailed, "补数 DAG 运行记录已不存在")
			return err
		}
		if run.Status == domain.DAGRunStatusRunning || run.Status == domain.DAGRunStatusPending {
			return s.store.DeferManualBackfillInstancePoll(instance.ID, claimToken, manualBackfillPollInterval)
		}
		status := domain.ManualBackfillInstanceSuccess
		reason := ""
		if run.Status != domain.DAGRunStatusSuccess {
			status = domain.ManualBackfillInstanceFailed
			reason = valueOrDefault(strings.TrimSpace(run.ErrorSummary), "补数 DAG 执行失败")
		}
		_, err = s.store.FinishManualBackfillInstance(instance.ID, claimToken, status, reason)
		if shouldCleanupManualBackfillRuntime(status) {
			_ = s.cleanupManualBackfillInstance(auth, batch, instance)
		}
		return err
	default:
		_, err := s.store.FinishManualBackfillInstance(instance.ID, claimToken, domain.ManualBackfillInstanceFailed, "补数执行对象类型不合法")
		return err
	}
}

func shouldCleanupManualBackfillRuntime(status domain.ManualBackfillInstanceStatus) bool {
	return status == domain.ManualBackfillInstanceSuccess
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

package service

import (
	"errors"
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func (s *ManualBackfillService) Delete(auth AuthContext, id string) error {
	if s == nil || s.store == nil || s.jobs == nil || s.dags == nil {
		return errors.New("手动补数服务未初始化")
	}

	batchID := strings.TrimSpace(id)
	batch, err := s.store.GetManualBackfillBatch(auth.CurrentTenantID, batchID)
	if err != nil {
		return err
	}
	instances, err := s.instancesForManualBackfillDelete(auth.CurrentTenantID, batch)
	if err != nil {
		return err
	}

	runtimeAuth := systemManualBackfillAuth(batch)
	if err := s.cleanupManualBackfillBatchResources(runtimeAuth, instances); err != nil {
		return fmt.Errorf("补数任务资源清理失败，补数记录已保留: %w", err)
	}
	return s.store.DeleteManualBackfillBatchRecords(auth.CurrentTenantID, batch.ID)
}

func (s *ManualBackfillService) instancesForManualBackfillDelete(
	tenantID string,
	batch domain.ManualBackfillBatch,
) ([]domain.ManualBackfillInstance, error) {
	if batch.Status != domain.ManualBackfillBatchQueued && batch.Status != domain.ManualBackfillBatchRunning {
		return s.store.ListManualBackfillInstances(tenantID, batch.ID)
	}

	_, instances, err := s.store.CancelManualBackfillBatch(tenantID, batch.ID)
	if !errors.Is(err, store.ErrManualBackfillBatchNotCancelable) {
		return instances, err
	}
	return s.store.ListManualBackfillInstances(tenantID, batch.ID)
}

func (s *ManualBackfillService) cleanupManualBackfillBatchResources(
	auth AuthContext,
	instances []domain.ManualBackfillInstance,
) error {
	dagIDs := make(map[string]struct{})
	jobIDs := make(map[string]struct{})
	for _, instance := range instances {
		if id := strings.TrimSpace(instance.CloneDAGID); id != "" {
			dagIDs[id] = struct{}{}
		}
		if id := strings.TrimSpace(instance.CloneJobID); id != "" {
			jobIDs[id] = struct{}{}
		}
	}

	var cleanupErr error
	for dagID := range dagIDs {
		cleanupErr = errors.Join(cleanupErr, s.dags.CleanupManualBackfillDAGExecution(auth, dagID))
	}
	for jobID := range jobIDs {
		cleanupErr = errors.Join(cleanupErr, s.jobs.CleanupManualBackfillJobExecution(auth, jobID))
	}
	return cleanupErr
}

package service

import (
	"context"

	"lakehouse-platform/backend/internal/domain"
)

func (s *DAGService) SetRunEventHandler(handler func(context.Context, domain.DAGRun) error) {
	if s == nil {
		return
	}
	s.eventMu.Lock()
	s.onRunChanged = handler
	s.eventMu.Unlock()
}

func (s *DAGService) notifyDAGRunChanged(ctx context.Context, run domain.DAGRun) error {
	if s == nil {
		return nil
	}
	s.eventMu.RLock()
	handler := s.onRunChanged
	s.eventMu.RUnlock()
	if handler == nil {
		return nil
	}
	return handler(ctx, run)
}

func (s *DAGService) ReconcileRunningDAGRunsForJob(
	ctx context.Context,
	job domain.SyncJob,
) error {
	if s == nil || s.store == nil {
		return nil
	}
	runs, err := s.store.ListRunningDAGRunsByJobID(job.TenantID, job.ID)
	if err != nil {
		return err
	}
	for _, run := range runs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.reconcileDAGRun(ctx, run); err != nil {
			return err
		}
		s.scheduleDAGRecoveryIfNeeded(run)
	}
	return nil
}

package service

import (
	"context"

	"lakehouse-platform/backend/internal/domain"
)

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
	}
	return nil
}

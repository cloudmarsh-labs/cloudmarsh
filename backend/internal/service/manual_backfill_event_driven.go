package service

import (
	"context"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ManualBackfillService) ReconcileRuntimeChanged(ctx context.Context, jobID string) error {
	if s == nil || s.store == nil {
		return nil
	}
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return nil
	}
	instanceIDs, err := s.store.ListRunningManualBackfillInstanceIDsForJob(jobID)
	if err != nil {
		return err
	}
	for _, instanceID := range instanceIDs {
		if err := ctx.Err(); err != nil {
			return err
		}
		s.enqueueManualBackfillInstance(instanceID)
	}
	return nil
}

func (s *ManualBackfillService) ReconcileDAGRuntimeChanged(ctx context.Context, run domain.DAGRun) error {
	if s == nil || s.store == nil {
		return nil
	}
	instanceIDs, err := s.store.ListRunningManualBackfillInstanceIDsForDAGRun(run.ID)
	if err != nil {
		return err
	}
	for _, instanceID := range instanceIDs {
		if err := ctx.Err(); err != nil {
			return err
		}
		s.enqueueManualBackfillInstance(instanceID)
	}
	return nil
}

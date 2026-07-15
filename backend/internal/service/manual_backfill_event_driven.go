package service

import (
	"context"
	"errors"
	"strings"

	"lakehouse-platform/backend/internal/store"
)

func (s *ManualBackfillService) ReconcileRuntimeChanged(ctx context.Context, jobID string) error {
	if s == nil || s.store == nil {
		return nil
	}
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return nil
	}
	claimToken := store.NewID("mbfevent")
	instances, err := s.store.ClaimManualBackfillRunningForJob(
		jobID,
		claimToken,
		manualBackfillWorkerBatch,
		int(manualBackfillClaimLease.Seconds()),
	)
	if err != nil {
		return err
	}
	for _, instance := range instances {
		if err := s.reconcileManualBackfillInstance(ctx, instance, claimToken); err != nil &&
			!errors.Is(err, store.ErrManualBackfillClaimLost) {
			return err
		}
	}
	return nil
}

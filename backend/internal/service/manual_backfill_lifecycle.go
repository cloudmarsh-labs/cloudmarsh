package service

import (
	"context"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ManualBackfillService) finishManualBackfillInstance(
	instanceID string,
	claimToken string,
	status domain.ManualBackfillInstanceStatus,
	errorSummary string,
) (domain.ManualBackfillBatch, error) {
	batch, err := s.store.FinishManualBackfillInstance(instanceID, claimToken, status, errorSummary)
	if err == nil {
		s.enqueueManualBackfillBatch(batch.ID)
	}
	return batch, err
}

func (s *ManualBackfillService) resetManualBackfillInstanceForRetry(
	instanceID string,
	claimToken string,
	reason string,
) error {
	batch, changed, err := s.store.ResetClaimedManualBackfillInstanceForRetry(instanceID, claimToken, reason)
	if err == nil && changed {
		s.enqueueManualBackfillBatch(batch.ID)
	}
	return err
}

func manualBackfillRemainingRuntime(instance domain.ManualBackfillInstance) time.Duration {
	if instance.StartedAt == nil {
		return manualBackfillMaxRuntime
	}
	remaining := manualBackfillMaxRuntime - time.Since(*instance.StartedAt)
	if remaining < time.Second {
		return time.Second
	}
	return remaining
}

func (s *ManualBackfillService) WaitForBackground(ctx context.Context) error {
	if s == nil {
		return nil
	}
	return waitGroupWithContext(ctx, &s.workers)
}

func (s *ManualBackfillService) releaseManualBackfillDispatchClaims(
	instances []domain.ManualBackfillInstance,
	claimToken string,
) {
	for _, instance := range instances {
		_ = s.store.DeferManualBackfillDispatch(instance.ID, claimToken, time.Second)
	}
}

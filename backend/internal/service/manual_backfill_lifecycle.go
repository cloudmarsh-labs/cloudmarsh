package service

import (
	"context"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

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

func (s *ManualBackfillService) releaseManualBackfillPollClaims(
	instances []domain.ManualBackfillInstance,
	claimToken string,
) {
	for _, instance := range instances {
		_ = s.store.DeferManualBackfillInstancePoll(instance.ID, claimToken, time.Second)
	}
}

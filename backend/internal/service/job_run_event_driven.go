package service

import (
	"context"

	"lakehouse-platform/backend/internal/domain"
)

func (s *JobService) SetKubernetesRunEventHandler(handler func(context.Context, domain.SyncJob) error) {
	if s == nil || s.runs == nil {
		return
	}
	s.runs.eventMu.Lock()
	s.runs.onEvent = handler
	s.runs.eventMu.Unlock()
}

func (s *JobRunTrackerService) notifyKubernetesRunEvent(ctx context.Context, job domain.SyncJob) error {
	if s == nil {
		return nil
	}
	s.eventMu.RLock()
	handler := s.onEvent
	s.eventMu.RUnlock()
	if handler != nil {
		return handler(ctx, job)
	}
	return nil
}

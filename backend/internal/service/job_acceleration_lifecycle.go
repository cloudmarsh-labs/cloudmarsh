package service

import "context"

func (s *JobAccelerationService) BeginShutdown() {
	if s == nil {
		return
	}
	s.asyncMu.Lock()
	s.stopping = true
	s.asyncMu.Unlock()
}

func (s *JobAccelerationService) WaitForBackground(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.BeginShutdown()
	return waitGroupWithContext(ctx, &s.asyncWG)
}

func (s *JobAccelerationService) startAsync(task func()) bool {
	if s == nil || task == nil {
		return false
	}
	s.asyncMu.Lock()
	if s.stopping {
		s.asyncMu.Unlock()
		return false
	}
	s.asyncWG.Add(1)
	s.asyncMu.Unlock()
	go func() {
		defer s.asyncWG.Done()
		task()
	}()
	return true
}

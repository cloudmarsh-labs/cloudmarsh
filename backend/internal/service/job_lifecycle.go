package service

import "context"

func (s *JobService) BeginShutdown() {
	if s == nil {
		return
	}
	s.asyncMu.Lock()
	s.stopping = true
	s.asyncMu.Unlock()
}

func (s *JobService) WaitForBackground(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.BeginShutdown()
	if s.runs != nil {
		if err := s.runs.WaitForBackground(ctx); err != nil {
			return err
		}
	}
	return waitGroupWithContext(ctx, &s.asyncWG)
}

func (s *JobService) startAsync(task func()) bool {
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

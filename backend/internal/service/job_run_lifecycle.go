package service

import "context"

func (s *JobRunTrackerService) WaitForBackground(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.asyncMu.Lock()
	s.stopping = true
	s.asyncMu.Unlock()
	if err := waitGroupWithContext(ctx, &s.workers); err != nil {
		return err
	}
	return waitGroupWithContext(ctx, &s.asyncWG)
}

func (s *JobRunTrackerService) startAsync(task func()) bool {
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

package service

import "context"

func (s *DAGService) WaitForBackground(ctx context.Context) error {
	if s == nil {
		return nil
	}
	return waitGroupWithContext(ctx, &s.workers)
}

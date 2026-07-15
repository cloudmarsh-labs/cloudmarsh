package service

import (
	"context"
	"sync"
)

func waitGroupWithContext(ctx context.Context, waitGroup *sync.WaitGroup) error {
	if waitGroup == nil {
		return nil
	}
	done := make(chan struct{})
	go func() {
		waitGroup.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

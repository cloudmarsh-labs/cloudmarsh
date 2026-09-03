package service

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"k8s.io/client-go/util/workqueue"

	"lakehouse-platform/backend/internal/domain"
)

const dagRecoveryPageSize = 100

type dagRecoveryKey struct {
	TenantID string
	RunID    string
}

func (s *DAGService) StartBackgroundRecovery(ctx context.Context) {
	if s == nil || s.store == nil || s.jobs == nil {
		return
	}
	s.startOnce.Do(func() {
		s.recoveryQueue = workqueue.NewNamedRateLimitingQueue(
			workqueue.DefaultControllerRateLimiter(),
			"dag-run-recovery",
		)

		s.workers.Add(3)
		go s.runDAGRecoveryWorker(ctx)
		go s.runDAGRecoveryStartup(ctx)
		go func() {
			defer s.workers.Done()
			<-ctx.Done()
			s.recoveryQueue.ShutDown()
		}()
	})
}

func (s *DAGService) runDAGRecoveryWorker(ctx context.Context) {
	defer s.workers.Done()
	for s.processDAGRecoveryItem(ctx) {
	}
}

func (s *DAGService) processDAGRecoveryItem(ctx context.Context) bool {
	item, shutdown := s.recoveryQueue.Get()
	if shutdown {
		return false
	}
	defer s.recoveryQueue.Done(item)

	key, ok := item.(dagRecoveryKey)
	if !ok || strings.TrimSpace(key.TenantID) == "" || strings.TrimSpace(key.RunID) == "" {
		s.recoveryQueue.Forget(item)
		return true
	}
	run, err := s.store.GetDAGRunByID(key.TenantID, key.RunID)
	if err == nil && run != nil && run.Status == domain.DAGRunStatusRunning {
		err = s.reconcileDAGRun(ctx, *run)
	}
	if err != nil && ctx.Err() == nil {
		s.recoveryQueue.AddRateLimited(item)
		return true
	}

	s.recoveryQueue.Forget(item)
	if run != nil && run.Status == domain.DAGRunStatusRunning {
		if delay, scheduleErr := s.nextDAGRecoveryDelay(*run); scheduleErr != nil {
			s.recoveryQueue.AddRateLimited(item)
		} else if delay > 0 {
			s.recoveryQueue.AddAfter(item, delay)
		}
	}
	return true
}

func (s *DAGService) runDAGRecoveryStartup(ctx context.Context) {
	defer s.workers.Done()
	delay := time.Second
	for {
		if err := s.seedRunningDAGRuns(ctx); err == nil {
			return
		} else if ctx.Err() == nil {
			slog.Error("seed running DAG recovery queue failed", "error", err)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if delay < 30*time.Second {
			delay *= 2
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
		}
	}
}

func (s *DAGService) seedRunningDAGRuns(ctx context.Context) error {
	afterID := ""
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		runs, err := s.store.ListRunningDAGRunsAfterID(afterID, dagRecoveryPageSize)
		if err != nil {
			return err
		}
		for _, run := range runs {
			s.enqueueDAGRecovery(run)
		}
		if len(runs) < dagRecoveryPageSize {
			return nil
		}
		afterID = runs[len(runs)-1].ID
	}
}

func (s *DAGService) RecoverRunningDAGRuns(ctx context.Context) error {
	afterID := ""
	for {
		runs, err := s.store.ListRunningDAGRunsAfterID(afterID, dagRecoveryPageSize)
		if err != nil {
			return err
		}
		for _, run := range runs {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := s.reconcileDAGRun(ctx, run); err != nil {
				return err
			}
		}
		if len(runs) < dagRecoveryPageSize {
			return nil
		}
		afterID = runs[len(runs)-1].ID
	}
}

func (s *DAGService) enqueueDAGRecovery(run domain.DAGRun) {
	if s == nil || s.recoveryQueue == nil || run.Status != domain.DAGRunStatusRunning {
		return
	}
	s.recoveryQueue.Add(dagRecoveryKey{TenantID: run.TenantID, RunID: run.ID})
}

func (s *DAGService) scheduleDAGRecoveryIfNeeded(run domain.DAGRun) {
	if s == nil || s.recoveryQueue == nil || run.Status != domain.DAGRunStatusRunning {
		return
	}
	delay, err := s.nextDAGRecoveryDelay(run)
	if err != nil {
		s.recoveryQueue.AddRateLimited(dagRecoveryKey{TenantID: run.TenantID, RunID: run.ID})
		return
	}
	if delay > 0 {
		s.recoveryQueue.AddAfter(dagRecoveryKey{TenantID: run.TenantID, RunID: run.ID}, delay)
	}
}

func (s *DAGService) nextDAGRecoveryDelay(run domain.DAGRun) (time.Duration, error) {
	nodeRuns, err := s.store.ListDAGNodeRuns(run.TenantID, run.ID)
	if err != nil {
		return 0, err
	}
	now := time.Now()
	var next time.Duration
	for _, nodeRun := range nodeRuns {
		if nodeRun.Status != domain.DAGNodeRunStatusRunning || strings.TrimSpace(nodeRun.JobRunID) != "" {
			continue
		}
		delay := dagNodeRunUnboundRetry
		if nodeRun.StartedAt != nil {
			remaining := dagNodeRunUnboundGrace - now.Sub(*nodeRun.StartedAt)
			if remaining > 0 {
				delay = remaining
			}
		}
		if next == 0 || delay < next {
			next = delay
		}
	}
	return next, nil
}

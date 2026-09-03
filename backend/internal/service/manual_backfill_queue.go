package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"k8s.io/client-go/util/workqueue"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

const (
	manualBackfillRecoveryPageSize = 100
	manualBackfillQueueRetryDelay  = time.Second
	manualBackfillReconcileWorkers = 2
)

func (s *ManualBackfillService) StartBackgroundWorker(ctx context.Context) {
	if s == nil || s.store == nil || s.jobs == nil || s.dags == nil {
		return
	}
	s.startOnce.Do(func() {
		dispatch := workqueue.NewNamedRateLimitingQueue(
			workqueue.DefaultControllerRateLimiter(),
			"manual-backfill-dispatch",
		)
		reconcile := workqueue.NewNamedRateLimitingQueue(
			workqueue.DefaultControllerRateLimiter(),
			"manual-backfill-reconcile",
		)
		s.queueMu.Lock()
		s.dispatch = dispatch
		s.reconcile = reconcile
		s.queueMu.Unlock()

		s.workers.Add(3 + manualBackfillReconcileWorkers)
		go s.runManualBackfillDispatchWorker(ctx, dispatch)
		for range manualBackfillReconcileWorkers {
			go s.runManualBackfillReconcileWorker(ctx, reconcile)
		}
		go s.runManualBackfillStartup(ctx)
		go func() {
			defer s.workers.Done()
			<-ctx.Done()
			dispatch.ShutDown()
			reconcile.ShutDown()
		}()
	})
}

func (s *ManualBackfillService) runManualBackfillDispatchWorker(
	ctx context.Context,
	queue workqueue.RateLimitingInterface,
) {
	defer s.workers.Done()
	for s.processManualBackfillDispatchItem(ctx, queue) {
	}
}

func (s *ManualBackfillService) processManualBackfillDispatchItem(
	ctx context.Context,
	queue workqueue.RateLimitingInterface,
) bool {
	item, shutdown := queue.Get()
	if shutdown {
		return false
	}
	defer queue.Done(item)

	batchID, ok := item.(string)
	batchID = strings.TrimSpace(batchID)
	if !ok || batchID == "" {
		queue.Forget(item)
		return true
	}
	if err := s.processManualBackfillBatch(ctx, batchID); err != nil && ctx.Err() == nil {
		queue.AddRateLimited(item)
		return true
	}
	queue.Forget(item)
	if next, err := s.store.NextManualBackfillDispatchAt(batchID, time.Now()); err != nil {
		queue.AddRateLimited(item)
	} else if next != nil {
		delay := time.Until(*next)
		if delay < manualBackfillQueueRetryDelay {
			delay = manualBackfillQueueRetryDelay
		}
		queue.AddAfter(item, delay)
	}
	return true
}

func (s *ManualBackfillService) processManualBackfillBatch(ctx context.Context, batchID string) error {
	claimToken := store.NewID("mbfclaim")
	instances, err := s.store.ClaimManualBackfillDispatches(
		batchID,
		claimToken,
		int(manualBackfillDispatchLease/time.Second),
	)
	if err != nil {
		if isManualBackfillCleanupNotFound(err) {
			return nil
		}
		return err
	}
	for index, instance := range instances {
		if err := ctx.Err(); err != nil {
			s.releaseManualBackfillDispatchClaims(instances[index:], claimToken)
			return err
		}
		if err := s.dispatchManualBackfillInstance(ctx, instance, claimToken); err != nil &&
			!errors.Is(err, store.ErrManualBackfillClaimLost) {
			continue
		}
	}
	if len(instances) > 0 {
		_, _ = s.store.RefreshManualBackfillBatch(batchID)
	}
	return nil
}

func (s *ManualBackfillService) runManualBackfillReconcileWorker(
	ctx context.Context,
	queue workqueue.RateLimitingInterface,
) {
	defer s.workers.Done()
	for s.processManualBackfillReconcileItem(ctx, queue) {
	}
}

func (s *ManualBackfillService) processManualBackfillReconcileItem(
	ctx context.Context,
	queue workqueue.RateLimitingInterface,
) bool {
	item, shutdown := queue.Get()
	if shutdown {
		return false
	}
	defer queue.Done(item)

	instanceID, ok := item.(string)
	instanceID = strings.TrimSpace(instanceID)
	if !ok || instanceID == "" {
		queue.Forget(item)
		return true
	}
	claimToken := store.NewID("mbfevent")
	instance, claimed, err := s.store.ClaimManualBackfillRunningByID(
		instanceID,
		claimToken,
		int(manualBackfillClaimLease/time.Second),
	)
	if err != nil && ctx.Err() == nil {
		queue.AddRateLimited(item)
		return true
	}
	if !claimed {
		queue.Forget(item)
		s.scheduleClaimedManualBackfillRetry(queue, item, instanceID)
		return true
	}

	err = s.reconcileManualBackfillInstance(ctx, instance, claimToken)
	if err != nil && !errors.Is(err, store.ErrManualBackfillClaimLost) && ctx.Err() == nil {
		queue.AddRateLimited(item)
		return true
	}
	queue.Forget(item)
	s.scheduleRunningManualBackfillTimeout(queue, item, instanceID)
	return true
}

func (s *ManualBackfillService) scheduleClaimedManualBackfillRetry(
	queue workqueue.RateLimitingInterface,
	item any,
	instanceID string,
) {
	instance, err := s.store.GetManualBackfillInstance(instanceID)
	if err != nil || instance == nil {
		return
	}
	if instance.Status == domain.ManualBackfillInstanceQueued {
		s.enqueueManualBackfillBatch(instance.BatchID)
		return
	}
	if instance.Status != domain.ManualBackfillInstanceRunning {
		return
	}
	delay := manualBackfillQueueRetryDelay
	if instance.ClaimUntil != nil && time.Until(*instance.ClaimUntil) > delay {
		delay = time.Until(*instance.ClaimUntil)
	}
	queue.AddAfter(item, delay)
}

func (s *ManualBackfillService) scheduleRunningManualBackfillTimeout(
	queue workqueue.RateLimitingInterface,
	item any,
	instanceID string,
) {
	instance, err := s.store.GetManualBackfillInstance(instanceID)
	if err != nil || instance == nil {
		return
	}
	if instance.Status != domain.ManualBackfillInstanceRunning {
		s.enqueueManualBackfillBatch(instance.BatchID)
		return
	}
	delay := manualBackfillMaxRuntime
	if instance.StartedAt != nil {
		delay = manualBackfillMaxRuntime - time.Since(*instance.StartedAt)
	}
	if delay < manualBackfillQueueRetryDelay {
		delay = manualBackfillQueueRetryDelay
	}
	queue.AddAfter(item, delay)
}

func (s *ManualBackfillService) runManualBackfillStartup(ctx context.Context) {
	defer s.workers.Done()
	delay := time.Second
	for {
		if err := s.seedManualBackfillQueues(ctx); err == nil {
			return
		} else if ctx.Err() == nil {
			slog.Error("seed manual backfill queues failed", "error", err)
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

func (s *ManualBackfillService) seedManualBackfillQueues(ctx context.Context) error {
	if err := s.seedActiveManualBackfillBatches(ctx); err != nil {
		return err
	}
	return s.seedRunningManualBackfillInstances(ctx)
}

func (s *ManualBackfillService) seedActiveManualBackfillBatches(ctx context.Context) error {
	afterID := ""
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		ids, err := s.store.ListActiveManualBackfillBatchIDsAfterID(afterID, manualBackfillRecoveryPageSize)
		if err != nil {
			return err
		}
		for _, id := range ids {
			s.enqueueManualBackfillBatch(id)
		}
		if len(ids) < manualBackfillRecoveryPageSize {
			return nil
		}
		afterID = ids[len(ids)-1]
	}
}

func (s *ManualBackfillService) seedRunningManualBackfillInstances(ctx context.Context) error {
	afterID := ""
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		ids, err := s.store.ListRunningManualBackfillInstanceIDsAfterID(afterID, manualBackfillRecoveryPageSize)
		if err != nil {
			return err
		}
		for _, id := range ids {
			s.enqueueManualBackfillInstance(id)
		}
		if len(ids) < manualBackfillRecoveryPageSize {
			return nil
		}
		afterID = ids[len(ids)-1]
	}
}

func (s *ManualBackfillService) enqueueManualBackfillBatch(batchID string) {
	s.queueMu.RLock()
	queue := s.dispatch
	s.queueMu.RUnlock()
	if queue != nil && strings.TrimSpace(batchID) != "" && !queue.ShuttingDown() {
		queue.Add(strings.TrimSpace(batchID))
	}
}

func (s *ManualBackfillService) enqueueManualBackfillInstance(instanceID string) {
	s.queueMu.RLock()
	queue := s.reconcile
	s.queueMu.RUnlock()
	if queue != nil && strings.TrimSpace(instanceID) != "" && !queue.ShuttingDown() {
		queue.Add(strings.TrimSpace(instanceID))
	}
}

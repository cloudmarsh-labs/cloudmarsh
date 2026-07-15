package service

import (
	"context"
	"log"
	"strings"
	"time"

	"k8s.io/client-go/util/workqueue"
)

func (s *JobRunTrackerService) StartBackgroundSync(ctx context.Context) {
	if s == nil || s.store == nil {
		return
	}
	s.startOnce.Do(func() {
		s.events = workqueue.NewNamedRateLimitingQueue(
			workqueue.DefaultControllerRateLimiter(),
			"job-run-kubernetes-events",
		)
		s.startPollingWorker(ctx)
		s.startKubernetesWatch(ctx)
		s.startKubernetesEventWorker(ctx)
	})
}

func (s *JobRunTrackerService) startPollingWorker(ctx context.Context) {
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()

		_ = s.SyncAll(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = s.SyncAll(ctx)
			}
		}
	}()
}

func (s *JobRunTrackerService) startKubernetesWatch(ctx context.Context) {
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		defer s.events.ShutDown()
		if s.releaser == nil {
			return
		}
		err := s.releaser.WatchRunResources(ctx, func(event KubernetesRunResourceEvent) {
			s.events.Add(event.JobID)
		})
		if err != nil && ctx.Err() == nil {
			log.Printf("kubernetes run resource watch stopped: %v", err)
		}
	}()
}

func (s *JobRunTrackerService) startKubernetesEventWorker(ctx context.Context) {
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		for s.processKubernetesRunEvent(ctx) {
		}
	}()
}

func (s *JobRunTrackerService) processKubernetesRunEvent(ctx context.Context) bool {
	item, shutdown := s.events.Get()
	if shutdown {
		return false
	}
	defer s.events.Done(item)

	jobID, ok := item.(string)
	if !ok || strings.TrimSpace(jobID) == "" {
		s.events.Forget(item)
		return true
	}
	syncCtx, cancel := kubernetesEventSyncContext(ctx)
	defer cancel()
	job, err := s.store.GetPublishedJobForRunSync(jobID)
	if err == nil && job != nil {
		err = s.SyncJob(syncCtx, *job)
		if err == nil {
			err = s.notifyKubernetesRunEvent(syncCtx, *job)
		}
	}
	if err != nil && ctx.Err() == nil {
		s.events.AddRateLimited(item)
		return true
	}
	s.events.Forget(item)
	return true
}

func kubernetesEventSyncContext(parent context.Context) (context.Context, context.CancelFunc) {
	if parent != nil && parent.Err() == nil {
		return context.WithTimeout(parent, 30*time.Second)
	}
	return context.WithTimeout(context.Background(), 30*time.Second)
}

package service

import (
	"context"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func (s *DAGService) recoverUnboundDAGNode(
	ctx context.Context,
	run domain.DAGRun,
	nodeRun domain.DAGNodeRun,
	job domain.SyncJob,
) (domain.DAGNodeRun, error) {
	candidate, err := s.latestJobRunForUnboundDAGNode(run.TenantID, nodeRun)
	if err != nil {
		return nodeRun, err
	}
	if candidate != nil {
		if !isTerminalJobRunStatus(candidate.Status) {
			exists, existsErr := s.jobs.runtimeResourceExists(ctx, job)
			if existsErr != nil {
				return nodeRun, existsErr
			}
			if !exists {
				if nodeRun.StartedAt == nil || time.Since(*nodeRun.StartedAt) < dagNodeRunUnboundGrace {
					return nodeRun, nil
				}
				return s.resetMissingDAGNodeForRetry(run, nodeRun)
			}
			if s.jobs != nil && s.jobs.runs != nil {
				s.jobs.runs.SyncJobBestEffort(ctx, job)
				if refreshed, loadErr := s.store.GetJobRunByID(run.TenantID, candidate.ID); loadErr != nil {
					return nodeRun, loadErr
				} else if refreshed != nil {
					candidate = refreshed
				}
			}
		}
		bound, changed, err := s.store.BindRunningDAGNodeRun(run.TenantID, nodeRun.ID, candidate.ID, time.Now())
		if err != nil {
			return nodeRun, err
		}
		if changed {
			return bound, nil
		}
		return nodeRun, nil
	}
	if nodeRun.StartedAt == nil || time.Since(*nodeRun.StartedAt) < dagNodeRunUnboundGrace {
		return nodeRun, nil
	}
	return s.resetMissingDAGNodeForRetry(run, nodeRun)
}

func (s *DAGService) latestJobRunForUnboundDAGNode(
	tenantID string,
	nodeRun domain.DAGNodeRun,
) (*domain.JobRun, error) {
	latest, err := s.store.GetLatestJobRunForJob(nodeRun.JobID)
	if err != nil {
		return nil, err
	}
	if latest == nil || latest.TenantID != tenantID || !isManualRun(*latest) || !jobRunTriggeredAfterDAGNodeStart(nodeRun, *latest) {
		return nil, nil
	}
	return latest, nil
}

func (s *DAGService) resetMissingDAGNodeForRetry(
	run domain.DAGRun,
	nodeRun domain.DAGNodeRun,
) (domain.DAGNodeRun, error) {
	reset, changed, err := s.store.ResetRunningDAGNodeRunForRetry(
		run.TenantID,
		nodeRun.ID,
		strings.TrimSpace(nodeRun.JobRunID),
		time.Now(),
	)
	if err != nil {
		return nodeRun, err
	}
	s.enqueueDAGRecovery(run)
	if changed {
		return reset, nil
	}
	return nodeRun, nil
}

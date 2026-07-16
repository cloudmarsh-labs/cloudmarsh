package service

import (
	"context"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

const runtimeLogsTimeout = 20 * time.Second

func (s *JobService) RuntimeLogs(auth AuthContext, id string) (domain.RuntimeLogSnapshot, error) {
	job, err := s.getTenantJob(auth, id)
	if err != nil {
		return domain.RuntimeLogSnapshot{}, err
	}
	return s.runtimeLogsWithTimeout(job)
}

func (s *JobService) runtimeLogsWithTimeout(job domain.SyncJob) (domain.RuntimeLogSnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), runtimeLogsTimeout)
	defer cancel()
	return s.runtimeLogsForJob(ctx, job)
}

func (s *JobService) runtimeLogsForJob(ctx context.Context, job domain.SyncJob) (domain.RuntimeLogSnapshot, error) {
	live, liveErr := s.releaser.RuntimeLogs(ctx, s.runtimeResourcesForJob(job))
	if liveErr == nil {
		return live, nil
	}
	if s.logArchive != nil {
		archived, archiveErr := s.logArchive.LatestSnapshot(job.TenantID, job.ID)
		if archiveErr == nil && archived != nil {
			return *archived, nil
		}
	}
	return domain.RuntimeLogSnapshot{}, liveErr
}

func (s *JobService) runtimeResourcesForJob(job domain.SyncJob) domain.ArtifactResources {
	if isAccelerationJob(job) && s.accel != nil {
		if resources, err := s.accel.RuntimeResources(job); err == nil && resources.FlinkDeploymentName != "" {
			return resources
		}
	}
	return s.templates.ResourceRefs(job)
}

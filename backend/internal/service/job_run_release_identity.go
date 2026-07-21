package service

import (
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func manualRunReleaseID(run domain.JobRun) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(run.RunKey), "manual:"))
}

func shouldApplyObservedToManualRun(
	run domain.JobRun,
	observed *FlinkObservedJob,
	deployment *FlinkDeploymentObservation,
) bool {
	if observed == nil || deployment == nil || !isManualRun(run) {
		return false
	}

	releaseID := manualRunReleaseID(run)
	if releaseID == "" || strings.TrimSpace(deployment.ReleaseID) != releaseID {
		return false
	}
	if deployment.RestartNonce != flinkDeploymentReleaseNonce(releaseID) {
		return false
	}
	if deployment.Generation <= 0 || deployment.ObservedGeneration < deployment.Generation {
		return false
	}

	observedJobID := strings.TrimSpace(observed.JobID)
	if observedJobID == "" {
		return false
	}
	if currentJobID := strings.TrimSpace(run.FlinkJobID); currentJobID != "" {
		return currentJobID == observedJobID
	}
	if observed.StartedAt == nil || observed.StartedAt.Before(run.TriggeredAt) {
		return false
	}
	return true
}

package service

import "lakehouse-platform/backend/internal/domain"

func normalizeJobType(value domain.JobType) domain.JobType {
	if value == domain.JobTypeCDCYAML {
		return domain.JobTypeCDCYAML
	}
	if value == domain.JobTypeAcceleration {
		return domain.JobTypeAcceleration
	}
	return domain.JobTypeSQLSync
}

func isCDCYAMLJob(job domain.SyncJob) bool {
	return normalizeJobType(job.JobType) == domain.JobTypeCDCYAML
}

func isAccelerationJob(job domain.SyncJob) bool {
	return normalizeJobType(job.JobType) == domain.JobTypeAcceleration
}

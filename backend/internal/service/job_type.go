package service

import "lakehouse-platform/backend/internal/domain"

func normalizeJobType(value domain.JobType) domain.JobType {
	if value == domain.JobTypeCDCYAML {
		return domain.JobTypeCDCYAML
	}
	if value == domain.JobTypeAcceleration {
		return domain.JobTypeAcceleration
	}
	if value == domain.JobTypeDorisSync {
		return domain.JobTypeDorisSync
	}
	return domain.JobTypeSQLSync
}

func isCDCYAMLJob(job domain.SyncJob) bool {
	return normalizeJobType(job.JobType) == domain.JobTypeCDCYAML
}

func isAccelerationJob(job domain.SyncJob) bool {
	return normalizeJobType(job.JobType) == domain.JobTypeAcceleration
}

func isDorisSyncJob(job domain.SyncJob) bool {
	return normalizeJobType(job.JobType) == domain.JobTypeDorisSync
}

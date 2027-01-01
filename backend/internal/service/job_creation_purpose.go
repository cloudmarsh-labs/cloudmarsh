package service

import (
	"errors"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

var (
	errJobVersionConflict  = errors.New("任务已被其他人更新（版本冲突），请刷新后重试")
	errBatchJobSQLReadOnly = errors.New("批同步任务的 SQL 为只读预览，如需自定义 SQL 请另存为 SQL 加工任务")
)

func parseCreationPurpose(value string) (domain.CreationPurpose, error) {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	switch domain.CreationPurpose(trimmed) {
	case domain.CreationPurposeBatch:
		return domain.CreationPurposeBatch, nil
	case domain.CreationPurposeKafka:
		return domain.CreationPurposeKafka, nil
	case domain.CreationPurposeSQL:
		return domain.CreationPurposeSQL, nil
	case domain.CreationPurposeCDC:
		return domain.CreationPurposeCDC, nil
	case "":
		return "", nil
	default:
		return "", errors.New("creationPurpose 仅支持 batch、kafka、sql、cdc")
	}
}

func validateCreationPurpose(purpose domain.CreationPurpose, jobType domain.JobType, syncMode domain.SyncMode, cdc domain.CDCConfig) error {
	switch purpose {
	case "":
		// Jobs created before creationPurpose existed keep the legacy behavior.
		return nil
	case domain.CreationPurposeBatch:
		if normalizeJobType(jobType) != domain.JobTypeSQLSync {
			return errors.New("creationPurpose=batch 仅适用于数据同步任务")
		}
		if syncMode == domain.SyncModeCDC {
			return errors.New("批同步任务不能使用 cdc 同步模式，流式 CDC 请使用 creationPurpose=cdc")
		}
	case domain.CreationPurposeKafka:
		if normalizeJobType(jobType) != domain.JobTypeSQLSync {
			return errors.New("creationPurpose=kafka 仅适用于流式 Kafka 同步任务")
		}
	case domain.CreationPurposeSQL:
		if normalizeJobType(jobType) != domain.JobTypeSQLSync {
			return errors.New("creationPurpose=sql 仅适用于 SQL 加工任务")
		}
		if syncMode == domain.SyncModeCDC {
			return errors.New("SQL 加工任务不能使用 cdc 同步模式，请使用 creationPurpose=cdc")
		}
	case domain.CreationPurposeCDC:
		if normalizeJobType(jobType) == domain.JobTypeAcceleration {
			return errors.New("数据加速任务不支持 creationPurpose=cdc")
		}
		if syncMode != domain.SyncModeCDC {
			return errors.New("CDC 任务必须使用 syncMode=cdc")
		}
		if !cdc.Enabled {
			return errors.New("CDC 任务必须启用 cdc.enabled")
		}
	default:
		return errors.New("creationPurpose 仅支持 batch、kafka、sql、cdc")
	}
	return nil
}

func isBatchPurposeJob(job domain.SyncJob) bool {
	return job.CreationPurpose == domain.CreationPurposeBatch
}

func isStandaloneSQLJob(job domain.SyncJob) bool {
	return job.CreationPurpose == domain.CreationPurposeSQL && normalizeJobType(job.JobType) == domain.JobTypeSQLSync
}

// jobUpdatedAtNow keeps API timestamps aligned with the microsecond precision
// used by the database, so the returned updatedAt can be sent back verbatim as
// expectedUpdatedAt on the next request.
func jobUpdatedAtNow() time.Time {
	return time.Now().Truncate(time.Microsecond)
}

func parseExpectedUpdatedAt(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil, errors.New("expectedUpdatedAt 格式无效，应为任务 updatedAt 原字符串（RFC3339）")
	}
	return &parsed, nil
}

func ensureJobExpectedVersion(job domain.SyncJob, expected *time.Time) error {
	if expected == nil {
		return nil
	}
	if !job.UpdatedAt.Equal(*expected) {
		return errJobVersionConflict
	}
	return nil
}

func (s *JobService) persistJob(job domain.SyncJob, expected *time.Time) (domain.SyncJob, error) {
	if expected != nil {
		saved, err := s.store.UpdateJobIfUnchanged(job, *expected)
		if errors.Is(err, store.ErrJobVersionConflict) {
			return domain.SyncJob{}, errJobVersionConflict
		}
		return saved, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.SyncJob{}, err
	}
	return s.store.GetJob(job.TenantID, job.ID)
}

func createdSQLOverride(purpose domain.CreationPurpose, value string) string {
	if purpose == domain.CreationPurposeSQL {
		return value
	}
	return stripManagedBootstrapSQL(value)
}

func applySubmittedSQL(job *domain.SyncJob, input UpdateJobInput) error {
	if input.SQLOverride != nil {
		if job.CreationPurpose == domain.CreationPurposeBatch {
			if strings.TrimSpace(*input.SQLOverride) == "" {
				return nil
			}
			return errBatchJobSQLReadOnly
		}
		if strings.TrimSpace(*input.SQLOverride) == "" {
			if job.CreationPurpose == domain.CreationPurposeSQL {
				return errors.New("SQL 加工任务的 SQL 正文不能为空")
			}
			// Schedule/resource-only payloads from older clients may carry an
			// empty sqlOverride (with or without sqlMode=custom). Never let
			// that erase a saved raw custom body.
			return nil
		}
		if input.SQLMode == domain.SQLModeTemplate {
			return errors.New("自定义 SQL 正文只能以 sqlMode=custom 保存")
		}
		job.SQLMode = domain.SQLModeCustom
		if job.CreationPurpose == domain.CreationPurposeSQL {
			// Keep the user's text exactly as submitted (comments, formatting,
			// CTE and joins included).
			job.SQLOverride = *input.SQLOverride
		} else {
			job.SQLOverride = stripManagedBootstrapSQL(*input.SQLOverride)
		}
		return nil
	}
	if input.SQLMode == domain.SQLModeCustom {
		job.SQLMode = domain.SQLModeCustom
	}
	return nil
}

// customSQLWritesAllowed reports whether an existing job may replace its
// manually edited SQL body. Legacy jobs without a purpose keep their original
// behavior; new batch sync jobs are read-only by construction.
func customSQLWritesAllowed(job domain.SyncJob) bool {
	return !isBatchPurposeJob(job)
}

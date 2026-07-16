package store

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lakehouse-platform/backend/internal/domain"
)

func (r *Repository) GetJobRuntimeLog(tenantID, jobID string) (*domain.JobRuntimeLog, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return nil, nil
	}

	var archived domain.JobRuntimeLog
	err := applyResourceScope(r.db.Model(&domain.JobRuntimeLog{}), tenantID).
		First(&archived, "job_id = ?", jobID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &archived, nil
}

func (r *Repository) SaveJobRuntimeLog(archived domain.JobRuntimeLog) (domain.JobRuntimeLog, error) {
	archived.JobID = strings.TrimSpace(archived.JobID)
	archived.JobRunID = strings.TrimSpace(archived.JobRunID)
	if archived.JobID == "" || archived.JobRunID == "" {
		return domain.JobRuntimeLog{}, errors.New("job runtime log requires job_id and job_run_id")
	}

	if archived.CreatedAt.IsZero() {
		archived.CreatedAt = time.Now()
	}
	archived.UpdatedAt = time.Now()

	err := r.db.Transaction(func(tx *gorm.DB) error {
		var existing domain.JobRuntimeLog
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&existing, "job_id = ?", archived.JobID).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return tx.Create(&archived).Error
		case err != nil:
			return err
		case existing.RunTriggeredAt.After(archived.RunTriggeredAt):
			archived = existing
			return nil
		default:
			archived.CreatedAt = existing.CreatedAt
			return tx.Save(&archived).Error
		}
	})
	return archived, err
}

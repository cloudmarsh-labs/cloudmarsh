package store

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lakehouse-platform/backend/internal/domain"
)

// ErrJobVersionConflict is returned when an optimistic-lock update finds that
// the stored updated_at no longer matches the version the caller last read.
var ErrJobVersionConflict = errors.New("job version conflict")

func saveJobTx(tx *gorm.DB, job domain.SyncJob, expected *time.Time) error {
	// GORM rewrites auto-update timestamps with its own NowFunc. Force it to
	// use the microsecond-truncated value the caller already returned to the
	// client, otherwise the stored updated_at and the API version drift apart
	// and the next expectedUpdatedAt check fails against an unchanged row.
	updatedAt := job.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now()
	}
	session := tx.Session(&gorm.Session{NowFunc: func() time.Time { return updatedAt }})
	query := session.Model(&domain.SyncJob{}).Where("id = ?", job.ID)
	if expected != nil {
		query = query.Where("updated_at = ?", expected.UTC())
	}
	result := query.Omit("CDCYAMLConfig").Select("*").Updates(&job)
	if result.Error != nil {
		return result.Error
	}
	if expected != nil && result.RowsAffected == 0 {
		return ErrJobVersionConflict
	}
	return nil
}

func (r *Repository) UpdateJobIfUnchanged(job domain.SyncJob, expectedUpdatedAt time.Time) (domain.SyncJob, error) {
	config := job.CDCYAMLConfig
	job.CDCYAMLConfig = nil
	var saved domain.SyncJob
	err := normalizeNotFound(r.db.Transaction(func(tx *gorm.DB) error {
		if err := saveJobTx(tx, job, &expectedUpdatedAt); err != nil {
			return err
		}
		if config != nil {
			config.JobID = job.ID
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "job_id"}},
				UpdateAll: true,
			}).Create(config).Error; err != nil {
				return err
			}
		}
		return tx.Omit("CDCYAMLConfig").First(&saved, "id = ?", job.ID).Error
	}), "job")
	if err != nil {
		return domain.SyncJob{}, err
	}
	return saved, nil
}

func (r *Repository) RecordReleaseIfUnchanged(job domain.SyncJob, release domain.JobRelease, expectedUpdatedAt time.Time) (domain.JobRelease, error) {
	if err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := saveJobTx(tx, job, &expectedUpdatedAt); err != nil {
			return err
		}
		if err := tx.Create(&release).Error; err != nil {
			return err
		}
		return trimReleaseHistory(tx, job.ID, maxJobReleaseHistory)
	}); err != nil {
		return domain.JobRelease{}, err
	}
	return release, nil
}

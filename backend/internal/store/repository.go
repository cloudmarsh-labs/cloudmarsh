package store

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

const maxJobReleaseHistory = 10

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateUser(user domain.AppUser) (domain.AppUser, error) {
	if err := r.db.Create(&user).Error; err != nil {
		return domain.AppUser{}, err
	}
	return user, nil
}

func (r *Repository) GetUserByUsername(username string) (domain.AppUser, error) {
	var user domain.AppUser
	if err := r.db.First(&user, "username = ?", username).Error; err != nil {
		return domain.AppUser{}, normalizeNotFound(err, "user")
	}
	return user, nil
}

func (r *Repository) GetUserByID(id string) (domain.AppUser, error) {
	var user domain.AppUser
	if err := r.db.First(&user, "id = ?", id).Error; err != nil {
		return domain.AppUser{}, normalizeNotFound(err, "user")
	}
	return user, nil
}

func (r *Repository) ListSources() ([]domain.SourceInstance, error) {
	var sources []domain.SourceInstance
	if err := r.db.Order("created_at desc").Find(&sources).Error; err != nil {
		return nil, err
	}
	return sources, nil
}

func (r *Repository) CreateSource(source domain.SourceInstance) (domain.SourceInstance, error) {
	if err := r.db.Create(&source).Error; err != nil {
		return domain.SourceInstance{}, err
	}
	return source, nil
}

func (r *Repository) GetSource(id string) (domain.SourceInstance, error) {
	var source domain.SourceInstance
	if err := r.db.First(&source, "id = ?", id).Error; err != nil {
		return domain.SourceInstance{}, normalizeNotFound(err, "source")
	}
	return source, nil
}

func (r *Repository) UpdateSource(source domain.SourceInstance) error {
	return normalizeNotFound(r.db.Save(&source).Error, "source")
}

func (r *Repository) SourceJobCount(sourceID string) (int64, error) {
	var count int64
	if err := r.db.Model(&domain.SyncJob{}).Where("source_id = ?", sourceID).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *Repository) DeleteSource(sourceID string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("source_id = ?", sourceID).Delete(&domain.SourceTable{}).Error; err != nil {
			return err
		}
		result := tx.Delete(&domain.SourceInstance{}, "id = ?", sourceID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (r *Repository) UpsertTables(sourceID string, tables []domain.SourceTable) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("source_id = ?", sourceID).Delete(&domain.SourceTable{}).Error; err != nil {
			return err
		}
		if len(tables) == 0 {
			return nil
		}
		return tx.Create(&tables).Error
	})
}

func (r *Repository) ListTables(sourceID string) ([]domain.SourceTable, error) {
	var tables []domain.SourceTable
	if err := r.db.Where("source_id = ?", sourceID).Order("table_name asc").Find(&tables).Error; err != nil {
		return nil, err
	}
	return tables, nil
}

func (r *Repository) GetTable(sourceID, tableID string) (domain.SourceTable, error) {
	var table domain.SourceTable
	if err := r.db.First(&table, "source_id = ? AND id = ?", sourceID, tableID).Error; err != nil {
		return domain.SourceTable{}, normalizeNotFound(err, "table")
	}
	return table, nil
}

func (r *Repository) ListJobs() ([]domain.SyncJob, error) {
	var jobs []domain.SyncJob
	if err := r.db.Order("created_at desc").Find(&jobs).Error; err != nil {
		return nil, err
	}
	return jobs, nil
}

func (r *Repository) CreateJob(job domain.SyncJob) (domain.SyncJob, error) {
	if err := r.db.Create(&job).Error; err != nil {
		return domain.SyncJob{}, err
	}
	return job, nil
}

func (r *Repository) GetJob(id string) (domain.SyncJob, error) {
	var job domain.SyncJob
	if err := r.db.First(&job, "id = ?", id).Error; err != nil {
		return domain.SyncJob{}, normalizeNotFound(err, "job")
	}
	return job, nil
}

func (r *Repository) UpdateJob(job domain.SyncJob) error {
	return normalizeNotFound(r.db.Save(&job).Error, "job")
}

func (r *Repository) DeleteJob(jobID string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("job_id = ?", jobID).Delete(&domain.JobRelease{}).Error; err != nil {
			return err
		}
		result := tx.Delete(&domain.SyncJob{}, "id = ?", jobID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (r *Repository) AddRelease(release domain.JobRelease) (domain.JobRelease, error) {
	if err := r.db.Create(&release).Error; err != nil {
		return domain.JobRelease{}, err
	}
	return release, nil
}

func (r *Repository) RecordRelease(job domain.SyncJob, release domain.JobRelease) (domain.JobRelease, error) {
	if err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&job).Error; err != nil {
			return normalizeNotFound(err, "job")
		}
		if err := tx.Create(&release).Error; err != nil {
			return err
		}
		if err := trimReleaseHistory(tx, job.ID, maxJobReleaseHistory); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return domain.JobRelease{}, err
	}
	return release, nil
}

func (r *Repository) ListReleases(jobID string) ([]domain.JobRelease, error) {
	var releases []domain.JobRelease
	if err := r.db.Where("job_id = ?", jobID).Order("version desc").Find(&releases).Error; err != nil {
		return nil, err
	}
	return releases, nil
}

func (r *Repository) GetRelease(jobID, releaseID string) (domain.JobRelease, error) {
	var release domain.JobRelease
	if err := r.db.First(&release, "job_id = ? AND id = ?", jobID, releaseID).Error; err != nil {
		return domain.JobRelease{}, normalizeNotFound(err, "release")
	}
	return release, nil
}

func (r *Repository) DeleteRelease(jobID, releaseID string) error {
	result := r.db.Delete(&domain.JobRelease{}, "job_id = ? AND id = ?", jobID, releaseID)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *Repository) NextReleaseVersion(jobID string) (int, error) {
	type result struct {
		MaxVersion int
	}
	var value result
	if err := r.db.Model(&domain.JobRelease{}).
		Select("COALESCE(MAX(version), 0) AS max_version").
		Where("job_id = ?", jobID).
		Scan(&value).Error; err != nil {
		return 0, err
	}
	return value.MaxVersion + 1, nil
}

func (r *Repository) DashboardSummary() (domain.DashboardSummary, error) {
	var sourceCount, tableCount, jobCount, releaseCount int64
	if err := r.db.Model(&domain.SourceInstance{}).Count(&sourceCount).Error; err != nil {
		return domain.DashboardSummary{}, err
	}
	if err := r.db.Model(&domain.SourceTable{}).Count(&tableCount).Error; err != nil {
		return domain.DashboardSummary{}, err
	}
	if err := r.db.Model(&domain.SyncJob{}).Count(&jobCount).Error; err != nil {
		return domain.DashboardSummary{}, err
	}
	if err := r.db.Model(&domain.JobRelease{}).Count(&releaseCount).Error; err != nil {
		return domain.DashboardSummary{}, err
	}

	jobs, err := r.ListJobs()
	if err != nil {
		return domain.DashboardSummary{}, err
	}

	publishedJobs := 0
	scheduledJobs := 0
	for _, job := range jobs {
		if job.Status == domain.JobStatusPublished {
			publishedJobs++
		}
		if job.Schedule.Enabled {
			scheduledJobs++
		}
	}

	return domain.DashboardSummary{
		SourceCount:   int(sourceCount),
		TableCount:    int(tableCount),
		JobCount:      int(jobCount),
		PublishedJobs: publishedJobs,
		ScheduledJobs: scheduledJobs,
		ReleaseCount:  int(releaseCount),
	}, nil
}

func NewID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

func normalizeNotFound(err error, entity string) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("%s not found", entity)
	}
	return err
}

func trimReleaseHistory(tx *gorm.DB, jobID string, keep int) error {
	if keep <= 0 {
		return nil
	}

	var staleIDs []string
	if err := tx.Model(&domain.JobRelease{}).
		Where("job_id = ?", jobID).
		Order("version desc").
		Offset(keep).
		Pluck("id", &staleIDs).Error; err != nil {
		return err
	}
	if len(staleIDs) == 0 {
		return nil
	}
	return tx.Delete(&domain.JobRelease{}, "id IN ?", staleIDs).Error
}

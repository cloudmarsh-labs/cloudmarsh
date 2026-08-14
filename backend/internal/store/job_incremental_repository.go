package store

import (
	"errors"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lakehouse-platform/backend/internal/domain"
)

func (r *Repository) CommitJobIncrementalCursor(expected domain.SyncJob, runID string, cursor []string) error {
	jobID := strings.TrimSpace(expected.ID)
	runID = strings.TrimSpace(runID)
	if jobID == "" || runID == "" || len(cursor) == 0 {
		return nil
	}

	return r.db.Transaction(func(tx *gorm.DB) error {
		var job domain.SyncJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&job, "id = ?", jobID).Error; err != nil {
			return normalizeNotFound(err, "job")
		}
		var run domain.JobRun
		if err := tx.First(&run, "id = ? AND job_id = ?", runID, jobID).Error; err != nil {
			return normalizeNotFound(err, "job run")
		}
		if run.Status != domain.JobRunStatusSuccess {
			return errors.New("only successful job runs can commit an incremental cursor")
		}
		if job.JobType != domain.JobTypeAcceleration || job.SyncMode != domain.SyncModeIncremental || !job.Incremental.Enabled {
			return nil
		}
		if !sameIncrementalCursorJobDefinition(job, expected) {
			return nil
		}
		if strings.TrimSpace(job.Incremental.CursorRunID) == runID {
			return nil
		}
		job.Incremental.Cursor = append([]string(nil), cursor...)
		job.Incremental.CursorRunID = runID
		return tx.Omit("CDCYAMLConfig").Save(&job).Error
	})
}

func sameIncrementalCursorJobDefinition(current, expected domain.SyncJob) bool {
	if !strings.EqualFold(strings.TrimSpace(current.SourceCatalog), strings.TrimSpace(expected.SourceCatalog)) ||
		!strings.EqualFold(strings.TrimSpace(current.SourceDatabase), strings.TrimSpace(expected.SourceDatabase)) ||
		!strings.EqualFold(strings.TrimSpace(current.SourceTable), strings.TrimSpace(expected.SourceTable)) ||
		strings.TrimSpace(current.TargetSourceID) != strings.TrimSpace(expected.TargetSourceID) ||
		!strings.EqualFold(strings.TrimSpace(current.TargetDatabase), strings.TrimSpace(expected.TargetDatabase)) ||
		!strings.EqualFold(strings.TrimSpace(current.TargetTable), strings.TrimSpace(expected.TargetTable)) ||
		len(current.Incremental.Conditions) != len(expected.Incremental.Conditions) {
		return false
	}
	for index := range current.Incremental.Conditions {
		if !strings.EqualFold(
			strings.TrimSpace(current.Incremental.Conditions[index].Field),
			strings.TrimSpace(expected.Incremental.Conditions[index].Field),
		) {
			return false
		}
	}
	return true
}

package store

import (
	"strings"
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

const maxJobRunEventHistory = 20

func recordJobRunEvent(tx *gorm.DB, event domain.JobRunEvent) error {
	if strings.TrimSpace(event.ID) == "" {
		event.ID = NewID("runevt")
	}
	if event.ObservedAt.IsZero() {
		event.ObservedAt = time.Now()
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now()
	}
	if strings.TrimSpace(event.Source) == "" {
		event.Source = "tracker"
	}
	if err := tx.Create(&event).Error; err != nil {
		return err
	}
	return trimJobRunEventHistory(tx, event.JobRunID, maxJobRunEventHistory)
}

func trimJobRunEventHistory(tx *gorm.DB, jobRunID string, keep int) error {
	if strings.TrimSpace(jobRunID) == "" || keep <= 0 {
		return nil
	}

	var staleIDs []string
	if err := tx.Model(&domain.JobRunEvent{}).
		Where("job_run_id = ?", jobRunID).
		Order("observed_at desc").
		Order("created_at desc").
		Offset(keep).
		Pluck("id", &staleIDs).Error; err != nil {
		return err
	}
	if len(staleIDs) == 0 {
		return nil
	}
	return tx.Delete(&domain.JobRunEvent{}, "id IN ?", staleIDs).Error
}

func (r *Repository) AttachJobRunEvents(tenantID string, runs []domain.JobRun, limit int) ([]domain.JobRun, error) {
	if len(runs) == 0 {
		return runs, nil
	}
	if limit <= 0 {
		limit = maxJobRunEventHistory
	}

	runIDs := make([]string, 0, len(runs))
	indexByRunID := make(map[string]int, len(runs))
	for index, run := range runs {
		if strings.TrimSpace(run.ID) == "" {
			continue
		}
		runIDs = append(runIDs, run.ID)
		indexByRunID[run.ID] = index
	}
	if len(runIDs) == 0 {
		return runs, nil
	}

	var events []domain.JobRunEvent
	if err := applyResourceScope(r.db.Model(&domain.JobRunEvent{}), tenantID).
		Where("job_run_id IN ?", runIDs).
		Order("job_run_id asc").
		Order("observed_at asc").
		Order("created_at asc").
		Find(&events).Error; err != nil {
		return nil, err
	}

	for _, event := range events {
		index, exists := indexByRunID[event.JobRunID]
		if !exists || len(runs[index].Events) >= limit {
			continue
		}
		runs[index].Events = append(runs[index].Events, event)
	}
	return runs, nil
}

func inferJobRunEventSource(run domain.JobRun) string {
	switch {
	case strings.HasPrefix(strings.TrimSpace(run.RunKey), "offline:"):
		return "offline"
	case strings.TrimSpace(run.FlinkJobID) != "":
		return "flink"
	case strings.TrimSpace(run.KubernetesJobName) != "":
		return "cronjob"
	case strings.HasPrefix(strings.TrimSpace(run.RunKey), "manual:"):
		return "manual_release"
	default:
		return "tracker"
	}
}

func jobRunEventObservedAt(run domain.JobRun) time.Time {
	if !run.UpdatedAt.IsZero() {
		return run.UpdatedAt
	}
	if run.FinishedAt != nil && !run.FinishedAt.IsZero() {
		return *run.FinishedAt
	}
	if run.StartedAt != nil && !run.StartedAt.IsZero() {
		return *run.StartedAt
	}
	if !run.TriggeredAt.IsZero() {
		return run.TriggeredAt
	}
	return time.Now()
}

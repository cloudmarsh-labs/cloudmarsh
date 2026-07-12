package store

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

var ErrBackfillSensorClaimLost = errors.New("backfill sensor claim lost")

type BackfillSensorListFilter struct {
	Query  string
	Status domain.BackfillSensorStatus
}

type BackfillTriggerTarget struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (r *Repository) ListActiveBackfillSensors(limit int) ([]domain.BackfillSensorRule, error) {
	if limit <= 0 {
		limit = 100
	}
	runnableStatuses := []domain.BackfillSensorStatus{
		domain.BackfillSensorStatusActive,
		domain.BackfillSensorStatusError,
	}
	var rules []domain.BackfillSensorRule
	if err := r.db.Model(&domain.BackfillSensorRule{}).
		Where("status IN ?", runnableStatuses).
		Where("(scan_claim_until IS NULL OR scan_claim_until <= NOW())").
		Where("(last_scan_at IS NULL OR last_scan_at <= NOW() - (scan_interval_seconds * INTERVAL '1 second'))").
		Order("last_scan_at asc nulls first, updated_at asc").
		Limit(limit).
		Find(&rules).Error; err != nil {
		return nil, err
	}
	return rules, nil
}

func (r *Repository) ListBackfillSensors(tenantID string, page int, pageSize int, filter BackfillSensorListFilter) ([]domain.BackfillSensorRule, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	query := applyBackfillSensorFilter(applyResourceScope(r.db.Model(&domain.BackfillSensorRule{}), tenantID), filter)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rules []domain.BackfillSensorRule
	if err := applyBackfillSensorFilter(applyResourceScope(r.db.Model(&domain.BackfillSensorRule{}), tenantID), filter).
		Select(
			"id",
			"name",
			"catalog",
			"database_name",
			"table_name",
			"time_field",
			"granularity",
			"range_type",
			"recent_window_count",
			"specific_time_values",
			"time_range_start",
			"time_range_end",
			"trigger_type",
			"trigger_target_id",
			"trigger_target_name",
			"status",
			"last_scan_at",
			"last_event_at",
			"last_result",
			"event_count",
			"scan_interval_value",
			"scan_interval_unit",
			"scan_interval_seconds",
		).
		Order("updated_at desc").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&rules).Error; err != nil {
		return nil, 0, err
	}
	return rules, total, nil
}

func (r *Repository) ListBackfillSensorsForScheduleSync() ([]domain.BackfillSensorRule, error) {
	var rules []domain.BackfillSensorRule
	if err := r.db.Model(&domain.BackfillSensorRule{}).
		Select(
			"id",
			"tenant_id",
			"name",
			"status",
			"scan_interval_value",
			"scan_interval_unit",
			"scan_interval_seconds",
		).
		Order("created_at asc").
		Find(&rules).Error; err != nil {
		return nil, err
	}
	return rules, nil
}

func (r *Repository) GetBackfillSensor(tenantID, id string) (domain.BackfillSensorRule, error) {
	var rule domain.BackfillSensorRule
	if err := applyResourceScope(r.db.Model(&domain.BackfillSensorRule{}), tenantID).
		First(&rule, "id = ?", id).Error; err != nil {
		return domain.BackfillSensorRule{}, normalizeNotFound(err, "backfill sensor")
	}
	return rule, nil
}

func (r *Repository) CreateBackfillSensor(rule domain.BackfillSensorRule) (domain.BackfillSensorRule, error) {
	if err := r.db.Create(&rule).Error; err != nil {
		return domain.BackfillSensorRule{}, err
	}
	return rule, nil
}

func (r *Repository) UpdateBackfillSensor(rule domain.BackfillSensorRule) error {
	return normalizeNotFound(r.db.Save(&rule).Error, "backfill sensor")
}

func (r *Repository) AddBackfillSensorEvent(event domain.BackfillSensorEvent) (domain.BackfillSensorEvent, error) {
	if err := r.db.Create(&event).Error; err != nil {
		return domain.BackfillSensorEvent{}, err
	}
	return event, nil
}

func (r *Repository) ListBackfillSensorEvents(tenantID, sensorID string, ruleVersion int, page int, pageSize int) ([]domain.BackfillSensorEvent, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	query := applyResourceScope(r.db.Model(&domain.BackfillSensorEvent{}), tenantID).
		Where("sensor_id = ? AND rule_version = ?", sensorID, ruleVersion)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var events []domain.BackfillSensorEvent
	if err := query.
		Select(
			"id",
			"time_field",
			"granularity",
			"time_bucket_value",
			"snapshot_id",
			"operation",
			"trigger_type",
			"trigger_target_id",
			"trigger_target_name",
			"status",
			"run_id",
			"summary",
			"runtime_variables",
			"happened_at",
		).
		Order("happened_at desc, created_at desc").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&events).Error; err != nil {
		return nil, 0, err
	}
	return events, total, nil
}

func (r *Repository) GetBackfillSensorEventByKey(tenantID, sensorID string, ruleVersion int, snapshotID, bucketValue string) (domain.BackfillSensorEvent, error) {
	var event domain.BackfillSensorEvent
	if err := applyResourceScope(r.db.Model(&domain.BackfillSensorEvent{}), tenantID).
		Where("sensor_id = ? AND rule_version = ? AND snapshot_id = ? AND time_bucket_value = ?", sensorID, ruleVersion, snapshotID, bucketValue).
		First(&event).Error; err != nil {
		return domain.BackfillSensorEvent{}, normalizeNotFound(err, "backfill sensor event")
	}
	return event, nil
}

func (r *Repository) GetBackfillSensorOffset(tenantID, sensorID string) (domain.BackfillSensorOffset, error) {
	var offset domain.BackfillSensorOffset
	if err := applyResourceScope(r.db.Model(&domain.BackfillSensorOffset{}), tenantID).
		First(&offset, "sensor_id = ?", sensorID).Error; err != nil {
		return domain.BackfillSensorOffset{}, normalizeNotFound(err, "backfill sensor offset")
	}
	return offset, nil
}

func (r *Repository) SaveBackfillSensorOffset(offset domain.BackfillSensorOffset) error {
	return r.db.Save(&offset).Error
}

func (r *Repository) ClaimBackfillSensorScan(tenantID, sensorID, token string, now, claimUntil time.Time, requireDue bool) (bool, error) {
	updates := map[string]any{
		"scan_claim_token": token,
		"scan_claim_until": claimUntil,
	}
	query := applyResourceScope(r.db.Model(&domain.BackfillSensorRule{}), tenantID).
		Where("id = ?", sensorID).
		Where("(scan_claim_until IS NULL OR scan_claim_until <= ?)", now)
	if requireDue {
		runnableStatuses := []domain.BackfillSensorStatus{
			domain.BackfillSensorStatusActive,
			domain.BackfillSensorStatusError,
		}
		query = query.
			Where("status IN ?", runnableStatuses).
			Where("(last_scan_at IS NULL OR last_scan_at + (scan_interval_seconds * INTERVAL '1 second') <= ?)", now)
	}
	result := query.UpdateColumns(updates)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

func (r *Repository) ReleaseBackfillSensorScan(tenantID, sensorID, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}
	return applyResourceScope(r.db.Model(&domain.BackfillSensorRule{}), tenantID).
		Where("id = ? AND scan_claim_token = ?", sensorID, token).
		UpdateColumns(map[string]any{
			"scan_claim_token": "",
			"scan_claim_until": nil,
		}).Error
}

func (r *Repository) RenewBackfillSensorScan(tenantID, sensorID, token string, claimUntil time.Time) (bool, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return false, nil
	}
	result := applyResourceScope(r.db.Model(&domain.BackfillSensorRule{}), tenantID).
		Where("id = ? AND scan_claim_token = ?", sensorID, token).
		UpdateColumns(map[string]any{
			"scan_claim_until": claimUntil,
		})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

func (r *Repository) AddBackfillSensorTriggerRun(run domain.BackfillSensorTriggerRun) (domain.BackfillSensorTriggerRun, error) {
	if err := r.db.Create(&run).Error; err != nil {
		return domain.BackfillSensorTriggerRun{}, err
	}
	return run, nil
}

func (r *Repository) RecordBackfillSensorPendingEvent(
	tenantID string,
	rule domain.BackfillSensorRule,
	claimToken string,
	event domain.BackfillSensorEvent,
) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := updateBackfillSensorRuleWithClaim(tx, tenantID, rule, claimToken, map[string]any{
			"last_event_at": event.HappenedAt,
			"last_result":   event.Summary,
			"event_count":   gorm.Expr("event_count + 1"),
			"updated_at":    time.Now(),
		}); err != nil {
			return err
		}
		if err := tx.Create(&event).Error; err != nil {
			return err
		}
		return nil
	})
}

func (r *Repository) RetryBackfillSensorPendingEvent(
	tenantID string,
	rule domain.BackfillSensorRule,
	claimToken string,
	existing domain.BackfillSensorEvent,
	event domain.BackfillSensorEvent,
) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := updateBackfillSensorRuleWithClaim(tx, tenantID, rule, claimToken, map[string]any{
			"last_event_at": event.HappenedAt,
			"last_result":   event.Summary,
			"updated_at":    time.Now(),
		}); err != nil {
			return err
		}
		if err := applyResourceScope(tx.Model(&domain.BackfillSensorEvent{}), tenantID).
			Where("id = ?", existing.ID).
			Updates(map[string]any{
				"status":      event.Status,
				"run_id":      "",
				"summary":     event.Summary,
				"happened_at": event.HappenedAt,
				"updated_at":  time.Now(),
				"operation":   event.Operation,
			}).Error; err != nil {
			return err
		}
		return nil
	})
}

func (r *Repository) ListBackfillSensorTriggerRunsByEventID(tenantID, eventID string) ([]domain.BackfillSensorTriggerRun, error) {
	var runs []domain.BackfillSensorTriggerRun
	if err := applyResourceScope(r.db.Model(&domain.BackfillSensorTriggerRun{}), tenantID).
		Where("event_id = ?", eventID).
		Order("created_at asc").
		Find(&runs).Error; err != nil {
		return nil, err
	}
	return runs, nil
}

func (r *Repository) ListBackfillJobTargets(tenantID string, page int, pageSize int, query string) ([]BackfillTriggerTarget, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	db := applyManualBackfillJobTargetFilter(applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID), query)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []BackfillTriggerTarget
	if err := applyManualBackfillJobTargetFilter(applyResourceScope(r.db.Model(&domain.SyncJob{}), tenantID), query).
		Select("id, name").
		Order("updated_at desc").
		Order("id desc").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *Repository) ListBackfillDAGTargets(tenantID string, page int, pageSize int, query string) ([]BackfillTriggerTarget, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	db := applyBackfillSensorDAGTargetFilter(applyResourceScope(r.db.Model(&domain.DAGWorkflow{}), tenantID), query)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []BackfillTriggerTarget
	if err := applyBackfillSensorDAGTargetFilter(applyResourceScope(r.db.Model(&domain.DAGWorkflow{}), tenantID), query).
		Select("id, name").
		Order("updated_at desc").
		Order("id desc").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *Repository) TouchBackfillSensorAfterRun(
	tenantID string,
	rule domain.BackfillSensorRule,
	claimToken string,
	event domain.BackfillSensorEvent,
) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := updateBackfillSensorRuleWithClaim(tx, tenantID, rule, claimToken, map[string]any{
			"last_scan_at":  event.HappenedAt,
			"last_event_at": event.HappenedAt,
			"last_result":   event.Summary,
			"event_count":   gorm.Expr("event_count + 1"),
			"updated_at":    time.Now(),
		}); err != nil {
			return err
		}
		if err := tx.Create(&event).Error; err != nil {
			return err
		}
		return nil
	})
}

func (r *Repository) RecordBackfillSensorTriggerOutcome(
	tenantID string,
	rule domain.BackfillSensorRule,
	claimToken string,
	event domain.BackfillSensorEvent,
	run domain.BackfillSensorTriggerRun,
	offset *domain.BackfillSensorOffset,
) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := updateBackfillSensorRuleWithClaim(tx, tenantID, rule, claimToken, map[string]any{
			"last_scan_at":  event.HappenedAt,
			"last_event_at": event.HappenedAt,
			"last_result":   run.Summary,
			"event_count":   gorm.Expr("event_count + 1"),
			"updated_at":    time.Now(),
		}); err != nil {
			return err
		}
		if err := tx.Create(&event).Error; err != nil {
			return err
		}
		run.EventID = event.ID
		if err := tx.Create(&run).Error; err != nil {
			return err
		}
		if offset != nil {
			if err := tx.Save(offset).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repository) RetryBackfillSensorTriggerOutcome(
	tenantID string,
	rule domain.BackfillSensorRule,
	claimToken string,
	existing domain.BackfillSensorEvent,
	event domain.BackfillSensorEvent,
	run domain.BackfillSensorTriggerRun,
	offset *domain.BackfillSensorOffset,
) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := updateBackfillSensorRuleWithClaim(tx, tenantID, rule, claimToken, map[string]any{
			"last_scan_at":  event.HappenedAt,
			"last_event_at": event.HappenedAt,
			"last_result":   run.Summary,
			"updated_at":    time.Now(),
		}); err != nil {
			return err
		}
		run.EventID = existing.ID
		if err := tx.Create(&run).Error; err != nil {
			return err
		}
		if offset != nil {
			if err := tx.Save(offset).Error; err != nil {
				return err
			}
		}
		if err := applyResourceScope(tx.Model(&domain.BackfillSensorEvent{}), tenantID).
			Where("id = ?", existing.ID).
			Updates(map[string]any{
				"status":            event.Status,
				"run_id":            run.ID,
				"summary":           event.Summary,
				"runtime_variables": event.RuntimeVariables,
				"happened_at":       event.HappenedAt,
				"updated_at":        time.Now(),
				"operation":         event.Operation,
			}).Error; err != nil {
			return err
		}
		return nil
	})
}

func (r *Repository) TouchBackfillSensorScan(
	tenantID,
	sensorID,
	token string,
	expectedVersion int,
	scannedAt time.Time,
	lastResult string,
	eventAt *time.Time,
	status *domain.BackfillSensorStatus,
	offset *domain.BackfillSensorOffset,
) (bool, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return false, nil
	}
	if expectedVersion < 1 {
		expectedVersion = 1
	}
	updated := false
	err := r.db.Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{
			"last_scan_at": scannedAt,
			"last_result":  strings.TrimSpace(lastResult),
			"updated_at":   time.Now(),
		}
		if eventAt != nil {
			updates["last_event_at"] = *eventAt
		}
		if status != nil {
			updates["status"] = *status
		}
		query := applyResourceScope(tx.Model(&domain.BackfillSensorRule{}), tenantID).
			Where("id = ? AND scan_claim_token = ? AND version = ?", sensorID, token, expectedVersion)
		result := query.Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return nil
		}
		if offset != nil {
			if err := tx.Save(offset).Error; err != nil {
				return err
			}
		}
		updated = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return updated, nil
}

func updateBackfillSensorRuleWithClaim(
	tx *gorm.DB,
	tenantID string,
	rule domain.BackfillSensorRule,
	claimToken string,
	updates map[string]any,
) error {
	claimToken = strings.TrimSpace(claimToken)
	if claimToken == "" {
		return ErrBackfillSensorClaimLost
	}
	expectedVersion := rule.Version
	if expectedVersion < 1 {
		expectedVersion = 1
	}
	result := applyResourceScope(tx.Model(&domain.BackfillSensorRule{}), tenantID).
		Where("id = ? AND version = ? AND scan_claim_token = ?", rule.ID, expectedVersion, claimToken).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrBackfillSensorClaimLost
	}
	return nil
}

func applyBackfillSensorFilter(db *gorm.DB, filter BackfillSensorListFilter) *gorm.DB {
	keyword := strings.TrimSpace(filter.Query)
	if keyword != "" {
		like := "%" + keyword + "%"
		db = db.Where(
			`(name ILIKE ? OR catalog ILIKE ? OR database_name ILIKE ? OR table_name ILIKE ? OR time_field ILIKE ? OR trigger_target_name ILIKE ? OR trigger_target_id ILIKE ? OR last_result ILIKE ?)`,
			like, like, like, like, like, like, like, like,
		)
	}
	if filter.Status != "" {
		db = db.Where("status = ?", filter.Status)
	}
	return db
}

func applyBackfillSensorDAGTargetFilter(db *gorm.DB, query string) *gorm.DB {
	return applyManualBackfillDAGTargetFilter(db, query)
}

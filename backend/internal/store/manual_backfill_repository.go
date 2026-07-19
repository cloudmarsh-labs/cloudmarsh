package store

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lakehouse-platform/backend/internal/domain"
)

var (
	ErrManualBackfillClaimLost           = errors.New("补数实例 claim 已失效")
	ErrManualBackfillIdempotencyConflict = errors.New("补数请求幂等键已用于不同请求")
	ErrManualBackfillBatchNotCancelable  = errors.New("补数批次当前状态不可取消")
)

type ManualBackfillListFilter struct {
	Status     domain.ManualBackfillBatchStatus
	TargetType domain.ManualBackfillTargetType
	Query      string
}

func (r *Repository) CreateManualBackfillBatch(batch domain.ManualBackfillBatch, instances []domain.ManualBackfillInstance) (domain.ManualBackfillBatch, error) {
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if strings.TrimSpace(batch.IdempotencyKey) != "" {
			if err := lockManualBackfillIdempotency(tx, batch); err != nil {
				return err
			}
			existing, found, err := findManualBackfillBatchByIdempotency(tx, batch)
			if err != nil {
				return err
			}
			if found {
				if existing.RequestFingerprint != batch.RequestFingerprint {
					return ErrManualBackfillIdempotencyConflict
				}
				batch = existing
				return nil
			}
		}
		if err := tx.Create(&batch).Error; err != nil {
			return err
		}
		if len(instances) == 0 {
			return errors.New("补数批次至少需要一个实例")
		}
		return tx.Create(&instances).Error
	})
	if err != nil {
		return domain.ManualBackfillBatch{}, err
	}
	return batch, nil
}

func lockManualBackfillIdempotency(tx *gorm.DB, batch domain.ManualBackfillBatch) error {
	if tx.Dialector.Name() != "postgres" {
		return nil
	}
	digest := sha256.Sum256([]byte(batch.TenantID + "\x00" + string(batch.ResourceScope) + "\x00" + batch.IdempotencyKey))
	lockKey := int64(binary.BigEndian.Uint64(digest[:8]) & (uint64(1)<<63 - 1))
	return tx.Exec("SELECT pg_advisory_xact_lock(?)", lockKey).Error
}

func findManualBackfillBatchByIdempotency(
	tx *gorm.DB,
	batch domain.ManualBackfillBatch,
) (domain.ManualBackfillBatch, bool, error) {
	var existing domain.ManualBackfillBatch
	err := tx.Model(&domain.ManualBackfillBatch{}).
		Where("tenant_id = ? AND resource_scope = ? AND idempotency_key = ?",
			batch.TenantID,
			batch.ResourceScope,
			batch.IdempotencyKey,
		).
		First(&existing).Error
	if err == nil {
		return existing, true, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ManualBackfillBatch{}, false, nil
	}
	return domain.ManualBackfillBatch{}, false, err
}

func (r *Repository) GetManualBackfillBatch(tenantID, id string) (domain.ManualBackfillBatch, error) {
	var batch domain.ManualBackfillBatch
	if err := applyResourceScope(r.db.Model(&domain.ManualBackfillBatch{}), tenantID).
		First(&batch, "id = ?", id).Error; err != nil {
		return domain.ManualBackfillBatch{}, normalizeNotFound(err, "manual backfill batch")
	}
	return batch, nil
}

func (r *Repository) ListManualBackfillBatches(
	tenantID string,
	page int,
	pageSize int,
	filter ManualBackfillListFilter,
) ([]domain.ManualBackfillBatch, int64, error) {
	base := applyManualBackfillBatchFilter(
		applyResourceScope(r.db.Model(&domain.ManualBackfillBatch{}), tenantID),
		filter,
	)
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var batches []domain.ManualBackfillBatch
	if err := applyManualBackfillBatchFilter(
		applyResourceScope(r.db.Model(&domain.ManualBackfillBatch{}), tenantID),
		filter,
	).
		Omit("target_snapshot", "shared_variables").
		Order("created_at DESC, id DESC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&batches).Error; err != nil {
		return nil, 0, err
	}
	return batches, total, nil
}

func applyManualBackfillBatchFilter(db *gorm.DB, filter ManualBackfillListFilter) *gorm.DB {
	if filter.Status != "" {
		db = db.Where("status = ?", filter.Status)
	}
	if filter.TargetType != "" {
		db = db.Where("target_type = ?", filter.TargetType)
	}
	if query := strings.TrimSpace(filter.Query); query != "" {
		like := "%" + query + "%"
		db = db.Where("(id ILIKE ? OR target_id ILIKE ? OR target_name ILIKE ? OR target_label ILIKE ?)", like, like, like, like)
	}
	return db
}

func (r *Repository) ListManualBackfillInstances(tenantID, batchID string) ([]domain.ManualBackfillInstance, error) {
	var instances []domain.ManualBackfillInstance
	if err := applyResourceScope(r.db.Model(&domain.ManualBackfillInstance{}), tenantID).
		Where("batch_id = ?", batchID).
		Order("sequence ASC").
		Find(&instances).Error; err != nil {
		return nil, err
	}
	return instances, nil
}

func (r *Repository) GetManualBackfillInstance(id string) (*domain.ManualBackfillInstance, error) {
	var instance domain.ManualBackfillInstance
	if err := r.db.Model(&domain.ManualBackfillInstance{}).First(&instance, "id = ?", strings.TrimSpace(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &instance, nil
}

func (r *Repository) ManualBackfillSinglePartitionValues(
	tenantID string,
	batchIDs []string,
) (map[string]string, error) {
	result := make(map[string]string)
	if len(batchIDs) == 0 {
		return result, nil
	}

	type partitionRow struct {
		BatchID        string `gorm:"column:batch_id"`
		PartitionValue string `gorm:"column:partition_value"`
	}
	var rows []partitionRow
	if err := applyResourceScope(r.db.Model(&domain.ManualBackfillInstance{}), tenantID).
		Select("batch_id", "partition_value").
		Where("batch_id IN ? AND sequence = ?", batchIDs, 1).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.BatchID] = row.PartitionValue
	}
	return result, nil
}

func (r *Repository) ListActiveManualBackfillBatchIDs(limit int) ([]string, error) {
	if limit < 1 {
		limit = 50
	}
	var ids []string
	if err := r.db.Model(&domain.ManualBackfillBatch{}).
		Where("status IN ?", []domain.ManualBackfillBatchStatus{
			domain.ManualBackfillBatchQueued,
			domain.ManualBackfillBatchRunning,
		}).
		Order("updated_at ASC, id ASC").
		Limit(limit).
		Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *Repository) ListActiveManualBackfillBatchIDsAfterID(afterID string, limit int) ([]string, error) {
	if limit < 1 {
		limit = 100
	}
	query := r.db.Model(&domain.ManualBackfillBatch{}).
		Where("status IN ?", []domain.ManualBackfillBatchStatus{
			domain.ManualBackfillBatchQueued,
			domain.ManualBackfillBatchRunning,
		})
	if strings.TrimSpace(afterID) != "" {
		query = query.Where("id > ?", afterID)
	}

	var ids []string
	if err := query.Order("id ASC").Limit(limit).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *Repository) ListRunningManualBackfillInstanceIDsAfterID(afterID string, limit int) ([]string, error) {
	if limit < 1 {
		limit = 100
	}
	query := r.db.Model(&domain.ManualBackfillInstance{}).
		Where("status = ?", domain.ManualBackfillInstanceRunning)
	if strings.TrimSpace(afterID) != "" {
		query = query.Where("id > ?", afterID)
	}

	var ids []string
	if err := query.Order("id ASC").Limit(limit).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *Repository) ListRunningManualBackfillInstanceIDsForJob(jobID string) ([]string, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return nil, nil
	}
	dagRunsForJob := r.db.Model(&domain.DAGNodeRun{}).
		Select("dag_run_id").
		Where("job_id = ?", jobID)

	var ids []string
	if err := r.db.Model(&domain.ManualBackfillInstance{}).
		Distinct("id").
		Where("status = ?", domain.ManualBackfillInstanceRunning).
		Where("clone_job_id = ? OR dag_run_id IN (?)", jobID, dagRunsForJob).
		Order("id ASC").
		Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *Repository) ListRunningManualBackfillInstanceIDsForDAGRun(dagRunID string) ([]string, error) {
	dagRunID = strings.TrimSpace(dagRunID)
	if dagRunID == "" {
		return nil, nil
	}
	var ids []string
	if err := r.db.Model(&domain.ManualBackfillInstance{}).
		Where("status = ? AND dag_run_id = ?", domain.ManualBackfillInstanceRunning, dagRunID).
		Order("id ASC").
		Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *Repository) CancelManualBackfillBatch(
	tenantID string,
	batchID string,
) (domain.ManualBackfillBatch, []domain.ManualBackfillInstance, error) {
	var batch domain.ManualBackfillBatch
	var instances []domain.ManualBackfillInstance
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := applyResourceScope(tx.Model(&domain.ManualBackfillBatch{}), tenantID).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&batch, "id = ?", batchID).Error; err != nil {
			return normalizeNotFound(err, "manual backfill batch")
		}
		if batch.Status == domain.ManualBackfillBatchSuccess || batch.Status == domain.ManualBackfillBatchFailed {
			return ErrManualBackfillBatchNotCancelable
		}

		if err := applyResourceScope(tx.Model(&domain.ManualBackfillInstance{}), tenantID).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("batch_id = ?", batch.ID).
			Order("sequence ASC").
			Find(&instances).Error; err != nil {
			return err
		}
		if err := tx.Model(&domain.ManualBackfillInstance{}).
			Where("batch_id = ? AND status IN ?", batch.ID, []domain.ManualBackfillInstanceStatus{
				domain.ManualBackfillInstanceQueued,
				domain.ManualBackfillInstanceDispatching,
				domain.ManualBackfillInstanceRunning,
			}).
			Updates(map[string]any{
				"status":       domain.ManualBackfillInstanceCanceled,
				"claim_token":  "",
				"claim_until":  nil,
				"next_poll_at": nil,
				"finished_at":  gorm.Expr("COALESCE(finished_at, NOW())"),
				"updated_at":   gorm.Expr("NOW()"),
			}).Error; err != nil {
			return err
		}

		values, err := loadManualBackfillInstanceCounts(tx, batch.ID)
		if err != nil {
			return err
		}
		if err := tx.Model(&domain.ManualBackfillBatch{}).Where("id = ?", batch.ID).Updates(map[string]any{
			"status":          domain.ManualBackfillBatchCanceled,
			"queued_count":    values.Queued,
			"running_count":   values.Dispatching + values.Running,
			"success_count":   values.Success,
			"failed_count":    values.Failed,
			"canceled_count":  values.Canceled,
			"completed_count": values.Success + values.Failed + values.Canceled,
			"finished_at":     gorm.Expr("COALESCE(finished_at, NOW())"),
			"updated_at":      gorm.Expr("NOW()"),
		}).Error; err != nil {
			return err
		}
		if err := tx.First(&batch, "id = ?", batch.ID).Error; err != nil {
			return err
		}
		return applyResourceScope(tx.Model(&domain.ManualBackfillInstance{}), tenantID).
			Where("batch_id = ?", batch.ID).
			Order("sequence ASC").
			Find(&instances).Error
	})
	return batch, instances, err
}

func (r *Repository) ClaimManualBackfillDispatches(batchID, claimToken string, leaseSeconds int) ([]domain.ManualBackfillInstance, error) {
	if leaseSeconds < 1 {
		leaseSeconds = 60
	}
	claimed := []domain.ManualBackfillInstance{}
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var batch domain.ManualBackfillBatch
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&batch, "id = ?", batchID).Error; err != nil {
			return err
		}
		if batch.Status == domain.ManualBackfillBatchSuccess ||
			batch.Status == domain.ManualBackfillBatchFailed ||
			batch.Status == domain.ManualBackfillBatchCanceled {
			return nil
		}

		var active int64
		if err := tx.Model(&domain.ManualBackfillInstance{}).
			Where("batch_id = ?", batchID).
			Where("status = ? OR (status = ? AND claim_until >= NOW())",
				domain.ManualBackfillInstanceRunning,
				domain.ManualBackfillInstanceDispatching,
			).
			Count(&active).Error; err != nil {
			return err
		}
		slots := batch.Concurrency - int(active)
		if slots <= 0 {
			return nil
		}

		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("batch_id = ?", batchID).
			Where("status = ? OR (status = ? AND (claim_until IS NULL OR claim_until < NOW()))",
				domain.ManualBackfillInstanceQueued,
				domain.ManualBackfillInstanceDispatching,
			).
			Order("sequence ASC").
			Limit(slots).
			Find(&claimed).Error; err != nil {
			return err
		}
		if len(claimed) == 0 {
			return nil
		}

		ids := make([]string, 0, len(claimed))
		for index := range claimed {
			ids = append(ids, claimed[index].ID)
			claimed[index].Status = domain.ManualBackfillInstanceDispatching
			claimed[index].ClaimToken = claimToken
			if claimed[index].Attempt == 0 {
				claimed[index].Attempt = 1
			}
		}
		updates := map[string]any{
			"status":      domain.ManualBackfillInstanceDispatching,
			"claim_token": claimToken,
			"claim_until": gorm.Expr("NOW() + (? * INTERVAL '1 second')", leaseSeconds),
			"attempt":     gorm.Expr("CASE WHEN status = 'queued' THEN attempt + 1 ELSE attempt END"),
			"updated_at":  gorm.Expr("NOW()"),
		}
		if err := tx.Model(&domain.ManualBackfillInstance{}).Where("id IN ?", ids).Updates(updates).Error; err != nil {
			return err
		}
		batchUpdates := map[string]any{
			"status":     domain.ManualBackfillBatchRunning,
			"started_at": gorm.Expr("COALESCE(started_at, NOW())"),
			"updated_at": gorm.Expr("NOW()"),
		}
		return tx.Model(&domain.ManualBackfillBatch{}).Where("id = ?", batchID).Updates(batchUpdates).Error
	})
	return claimed, err
}

func (r *Repository) DeferManualBackfillDispatch(instanceID, claimToken string, retryAfter time.Duration) error {
	result := r.db.Model(&domain.ManualBackfillInstance{}).
		Where("id = ? AND status = ? AND claim_token = ?", instanceID, domain.ManualBackfillInstanceDispatching, claimToken).
		Updates(map[string]any{
			"claim_token": "",
			"claim_until": gorm.Expr("NOW() + (? * INTERVAL '1 second')", durationSeconds(retryAfter)),
			"updated_at":  gorm.Expr("NOW()"),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrManualBackfillClaimLost
	}
	return nil
}

func (r *Repository) BindManualBackfillInstanceRun(
	instanceID string,
	claimToken string,
	cloneJobID string,
	cloneDAGID string,
	jobRunID string,
	dagRunID string,
	pollAfter time.Duration,
) error {
	result := r.db.Model(&domain.ManualBackfillInstance{}).
		Where("id = ? AND status = ? AND claim_token = ?", instanceID, domain.ManualBackfillInstanceDispatching, claimToken).
		Updates(map[string]any{
			"status":        domain.ManualBackfillInstanceRunning,
			"clone_job_id":  cloneJobID,
			"clone_dag_id":  cloneDAGID,
			"job_run_id":    jobRunID,
			"dag_run_id":    dagRunID,
			"claim_token":   "",
			"claim_until":   nil,
			"next_poll_at":  gorm.Expr("NOW() + (? * INTERVAL '1 second')", durationSeconds(pollAfter)),
			"error_summary": "",
			"started_at":    gorm.Expr("COALESCE(started_at, NOW())"),
			"updated_at":    gorm.Expr("NOW()"),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrManualBackfillClaimLost
	}
	return nil
}

func (r *Repository) ClaimManualBackfillRunning(claimToken string, limit int, leaseSeconds int) ([]domain.ManualBackfillInstance, error) {
	if limit < 1 {
		limit = 100
	}
	if leaseSeconds < 1 {
		leaseSeconds = 60
	}
	claimed := []domain.ManualBackfillInstance{}
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("status = ?", domain.ManualBackfillInstanceRunning).
			Where("(claim_until IS NULL OR claim_until < NOW())").
			Where("(next_poll_at IS NULL OR next_poll_at <= NOW())").
			Order("next_poll_at ASC NULLS FIRST, updated_at ASC, id ASC").
			Limit(limit).
			Find(&claimed).Error; err != nil {
			return err
		}
		if len(claimed) == 0 {
			return nil
		}
		ids := make([]string, 0, len(claimed))
		for index := range claimed {
			ids = append(ids, claimed[index].ID)
			claimed[index].ClaimToken = claimToken
		}
		return tx.Model(&domain.ManualBackfillInstance{}).
			Where("id IN ?", ids).
			Updates(map[string]any{
				"claim_token": claimToken,
				"claim_until": gorm.Expr("NOW() + (? * INTERVAL '1 second')", leaseSeconds),
				"updated_at":  gorm.Expr("NOW()"),
			}).Error
	})
	return claimed, err
}

func (r *Repository) ClaimManualBackfillRunningForJob(
	jobID string,
	claimToken string,
	limit int,
	leaseSeconds int,
) ([]domain.ManualBackfillInstance, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return nil, nil
	}
	if limit < 1 {
		limit = 100
	}
	if leaseSeconds < 1 {
		leaseSeconds = 60
	}
	claimed := []domain.ManualBackfillInstance{}
	err := r.db.Transaction(func(tx *gorm.DB) error {
		dagRunsForJob := tx.Model(&domain.DAGNodeRun{}).
			Select("dag_run_id").
			Where("job_id = ?", jobID)
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("status = ?", domain.ManualBackfillInstanceRunning).
			Where("claim_until IS NULL OR claim_until < NOW()").
			Where("clone_job_id = ? OR dag_run_id IN (?)", jobID, dagRunsForJob).
			Order("updated_at ASC, id ASC").
			Limit(limit).
			Find(&claimed).Error; err != nil {
			return err
		}
		if len(claimed) == 0 {
			return nil
		}
		ids := make([]string, 0, len(claimed))
		for index := range claimed {
			ids = append(ids, claimed[index].ID)
			claimed[index].ClaimToken = claimToken
		}
		return tx.Model(&domain.ManualBackfillInstance{}).
			Where("id IN ?", ids).
			Updates(map[string]any{
				"claim_token": claimToken,
				"claim_until": gorm.Expr("NOW() + (? * INTERVAL '1 second')", leaseSeconds),
				"updated_at":  gorm.Expr("NOW()"),
			}).Error
	})
	return claimed, err
}

func (r *Repository) ClaimManualBackfillRunningByID(
	instanceID string,
	claimToken string,
	leaseSeconds int,
) (domain.ManualBackfillInstance, bool, error) {
	if leaseSeconds < 1 {
		leaseSeconds = 60
	}
	result := r.db.Model(&domain.ManualBackfillInstance{}).
		Where("id = ? AND status = ?", strings.TrimSpace(instanceID), domain.ManualBackfillInstanceRunning).
		Where("claim_until IS NULL OR claim_until < NOW()").
		Updates(map[string]any{
			"claim_token": claimToken,
			"claim_until": gorm.Expr("NOW() + (? * INTERVAL '1 second')", leaseSeconds),
			"updated_at":  gorm.Expr("NOW()"),
		})
	if result.Error != nil {
		return domain.ManualBackfillInstance{}, false, result.Error
	}
	if result.RowsAffected == 0 {
		return domain.ManualBackfillInstance{}, false, nil
	}

	var instance domain.ManualBackfillInstance
	if err := r.db.First(&instance, "id = ?", strings.TrimSpace(instanceID)).Error; err != nil {
		return domain.ManualBackfillInstance{}, false, err
	}
	return instance, true, nil
}

func (r *Repository) DeferManualBackfillInstancePoll(instanceID, claimToken string, pollAfter time.Duration) error {
	result := r.db.Model(&domain.ManualBackfillInstance{}).
		Where("id = ? AND status = ? AND claim_token = ?", instanceID, domain.ManualBackfillInstanceRunning, claimToken).
		Updates(map[string]any{
			"claim_token":  "",
			"claim_until":  nil,
			"next_poll_at": gorm.Expr("NOW() + (? * INTERVAL '1 second')", durationSeconds(pollAfter)),
			"updated_at":   gorm.Expr("NOW()"),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrManualBackfillClaimLost
	}
	return nil
}

func (r *Repository) ResetClaimedManualBackfillInstanceForRetry(
	instanceID string,
	claimToken string,
	errorSummary string,
) (domain.ManualBackfillBatch, bool, error) {
	var batch domain.ManualBackfillBatch
	changed := false
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var instance domain.ManualBackfillInstance
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&instance, "id = ?", strings.TrimSpace(instanceID)).Error; err != nil {
			return err
		}
		if instance.Status != domain.ManualBackfillInstanceRunning || instance.ClaimToken != claimToken {
			return ErrManualBackfillClaimLost
		}
		if err := tx.Model(&domain.ManualBackfillInstance{}).Where("id = ?", instance.ID).Updates(map[string]any{
			"status":        domain.ManualBackfillInstanceQueued,
			"claim_token":   "",
			"claim_until":   nil,
			"next_poll_at":  nil,
			"error_summary": strings.TrimSpace(errorSummary),
			"started_at":    nil,
			"finished_at":   nil,
			"updated_at":    gorm.Expr("NOW()"),
		}).Error; err != nil {
			return err
		}
		changed = true
		var err error
		batch, err = rollupManualBackfillBatch(tx, instance.BatchID)
		return err
	})
	return batch, changed, err
}

func (r *Repository) NextManualBackfillDispatchAt(batchID string, now time.Time) (*time.Time, error) {
	var batch domain.ManualBackfillBatch
	if err := r.db.Model(&domain.ManualBackfillBatch{}).First(&batch, "id = ?", strings.TrimSpace(batchID)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if batch.Status != domain.ManualBackfillBatchQueued && batch.Status != domain.ManualBackfillBatchRunning {
		return nil, nil
	}

	var instances []domain.ManualBackfillInstance
	if err := r.db.Model(&domain.ManualBackfillInstance{}).
		Select("id", "status", "claim_until").
		Where("batch_id = ? AND status IN ?", batch.ID, []domain.ManualBackfillInstanceStatus{
			domain.ManualBackfillInstanceQueued,
			domain.ManualBackfillInstanceDispatching,
			domain.ManualBackfillInstanceRunning,
		}).
		Find(&instances).Error; err != nil {
		return nil, err
	}

	active := 0
	ready := false
	var earliestLease *time.Time
	for _, instance := range instances {
		switch instance.Status {
		case domain.ManualBackfillInstanceRunning:
			active++
		case domain.ManualBackfillInstanceQueued:
			ready = true
		case domain.ManualBackfillInstanceDispatching:
			if instance.ClaimUntil == nil || !instance.ClaimUntil.After(now) {
				ready = true
				continue
			}
			active++
			if earliestLease == nil || instance.ClaimUntil.Before(*earliestLease) {
				value := *instance.ClaimUntil
				earliestLease = &value
			}
		}
	}
	if ready && active < batch.Concurrency {
		value := now
		return &value, nil
	}
	return earliestLease, nil
}

func (r *Repository) FinishManualBackfillInstance(
	instanceID string,
	claimToken string,
	status domain.ManualBackfillInstanceStatus,
	errorSummary string,
) (domain.ManualBackfillBatch, error) {
	var batch domain.ManualBackfillBatch
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var instance domain.ManualBackfillInstance
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&instance, "id = ?", instanceID).Error; err != nil {
			return err
		}
		if instance.Status == domain.ManualBackfillInstanceSuccess || instance.Status == domain.ManualBackfillInstanceFailed {
			return tx.First(&batch, "id = ?", instance.BatchID).Error
		}
		if instance.Status == domain.ManualBackfillInstanceCanceled {
			return ErrManualBackfillClaimLost
		}
		if instance.ClaimToken != claimToken {
			return ErrManualBackfillClaimLost
		}
		if status != domain.ManualBackfillInstanceSuccess && status != domain.ManualBackfillInstanceFailed {
			return errors.New("补数实例终态不合法")
		}
		if err := tx.Model(&domain.ManualBackfillInstance{}).Where("id = ?", instance.ID).Updates(map[string]any{
			"status":        status,
			"error_summary": strings.TrimSpace(errorSummary),
			"claim_token":   "",
			"claim_until":   nil,
			"next_poll_at":  nil,
			"finished_at":   gorm.Expr("NOW()"),
			"updated_at":    gorm.Expr("NOW()"),
		}).Error; err != nil {
			return err
		}
		var err error
		batch, err = rollupManualBackfillBatch(tx, instance.BatchID)
		return err
	})
	return batch, err
}

func (r *Repository) FailClaimedManualBackfillDispatch(instanceID, claimToken, errorSummary string) (domain.ManualBackfillBatch, error) {
	return r.FinishManualBackfillInstance(instanceID, claimToken, domain.ManualBackfillInstanceFailed, errorSummary)
}

func (r *Repository) RefreshManualBackfillBatch(batchID string) (domain.ManualBackfillBatch, error) {
	var batch domain.ManualBackfillBatch
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var err error
		batch, err = rollupManualBackfillBatch(tx, batchID)
		return err
	})
	return batch, err
}

func rollupManualBackfillBatch(tx *gorm.DB, batchID string) (domain.ManualBackfillBatch, error) {
	var batch domain.ManualBackfillBatch
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&batch, "id = ?", batchID).Error; err != nil {
		return domain.ManualBackfillBatch{}, err
	}
	values, err := loadManualBackfillInstanceCounts(tx, batchID)
	if err != nil {
		return domain.ManualBackfillBatch{}, err
	}

	completed := values.Success + values.Failed + values.Canceled
	status := domain.ManualBackfillBatchRunning
	updates := map[string]any{
		"queued_count":    values.Queued,
		"running_count":   values.Dispatching + values.Running,
		"success_count":   values.Success,
		"failed_count":    values.Failed,
		"canceled_count":  values.Canceled,
		"completed_count": completed,
		"updated_at":      gorm.Expr("NOW()"),
	}
	switch {
	case batch.Status == domain.ManualBackfillBatchCanceled || values.Canceled > 0:
		status = domain.ManualBackfillBatchCanceled
		updates["finished_at"] = gorm.Expr("COALESCE(finished_at, NOW())")
	case completed == batch.InstanceCount && values.Failed == 0:
		status = domain.ManualBackfillBatchSuccess
		updates["finished_at"] = gorm.Expr("COALESCE(finished_at, NOW())")
	case completed == batch.InstanceCount:
		status = domain.ManualBackfillBatchFailed
		updates["finished_at"] = gorm.Expr("COALESCE(finished_at, NOW())")
		var firstFailure string
		_ = tx.Model(&domain.ManualBackfillInstance{}).
			Where("batch_id = ? AND status = ?", batchID, domain.ManualBackfillInstanceFailed).
			Order("sequence ASC").
			Limit(1).
			Pluck("error_summary", &firstFailure).Error
		updates["error_summary"] = strings.TrimSpace(firstFailure)
	case values.Queued == batch.InstanceCount:
		status = domain.ManualBackfillBatchQueued
	default:
		updates["started_at"] = gorm.Expr("COALESCE(started_at, NOW())")
	}
	updates["status"] = status
	if err := tx.Model(&domain.ManualBackfillBatch{}).Where("id = ?", batchID).Updates(updates).Error; err != nil {
		return domain.ManualBackfillBatch{}, err
	}
	if err := tx.First(&batch, "id = ?", batchID).Error; err != nil {
		return domain.ManualBackfillBatch{}, err
	}
	return batch, nil
}

type manualBackfillInstanceCounts struct {
	Queued      int
	Dispatching int
	Running     int
	Success     int
	Failed      int
	Canceled    int
}

func loadManualBackfillInstanceCounts(tx *gorm.DB, batchID string) (manualBackfillInstanceCounts, error) {
	var values manualBackfillInstanceCounts
	err := tx.Model(&domain.ManualBackfillInstance{}).
		Where("batch_id = ?", batchID).
		Select(`
			COALESCE(SUM(CASE WHEN status = 'queued' THEN 1 ELSE 0 END), 0) AS queued,
			COALESCE(SUM(CASE WHEN status = 'dispatching' THEN 1 ELSE 0 END), 0) AS dispatching,
			COALESCE(SUM(CASE WHEN status = 'running' THEN 1 ELSE 0 END), 0) AS running,
			COALESCE(SUM(CASE WHEN status = 'success' THEN 1 ELSE 0 END), 0) AS success,
			COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0) AS failed,
			COALESCE(SUM(CASE WHEN status = 'canceled' THEN 1 ELSE 0 END), 0) AS canceled`).
		Scan(&values).Error
	return values, err
}

func durationSeconds(value time.Duration) int64 {
	seconds := int64(value / time.Second)
	if seconds < 1 {
		return 1
	}
	return seconds
}

package store

import (
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lakehouse-platform/backend/internal/domain"
)

func (r *Repository) DeleteManualBackfillBatchRecords(tenantID, batchID string) error {
	batchID = strings.TrimSpace(batchID)
	if batchID == "" {
		return normalizeNotFound(gorm.ErrRecordNotFound, "manual backfill batch")
	}

	return r.db.Transaction(func(tx *gorm.DB) error {
		var batch domain.ManualBackfillBatch
		if err := applyResourceScope(tx.Model(&domain.ManualBackfillBatch{}), tenantID).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&batch, "id = ?", batchID).Error; err != nil {
			return normalizeNotFound(err, "manual backfill batch")
		}
		if err := tx.Where("batch_id = ?", batch.ID).
			Delete(&domain.ManualBackfillInstance{}).Error; err != nil {
			return err
		}
		result := tx.Delete(&domain.ManualBackfillBatch{}, "id = ?", batch.ID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return normalizeNotFound(gorm.ErrRecordNotFound, "manual backfill batch")
		}
		return nil
	})
}

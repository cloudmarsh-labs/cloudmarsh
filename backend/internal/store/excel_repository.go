package store

import (
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

func (r *Repository) CreateExcelSource(source domain.SourceInstance, tables []domain.SourceTable, sheets []domain.ExcelSheetData) (domain.SourceInstance, error) {
	if err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&source).Error; err != nil {
			return err
		}
		if len(tables) > 0 {
			if err := tx.Create(&tables).Error; err != nil {
				return err
			}
		}
		if len(sheets) > 0 {
			if err := tx.Create(&sheets).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return domain.SourceInstance{}, err
	}
	return source, nil
}

func (r *Repository) GetUsableExcelSheetData(tenantID, sourceID, tableID string) (domain.ExcelSheetData, error) {
	var sheet domain.ExcelSheetData
	if err := applyUsableSourceScope(r.db.Model(&domain.ExcelSheetData{}), tenantID).
		First(&sheet, "source_id = ? AND table_id = ?", sourceID, tableID).Error; err != nil {
		return domain.ExcelSheetData{}, normalizeNotFound(err, "excel sheet")
	}
	return sheet, nil
}

func (r *Repository) UpdateExcelSheetStaging(id string, stagingURI string, stagingFormat string) error {
	return r.db.Model(&domain.ExcelSheetData{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"staging_uri":    stagingURI,
			"staging_format": stagingFormat,
			"updated_at":     time.Now(),
		}).Error
}

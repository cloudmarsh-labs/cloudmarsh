package store

import (
	"strings"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

type SourceTableListFilter struct {
	Query    string
	Database string
}

func (r *Repository) ListTablesPage(
	tenantID string,
	sourceID string,
	page int,
	pageSize int,
	filter SourceTableListFilter,
) ([]domain.SourceTable, int64, []string, error) {
	baseQuery := func() *gorm.DB {
		return applyResourceScope(r.db.Model(&domain.SourceTable{}), tenantID).
			Where("source_id = ?", sourceID)
	}

	var total int64
	if err := applySourceTableListFilter(baseQuery(), filter).Count(&total).Error; err != nil {
		return nil, 0, nil, err
	}

	tables := make([]domain.SourceTable, 0, pageSize)
	if err := applySourceTableListFilter(baseQuery(), filter).
		Order("database_name asc, table_name asc").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&tables).Error; err != nil {
		return nil, 0, nil, err
	}

	databaseNames := make([]string, 0)
	if err := baseQuery().
		Where("database_name <> ''").
		Distinct("database_name").
		Order("database_name asc").
		Pluck("database_name", &databaseNames).Error; err != nil {
		return nil, 0, nil, err
	}

	return tables, total, databaseNames, nil
}

func applySourceTableListFilter(db *gorm.DB, filter SourceTableListFilter) *gorm.DB {
	if database := strings.TrimSpace(filter.Database); database != "" {
		db = db.Where("database_name = ?", database)
	}
	if query := strings.ToLower(strings.TrimSpace(filter.Query)); query != "" {
		pattern := "%" + query + "%"
		db = db.Where(
			"(LOWER(table_name) LIKE ? OR LOWER(database_name || '.' || table_name) LIKE ?)",
			pattern,
			pattern,
		)
	}
	return db
}

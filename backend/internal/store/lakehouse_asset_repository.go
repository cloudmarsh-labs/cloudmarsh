package store

import (
	"strings"
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

type LakehouseAssetKey struct {
	Catalog  string
	Database string
	Table    string
}

type LakehouseAssetListFilter struct {
	Query    string
	Page     int
	PageSize int
}

type LakehouseAssetListRow struct {
	Catalog           string    `gorm:"column:catalog"`
	Database          string    `gorm:"column:database"`
	Table             string    `gorm:"column:table"`
	JobCount          int64     `gorm:"column:job_count"`
	PublishedJobCount int64     `gorm:"column:published_job_count"`
	FirstJobCreatedAt time.Time `gorm:"column:first_job_created_at"`
	LastJobUpdatedAt  time.Time `gorm:"column:last_job_updated_at"`
}

type LakehouseAssetJobRow struct {
	JobID          string           `gorm:"column:job_id"`
	JobName        string           `gorm:"column:job_name"`
	RuntimeName    string           `gorm:"column:runtime_name"`
	JobStatus      domain.JobStatus `gorm:"column:job_status"`
	SyncMode       domain.SyncMode  `gorm:"column:sync_mode"`
	SourceID       string           `gorm:"column:source_id"`
	SourceCatalog  string           `gorm:"column:source_catalog"`
	SourceDatabase string           `gorm:"column:source_database"`
	SourceTable    string           `gorm:"column:source_table"`
	SourceTableID  string           `gorm:"column:source_table_id"`
	Catalog        string           `gorm:"column:catalog"`
	Database       string           `gorm:"column:database"`
	Table          string           `gorm:"column:table"`
	CreatedAt      time.Time        `gorm:"column:created_at"`
	UpdatedAt      time.Time        `gorm:"column:updated_at"`
}

type LakehouseAssetLatestWriteRow struct {
	Catalog       string              `gorm:"column:catalog"`
	Database      string              `gorm:"column:database"`
	Table         string              `gorm:"column:table"`
	JobID         string              `gorm:"column:job_id"`
	JobName       string              `gorm:"column:job_name"`
	Status        domain.JobRunStatus `gorm:"column:status"`
	TriggeredAt   time.Time           `gorm:"column:triggered_at"`
	StartedAt     *time.Time          `gorm:"column:started_at"`
	FinishedAt    *time.Time          `gorm:"column:finished_at"`
	FlinkJobID    string              `gorm:"column:flink_job_id"`
	FlinkJobName  string              `gorm:"column:flink_job_name"`
	ErrorSummary  string              `gorm:"column:error_summary"`
	KubernetesJob string              `gorm:"column:kubernetes_job_name"`
}

type LakehouseAssetRecentRunRow struct {
	JobID         string              `gorm:"column:job_id"`
	JobName       string              `gorm:"column:job_name"`
	Status        domain.JobRunStatus `gorm:"column:status"`
	TriggeredAt   time.Time           `gorm:"column:triggered_at"`
	StartedAt     *time.Time          `gorm:"column:started_at"`
	FinishedAt    *time.Time          `gorm:"column:finished_at"`
	FlinkJobID    string              `gorm:"column:flink_job_id"`
	FlinkJobName  string              `gorm:"column:flink_job_name"`
	ErrorSummary  string              `gorm:"column:error_summary"`
	KubernetesJob string              `gorm:"column:kubernetes_job_name"`
}

func (r *Repository) ListLakehouseAssets(tenantID string, filter LakehouseAssetListFilter) ([]LakehouseAssetListRow, int64, error) {
	filter = normalizeLakehouseAssetListFilter(filter)

	base := lakehouseAssetJobBaseQuery(r.db, tenantID, filter.Query)
	grouped := base.Session(&gorm.Session{}).
		Select("target_catalog, target_database, target_table").
		Group("target_catalog, target_database, target_table")

	var total int64
	if err := r.db.Table("(?) AS lakehouse_assets", grouped).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	rows := make([]LakehouseAssetListRow, 0)
	if err := base.Session(&gorm.Session{}).
		Select([]string{
			"target_catalog AS catalog",
			"target_database AS database",
			"target_table AS table",
			"COUNT(*) AS job_count",
			"COUNT(*) FILTER (WHERE status = 'published') AS published_job_count",
			"MIN(created_at) AS first_job_created_at",
			"MAX(updated_at) AS last_job_updated_at",
		}).
		Group("target_catalog, target_database, target_table").
		Order("target_catalog ASC").
		Order("target_database ASC").
		Order("target_table ASC").
		Limit(filter.PageSize).
		Offset((filter.Page - 1) * filter.PageSize).
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

func (r *Repository) ListLakehouseAssetJobs(tenantID string, keys []LakehouseAssetKey) ([]LakehouseAssetJobRow, error) {
	if len(keys) == 0 {
		return []LakehouseAssetJobRow{}, nil
	}

	rows := make([]LakehouseAssetJobRow, 0)
	query := lakehouseAssetJobBaseQuery(r.db, tenantID, "")
	query = applyLakehouseAssetKeys(query, keys)

	if err := query.
		Select([]string{
			"id AS job_id",
			"name AS job_name",
			"runtime_name",
			"status AS job_status",
			"sync_mode",
			"source_id",
			"source_catalog",
			"source_database",
			"source_table",
			"source_table_id",
			"target_catalog AS catalog",
			"target_database AS database",
			"target_table AS table",
			"created_at",
			"updated_at",
		}).
		Order("updated_at DESC").
		Order("created_at DESC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repository) GetLakehouseAssetJobs(tenantID string, key LakehouseAssetKey) ([]LakehouseAssetJobRow, error) {
	rows := make([]LakehouseAssetJobRow, 0)
	query := lakehouseAssetJobBaseQuery(r.db, tenantID, "")
	query = applySingleLakehouseAssetKey(query, key)

	if err := query.
		Select([]string{
			"id AS job_id",
			"name AS job_name",
			"runtime_name",
			"status AS job_status",
			"sync_mode",
			"source_id",
			"source_catalog",
			"source_database",
			"source_table",
			"source_table_id",
			"target_catalog AS catalog",
			"target_database AS database",
			"target_table AS table",
			"created_at",
			"updated_at",
		}).
		Order("updated_at DESC").
		Order("created_at DESC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repository) ListLakehouseAssetLatestWrites(tenantID string, keys []LakehouseAssetKey) ([]LakehouseAssetLatestWriteRow, error) {
	if len(keys) == 0 {
		return []LakehouseAssetLatestWriteRow{}, nil
	}

	rows := make([]LakehouseAssetLatestWriteRow, 0)
	query := applyQualifiedResourceScope(
		r.db.Table("job_runs AS jr").Joins("JOIN sync_jobs AS j ON j.id = jr.job_id"),
		"j",
		tenantID,
	).
		Where("j.clone_kind = ''").
		Where("j.target_source_id = ?", domain.LakehouseSourceID).
		Where("j.target_catalog <> '' AND j.target_database <> '' AND j.target_table <> ''")
	query = applyLakehouseAssetKeysWithAlias(query, "j", keys)

	if err := query.
		Select([]string{
			"DISTINCT ON (j.target_catalog, j.target_database, j.target_table) j.target_catalog AS catalog",
			"j.target_database AS database",
			"j.target_table AS table",
			"jr.job_id",
			"j.name AS job_name",
			"jr.status",
			"jr.triggered_at",
			"jr.started_at",
			"jr.finished_at",
			"jr.flink_job_id",
			"jr.flink_job_name",
			"jr.error_summary",
			"jr.kubernetes_job_name",
		}).
		Order("j.target_catalog ASC").
		Order("j.target_database ASC").
		Order("j.target_table ASC").
		Order("CASE WHEN jr.status = 'success' THEN 0 ELSE 1 END ASC").
		Order("jr.triggered_at DESC").
		Order("jr.created_at DESC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repository) ListLakehouseAssetLatestJobRuns(tenantID string, jobIDs []string) ([]LakehouseAssetLatestWriteRow, error) {
	if len(jobIDs) == 0 {
		return []LakehouseAssetLatestWriteRow{}, nil
	}

	rows := make([]LakehouseAssetLatestWriteRow, 0)
	query := applyQualifiedResourceScope(
		r.db.Table("job_runs AS jr").Joins("JOIN sync_jobs AS j ON j.id = jr.job_id"),
		"j",
		tenantID,
	).
		Where("j.clone_kind = ''").
		Where("j.target_source_id = ?", domain.LakehouseSourceID).
		Where("jr.job_id IN ?", jobIDs)

	if err := query.
		Select([]string{
			"DISTINCT ON (jr.job_id) j.target_catalog AS catalog",
			"j.target_database AS database",
			"j.target_table AS table",
			"jr.job_id",
			"j.name AS job_name",
			"jr.status",
			"jr.triggered_at",
			"jr.started_at",
			"jr.finished_at",
			"jr.flink_job_id",
			"jr.flink_job_name",
			"jr.error_summary",
			"jr.kubernetes_job_name",
		}).
		Order("jr.job_id ASC").
		Order("jr.triggered_at DESC").
		Order("jr.created_at DESC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repository) ListLakehouseAssetRecentRuns(tenantID string, key LakehouseAssetKey, limit int) ([]LakehouseAssetRecentRunRow, error) {
	if limit <= 0 {
		limit = 20
	}

	rows := make([]LakehouseAssetRecentRunRow, 0)
	query := applyQualifiedResourceScope(
		r.db.Table("job_runs AS jr").Joins("JOIN sync_jobs AS j ON j.id = jr.job_id"),
		"j",
		tenantID,
	).
		Where("j.clone_kind = ''").
		Where("j.target_source_id = ?", domain.LakehouseSourceID)
	query = applySingleLakehouseAssetKeyWithAlias(query, "j", key)

	if err := query.
		Select([]string{
			"jr.job_id",
			"j.name AS job_name",
			"jr.status",
			"jr.triggered_at",
			"jr.started_at",
			"jr.finished_at",
			"jr.flink_job_id",
			"jr.flink_job_name",
			"jr.error_summary",
			"jr.kubernetes_job_name",
		}).
		Order("jr.triggered_at DESC").
		Order("jr.created_at DESC").
		Limit(limit).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repository) ListLakehouseAssetSourceTables(tenantID string, tableIDs []string) ([]domain.SourceTable, error) {
	if len(tableIDs) == 0 {
		return []domain.SourceTable{}, nil
	}

	tables := make([]domain.SourceTable, 0)
	if err := applyUsableSourceScope(r.db.Model(&domain.SourceTable{}), tenantID).
		Where("id IN ?", tableIDs).
		Order("last_discovered_at DESC").
		Find(&tables).Error; err != nil {
		return nil, err
	}
	return tables, nil
}

func normalizeLakehouseAssetListFilter(filter LakehouseAssetListFilter) LakehouseAssetListFilter {
	filter.Query = strings.TrimSpace(filter.Query)
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 {
		filter.PageSize = 20
	}
	if filter.PageSize > 100 {
		filter.PageSize = 100
	}
	return filter
}

func lakehouseAssetJobBaseQuery(db *gorm.DB, tenantID string, query string) *gorm.DB {
	result := applyResourceScope(db.Model(&domain.SyncJob{}), tenantID).
		Where("clone_kind = ''").
		Where("target_source_id = ?", domain.LakehouseSourceID).
		Where("target_catalog <> '' AND target_database <> '' AND target_table <> ''")

	keyword := strings.TrimSpace(query)
	if keyword == "" {
		return result
	}

	like := "%" + keyword + "%"
	return result.Where(
		`(
			name ILIKE ? OR
			target_catalog ILIKE ? OR
			target_database ILIKE ? OR
			target_table ILIKE ? OR
			source_catalog ILIKE ? OR
			source_database ILIKE ? OR
			source_table ILIKE ?
		)`,
		like, like, like, like, like, like, like,
	)
}

func applyLakehouseAssetKeys(db *gorm.DB, keys []LakehouseAssetKey) *gorm.DB {
	if len(keys) == 0 {
		return db
	}

	return db.Scopes(buildLakehouseAssetKeysCondition("", keys))
}

func applyLakehouseAssetKeysWithAlias(db *gorm.DB, alias string, keys []LakehouseAssetKey) *gorm.DB {
	if len(keys) == 0 {
		return db
	}

	return db.Scopes(buildLakehouseAssetKeysCondition(alias, keys))
}

func applySingleLakehouseAssetKey(db *gorm.DB, key LakehouseAssetKey) *gorm.DB {
	return applySingleLakehouseAssetKeyWithAlias(db, "", key)
}

func applySingleLakehouseAssetKeyWithAlias(db *gorm.DB, alias string, key LakehouseAssetKey) *gorm.DB {
	prefix := qualifiedLakehouseAssetColumnPrefix(alias)
	return db.Where(prefix+"target_catalog = ? AND "+prefix+"target_database = ? AND "+prefix+"target_table = ?", key.Catalog, key.Database, key.Table)
}

func buildLakehouseAssetKeysCondition(alias string, keys []LakehouseAssetKey) func(*gorm.DB) *gorm.DB {
	prefix := qualifiedLakehouseAssetColumnPrefix(alias)
	return func(tx *gorm.DB) *gorm.DB {
		clauses := make([]string, 0, len(keys))
		args := make([]any, 0, len(keys)*3)
		for idx, key := range keys {
			_ = idx
			clauses = append(clauses, "("+prefix+"target_catalog = ? AND "+prefix+"target_database = ? AND "+prefix+"target_table = ?)")
			args = append(args, key.Catalog, key.Database, key.Table)
		}
		if len(clauses) == 0 {
			return tx
		}
		return tx.Where("("+strings.Join(clauses, " OR ")+")", args...)
	}
}

func qualifiedLakehouseAssetColumnPrefix(alias string) string {
	name := strings.TrimSpace(alias)
	if name == "" {
		return ""
	}
	return name + "."
}

package store

import (
	"strings"
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

type OperationAuditQuery struct {
	Query        string
	Method       string
	TenantID     string
	UserID       string
	ResourceType string
	Success      *bool
	StartAt      time.Time
	EndAt        time.Time
}

func (r *Repository) CreateOperationAudit(audit domain.OperationAudit) error {
	return r.db.Create(&audit).Error
}

func (r *Repository) ListOperationAudits(page int, pageSize int, filter OperationAuditQuery) ([]domain.OperationAudit, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	query := applyOperationAuditFilter(r.db.Model(&domain.OperationAudit{}), filter)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var audits []domain.OperationAudit
	if err := applyOperationAuditFilter(r.db.Model(&domain.OperationAudit{}), filter).
		Order("created_at desc").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&audits).Error; err != nil {
		return nil, 0, err
	}
	return audits, total, nil
}

func (r *Repository) DeleteOperationAuditsBefore(cutoff time.Time) error {
	return r.db.Where("created_at < ?", cutoff).Delete(&domain.OperationAudit{}).Error
}

func applyOperationAuditFilter(db *gorm.DB, filter OperationAuditQuery) *gorm.DB {
	keyword := strings.TrimSpace(filter.Query)
	if keyword != "" {
		like := "%" + keyword + "%"
		db = db.Where(
			`(id ILIKE ? OR tenant_id ILIKE ? OR tenant_code ILIKE ? OR tenant_name ILIKE ? OR user_id ILIKE ? OR username ILIKE ? OR display_name ILIKE ? OR method ILIKE ? OR path ILIKE ? OR route ILIKE ? OR action ILIKE ? OR resource_type ILIKE ? OR resource_id ILIKE ? OR error ILIKE ?)`,
			like, like, like, like, like, like, like, like, like, like, like, like, like, like,
		)
	}

	if method := strings.ToUpper(strings.TrimSpace(filter.Method)); method != "" {
		db = db.Where("method = ?", method)
	}
	if tenantID := strings.TrimSpace(filter.TenantID); tenantID != "" {
		db = db.Where("tenant_id = ?", tenantID)
	}
	if userID := strings.TrimSpace(filter.UserID); userID != "" {
		db = db.Where("user_id = ?", userID)
	}
	if resourceType := strings.TrimSpace(filter.ResourceType); resourceType != "" {
		db = db.Where("resource_type = ?", resourceType)
	}
	if filter.Success != nil {
		db = db.Where("success = ?", *filter.Success)
	}
	if !filter.StartAt.IsZero() {
		db = db.Where("created_at >= ?", filter.StartAt)
	}
	if !filter.EndAt.IsZero() {
		db = db.Where("created_at <= ?", filter.EndAt)
	}
	return db
}

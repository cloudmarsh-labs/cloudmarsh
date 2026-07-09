package service

import (
	"sync"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

const auditRetentionMonths = 2

type AuditService struct {
	store       *store.Repository
	cleanupMu   sync.Mutex
	lastCleanup time.Time
}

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

type OperationAuditPage struct {
	Items    []domain.OperationAudit `json:"items"`
	Total    int64                   `json:"total"`
	Page     int                     `json:"page"`
	PageSize int                     `json:"pageSize"`
}

func NewAuditService(store *store.Repository) *AuditService {
	return &AuditService{store: store}
}

func (s *AuditService) Record(audit domain.OperationAudit) error {
	s.cleanupExpiredThrottled()
	return s.store.CreateOperationAudit(audit)
}

func (s *AuditService) List(auth AuthContext, page int, pageSize int, filter OperationAuditQuery) (OperationAuditPage, error) {
	if err := requireSuperAdmin(auth); err != nil {
		return OperationAuditPage{}, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	_ = s.cleanupExpired()

	audits, total, err := s.store.ListOperationAudits(page, pageSize, store.OperationAuditQuery{
		Query:        filter.Query,
		Method:       filter.Method,
		TenantID:     filter.TenantID,
		UserID:       filter.UserID,
		ResourceType: filter.ResourceType,
		Success:      filter.Success,
		StartAt:      filter.StartAt,
		EndAt:        filter.EndAt,
	})
	if err != nil {
		return OperationAuditPage{}, err
	}
	if total > 0 && len(audits) == 0 && page > 1 {
		page = int((total + int64(pageSize) - 1) / int64(pageSize))
		audits, total, err = s.store.ListOperationAudits(page, pageSize, store.OperationAuditQuery{
			Query:        filter.Query,
			Method:       filter.Method,
			TenantID:     filter.TenantID,
			UserID:       filter.UserID,
			ResourceType: filter.ResourceType,
			Success:      filter.Success,
			StartAt:      filter.StartAt,
			EndAt:        filter.EndAt,
		})
		if err != nil {
			return OperationAuditPage{}, err
		}
	}

	return OperationAuditPage{
		Items:    audits,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *AuditService) Get(auth AuthContext, id string) (domain.OperationAudit, error) {
	if err := requireSuperAdmin(auth); err != nil {
		return domain.OperationAudit{}, err
	}
	return s.store.GetOperationAudit(id)
}

func (s *AuditService) cleanupExpiredThrottled() {
	s.cleanupMu.Lock()
	defer s.cleanupMu.Unlock()

	if time.Since(s.lastCleanup) < 12*time.Hour {
		return
	}
	if err := s.cleanupExpired(); err != nil {
		return
	}
	s.lastCleanup = time.Now()
}

func (s *AuditService) cleanupExpired() error {
	cutoff := time.Now().AddDate(0, -auditRetentionMonths, 0)
	return s.store.DeleteOperationAuditsBefore(cutoff)
}

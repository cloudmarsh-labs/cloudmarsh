package service

import (
	"errors"

	"lakehouse-platform/backend/internal/domain"
)

func (s *JobService) ensureAIEnabled() error {
	if s.ai == nil {
		return errors.New("AI SQL 服务未启用")
	}
	return nil
}

func (s *JobService) getTenantJob(auth AuthContext, id string) (domain.SyncJob, error) {
	return s.store.GetJob(auth.CurrentTenantID, id)
}

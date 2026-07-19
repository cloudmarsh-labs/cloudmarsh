package service

import (
	"context"
	"errors"

	"lakehouse-platform/backend/internal/domain"
)

func (s *JobService) runtimeResourceExists(ctx context.Context, job domain.SyncJob) (bool, error) {
	if s == nil || s.templates == nil || s.releaser == nil {
		return false, errors.New("任务 Kubernetes 运行服务未初始化")
	}
	resources := s.templates.ResourceRefs(job)
	return s.releaser.FlinkDeploymentExists(ctx, resources.Namespace, resources.FlinkDeploymentName)
}

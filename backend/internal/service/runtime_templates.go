package service

import (
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func (s *ArtifactTemplateService) LoadRuntimeTemplates(repo *store.Repository) error {
	s.runtimeTemplateRepo = repo
	now := time.Now()
	template, err := repo.EnsureDefaultRuntimeTemplate(domain.RuntimeTemplate{
		ID:        store.NewID("rtpl"),
		Type:      domain.RuntimeTemplateTypeFlinkDeployment,
		Name:      "默认 FlinkDeployment 模板",
		Content:   defaultFlinkDeploymentTemplate(),
		Enabled:   true,
		IsDefault: true,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		return fmt.Errorf("load runtime templates: %w", err)
	}

	s.flinkDeploymentTemplate = template.Content
	return nil
}

func (s *ArtifactTemplateService) flinkDeploymentTemplateFormat() string {
	if s.runtimeTemplateRepo != nil {
		template, err := s.runtimeTemplateRepo.GetDefaultRuntimeTemplate(domain.RuntimeTemplateTypeFlinkDeployment)
		if err == nil && strings.TrimSpace(template.Content) != "" {
			s.flinkDeploymentTemplate = template.Content
			return template.Content
		}
	}
	if strings.TrimSpace(s.flinkDeploymentTemplate) == "" {
		return defaultFlinkDeploymentTemplate()
	}
	return s.flinkDeploymentTemplate
}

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
	flinkDeploymentTemplate, err := repo.EnsureDefaultRuntimeTemplate(domain.RuntimeTemplate{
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
	baseFlinkDeploymentContent := flinkDeploymentTemplate.Content
	if strings.TrimSpace(baseFlinkDeploymentContent) == "" {
		baseFlinkDeploymentContent = defaultFlinkDeploymentTemplate()
	}
	lakehouseFlinkDeploymentTemplate, err := repo.EnsureDefaultRuntimeTemplate(domain.RuntimeTemplate{
		ID:        store.NewID("rtpl"),
		Type:      domain.RuntimeTemplateTypeLakehouseFlinkDeployment,
		Name:      "湖仓到湖仓 FlinkDeployment 模板",
		Content:   baseFlinkDeploymentContent,
		Enabled:   true,
		IsDefault: true,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		return fmt.Errorf("load lakehouse runtime templates: %w", err)
	}
	lakehouseFlinkDeploymentTemplate, err = s.normalizeLakehouseFlinkDeploymentTemplate(repo, lakehouseFlinkDeploymentTemplate, baseFlinkDeploymentContent)
	if err != nil {
		return err
	}
	accelerationFlinkDeploymentTemplate, err := repo.EnsureDefaultRuntimeTemplate(domain.RuntimeTemplate{
		ID:        store.NewID("rtpl"),
		Type:      domain.RuntimeTemplateTypeAccelerationFlinkDeployment,
		Name:      "流式加速 FlinkDeployment 模板",
		Content:   accelerationFlinkDeploymentTemplateFromBase(baseFlinkDeploymentContent),
		Enabled:   true,
		IsDefault: true,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		return fmt.Errorf("load acceleration runtime templates: %w", err)
	}
	cdcYAMLFlinkDeploymentTemplate, err := repo.EnsureDefaultRuntimeTemplate(domain.RuntimeTemplate{
		ID:        store.NewID("rtpl"),
		Type:      domain.RuntimeTemplateTypeCDCYAMLFlinkDeployment,
		Name:      "CDC YAML FlinkDeployment 模板",
		Content:   defaultCDCYAMLFlinkDeploymentTemplate(),
		Enabled:   true,
		IsDefault: true,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		return fmt.Errorf("load cdc yaml runtime templates: %w", err)
	}

	s.flinkDeploymentTemplate = baseFlinkDeploymentContent
	s.lakehouseFlinkDeploymentTemplate = lakehouseFlinkDeploymentTemplate.Content
	s.accelerationFlinkDeploymentTemplate = accelerationFlinkDeploymentTemplate.Content
	s.cdcYAMLFlinkDeploymentTemplate = cdcYAMLFlinkDeploymentTemplate.Content
	return nil
}

func (s *ArtifactTemplateService) normalizeLakehouseFlinkDeploymentTemplate(repo *store.Repository, template domain.RuntimeTemplate, replacementContent string) (domain.RuntimeTemplate, error) {
	if !isDeprecatedLakehouseFlinkDeploymentTemplate(template.Content) {
		return template, nil
	}
	template.Content = replacementContent
	if err := repo.UpdateRuntimeTemplateContent(template.ID, template.Content); err != nil {
		return domain.RuntimeTemplate{}, fmt.Errorf("normalize lakehouse runtime template: %w", err)
	}
	return template, nil
}

func isDeprecatedLakehouseFlinkDeploymentTemplate(content string) bool {
	return strings.Contains(content, "fetch-lakehouse-deps") ||
		(strings.Contains(content, "/sql-template/statements.sql") && !strings.Contains(content, "/rendered-sql/statements.sql"))
}

func (s *ArtifactTemplateService) flinkDeploymentTemplateFormat() string {
	return s.runtimeTemplateFormat(
		domain.RuntimeTemplateTypeFlinkDeployment,
		&s.flinkDeploymentTemplate,
		defaultFlinkDeploymentTemplate(),
	)
}

func (s *ArtifactTemplateService) lakehouseFlinkDeploymentTemplateFormat() string {
	return s.runtimeTemplateFormat(
		domain.RuntimeTemplateTypeLakehouseFlinkDeployment,
		&s.lakehouseFlinkDeploymentTemplate,
		defaultLakehouseFlinkDeploymentTemplate(),
	)
}

func (s *ArtifactTemplateService) accelerationFlinkDeploymentTemplateFormat() string {
	return s.runtimeTemplateFormat(
		domain.RuntimeTemplateTypeAccelerationFlinkDeployment,
		&s.accelerationFlinkDeploymentTemplate,
		defaultAccelerationFlinkDeploymentTemplate(),
	)
}

func (s *ArtifactTemplateService) cdcYAMLFlinkDeploymentTemplateFormat() string {
	return s.runtimeTemplateFormat(
		domain.RuntimeTemplateTypeCDCYAMLFlinkDeployment,
		&s.cdcYAMLFlinkDeploymentTemplate,
		defaultCDCYAMLFlinkDeploymentTemplate(),
	)
}

func (s *ArtifactTemplateService) runtimeTemplateFormat(templateType domain.RuntimeTemplateType, cache *string, fallback string) string {
	if s.runtimeTemplateRepo != nil {
		template, err := s.runtimeTemplateRepo.GetDefaultRuntimeTemplate(templateType)
		if err == nil && strings.TrimSpace(template.Content) != "" {
			*cache = template.Content
			return template.Content
		}
	}
	if strings.TrimSpace(*cache) == "" {
		return fallback
	}
	return *cache
}

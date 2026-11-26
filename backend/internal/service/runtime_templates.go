package service

import (
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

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
		Content:   withFlinkBatchTuning(defaultFlinkDeploymentTemplate()),
		Enabled:   true,
		IsDefault: true,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		return fmt.Errorf("load runtime templates: %w", err)
	}
	flinkDeploymentTemplate, err = s.upgradeBuiltinBatchTemplate(repo, flinkDeploymentTemplate, withFlinkBatchTuning(defaultFlinkDeploymentTemplate()))
	if err != nil {
		return err
	}
	flinkDeploymentTemplate, err = s.normalizeFlinkDeploymentFetchDepsTemplate(repo, flinkDeploymentTemplate)
	if err != nil {
		return err
	}
	baseFlinkDeploymentContent := flinkDeploymentTemplate.Content
	if strings.TrimSpace(baseFlinkDeploymentContent) == "" {
		baseFlinkDeploymentContent = withFlinkBatchTuning(defaultFlinkDeploymentTemplate())
	}
	lakehouseFlinkDeploymentTemplate, err := repo.EnsureDefaultRuntimeTemplate(domain.RuntimeTemplate{
		ID:        store.NewID("rtpl"),
		Type:      domain.RuntimeTemplateTypeLakehouseFlinkDeployment,
		Name:      "湖仓到湖仓 FlinkDeployment 模板",
		Content:   defaultLakehouseFlinkDeploymentTemplate(),
		Enabled:   true,
		IsDefault: true,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		return fmt.Errorf("load lakehouse runtime templates: %w", err)
	}
	lakehouseFlinkDeploymentTemplate, err = s.upgradeBuiltinBatchTemplate(repo, lakehouseFlinkDeploymentTemplate, defaultLakehouseFlinkDeploymentTemplate())
	if err != nil {
		return err
	}
	lakehouseFlinkDeploymentTemplate, err = s.normalizeFlinkDeploymentFetchDepsTemplate(repo, lakehouseFlinkDeploymentTemplate)
	if err != nil {
		return err
	}
	lakehouseFlinkDeploymentTemplate, err = s.normalizeLakehouseFlinkDeploymentTemplate(repo, lakehouseFlinkDeploymentTemplate, defaultLakehouseFlinkDeploymentTemplate())
	if err != nil {
		return err
	}
	cdcYAMLFlinkDeploymentTemplate, err := repo.EnsureDefaultRuntimeTemplate(domain.RuntimeTemplate{
		ID:        store.NewID("rtpl"),
		Type:      domain.RuntimeTemplateTypeCDCYAMLFlinkDeployment,
		Name:      "CDC YAML FlinkDeployment 模板",
		Content:   defaultCDCYAMLFlinkDeploymentYAMLTemplate(),
		Enabled:   true,
		IsDefault: true,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		return fmt.Errorf("load cdc yaml runtime templates: %w", err)
	}
	cdcYAMLFlinkDeploymentTemplate, err = s.normalizeFlinkDeploymentFetchDepsTemplate(repo, cdcYAMLFlinkDeploymentTemplate)
	if err != nil {
		return err
	}
	cdcYAMLFlinkDeploymentTemplate, err = s.normalizeCDCYAMLFlinkDeploymentTemplate(repo, cdcYAMLFlinkDeploymentTemplate)
	if err != nil {
		return err
	}

	s.flinkDeploymentTemplate = baseFlinkDeploymentContent
	s.lakehouseFlinkDeploymentTemplate = lakehouseFlinkDeploymentTemplate.Content
	s.cdcYAMLFlinkDeploymentTemplate = cdcYAMLFlinkDeploymentTemplate.Content
	return nil
}

func (s *ArtifactTemplateService) upgradeBuiltinBatchTemplate(repo *store.Repository, template domain.RuntimeTemplate, replacement string) (domain.RuntimeTemplate, error) {
	if !isLegacyBatchTemplate(template.Content) {
		return template, nil
	}
	template.Content = replacement
	if err := repo.UpdateRuntimeTemplateContent(template.ID, template.Content); err != nil {
		return domain.RuntimeTemplate{}, fmt.Errorf("update default %s template: %w", template.Type, err)
	}
	return template, nil
}

// normalizeFlinkDeploymentFetchDepsTemplate upgrades the persisted fetch
// helper created by older local installs. Those templates passed local:// and
// file:// artifact URLs to busybox wget. Keep the rest of an operator-edited
// template intact while making cache reuse and local artifact handling safe.
func (s *ArtifactTemplateService) normalizeFlinkDeploymentFetchDepsTemplate(repo *store.Repository, template domain.RuntimeTemplate) (domain.RuntimeTemplate, error) {
	normalized := normalizeFlinkDeploymentFetchDepsTemplate(template.Content)
	if normalized == template.Content {
		return template, nil
	}
	template.Content = normalized
	if err := repo.UpdateRuntimeTemplateContent(template.ID, template.Content); err != nil {
		return domain.RuntimeTemplate{}, fmt.Errorf("normalize fetch-deps runtime template: %w", err)
	}
	return template, nil
}

func (s *ArtifactTemplateService) normalizeCDCYAMLFlinkDeploymentTemplate(repo *store.Repository, template domain.RuntimeTemplate) (domain.RuntimeTemplate, error) {
	content := template.Content
	// Older local installs put the CDC distribution in usrlib while the
	// pipeline connector factories stayed in lib.  Their ServiceLoader path
	// can then load a connector without seeing DataSinkFactory from the
	// distribution JAR.  Rehydrate the known old shapes so persisted runtime
	// templates use one parent classpath for the official CDC components.
	legacyClasspath := strings.Contains(content, "mountPath: /opt/flink/usrlib/flink-cdc-dist.jar") ||
		strings.Contains(content, "jarURI: file:///opt/flink/usrlib/flink-cdc-dist.jar")
	legacyJarURI := strings.Contains(content, "jarURI: local:///opt/flink/lib/flink-cdc-dist.jar")
	if !legacyClasspath && !legacyJarURI {
		return template, nil
	}
	template.Content = rehydrateLegacyCDCYAMLFlinkDeploymentTemplate(content)
	if err := repo.UpdateRuntimeTemplateContent(template.ID, template.Content); err != nil {
		return domain.RuntimeTemplate{}, fmt.Errorf("normalize cdc yaml runtime template: %w", err)
	}
	return template, nil
}

// rehydrateLegacyCDCYAMLFlinkDeploymentTemplate preserves an administrator's
// custom flinkConfiguration and pod/job settings while repairing the known
// old CDC distribution classpath. Replacing the whole template on a YAML
// substring would discard unrelated persisted customizations.
func rehydrateLegacyCDCYAMLFlinkDeploymentTemplate(content string) string {
	// An empty or malformed saved template has no user configuration worth
	// preserving. Applying only the path repair to it would yield an invalid
	// deployment.
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(coverPrintfPercent(content)), &document); err != nil || yamlDocumentMapping(&document) == nil {
		return defaultCDCYAMLFlinkDeploymentYAMLTemplate()
	}
	content = strings.ReplaceAll(content, "mountPath: /opt/flink/usrlib/flink-cdc-dist.jar", "mountPath: /opt/flink/lib/flink-cdc-dist.jar")
	content = strings.ReplaceAll(content, "jarURI: file:///opt/flink/usrlib/flink-cdc-dist.jar", "jarURI: file:///opt/flink/lib/flink-cdc-dist.jar")
	content = strings.ReplaceAll(content, "jarURI: local:///opt/flink/lib/flink-cdc-dist.jar", "jarURI: file:///opt/flink/lib/flink-cdc-dist.jar")
	return content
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
		withFlinkBatchTuning(defaultFlinkDeploymentTemplate()),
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
		defaultCDCYAMLFlinkDeploymentYAMLTemplate(),
	)
}

func (s *ArtifactTemplateService) runtimeTemplateFormat(templateType domain.RuntimeTemplateType, cache *string, fallback string) string {
	if s.runtimeTemplateRepo != nil {
		template, err := s.runtimeTemplateRepo.GetDefaultRuntimeTemplate(templateType)
		if err == nil && strings.TrimSpace(template.Content) != "" {
			*cache = normalizeFlinkDeploymentFetchDepsTemplate(template.Content)
			return *cache
		}
	}
	if strings.TrimSpace(*cache) == "" {
		return normalizeFlinkDeploymentFetchDepsTemplate(fallback)
	}
	*cache = normalizeFlinkDeploymentFetchDepsTemplate(*cache)
	return *cache
}

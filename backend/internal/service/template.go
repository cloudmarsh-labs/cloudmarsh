package service

import (
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type ArtifactTemplateService struct {
	cfg                                 config.Config
	runtimeTemplateRepo                 *store.Repository
	flinkDeploymentTemplate             string
	lakehouseFlinkDeploymentTemplate    string
	accelerationFlinkDeploymentTemplate string
	cdcYAMLFlinkDeploymentTemplate      string
}

func NewArtifactTemplateService(cfg config.Config) *ArtifactTemplateService {
	return &ArtifactTemplateService{
		cfg: cfg,
	}
}

func (s *ArtifactTemplateService) Build(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (domain.ArtifactPreview, error) {
	sql, err := s.buildPrimaryArtifact(job, source, table)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}

	resources := s.ResourceRefs(job)

	flinkDeploymentYAML := s.buildGeneratedFlinkDeployment(job)
	if strings.TrimSpace(job.FlinkDeploymentOverride) != "" {
		flinkDeploymentYAML = job.FlinkDeploymentOverride
	}

	cronJobYAML := s.buildGeneratedCronJob(job)
	if isCDCYAMLJob(job) {
		cronJobYAML = "# CDC YAML tasks run as a long-lived FlinkDeployment; CronJob disabled."
	}
	if job.Schedule.Enabled && shouldUseCronJobOverride(job.CronJobOverride) {
		cronJobYAML = job.CronJobOverride
	}

	return domain.ArtifactPreview{
		SQL:                 sql,
		FlinkDeploymentYAML: flinkDeploymentYAML,
		CronJobYAML:         cronJobYAML,
		Resources:           resources,
	}, nil
}

func (s *ArtifactTemplateService) buildPrimaryArtifact(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	if isCDCYAMLJob(job) {
		return s.buildCDCYAML(job, source, table)
	}
	return s.buildSQL(job, source, table)
}

func (s *ArtifactTemplateService) ResourceRefs(job domain.SyncJob) domain.ArtifactResources {
	baseName := s.resourceBaseName(job)
	return domain.ArtifactResources{
		Namespace:            s.cfg.KubernetesNamespace,
		BaseName:             baseName,
		ConfigMapName:        k8sJoinedName(baseName, "artifacts", 52),
		FlinkDeploymentName:  baseName,
		CronJobName:          k8sJoinedName(baseName, "scheduler", 52),
		JobManagerPodPrefix:  k8sJoinedName(baseName, "jm", 58),
		TaskManagerPodPrefix: k8sJoinedName(baseName, "tm", 58),
		LabelSelector:        fmt.Sprintf("app.kubernetes.io/part-of=lakehouse-platform,lakehouse-platform/job-id=%s", job.ID),
	}
}

func (s *ArtifactTemplateService) buildSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	if isCDCJob(job) {
		if job.SQLMode == domain.SQLModeCustom && strings.TrimSpace(job.SQLOverride) != "" {
			userSQL := stripManagedBootstrapSQL(job.SQLOverride)
			return s.buildCustomCDCSQL(job, source, table, userSQL)
		}
		return s.buildCDCSQL(job, source, table)
	}
	if isLakehouseEndpoint(job.SourceID) && isLakehouseEndpoint(job.TargetSourceID) {
		return s.buildLakehouseToLakehouseSQL(job), nil
	}
	if !isLakehouseEndpoint(job.TargetSourceID) {
		return s.buildLakehouseToClickHouseSQL(job, source, table)
	}

	if job.SQLMode == domain.SQLModeCustom && job.SQLOverride != "" {
		userSQL := stripManagedMetadataSQL(strings.TrimSpace(job.SQLOverride))
		userSQL = s.injectManagedMetadataSQL(job, table, userSQL)
		return s.buildCustomSQLWithManagedBootstrap(job, source, table, userSQL)
	}

	if err := validateJobSourceCompatibility(source); err != nil {
		return "", err
	}

	bootstrapSQL, err := s.buildManagedBootstrapSQL(job, source, table)
	if err != nil {
		return "", err
	}
	userSQL := s.buildGeneratedUserSQL(job, source, table)
	userSQL = s.injectManagedMetadataSQL(job, table, userSQL)
	return bootstrapSQL + "\n\n" + userSQL, nil
}

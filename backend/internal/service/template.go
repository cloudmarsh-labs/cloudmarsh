package service

import (
	"errors"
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
	dorisFlinkDeploymentTemplate        string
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
	preview := s.buildArtifactPreview(job, sql)
	if isPaimonSource(source) {
		return s.preparePaimonArtifacts(job, source, table, preview)
	}
	return preview, nil
}

func (s *ArtifactTemplateService) BuildCDCYAML(
	job domain.SyncJob,
	source domain.SourceInstance,
	target domain.SourceInstance,
	tables []domain.SourceTable,
) (domain.ArtifactPreview, error) {
	sql, err := s.buildCDCYAMLForEndpoints(job, source, target, tables)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	return s.buildArtifactPreview(job, sql), nil
}

func (s *ArtifactTemplateService) buildArtifactPreview(job domain.SyncJob, sql string) domain.ArtifactPreview {
	resources := s.ResourceRefs(job)

	flinkDeploymentYAML := s.buildGeneratedFlinkDeployment(job)
	if isDorisSyncJob(job) {
		flinkDeploymentYAML = s.buildDorisFlinkDeployment(job)
	}
	if override := strings.TrimSpace(job.FlinkDeploymentOverride); override != "" &&
		(!isAccelerationJob(job) || !isLegacyAccelerationFlinkDeployment(override)) &&
		!isCustomDorisFlinkDeployment(job) {
		flinkDeploymentYAML = override
	}

	cronJobYAML := s.buildGeneratedCronJob(job)
	if isDorisSyncJob(job) {
		cronJobYAML = s.buildDorisCronJob(job)
	}
	if isCDCYAMLJob(job) {
		cronJobYAML = "# CDC YAML tasks run as a long-lived FlinkDeployment; CronJob disabled."
	} else if isAccelerationJob(job) {
		cronJobYAML = "# Acceleration tasks require ClickHouse preparation before each run; CronJob disabled."
	}
	if isDorisSyncJob(job) && job.SQLMode != domain.SQLModeTemplate {
		cronJobYAML = "# Doris custom SQL does not use the managed Stream Load sink; CronJob disabled."
	}
	if !isAccelerationJob(job) && job.Schedule.Enabled && shouldUseCronJobOverride(job.CronJobOverride) {
		cronJobYAML = job.CronJobOverride
	}

	return domain.ArtifactPreview{
		SQL:                 sql,
		FlinkDeploymentYAML: flinkDeploymentYAML,
		CronJobYAML:         cronJobYAML,
		Resources:           resources,
	}
}

func isLegacyAccelerationFlinkDeployment(value string) bool {
	return strings.Contains(value, "lakehouse-acceleration-runner") ||
		strings.Contains(value, "com.lakehouse.flink.acceleration.AccelerationSqlRunner") ||
		strings.Contains(value, "/rendered-sql/config.yaml")
}

// A Doris task with a user-managed SQL statement cannot be generated into the
// platform's Stream Load sink. Its custom FlinkDeployment must therefore remain
// the artifact authored in the task detail view.
func isCustomDorisFlinkDeployment(job domain.SyncJob) bool {
	return isDorisSyncJob(job) && job.SQLMode == domain.SQLModeCustom
}

func (s *ArtifactTemplateService) buildPrimaryArtifact(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	if isCDCYAMLJob(job) {
		return s.buildCDCYAML(job, source, table)
	}
	if isAccelerationJob(job) {
		return s.buildAccelerationSQL(job, source, table)
	}
	if isDorisSyncJob(job) {
		if job.SQLMode == domain.SQLModeCustom {
			return stripManagedBootstrapSQL(strings.TrimSpace(job.SQLOverride)), nil
		}
		return s.buildLakehouseToDorisSQL(job)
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
	if isKafkaSource(source) || isKafkaJob(job) {
		if source.Type != domain.SourceTypeKafka {
			return "", errors.New("Kafka 任务的同步源必须是 Kafka 数据源")
		}
		return s.buildKafkaSQL(job, source, table)
	}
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
	if isPaimonSource(source) {
		if job.SQLMode == domain.SQLModeCustom && strings.TrimSpace(job.SQLOverride) != "" {
			return s.buildPaimonCustomSQL(job, source, table)
		}
		return s.buildPaimonToIcebergSQL(job, source, table)
	}
	if !isLakehouseEndpoint(job.TargetSourceID) {
		if isDorisSyncJob(job) {
			return s.buildLakehouseToDorisSQL(job)
		}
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

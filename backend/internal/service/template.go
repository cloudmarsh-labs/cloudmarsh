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
}

func NewArtifactTemplateService(cfg config.Config) *ArtifactTemplateService {
	return &ArtifactTemplateService{
		cfg: cfg,
	}
}

func (s *ArtifactTemplateService) Build(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (domain.ArtifactPreview, error) {
	return s.BuildWithSourceTables(job, source, []domain.SourceTable{table})
}

// BuildWithSourceTables renders a job from an ordered source table list. It is
// used by MongoDB CDC SQL jobs that explicitly selected multiple collections.
func (s *ArtifactTemplateService) BuildWithSourceTables(job domain.SyncJob, source domain.SourceInstance, tables []domain.SourceTable) (domain.ArtifactPreview, error) {
	if len(tables) == 0 {
		tables = []domain.SourceTable{{}}
	}
	sql, err := s.buildPrimaryArtifactWithTables(job, source, tables)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	preview := s.buildArtifactPreview(job, sql)
	if isPaimonSource(source) {
		return s.preparePaimonArtifacts(job, source, tables[0], preview)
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
	if isFlinkArtifactImageMode(s.cfg.FlinkArtifactMode) {
		flinkDeploymentYAML = stripFlinkSharedArtifacts(flinkDeploymentYAML)
	} else {
		flinkDeploymentYAML = ensurePostgreSQLDriverArtifacts(flinkDeploymentYAML, s.cfg.PostgreSQLDriverJarURL)
	}
	if override := strings.TrimSpace(job.FlinkDeploymentOverride); override != "" &&
		(!isAccelerationJob(job) || !isLegacyAccelerationFlinkDeployment(override)) {
		flinkDeploymentYAML = override
	}

	cronJobYAML := s.buildGeneratedCronJob(job)
	if isCDCYAMLJob(job) {
		cronJobYAML = "# CDC tasks run as a long-lived FlinkDeployment; CronJob disabled."
	} else if isAccelerationJob(job) {
		cronJobYAML = "# Acceleration tasks require ClickHouse preparation before each run; CronJob disabled."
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

func (s *ArtifactTemplateService) buildPrimaryArtifact(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	return s.buildPrimaryArtifactWithTables(job, source, []domain.SourceTable{table})
}

func (s *ArtifactTemplateService) buildPrimaryArtifactWithTables(job domain.SyncJob, source domain.SourceInstance, tables []domain.SourceTable) (string, error) {
	table := tables[0]
	if isCDCYAMLJob(job) {
		return s.buildCDCYAML(job, source, table)
	}
	if isAccelerationJob(job) {
		return s.buildAccelerationSQL(job, source, table)
	}
	if isCDCJob(job) && source.Type == domain.SourceTypeMongoDB && len(tables) > 1 &&
		!(job.SQLMode == domain.SQLModeCustom && strings.TrimSpace(job.SQLOverride) != "") {
		return s.buildMongoDBCDCSQLForTables(job, source, tables)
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
	if source.Type == domain.SourceTypeMySQL {
		if _, err := parseMySQLConnectionOptions(source.ConnectionOptions); err != nil {
			return "", err
		}
	}
	if isKafkaSource(source) || isKafkaJob(job) {
		if source.Type != domain.SourceTypeKafka {
			return "", errors.New("Kafka 任务的同步源必须是 Kafka 数据源")
		}
		return s.buildKafkaSQL(job, source, table)
	}
	if isStandaloneSQLJob(job) && strings.TrimSpace(job.SQLOverride) == "" &&
		(strings.TrimSpace(job.SourceDatabase) == "" || strings.TrimSpace(job.SourceTable) == "" ||
			strings.TrimSpace(job.TargetDatabase) == "" || strings.TrimSpace(job.TargetTable) == "") {
		return "", nil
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

package service

import (
	"bytes"
	"errors"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"lakehouse-platform/backend/internal/domain"
)

func applyJobAccelerationArtifactOverrides(job domain.SyncJob, preview JobAccelerationPreview) JobAccelerationPreview {
	if override := strings.TrimSpace(job.SQLOverride); shouldApplyJobAccelerationRunnerOverride(override) {
		preview.RunnerConfigYAML = normalizeJobAccelerationRunnerOverride(override, preview.RunnerConfigYAML)
	}
	if override := strings.TrimSpace(job.FlinkDeploymentOverride); shouldApplyJobAccelerationDeploymentOverride(override, preview.Resources.FlinkDeploymentName) {
		preview.FlinkDeploymentYAML = override
	}
	preview.Artifacts = buildJobAccelerationPreviewArtifacts(preview)
	return preview
}

func shouldApplyJobAccelerationRunnerOverride(override string) bool {
	if strings.TrimSpace(override) == "" {
		return false
	}

	var root yaml.Node
	if err := yaml.Unmarshal([]byte(override), &root); err != nil {
		return false
	}
	mapping := yamlDocumentMapping(&root)
	if mapping == nil {
		return false
	}

	if getScalarValue(mapping, "version") == "" || getScalarValue(mapping, "sqlFile") == "" {
		return false
	}
	if mappingChild(mapping, "iceberg") == nil || mappingChild(mapping, "clickhouse") == nil || mappingChild(mapping, "sync") == nil {
		return false
	}
	return true
}

func shouldApplyJobAccelerationDeploymentOverride(override string, expectedName string) bool {
	override = strings.TrimSpace(override)
	expectedName = strings.TrimSpace(expectedName)
	if override == "" {
		return false
	}
	if expectedName == "" {
		return strings.Contains(override, "kind: FlinkDeployment") && isJobAccelerationDeploymentManifest(override)
	}
	return validateManifestKindName(override, "FlinkDeployment", expectedName) == nil &&
		isJobAccelerationDeploymentManifest(override)
}

func normalizeJobAccelerationRunnerOverride(override string, generated string) string {
	managedID := jobAccelerationRunnerConfigSyncID(generated)
	if managedID == "" {
		return override
	}

	var root yaml.Node
	if err := yaml.Unmarshal([]byte(override), &root); err != nil {
		return override
	}
	mapping := yamlDocumentMapping(&root)
	if mapping == nil {
		return override
	}
	syncNode := ensureMappingChild(mapping, "sync")
	setStringScalar(syncNode, "id", managedID)
	rendered, err := marshalYAMLNodeWithIndent(&root, 2)
	if err != nil {
		return override
	}
	return strings.TrimSpace(rendered) + "\n"
}

func jobAccelerationRunnerConfigSyncID(configYAML string) string {
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(configYAML), &root); err != nil {
		return ""
	}
	mapping := yamlDocumentMapping(&root)
	if mapping == nil {
		return ""
	}
	return strings.TrimSpace(getScalarValue(mappingChild(mapping, "sync"), "id"))
}

func marshalYAMLNodeWithIndent(node *yaml.Node, indent int) (string, error) {
	var buffer bytes.Buffer
	encoder := yaml.NewEncoder(&buffer)
	encoder.SetIndent(indent)
	if err := encoder.Encode(node); err != nil {
		_ = encoder.Close()
		return "", err
	}
	if err := encoder.Close(); err != nil {
		return "", err
	}
	return buffer.String(), nil
}

func isJobAccelerationDeploymentManifest(manifest string) bool {
	manifest = strings.TrimSpace(manifest)
	if manifest == "" {
		return false
	}
	required := []string{
		"kind: FlinkDeployment",
		"lakehouse-acceleration-runner",
		"entryClass: com.lakehouse.flink.acceleration.AccelerationSqlRunner",
		"/rendered-sql/config.yaml",
		"acceleration-usrlib",
	}
	for _, part := range required {
		if !strings.Contains(manifest, part) {
			return false
		}
	}
	forbidden := []string{
		"flink-sql-runner-example",
		"entryClass: org.apache.flink.examples.SqlRunner",
		"args:\n      - /rendered-sql/statements.sql",
		"USRLIB_DIR=${SHARED_ROOT}/usrlib",
		"subPath: usrlib",
	}
	for _, part := range forbidden {
		if strings.Contains(manifest, part) {
			return false
		}
	}
	return true
}

func jobAccelerationArtifactPreview(preview JobAccelerationPreview) domain.ArtifactPreview {
	return domain.ArtifactPreview{
		SQL:                 preview.RunnerConfigYAML,
		FlinkDeploymentYAML: preview.FlinkDeploymentYAML,
		CronJobYAML:         jobAccelerationCronJobDisabledYAML,
		AdditionalFiles: map[string]string{
			"config.yaml":    preview.RunnerConfigYAML,
			"statements.sql": preview.FlinkSQL,
		},
		Resources: domain.ArtifactResources{
			Namespace:            preview.Resources.Namespace,
			BaseName:             preview.Resources.BaseName,
			ConfigMapName:        preview.Resources.ConfigMapName,
			FlinkDeploymentName:  preview.Resources.FlinkDeploymentName,
			CronJobName:          preview.Resources.CronJobName,
			JobManagerPodPrefix:  preview.Resources.JobManagerPodPrefix,
			TaskManagerPodPrefix: preview.Resources.TaskManagerPodPrefix,
			LabelSelector:        preview.Resources.LabelSelector,
		},
	}
}

func (s *JobAccelerationService) UpdateArtifacts(
	auth AuthContext,
	jobID string,
	input UpdateJobArtifactsInput,
) (domain.ArtifactPreview, error) {
	job, err := s.loadAcceleratableJob(auth.CurrentTenantID, jobID)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if err := s.validateJobAccelerationArtifactOverrides(auth, job, input); err != nil {
		return domain.ArtifactPreview{}, err
	}

	job.SQLMode = domain.SQLModeCustom
	job.SQLOverride = strings.TrimSpace(input.SQL)
	job.FlinkDeploymentOverride = strings.TrimSpace(input.FlinkDeploymentYAML)
	job.CronJobOverride = ""
	job.UpdatedAt = time.Now().UTC()

	preview, err := s.buildArtifactPreviewForJob(auth, job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if err := s.ValidateArtifacts(auth, job.ID, preview); err != nil {
		return domain.ArtifactPreview{}, err
	}
	if strings.TrimSpace(input.SQL) != "" {
		job.SQLOverride = strings.TrimSpace(preview.SQL)
	}
	if strings.TrimSpace(input.FlinkDeploymentYAML) != "" {
		job.FlinkDeploymentOverride = strings.TrimSpace(preview.FlinkDeploymentYAML)
	}
	job.ComponentMetricsEnabled = jobHasComponentMetrics(job.FlinkDeploymentOverride)
	if err := s.store.UpdateJob(job); err != nil {
		return domain.ArtifactPreview{}, err
	}
	return preview, nil
}

func (s *JobAccelerationService) validateJobAccelerationArtifactOverrides(
	auth AuthContext,
	job domain.SyncJob,
	input UpdateJobArtifactsInput,
) error {
	if config := strings.TrimSpace(input.SQL); config != "" && !shouldApplyJobAccelerationRunnerOverride(config) {
		return errors.New("任务加速 config.yaml 必须包含 version、sqlFile、iceberg、clickhouse 和 sync 配置")
	}
	manifest := strings.TrimSpace(input.FlinkDeploymentYAML)
	if manifest == "" {
		return nil
	}
	runtimeJob, err := s.buildRuntimeJobForAcceleratableJob(auth, job.ID)
	if err != nil {
		return err
	}
	expectedName := s.templates.ResourceRefs(runtimeJob).FlinkDeploymentName
	if !shouldApplyJobAccelerationDeploymentOverride(manifest, expectedName) {
		return errors.New("任务加速 FlinkDeployment 必须使用受平台管理的资源名、lakehouse-acceleration-runner 和 /rendered-sql/config.yaml")
	}
	return nil
}

func (s *JobAccelerationService) ValidateArtifacts(
	auth AuthContext,
	jobID string,
	preview domain.ArtifactPreview,
) error {
	runtimeJob, err := s.buildRuntimeJobForAcceleratableJob(auth, jobID)
	if err != nil {
		return err
	}
	if err := s.templates.ValidateRuntimeArtifactNames(
		runtimeJob,
		preview.FlinkDeploymentYAML,
		preview.CronJobYAML,
	); err != nil {
		return err
	}
	if strings.TrimSpace(preview.FlinkDeploymentYAML) != "" &&
		!isJobAccelerationDeploymentManifest(preview.FlinkDeploymentYAML) {
		return errors.New("任务加速 FlinkDeployment 必须使用 lakehouse-acceleration-runner 和 /rendered-sql/config.yaml")
	}
	return nil
}

func (s *JobAccelerationService) buildArtifactPreviewForJob(
	auth AuthContext,
	job domain.SyncJob,
) (domain.ArtifactPreview, error) {
	resolved, err := s.resolveDetailContext(auth, job.ID)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	resolved.job = job

	preview, _, _, err := s.buildAccelerationRuntime(auth, resolved)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	return jobAccelerationArtifactPreview(preview), nil
}

func (s *JobAccelerationService) buildRuntimeJobForAcceleratableJob(
	auth AuthContext,
	jobID string,
) (domain.SyncJob, error) {
	resolved, err := s.resolveDetailContext(auth, jobID)
	if err != nil {
		return domain.SyncJob{}, err
	}
	_, runtimeJob, _, err := s.buildAccelerationRuntime(auth, resolved)
	if err != nil {
		return domain.SyncJob{}, err
	}
	return runtimeJob, nil
}

func (s *JobAccelerationService) RuntimeResources(job domain.SyncJob) (domain.ArtifactResources, error) {
	if s == nil || s.templates == nil {
		return domain.ArtifactResources{}, errors.New("数据加速服务未初始化")
	}
	if !isAccelerationJob(job) {
		return s.templates.ResourceRefs(job), nil
	}
	runtimeJob, err := s.buildRuntimeJobForAcceleratableJob(syntheticJobAccelerationAuth(job), job.ID)
	if err != nil {
		return domain.ArtifactResources{}, err
	}
	return s.templates.ResourceRefs(runtimeJob), nil
}

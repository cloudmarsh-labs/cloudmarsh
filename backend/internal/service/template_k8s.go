package service

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) BuildConfigMapYAML(job domain.SyncJob, preview domain.ArtifactPreview) string {
	files := map[string]string{"statements.sql": preview.SQL}
	if isCDCYAMLJob(job) {
		files = map[string]string{"pipeline.yaml": preview.SQL}
	}
	for name, content := range preview.AdditionalFiles {
		if strings.TrimSpace(name) != "" {
			files[name] = content
		}
	}
	if isPaimonJob(job) && strings.TrimSpace(preview.SQL) != "" {
		files["statements.sql"] = preview.SQL
	}
	return fmt.Sprintf(`apiVersion: v1
kind: ConfigMap
metadata:
  name: %s
  namespace: %s
  labels:
%s
data:
%s
`,
		preview.Resources.ConfigMapName,
		s.cfg.KubernetesNamespace,
		s.resourceLabelsYAML(job, 4),
		artifactConfigMapDataYAML(files),
	)
}

func artifactConfigMapDataYAML(files map[string]string) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var output strings.Builder
	for _, name := range names {
		if output.Len() > 0 {
			output.WriteByte('\n')
		}
		fmt.Fprintf(&output, "  %s: |\n%s", name, indentYAML(strings.TrimRight(files[name], "\r\n"), 4))
	}
	return strings.TrimRight(output.String(), "\n")
}

func (s *ArtifactTemplateService) buildGeneratedFlinkDeployment(job domain.SyncJob) string {
	if isCDCYAMLJob(job) {
		return s.buildGeneratedCDCYAMLFlinkDeployment(job)
	}
	if isAccelerationJob(job) {
		return s.buildGeneratedDefaultFlinkDeployment(job)
	}
	if isPostgreSQLCDCJob(job) {
		// Route PostgreSQL CDC before the generic Kafka/CDC branches: a
		// self-contained PostgreSQL CDC deployment must strip the legacy
		// downloader regardless of any Kafka config attached to the job.
		return s.patchPostgreSQLCDCDeployment(job, s.buildGeneratedDefaultFlinkDeployment(job))
	}
	if isKafkaJob(job) {
		return s.patchKafkaDeploymentRuntime(s.buildGeneratedDefaultFlinkDeployment(job))
	}
	if isCDCJob(job) {
		return s.patchCDCDeploymentRuntime(s.buildGeneratedDefaultFlinkDeployment(job))
	}
	if isLakehouseEndpoint(job.SourceID) && isLakehouseEndpoint(job.TargetSourceID) {
		return s.buildGeneratedLakehouseFlinkDeployment(job)
	}
	return s.buildGeneratedDefaultFlinkDeployment(job)
}

func (s *ArtifactTemplateService) buildGeneratedDefaultFlinkDeployment(job domain.SyncJob) string {
	template := s.flinkDeploymentTemplateFormat()
	if isKafkaJob(job) || isCDCJob(job) {
		template = withoutBuiltinBatchTuning(template)
	}
	return s.buildGeneratedFlinkDeploymentWithTemplate(job, template)
}

func (s *ArtifactTemplateService) buildGeneratedLakehouseFlinkDeployment(job domain.SyncJob) string {
	template := s.lakehouseFlinkDeploymentTemplateFormat()
	return s.buildGeneratedFlinkDeploymentWithTemplate(job, template)
}

// withoutBuiltinBatchTuning derives the streaming baseline from the built-in
// batch-tuned default. Customized templates are left untouched.
func withoutBuiltinBatchTuning(template string) string {
	if isBuiltinFlinkDefaultTemplate(template) {
		return streamingFlinkDeploymentTemplate()
	}
	return template
}

// isDumpFlinkDeploymentRenderTemplate reports whether the template is one of
// the dump-built deployment baselines. Those templates must render the exact
// form resources and original Flink memory configuration without injecting
// extra JVM memory keys or raising process memory minimums.
func isDumpFlinkDeploymentRenderTemplate(template string) bool {
	return template == defaultFlinkDeploymentTemplate() ||
		template == defaultLakehouseFlinkDeploymentTemplate() ||
		template == streamingFlinkDeploymentTemplate()
}

func (s *ArtifactTemplateService) buildGeneratedAccelerationFlinkDeployment(job domain.SyncJob) string {
	runnerJarURL := strings.TrimSpace(s.cfg.FlinkAccelerationRunnerJarURL)
	template := s.accelerationFlinkDeploymentTemplateFormat()
	parallelism := maxInt(job.Resources.Parallelism, 1)
	template = upsertFlinkConfigurationEntry(template, "execution.runtime-mode", `"streaming"`)
	template = upsertFlinkConfigurationEntry(template, "table.dynamic-table-options.enabled", `"true"`)
	template = upsertFlinkConfigurationEntry(template, "parallelism.default", fmt.Sprintf(`"%d"`, parallelism))
	template = upsertFlinkConfigurationEntry(
		template,
		"table.exec.resource.default-parallelism",
		fmt.Sprintf(`"%d"`, parallelism),
	)
	template = upsertFlinkConfigurationEntry(template, "restart-strategy.fixed-delay.attempts", `"1"`)
	template = upsertFlinkConfigurationEntry(template, "restart-strategy.fixed-delay.delay", `"10s"`)
	template = replaceFlinkSQLRunnerJarNames(template, "lakehouse-acceleration-runner.jar")
	template = strings.ReplaceAll(template, "org.apache.flink.examples.SqlRunner", "com.lakehouse.flink.acceleration.AccelerationSqlRunner")
	template = strings.ReplaceAll(template, "      - /rendered-sql/statements.sql", "      - /rendered-sql/config.yaml")
	flinkDeployment := s.buildGeneratedFlinkDeploymentWithTemplateAndRunner(job, template, runnerJarURL)
	return strings.ReplaceAll(flinkDeployment, "lakehouse-acceleration-runner.jar", accelerationRunnerJarFileName(runnerJarURL))
}

func accelerationRunnerJarFileName(rawURL string) string {
	const fallback = "lakehouse-acceleration-runner.jar"
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return fallback
	}
	if queryIndex := strings.Index(trimmed, "?"); queryIndex >= 0 {
		trimmed = trimmed[:queryIndex]
	}
	if fragmentIndex := strings.Index(trimmed, "#"); fragmentIndex >= 0 {
		trimmed = trimmed[:fragmentIndex]
	}
	if slashIndex := strings.LastIndex(trimmed, "/"); slashIndex >= 0 {
		trimmed = trimmed[slashIndex+1:]
	}
	if trimmed == "" || !strings.HasSuffix(strings.ToLower(trimmed), ".jar") {
		return fallback
	}
	return trimmed
}

func (s *ArtifactTemplateService) buildGeneratedFlinkDeploymentWithTemplate(job domain.SyncJob, template string) string {
	return s.buildGeneratedFlinkDeploymentWithTemplateAndRunner(job, template, s.cfg.FlinkRunnerJarURL)
}

func (s *ArtifactTemplateService) buildGeneratedFlinkDeploymentWithTemplateAndRunner(job domain.SyncJob, template string, runnerJarURL string) string {
	resources := s.ResourceRefs(job)
	runtimeResources := normalizeFlinkRuntimeResources(job.Resources)
	tuneMemory := true
	if isDumpFlinkDeploymentRenderTemplate(template) {
		runtimeResources = job.Resources
		tuneMemory = false
	}
	rendered := renderFlinkDeploymentTemplateWithMemoryTuning(template, runtimeResources, tuneMemory,
		resources.FlinkDeploymentName,
		s.cfg.KubernetesNamespace,
		s.resourceLabelsYAML(job, 4),
		s.cfg.KubernetesFlinkImage,
		s.cfg.KubernetesFlinkSA,
		runtimeResources.TaskManagerReplicas,
		s.flinkHAStorageDir(job),
		s.flinkCheckpointDir(job),
		s.flinkSavepointDir(job),
		s.checkpointInterval(job),
		s.cfg.S3Endpoint,
		s.cfg.S3PathStyleAccess,
		s.cfg.S3AccessKey,
		s.cfg.S3SecretKey,
		s.resourceLabelsYAML(job, 8),
		resources.ConfigMapName,
		s.cfg.FlinkJarsPVC,
		s.cfg.FetchDepsImage,
		s.cfg.FetchDepsImage,
		runnerJarURL,
		s.cfg.IcebergRuntimeJarURL,
		s.cfg.IcebergAWSBundleJarURL,
		s.cfg.MySQLDriverJarURL,
		s.cfg.ClickHouseDriverJarURL,
		s.cfg.ClickHouseFlinkJarURL,
		s.cfg.HadoopClientAPIJarURL,
		s.cfg.HadoopClientRuntimeJarURL,
		s.cfg.S3PrestoPluginJarURL,
		s.cfg.FlinkParquetJarURL,
		s.cfg.FlinkJDBCConnectorJarURL,
		s.cfg.HTTPCore5JarURL,
		s.cfg.HTTPClient5JarURL,
		s.cfg.HTTPCore5H2JarURL,
		runtimeResources.Parallelism)
	if strings.EqualFold(strings.TrimSpace(s.cfg.FlinkArtifactMode), "image") {
		rendered = stripFlinkSharedArtifacts(rendered)
	} else {
		rendered = ensurePostgreSQLDriverArtifacts(rendered, s.cfg.PostgreSQLDriverJarURL)
	}
	return rendered
}

func ensurePostgreSQLDriverArtifacts(rendered, driverURL string) string {
	driverURL = strings.TrimSpace(driverURL)
	if rendered == "" || driverURL == "" || strings.Contains(rendered, "corejars/postgresql.jar") {
		return rendered
	}
	if strings.HasPrefix(driverURL, "local:///opt/flink/") {
		return rendered
	}
	downloadMarker := `              download_if_missing "${COREJARS_DIR}/clickhouse-jdbc.jar" `
	if strings.Contains(rendered, downloadMarker) {
		lineEnd := strings.Index(rendered[strings.Index(rendered, downloadMarker):], "\n")
		if lineEnd >= 0 {
			at := strings.Index(rendered, downloadMarker) + lineEnd
			rendered = rendered[:at] + fmt.Sprintf("\n              download_if_missing \"${COREJARS_DIR}/postgresql.jar\" \"%s\"", driverURL) + rendered[at:]
		}
	}

	mountMarker := `              subPath: corejars/mysql-connector-j.jar`
	if strings.Contains(rendered, mountMarker) {
		rendered = strings.Replace(rendered, mountMarker, mountMarker+"\n            - name: shared-jars\n              mountPath: /opt/flink/lib/postgresql.jar\n              subPath: corejars/postgresql.jar", 1)
	}

	return rendered
}

func (s *ArtifactTemplateService) buildGeneratedCronJob(job domain.SyncJob) string {
	cron := strings.TrimSpace(job.Schedule.Cron)
	suspend := !job.Schedule.Enabled
	if cron == "" {
		cron = "0 0 * * *"
	}
	resources := s.ResourceRefs(job)
	return fmt.Sprintf(`apiVersion: batch/v1
kind: CronJob
metadata:
  name: %s
  namespace: %s
  labels:
%s
spec:
  schedule: "%s"
  suspend: %t
  timeZone: "Asia/Shanghai"
  startingDeadlineSeconds: 300
  concurrencyPolicy: Replace
  successfulJobsHistoryLimit: 3
  failedJobsHistoryLimit: 3
  jobTemplate:
    metadata:
      labels:
%s
    spec:
      activeDeadlineSeconds: 180
      backoffLimit: 1
      template:
        metadata:
          labels:
%s
        spec:
          serviceAccountName: %s
          restartPolicy: Never
          containers:
            - name: trigger
              image: %s
              env:
                - name: TZ
                  value: "Asia/Shanghai"
              command:
                - /bin/sh
                - -c
                - |
                  RESTART_NONCE="$(date +%%s)"
                  echo "[$(date)] Patching FlinkDeployment restartNonce=${RESTART_NONCE}..."
                  kubectl patch flinkdeployment %s -n %s --type merge -p "{\"spec\":{\"restartNonce\":${RESTART_NONCE}}}"
                  echo "[$(date)] Done."
`, resources.CronJobName, s.cfg.KubernetesNamespace, s.resourceLabelsYAML(job, 4), cron, suspend, s.resourceLabelsYAML(job, 8), s.resourceLabelsYAML(job, 12), s.cfg.KubernetesCronJobSA, s.cfg.KubernetesKubectlImage, resources.FlinkDeploymentName, s.cfg.KubernetesNamespace)
}

func (s *ArtifactTemplateService) configMapName(job domain.SyncJob) string {
	return s.ResourceRefs(job).ConfigMapName
}

func (s *ArtifactTemplateService) flinkDeploymentName(job domain.SyncJob) string {
	return s.ResourceRefs(job).FlinkDeploymentName
}

func (s *ArtifactTemplateService) cronJobName(job domain.SyncJob) string {
	return s.ResourceRefs(job).CronJobName
}

func shouldUseCronJobOverride(value string) bool {
	trimmed := strings.TrimSpace(value)
	return trimmed != "" && !strings.HasPrefix(trimmed, "#")
}

func (s *ArtifactTemplateService) flinkHAStorageDir(job domain.SyncJob) string {
	return fmt.Sprintf("%s/ha/%s", strings.TrimRight(s.cfg.FlinkStateRoot, "/"), s.flinkDeploymentName(job))
}

func (s *ArtifactTemplateService) flinkCheckpointDir(job domain.SyncJob) string {
	return fmt.Sprintf("%s/checkpoints/%s", strings.TrimRight(s.cfg.FlinkStateRoot, "/"), s.flinkDeploymentName(job))
}

func (s *ArtifactTemplateService) flinkSavepointDir(job domain.SyncJob) string {
	return fmt.Sprintf("%s/savepoints/%s", strings.TrimRight(s.cfg.FlinkStateRoot, "/"), s.flinkDeploymentName(job))
}

func (s *ArtifactTemplateService) checkpointInterval(job domain.SyncJob) string {
	if isCDCYAMLJob(job) && job.CDCYAMLConfig != nil && strings.TrimSpace(job.CDCYAMLConfig.CheckpointInterval) != "" {
		return strings.TrimSpace(job.CDCYAMLConfig.CheckpointInterval)
	}
	if job.SyncMode == domain.SyncModeIncremental || job.SyncMode == domain.SyncModeCDC {
		return "60s"
	}
	return "120s"
}

func indentYAML(value string, spaces int) string {
	padding := strings.Repeat(" ", spaces)
	lines := strings.Split(strings.TrimRight(value, "\n"), "\n")
	for index, line := range lines {
		lines[index] = padding + line
	}
	return strings.Join(lines, "\n")
}

func k8sName(value string) string {
	normalized := strings.ToLower(value)
	normalized = regexp.MustCompile(`[^a-z0-9-]+`).ReplaceAllString(normalized, "-")
	normalized = strings.Trim(normalized, "-")
	if normalized == "" {
		return "lakehouse-job"
	}
	if len(normalized) > 53 {
		return normalized[:53]
	}
	return normalized
}

func k8sJoinedName(base, suffix string, maxLen int) string {
	joined := k8sName(strings.Trim(strings.Join([]string{base, suffix}, "-"), "-"))
	if maxLen <= 0 || len(joined) <= maxLen {
		return joined
	}
	return strings.Trim(joined[:maxLen], "-")
}

func (s *ArtifactTemplateService) resourceLabelsYAML(job domain.SyncJob, spaces int) string {
	padding := strings.Repeat(" ", spaces)
	safeName := s.resourceBaseName(job)
	return strings.Join([]string{
		fmt.Sprintf("%sapp.kubernetes.io/name: lakehouse-platform", padding),
		fmt.Sprintf("%sapp.kubernetes.io/part-of: lakehouse-platform", padding),
		fmt.Sprintf("%sapp.kubernetes.io/managed-by: lakehouse-platform-api", padding),
		fmt.Sprintf("%slakehouse-platform/job-id: %q", padding, job.ID),
		fmt.Sprintf("%slakehouse-platform/job-name: %q", padding, safeName),
	}, "\n")
}

func shortK8sSuffix(value string) string {
	cleaned := regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(value), "")
	if cleaned == "" {
		return "runtime"
	}
	if len(cleaned) > 8 {
		return cleaned[len(cleaned)-8:]
	}
	return cleaned
}

func trimK8sToken(value string, maxLen int) string {
	value = strings.Trim(value, "-")
	if maxLen <= 0 || len(value) <= maxLen {
		return value
	}
	return strings.Trim(value[:maxLen], "-")
}

package service

import (
	"fmt"
	"regexp"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) BuildConfigMapYAML(job domain.SyncJob, preview domain.ArtifactPreview) string {
	return fmt.Sprintf(`apiVersion: v1
kind: ConfigMap
metadata:
  name: %s
  namespace: %s
  labels:
%s
data:
  statements.sql: |
%s
  flinkdeployment.yaml: |
%s
`,
		preview.Resources.ConfigMapName,
		s.cfg.KubernetesNamespace,
		s.resourceLabelsYAML(job, 4),
		indentYAML(preview.SQL, 4),
		indentYAML(preview.FlinkDeploymentYAML, 4),
	)
}

func (s *ArtifactTemplateService) buildGeneratedFlinkDeployment(job domain.SyncJob) string {
	if isCDCJob(job) {
		return s.patchCDCDeploymentRuntime(s.buildGeneratedDefaultFlinkDeployment(job))
	}
	if isLakehouseEndpoint(job.SourceID) && isLakehouseEndpoint(job.TargetSourceID) {
		return s.buildGeneratedLakehouseFlinkDeployment(job)
	}
	return s.buildGeneratedDefaultFlinkDeployment(job)
}

func (s *ArtifactTemplateService) buildGeneratedDefaultFlinkDeployment(job domain.SyncJob) string {
	return s.buildGeneratedFlinkDeploymentWithTemplate(job, s.flinkDeploymentTemplateFormat())
}

func (s *ArtifactTemplateService) buildGeneratedLakehouseFlinkDeployment(job domain.SyncJob) string {
	return s.buildGeneratedFlinkDeploymentWithTemplate(job, s.lakehouseFlinkDeploymentTemplateFormat())
}

func (s *ArtifactTemplateService) buildGeneratedFlinkDeploymentWithTemplate(job domain.SyncJob, template string) string {
	resources := s.ResourceRefs(job)
	return fmt.Sprintf(template,
		resources.FlinkDeploymentName,
		s.cfg.KubernetesNamespace,
		s.resourceLabelsYAML(job, 4),
		s.cfg.KubernetesFlinkImage,
		s.cfg.KubernetesFlinkSA,
		job.Resources.TaskManagerReplicas,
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
		s.cfg.FlinkRunnerJarURL,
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
		job.Resources.Parallelism)
}

func (s *ArtifactTemplateService) buildGeneratedCronJob(job domain.SyncJob) string {
	if !job.Schedule.Enabled {
		return "# scheduling disabled\n"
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
                  echo "[$(date)] Deleting old FlinkDeployment..."
                  kubectl delete flinkdeployment %s -n %s --ignore-not-found=true
                  echo "[$(date)] Waiting for cleanup..."
                  sleep 15
                  echo "[$(date)] Creating new FlinkDeployment..."
                  kubectl apply -f /opt/flink-deployment/flinkdeployment.yaml
                  echo "[$(date)] Done."
              volumeMounts:
                - name: flinkdeployment-artifact
                  mountPath: /opt/flink-deployment
          volumes:
            - name: flinkdeployment-artifact
              configMap:
                name: %s
                items:
                  - key: flinkdeployment.yaml
                    path: flinkdeployment.yaml
`, resources.CronJobName, s.cfg.KubernetesNamespace, s.resourceLabelsYAML(job, 4), job.Schedule.Cron, s.resourceLabelsYAML(job, 8), s.resourceLabelsYAML(job, 12), s.cfg.KubernetesCronJobSA, s.cfg.KubernetesKubectlImage, resources.FlinkDeploymentName, s.cfg.KubernetesNamespace, resources.ConfigMapName)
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

func (s *ArtifactTemplateService) resourceBaseName(job domain.SyncJob) string {
	namePart := trimK8sToken(k8sName(job.Name), 28)
	if namePart == "" {
		namePart = "lakehouse-job"
	}
	suffix := shortK8sSuffix(job.ID)
	return k8sJoinedName(namePart, suffix, 40)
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

package service

import (
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func jobHasComponentMetrics(yaml string) bool {
	return strings.Contains(yaml, "metrics.reporter.prom.factory.class")
}

func (s *JobService) cdcYAMLComponentMetricsDefault() bool {
	if s.templates == nil {
		return jobHasComponentMetrics(defaultCDCYAMLFlinkDeploymentYAMLTemplate())
	}
	return jobHasComponentMetrics(s.templates.cdcYAMLFlinkDeploymentTemplateFormat())
}

func (s *JobService) applyCDCYAMLComponentMetrics(job *domain.SyncJob) {
	if !isCDCYAMLJob(*job) {
		return
	}
	if override := strings.TrimSpace(job.FlinkDeploymentOverride); override != "" {
		job.ComponentMetricsEnabled = jobHasComponentMetrics(override)
		return
	}
	job.ComponentMetricsEnabled = s.cdcYAMLComponentMetricsDefault()
}

// The existing toggle changes the reporter keys in the saved artifact. Keep
// the label supplied by the built-in pod template in sync as well.
func syncCDCYAMLComponentMetricsLabel(manifest string, enabled bool) string {
	const on = "\n        lakehouse-platform/component-metrics: \"true\"\n"
	const off = "\n        lakehouse-platform/component-metrics: \"false\"\n"
	if enabled {
		return strings.Replace(manifest, off, on, 1)
	}
	return strings.Replace(manifest, on, off, 1)
}

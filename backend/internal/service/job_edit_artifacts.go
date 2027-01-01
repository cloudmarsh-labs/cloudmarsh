package service

import (
	"context"
	"errors"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

// JobArtifactOverrides is the explicit artifact diff submitted by the unified
// task editor. A nil field means "not submitted" and must preserve the saved
// custom content; an empty non-nil object enters joint edit mode without
// changing any custom artifact.
type JobArtifactOverrides struct {
	SQL                 *string `json:"sql"`
	FlinkDeploymentYAML *string `json:"flinkDeploymentYaml"`
	CronJobYAML         *string `json:"cronJobYaml"`
}

func artifactEditMode(input UpdateJobInput) bool {
	return input.ArtifactOverrides != nil
}

func normalizeArtifactOverrideSQL(job domain.SyncJob, raw string) string {
	if isCDCYAMLJob(job) {
		// pipeline.yaml is not wrapped in the managed bootstrap block and must
		// retain its exact custom YAML body (only outer whitespace is trimmed).
		return strings.TrimSpace(raw)
	}
	if isStandaloneSQLJob(job) {
		return raw
	}
	return stripManagedBootstrapSQL(raw)
}

// applyArtifactOverrides applies only explicitly submitted artifact fields to
// a job that has already been updated with the form fields. Unsubmitted fields
// keep the saved custom content from original, and form-only edits never turn
// a template task into a custom-SQL task.
func (s *JobService) applyArtifactOverrides(job *domain.SyncJob, original domain.SyncJob, input UpdateJobInput) error {
	overrides := input.ArtifactOverrides
	if overrides == nil {
		return nil
	}

	if overrides.SQL != nil {
		raw := *overrides.SQL
		if strings.TrimSpace(raw) == "" {
			if isStandaloneSQLJob(*job) {
				return errors.New("SQL 加工任务的 SQL 正文不能为空")
			}
			job.SQLMode = original.SQLMode
			job.SQLOverride = original.SQLOverride
		} else {
			cleanSQL := normalizeArtifactOverrideSQL(*job, raw)
			if cleanSQL == "" {
				if original.SQLMode == domain.SQLModeCustom && strings.TrimSpace(original.SQLOverride) != "" {
					job.SQLMode = original.SQLMode
					job.SQLOverride = original.SQLOverride
				} else {
					job.SQLMode = domain.SQLModeTemplate
					job.SQLOverride = ""
				}
			} else {
				job.SQLMode = domain.SQLModeCustom
				job.SQLOverride = cleanSQL
			}
			if isCDCYAMLJob(*job) {
				if err := validateCDCYAMLPipelineYAML(job.SQLOverride); err != nil {
					return err
				}
			}
		}
	} else {
		// The new protocol only trusts artifactOverrides.sql as the SQL diff.
		// Legacy sqlMode/sqlOverride payloads present in the same request must
		// not mark template SQL as custom or erase saved custom SQL.
		job.SQLMode = original.SQLMode
		job.SQLOverride = original.SQLOverride
	}

	if overrides.FlinkDeploymentYAML != nil {
		job.FlinkDeploymentOverride = *overrides.FlinkDeploymentYAML
		job.ComponentMetricsEnabled = jobHasComponentMetrics(job.FlinkDeploymentOverride)
	} else if strings.TrimSpace(job.FlinkDeploymentOverride) == "" && original.FlinkDeploymentOverride != "" {
		job.FlinkDeploymentOverride = original.FlinkDeploymentOverride
	}
	if overrides.CronJobYAML != nil {
		job.CronJobOverride = *overrides.CronJobYAML
	} else if strings.TrimSpace(job.CronJobOverride) == "" && original.CronJobOverride != "" {
		job.CronJobOverride = original.CronJobOverride
	}
	if isCDCYAMLJob(*job) {
		s.applyCDCYAMLComponentMetrics(job)
		job.FlinkDeploymentOverride = syncCDCYAMLComponentMetricsLabel(job.FlinkDeploymentOverride, job.ComponentMetricsEnabled)
	}
	return nil
}

// validateJointArtifactEdit runs the existing preview/runtime validations on
// the fully merged job before the single persistence operation.
func (s *JobService) validateJointArtifactEdit(auth AuthContext, job domain.SyncJob) error {
	if s.templates == nil {
		return nil
	}
	previewCtx := withIcebergKeyedWriteScope(context.Background(), &icebergKeyedWriteScope{checked: make(map[string]bool)})
	preview, err := s.buildPreviewContext(previewCtx, auth, job)
	if err != nil {
		return err
	}
	if err := validateCDCYAMLArtifacts(job, preview); err != nil {
		return err
	}
	return s.templates.ValidateRuntimeArtifactNames(job, preview.FlinkDeploymentYAML, preview.CronJobYAML)
}

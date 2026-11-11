package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type ResourceScaleUpResult struct {
	Message              string `json:"message"`
	Released             bool   `json:"released"`
	RequiresConfirmation bool   `json:"requiresConfirmation"`
	ToolInputJSON        string `json:"-"`
	BeforeJSON           string `json:"before,omitempty"`
	AfterJSON            string `json:"after,omitempty"`
	Error                string `json:"error,omitempty"`
}

func (r ResourceScaleUpResult) AuditStatus() string {
	if strings.TrimSpace(r.Error) != "" {
		return "failed"
	}
	if r.Released {
		return "submitted"
	}
	return "skipped"
}

func (r ResourceScaleUpResult) AuditError() string {
	return strings.TrimSpace(r.Error)
}

type resourceScaleUpToolInput struct {
	JobID               string                        `json:"jobId"`
	JobName             string                        `json:"jobName"`
	FlinkDeploymentYAML string                        `json:"flinkDeploymentYaml"`
	Before              flinkDeploymentResourceValues `json:"before"`
	After               flinkDeploymentResourceValues `json:"after"`
	Evidence            []string                      `json:"evidence"`
}

// PlanResourceScale computes the next step allowed by the platform's fixed
// resource policy. It deliberately does not call an AI service: DSH decides
// whether scaling is appropriate and uses this tool only to obtain the bounded
// change and its diff.
func (s *JobService) PlanResourceScale(auth AuthContext, id string) (ResourceScaleUpResult, error) {
	job, err := s.getTenantJob(auth, id)
	if err != nil {
		return ResourceScaleUpResult{}, err
	}
	preview, err := s.buildPreview(auth, job)
	if err != nil {
		return ResourceScaleUpResult{}, err
	}
	patch, err := patchFlinkDeploymentResources(preview.FlinkDeploymentYAML)
	if err != nil {
		return ResourceScaleUpResult{
			Message:    err.Error(),
			BeforeJSON: mustJSON(map[string]any{"jobId": job.ID, "jobName": job.Name}),
			AfterJSON:  mustJSON(map[string]any{"released": false, "reason": "patch_failed"}),
			Error:      err.Error(),
		}, nil
	}
	if !patch.Changed {
		return ResourceScaleUpResult{
			Message: fmt.Sprintf("任务 `%s` 已达到平台扩容上限：TaskManager 内存最高 4096m，TaskManager slots 最高 8。请联系管理员继续处理。", job.Name),
			BeforeJSON: mustJSON(map[string]any{
				"jobId":     job.ID,
				"jobName":   job.Name,
				"resources": patch.Before,
			}),
			AfterJSON: mustJSON(map[string]any{
				"released": false,
				"reason":   "resource_limit_reached",
			}),
		}, nil
	}

	input := resourceScaleUpToolInput{
		JobID:               job.ID,
		JobName:             job.Name,
		FlinkDeploymentYAML: patch.YAML,
		Before:              patch.Before,
		After:               patch.After,
		Evidence: []string{
			"平台固定扩容策略：TaskManager 内存 1024m → 2048m → 4096m，最高 4096m；slots 不足 8 时提升到 8，最高 8。",
		},
	}
	return ResourceScaleUpResult{
		RequiresConfirmation: true,
		ToolInputJSON:        mustJSON(input),
		Message: fmt.Sprintf("任务 `%s` 的资源扩容计划已生成。\n\n调整内容：\n%s\n\n请确认后发布到 Kubernetes。",
			job.Name,
			resourceScaleChangeLines(patch.Before, patch.After),
		),
		BeforeJSON: mustJSON(map[string]any{
			"jobId":     job.ID,
			"jobName":   job.Name,
			"resources": patch.Before,
		}),
		AfterJSON: mustJSON(map[string]any{
			"released":  false,
			"proposed":  true,
			"resources": patch.After,
		}),
	}, nil
}

// ApplyResourceScale recomputes the bounded plan and applies it server-side.
// The caller cannot supply arbitrary YAML, so the platform remains the source
// of truth for the scaling limits.
func (s *JobService) ApplyResourceScale(auth AuthContext, id string) (ResourceScaleUpResult, error) {
	plan, err := s.PlanResourceScale(auth, id)
	if err != nil {
		return ResourceScaleUpResult{}, err
	}
	if !plan.RequiresConfirmation {
		return plan, nil
	}
	var input resourceScaleUpToolInput
	if err := json.Unmarshal([]byte(plan.ToolInputJSON), &input); err != nil {
		return ResourceScaleUpResult{}, fmt.Errorf("decode resource scale plan: %w", err)
	}
	return s.ConfirmResourceScaleUp(auth, input)
}

func (s *JobService) ConfirmResourceScaleUp(auth AuthContext, input resourceScaleUpToolInput) (ResourceScaleUpResult, error) {
	job, err := s.getTenantJob(auth, input.JobID)
	if err != nil {
		return ResourceScaleUpResult{}, err
	}
	if strings.TrimSpace(input.FlinkDeploymentYAML) == "" {
		return ResourceScaleUpResult{}, fmt.Errorf("扩容发布缺少 FlinkDeployment YAML")
	}
	if err := s.templates.ValidateRuntimeArtifactNames(job, input.FlinkDeploymentYAML, ""); err != nil {
		return ResourceScaleUpResult{}, err
	}

	job.FlinkDeploymentOverride = input.FlinkDeploymentYAML
	job.UpdatedAt = time.Now()
	if err := s.store.UpdateJob(job); err != nil {
		return ResourceScaleUpResult{}, err
	}

	release, err := s.Release(auth, job.ID)
	if err != nil {
		return ResourceScaleUpResult{}, err
	}

	return ResourceScaleUpResult{
		Released: true,
		Message: fmt.Sprintf("已确认任务 `%s` 的失败根因为内存或 network buffer 资源不足，已提交资源扩容发布，Kubernetes 会按平台现有发布流程异步更新运行时资源。\n\n调整结果：\n%s\n- 发布版本：v%d\n\n证据：%s",
			job.Name,
			resourceScaleResultLines(input.Before, input.After),
			release.Version,
			strings.Join(input.Evidence, "；"),
		),
		BeforeJSON: mustJSON(map[string]any{
			"jobId":     job.ID,
			"jobName":   job.Name,
			"resources": input.Before,
			"evidence":  input.Evidence,
		}),
		AfterJSON: mustJSON(map[string]any{
			"released":  true,
			"releaseId": release.ID,
			"version":   release.Version,
			"resources": input.After,
		}),
	}, nil
}

func resourceScaleChangeLines(before, after flinkDeploymentResourceValues) string {
	lines := make([]string, 0, 2)
	beforeMemory := defaultString(before.TaskManagerMemory, "1024m")
	if strings.TrimSpace(beforeMemory) != strings.TrimSpace(after.TaskManagerMemory) {
		lines = append(lines, fmt.Sprintf("- taskManager.resource.memory: `%s` -> `%s`", beforeMemory, after.TaskManagerMemory))
	}
	beforeSlots := defaultString(before.TaskSlots, "1")
	if strings.TrimSpace(beforeSlots) != strings.TrimSpace(after.TaskSlots) {
		lines = append(lines, fmt.Sprintf("- flinkConfiguration.taskmanager.numberOfTaskSlots: `%s` -> `%s`", beforeSlots, after.TaskSlots))
	}
	if len(lines) == 0 {
		return "- 无资源字段变化"
	}
	return strings.Join(lines, "\n")
}

func resourceScaleResultLines(before, after flinkDeploymentResourceValues) string {
	lines := make([]string, 0, 2)
	if strings.TrimSpace(defaultString(before.TaskManagerMemory, "1024m")) != strings.TrimSpace(after.TaskManagerMemory) {
		lines = append(lines, fmt.Sprintf("- taskManager.resource.memory: `%s`", after.TaskManagerMemory))
	}
	if strings.TrimSpace(defaultString(before.TaskSlots, "1")) != strings.TrimSpace(after.TaskSlots) {
		lines = append(lines, fmt.Sprintf("- flinkConfiguration.taskmanager.numberOfTaskSlots: `%s`", after.TaskSlots))
	}
	if len(lines) == 0 {
		return "- 无资源字段变化"
	}
	return strings.Join(lines, "\n")
}

func mustJSON(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func defaultString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

package service

import (
	"fmt"
	"strings"
	"time"
)

type ResourceScaleUpResult struct {
	Message              string
	Released             bool
	RequiresConfirmation bool
	ToolInputJSON        string
	BeforeJSON           string
	AfterJSON            string
	Error                string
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

func (s *JobService) PlanResourceScaleUpIfOOM(auth AuthContext, id string, userPrompt string) (ResourceScaleUpResult, error) {
	if err := s.ensureAIEnabled(); err != nil {
		return ResourceScaleUpResult{}, err
	}

	diagnosisCtx, err := s.buildTaskDiagnosisContext(auth, id)
	if err != nil {
		return ResourceScaleUpResult{}, err
	}

	decision, err := s.ai.DecideResourceScaleUp(
		diagnosisCtx.job,
		diagnosisCtx.logs,
		diagnosisCtx.flinkSQL,
		diagnosisCtx.flinkDeploymentYAML,
		diagnosisCtx.podEvents,
		userPrompt,
	)
	if err != nil {
		return ResourceScaleUpResult{}, err
	}
	if !decision.IsOOM {
		message := strings.TrimSpace(decision.Summary)
		if strings.TrimSpace(decision.Recommendation) != "" {
			message += "\n\n建议：" + strings.TrimSpace(decision.Recommendation)
		}
		if len(decision.Evidence) > 0 {
			message += "\n\n证据：" + strings.Join(decision.Evidence, "；")
		}
		if message == "" {
			message = "AI 判断当前失败根因不是 OOM，因此不会执行资源扩容。"
		}
		return ResourceScaleUpResult{
			Message: "已完成扩容前置诊断，AI 判断当前根因不是 OOM，所以没有生成扩容发布卡片。\n\n" + message,
			BeforeJSON: mustJSON(map[string]any{
				"jobId":    diagnosisCtx.job.ID,
				"jobName":  diagnosisCtx.job.Name,
				"decision": decision,
			}),
			AfterJSON: mustJSON(map[string]any{
				"released": false,
				"reason":   "ai_decision_not_oom",
			}),
		}, nil
	}

	patch, err := patchFlinkDeploymentResources(diagnosisCtx.flinkDeploymentYAML)
	if err != nil {
		result := ResourceScaleUpResult{
			Message:    err.Error(),
			BeforeJSON: mustJSON(map[string]any{"jobId": diagnosisCtx.job.ID, "jobName": diagnosisCtx.job.Name}),
			AfterJSON:  mustJSON(map[string]any{"released": false, "reason": "patch_failed"}),
			Error:      err.Error(),
		}
		return result, nil
	}
	if !patch.Changed {
		return ResourceScaleUpResult{
			Message: fmt.Sprintf("AI 判断任务 `%s` 的失败根因是 OOM，但当前 TaskManager 内存已经达到平台允许的最高上限 4096m，请联系管理员继续处理。\n\n证据：%s", diagnosisCtx.job.Name, strings.Join(decision.Evidence, "；")),
			BeforeJSON: mustJSON(map[string]any{
				"jobId":     diagnosisCtx.job.ID,
				"jobName":   diagnosisCtx.job.Name,
				"resources": patch.Before,
				"decision":  decision,
			}),
			AfterJSON: mustJSON(map[string]any{
				"released": false,
				"reason":   "memory_limit_reached",
			}),
		}, nil
	}

	input := resourceScaleUpToolInput{
		JobID:               diagnosisCtx.job.ID,
		JobName:             diagnosisCtx.job.Name,
		FlinkDeploymentYAML: patch.YAML,
		Before:              patch.Before,
		After:               patch.After,
		Evidence:            decision.Evidence,
	}

	return ResourceScaleUpResult{
		RequiresConfirmation: true,
		ToolInputJSON:        mustJSON(input),
		Message: fmt.Sprintf("AI 判断任务 `%s` 的失败根因是 OOM，建议执行资源扩容。\n\n计划调整：\n- taskManager.resource.memory: `%s` -> `%s`\n- flinkConfiguration.kubernetes.jobmanager.cpu.amount: `%s` -> `%s`\n- flinkConfiguration.kubernetes.taskmanager.cpu.amount: `%s` -> `%s`\n- flinkConfiguration.taskmanager.numberOfTaskSlots: `%s` -> `%s`\n\n诊断结论：%s\n证据：%s\n\n请确认后发布到 Kubernetes。",
			diagnosisCtx.job.Name,
			defaultString(patch.Before.TaskManagerMemory, "1024m"),
			patch.After.TaskManagerMemory,
			defaultString(patch.Before.JobManagerCPU, "0.5"),
			patch.After.JobManagerCPU,
			defaultString(patch.Before.TaskManagerCPU, "0.5"),
			patch.After.TaskManagerCPU,
			defaultString(patch.Before.TaskSlots, "1"),
			patch.After.TaskSlots,
			decision.Summary,
			strings.Join(decision.Evidence, "；"),
		),
		BeforeJSON: mustJSON(map[string]any{
			"jobId":     diagnosisCtx.job.ID,
			"jobName":   diagnosisCtx.job.Name,
			"resources": patch.Before,
			"decision":  decision,
		}),
		AfterJSON: mustJSON(map[string]any{
			"released":  false,
			"proposed":  true,
			"resources": patch.After,
		}),
	}, nil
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
		Message: fmt.Sprintf("已确认任务 `%s` 的失败根因包含 OOM，已提交资源扩容发布，Kubernetes 会按平台现有发布流程异步更新运行时资源。\n\n调整结果：\n- taskManager.resource.memory: `%s`\n- flinkConfiguration.kubernetes.jobmanager.cpu.amount: `%s`\n- flinkConfiguration.kubernetes.taskmanager.cpu.amount: `%s`\n- flinkConfiguration.taskmanager.numberOfTaskSlots: `%s`\n- 发布版本：v%d\n\n证据：%s",
			job.Name,
			input.After.TaskManagerMemory,
			input.After.JobManagerCPU,
			input.After.TaskManagerCPU,
			input.After.TaskSlots,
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

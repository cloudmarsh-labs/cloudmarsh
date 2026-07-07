package service

import (
	"context"
	"io"

	"lakehouse-platform/backend/internal/domain"
)

func (s *JobService) DiagnoseTask(auth AuthContext, id string, input AnalyzeRuntimeLogsInput) (domain.RuntimeLogAnalysis, error) {
	if err := s.ensureAIEnabled(); err != nil {
		return domain.RuntimeLogAnalysis{}, err
	}

	ctx, err := s.buildTaskDiagnosisContext(auth, id)
	if err != nil {
		return domain.RuntimeLogAnalysis{}, err
	}

	return s.ai.DiagnoseTask(ctx.job, ctx.logs, ctx.flinkSQL, ctx.flinkDeploymentYAML, ctx.podEvents, input.UserPrompt)
}

func (s *JobService) StreamDiagnoseTask(
	ctx context.Context,
	auth AuthContext,
	id string,
	input AnalyzeRuntimeLogsInput,
	writer io.Writer,
	flush func(),
) error {
	if err := s.ensureAIEnabled(); err != nil {
		return err
	}

	diagnosisCtx, err := s.buildTaskDiagnosisContextWithRuntimeContext(ctx, auth, id)
	if err != nil {
		return err
	}

	return s.ai.StreamDiagnoseTask(
		ctx,
		diagnosisCtx.job,
		diagnosisCtx.logs,
		diagnosisCtx.flinkSQL,
		diagnosisCtx.flinkDeploymentYAML,
		diagnosisCtx.podEvents,
		input.UserPrompt,
		writer,
		flush,
	)
}

type taskDiagnosisContext struct {
	job                 domain.SyncJob
	logs                domain.RuntimeLogSnapshot
	flinkSQL            string
	flinkDeploymentYAML string
	podEvents           string
}

func (s *JobService) buildTaskDiagnosisContext(auth AuthContext, id string) (taskDiagnosisContext, error) {
	job, err := s.getTenantJob(auth, id)
	if err != nil {
		return taskDiagnosisContext{}, err
	}

	logs, err := s.runtimeLogsWithTimeout(job)
	if err != nil {
		return taskDiagnosisContext{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), runtimeLogsTimeout)
	defer cancel()
	return s.buildTaskDiagnosisContextForJob(ctx, auth, job, logs)
}

func (s *JobService) buildTaskDiagnosisContextWithRuntimeContext(
	ctx context.Context,
	auth AuthContext,
	id string,
) (taskDiagnosisContext, error) {
	job, err := s.getTenantJob(auth, id)
	if err != nil {
		return taskDiagnosisContext{}, err
	}

	logs, err := s.runtimeLogsForJob(ctx, job)
	if err != nil {
		return taskDiagnosisContext{}, err
	}

	return s.buildTaskDiagnosisContextForJob(ctx, auth, job, logs)
}

func (s *JobService) buildTaskDiagnosisContextForJob(
	ctx context.Context,
	auth AuthContext,
	job domain.SyncJob,
	logs domain.RuntimeLogSnapshot,
) (taskDiagnosisContext, error) {
	preview, err := s.renderDiagnosisPreview(auth, job)
	if err != nil {
		return taskDiagnosisContext{}, err
	}
	podEvents := s.renderDiagnosisPodEvents(ctx, job)

	return taskDiagnosisContext{
		job:                 job,
		logs:                logs,
		flinkSQL:            preview.SQL,
		flinkDeploymentYAML: preview.FlinkDeploymentYAML,
		podEvents:           podEvents,
	}, nil
}

func (s *JobService) renderDiagnosisPreview(auth AuthContext, job domain.SyncJob) (domain.ArtifactPreview, error) {
	preview, err := s.buildPreview(auth, job)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	return preview, nil
}

func (s *JobService) renderDiagnosisPodEvents(ctx context.Context, job domain.SyncJob) string {
	events, err := s.releaser.RuntimePodEvents(ctx, s.runtimeResourcesForJob(job))
	if err != nil {
		return "Pod 事件查询失败: " + err.Error()
	}
	if events == "" {
		return "未查询到当前 Pod 相关事件。"
	}
	return events
}

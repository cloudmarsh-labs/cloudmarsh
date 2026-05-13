package service

import (
	"context"
	"io"

	"lakehouse-platform/backend/internal/domain"
)

func (s *JobService) AnalyzeRuntimeLogs(auth AuthContext, id string, input AnalyzeRuntimeLogsInput) (domain.RuntimeLogAnalysis, error) {
	if err := s.ensureAIEnabled(); err != nil {
		return domain.RuntimeLogAnalysis{}, err
	}

	job, err := s.getTenantJob(auth, id)
	if err != nil {
		return domain.RuntimeLogAnalysis{}, err
	}

	logs, err := s.runtimeLogsWithTimeout(job)
	if err != nil {
		return domain.RuntimeLogAnalysis{}, err
	}

	return s.ai.AnalyzeRuntimeLogs(job, logs, input.UserPrompt)
}

func (s *JobService) StreamRuntimeLogAnalysis(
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

	job, err := s.getTenantJob(auth, id)
	if err != nil {
		return err
	}

	logs, err := s.runtimeLogsForJob(ctx, job)
	if err != nil {
		return err
	}

	return s.ai.StreamRuntimeLogAnalysis(ctx, job, logs, input.UserPrompt, writer, flush)
}

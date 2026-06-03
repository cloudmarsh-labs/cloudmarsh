package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func (s *AISQLService) CheckFlinkSQL(job domain.SyncJob, preview domain.ArtifactPreview, userPrompt string) (domain.RuntimeLogAnalysis, error) {
	if strings.TrimSpace(s.cfg.AIAPIBaseURL) == "" || strings.TrimSpace(s.cfg.AIAPIKey) == "" {
		return domain.RuntimeLogAnalysis{}, errors.New("AI SQL 生成未配置，请先设置 AI_API_BASE_URL 和 AI_API_KEY")
	}

	payload := aiRequest{
		Model:        s.cfg.AIModel,
		Stream:       false,
		EnableSearch: false,
		Messages: []aiMessage{
			{
				Role:    "system",
				Content: aiSQLCheckSystemPrompt(),
			},
			{
				Role:    "user",
				Content: buildSQLCheckPrompt(job, preview, userPrompt),
			},
		},
	}

	content, err := s.completeAIText(payload)
	if err != nil {
		return domain.RuntimeLogAnalysis{}, err
	}
	summary := strings.TrimSpace(content)
	if summary == "" {
		return domain.RuntimeLogAnalysis{}, errors.New("ai returned empty sql check")
	}

	return domain.RuntimeLogAnalysis{
		Summary:    summary,
		AnalyzedAt: time.Now(),
		Model:      s.cfg.AIModel,
		UserPrompt: strings.TrimSpace(userPrompt),
	}, nil
}

func (s *AISQLService) StreamCheckFlinkSQL(
	ctx context.Context,
	job domain.SyncJob,
	preview domain.ArtifactPreview,
	userPrompt string,
	writer io.Writer,
	flush func(),
) error {
	if strings.TrimSpace(s.cfg.AIAPIBaseURL) == "" || strings.TrimSpace(s.cfg.AIAPIKey) == "" {
		return errors.New("AI SQL 生成未配置，请先设置 AI_API_BASE_URL 和 AI_API_KEY")
	}

	payload := aiRequest{
		Model:        s.cfg.AIModel,
		Stream:       true,
		EnableSearch: false,
		Messages: []aiMessage{
			{
				Role:    "system",
				Content: aiSQLCheckSystemPrompt(),
			},
			{
				Role:    "user",
				Content: buildSQLCheckPrompt(job, preview, userPrompt),
			},
		},
	}
	return s.streamAICompletion(ctx, payload, writer, flush, "ai returned empty sql check")
}

func aiSQLCheckSystemPrompt() string {
	return `你是湖仓平台 Flink SQL 检查助手。
只检查用户提供的当前 SQL 和任务配置，不要假设未提供的外部状态。
重点检查：
- 公共字段 data_source, ingest_ts, cdc_op, cdc_op_ts, window_start, window_end, batch_id, dt 是否明显缺失
- overwrite 任务是否使用 INSERT OVERWRITE，incremental 任务是否使用 INSERT INTO
- 是否误把平台托管 bootstrap、连接密码、token、access key、secret key 写进用户 SQL
- 目标端为 ClickHouse 时，用户 SQL 是否试图手写平台应注入的连接信息
输出纯文本，简洁列出问题和建议；没有明显问题就说明未发现明显风险。不得输出敏感值。`
}

func buildSQLCheckPrompt(job domain.SyncJob, preview domain.ArtifactPreview, userPrompt string) string {
	return fmt.Sprintf(`任务信息：
- job_id: %s
- job_name: %s
- sync_mode: %s
- source: %s.%s.%s
- target: %s.%s.%s
- target_source_id: %s

用户补充：
%s

当前 SQL：
%s`,
		job.ID,
		job.Name,
		job.SyncMode,
		job.SourceCatalog,
		job.SourceDatabase,
		job.SourceTable,
		job.TargetCatalog,
		job.TargetDatabase,
		job.TargetTable,
		job.TargetSourceID,
		defaultUserPrompt(userPrompt, "请检查这份 SQL 是否符合平台规范。"),
		preview.SQL,
	)
}

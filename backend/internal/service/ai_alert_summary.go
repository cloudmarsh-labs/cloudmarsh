package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/alert"
	"lakehouse-platform/backend/internal/domain"
)

func (s *AISQLService) SummarizeSyncJobFailureAlert(ctx context.Context, input alert.SyncJobFailure) (string, error) {
	if err := s.ensureAlertAIEnabled(); err != nil {
		return "", err
	}

	prompt := fmt.Sprintf(`告警对象：同步任务
任务名称：%s
任务ID：%s
运行Key：%s
Flink Job ID：%s
已有错误摘要：
%s

日志读取情况：
%s

运行日志：
%s`,
		input.Job.Name,
		input.Job.ID,
		input.Run.RunKey,
		input.Run.FlinkJobID,
		input.Run.ErrorSummary,
		firstNonEmptyString(input.RuntimeLogError, "日志已提供"),
		truncateAlertText(input.RuntimeLog, 12000),
	)
	return s.completeAlertSummary(ctx, prompt)
}

func (s *AISQLService) SummarizeDAGFailureAlert(ctx context.Context, input alert.DAGFailure) (string, error) {
	if err := s.ensureAlertAIEnabled(); err != nil {
		return "", err
	}

	prompt := fmt.Sprintf(`告警对象：DAG任务
DAG名称：%s
DAG ID：%s
运行Key：%s
已有错误摘要：
%s

节点运行情况：
%s`,
		input.Workflow.Name,
		input.Workflow.ID,
		input.Run.RunKey,
		input.Run.ErrorSummary,
		formatDAGNodeRunsForAlertAI(input.NodeRuns),
	)
	return s.completeAlertSummary(ctx, prompt)
}

func (s *AISQLService) ensureAlertAIEnabled() error {
	if strings.TrimSpace(s.cfg.AIAPIBaseURL) == "" || strings.TrimSpace(s.cfg.AIAPIKey) == "" {
		return errors.New("AI SQL 生成未配置，请先设置 AI_API_BASE_URL 和 AI_API_KEY")
	}
	return nil
}

func (s *AISQLService) completeAlertSummary(ctx context.Context, userPrompt string) (string, error) {
	payload := aiRequest{
		Model:        s.cfg.AIModel,
		Stream:       false,
		EnableSearch: false,
		Messages: []aiMessage{
			{
				Role: "system",
				Content: `你是云泽大数据管理平台的故障告警摘要助手。
基于输入判断最可能根因，输出一句中文短句，不超过 80 个汉字。
只说根因和关键证据，不要寒暄，不要 Markdown，不要分点。
不要输出 password、secret、token、authorization、access key、secret key、AK、SK、连接密码等敏感值。`,
			},
			{
				Role:    "user",
				Content: userPrompt,
			},
		},
	}

	content, err := s.completeAITextWithContext(ctx, payload)
	if err != nil {
		return "", err
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return "", errors.New("ai returned empty alert summary")
	}
	return truncateAlertText(content, 120), nil
}

func formatDAGNodeRunsForAlertAI(nodeRuns []domain.DAGNodeRun) string {
	if len(nodeRuns) == 0 {
		return "无节点运行记录。"
	}
	lines := make([]string, 0, len(nodeRuns))
	for _, nodeRun := range nodeRuns {
		lines = append(lines, fmt.Sprintf("- node_id=%s job_id=%s status=%s error=%s",
			nodeRun.DAGNodeID,
			nodeRun.JobID,
			nodeRun.Status,
			truncateAlertText(nodeRun.ErrorSummary, 500),
		))
	}
	return strings.Join(lines, "\n")
}

func truncateAlertText(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "..."
}

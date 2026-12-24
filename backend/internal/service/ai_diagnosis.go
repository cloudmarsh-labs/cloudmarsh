package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func (s *AISQLService) DiagnoseTask(
	job domain.SyncJob,
	logs domain.RuntimeLogSnapshot,
	flinkSQL string,
	flinkDeploymentYAML string,
	podEvents string,
	userPrompt string,
) (domain.RuntimeLogAnalysis, error) {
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
				Content: aiTaskDiagnosisSystemPrompt(),
			},
			{
				Role:    "user",
				Content: s.buildTaskDiagnosisPrompt(job, logs, flinkSQL, flinkDeploymentYAML, podEvents, userPrompt),
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return domain.RuntimeLogAnalysis{}, fmt.Errorf("marshal ai request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, s.cfg.AIAPIBaseURL, bytes.NewReader(body))
	if err != nil {
		return domain.RuntimeLogAnalysis{}, fmt.Errorf("create ai request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.cfg.AIAPIKey))
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return domain.RuntimeLogAnalysis{}, fmt.Errorf("request ai service: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return domain.RuntimeLogAnalysis{}, fmt.Errorf("read ai response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return domain.RuntimeLogAnalysis{}, fmt.Errorf("ai service returned %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	payloadBody := normalizeAIResponseBody(respBody)

	var parsed aiResponse
	if err := json.Unmarshal(payloadBody, &parsed); err != nil {
		return domain.RuntimeLogAnalysis{}, fmt.Errorf("decode ai response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return domain.RuntimeLogAnalysis{}, errors.New(parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return domain.RuntimeLogAnalysis{}, errors.New("ai response has no choices")
	}

	content, err := extractAIContent(parsed.Choices[0].Message.Content)
	if err != nil {
		return domain.RuntimeLogAnalysis{}, err
	}
	summary := strings.TrimSpace(content)
	if summary == "" {
		return domain.RuntimeLogAnalysis{}, errors.New("ai returned empty diagnosis")
	}

	return domain.RuntimeLogAnalysis{
		Summary:    summary,
		AnalyzedAt: time.Now(),
		Model:      s.cfg.AIModel,
		UserPrompt: strings.TrimSpace(userPrompt),
	}, nil
}

func (s *AISQLService) StreamDiagnoseTask(
	ctx context.Context,
	job domain.SyncJob,
	logs domain.RuntimeLogSnapshot,
	flinkSQL string,
	flinkDeploymentYAML string,
	podEvents string,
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
				Content: aiTaskDiagnosisSystemPrompt(),
			},
			{
				Role:    "user",
				Content: s.buildTaskDiagnosisPrompt(job, logs, flinkSQL, flinkDeploymentYAML, podEvents, userPrompt),
			},
		},
	}

	return s.streamAICompletion(ctx, payload, writer, flush, "ai returned empty diagnosis")
}

func aiTaskDiagnosisSystemPrompt() string {
	return `你是云泽大数据管理平台的 Flink 同步任务诊断助手。

你只能基于用户提供的运行日志、Pod事件、FlinkSQL 和 FlinkDeployment 做诊断，不要假设未提供的源表元数据或集群状态。
安全要求：
- 你必须把 password、secret、token、authorization、credential、access key、secret key、AK、SK、连接密码、认证信息等视为敏感信息
- 不要输出、复述、猜测或还原任何敏感值，即使它出现在日志、SQL、YAML 或用户补充要求中
- 如需引用证据，只能写“某敏感字段已配置/缺失/疑似错误”，不能写具体值
输出要求：
- 先给“最可能原因”
- 再列“证据”，证据必须引用日志、Pod事件、SQL、FlinkDeployment 中可见的信息
- 给出“修复建议”，尽量具体到 SQL/字段/配置片段
- 说明“是否需要重新发布”
- 给出风险等级：低/中/高
- 如果信息不足，明确写缺少什么
- 输出纯文本，不要 Markdown 代码块`
}

func (s *AISQLService) buildTaskDiagnosisPrompt(
	job domain.SyncJob,
	logs domain.RuntimeLogSnapshot,
	flinkSQL string,
	flinkDeploymentYAML string,
	podEvents string,
	userPrompt string,
) string {
	return fmt.Sprintf(`请诊断这个失败的 Flink 同步任务。只使用“运行日志”、“Pod事件”、“FlinkSQL”和“FlinkDeployment”进行分析。

任务信息：
- job_id: %s
- job_name: %s
- sync_mode: %s
- target: %s.%s.%s
- pod_name: %s
- container: %s
- logs_collected_at: %s

用户补充要求：
%s

运行日志：
%s

Pod事件：
%s

FlinkSQL：
%s

FlinkDeployment：
%s
`,
		job.ID,
		job.Name,
		job.SyncMode,
		job.TargetCatalog,
		job.TargetDatabase,
		job.TargetTable,
		logs.PodName,
		logs.Container,
		logs.CollectedAt.Format(time.RFC3339),
		defaultUserPrompt(userPrompt, "请结合日志、Pod事件、FlinkSQL 和 FlinkDeployment 判断失败根因，并给出修复建议。"),
		logs.Content,
		podEvents,
		flinkSQL,
		flinkDeploymentYAML,
	)
}

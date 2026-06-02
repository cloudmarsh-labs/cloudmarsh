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

type taskConsoleIntentResult struct {
	Intent     string `json:"intent"`
	Entity     string `json:"entity"`
	EntityType string `json:"entityType"`
}

func (s *AISQLService) ClassifyTaskConsoleMessage(message string, memory []domain.AIMessage, sourceContext string) (taskConsoleIntentResult, error) {
	if strings.TrimSpace(s.cfg.AIAPIBaseURL) == "" || strings.TrimSpace(s.cfg.AIAPIKey) == "" {
		return taskConsoleIntentResult{}, errors.New("AI SQL 生成未配置，请先设置 AI_API_BASE_URL 和 AI_API_KEY")
	}

	messages := []aiMessage{
		{
			Role: "system",
			Content: `你是湖仓平台 AI任务控制台的意图识别器。
只输出一个 JSON 对象，不要解释，不要 Markdown，不要代码块。
JSON 必须固定为：
{"intent":"","entity":"","entityType":""}

字段枚举：
- intent: troubleshooting/runtime_log_analysis/sql_generation/sql_check/metadata_refresh/source_test/job_query/release_risk_check/fix_draft/platform_question/unsupported
- entity: 用户提到或从最近会话历史推断出的任务名、任务ID、数据源名、目标表；如果用户使用“这个/它/刚才那个/继续/那”等指代，请参考最近会话历史推断实体
- entityType: job/source/table/dag/unknown

识别规则：
- 刷新库表、探表、字段探测、schema 探测 => metadata_refresh
- 用户说 ck、clickhouse、ck表 时，表示 ClickHouse 数据源或 ClickHouse 表，不要把 ck 拼进表名或库名
- 用户说“刷新 ck 表 xxx”但没有明确数据源名时，intent=metadata_refresh，entity 填用户提到的表名或库表路径，entityType=table
- 连接测试、测试连通性 => source_test
- 失败、报错、排查、诊断 => troubleshooting
- 日志、log、运行日志分析 => runtime_log_analysis
- 生成 SQL、改写 SQL、SQL 草稿 => sql_generation
- 检查 SQL、SQL 风险 => sql_check
- 查询任务状态、最近运行、发布版本 => job_query
- 发布前检查、发布风险 => release_risk_check
- 修复草稿 => fix_draft
- 湖仓平台功能咨询、SQL/Flink/湖仓开发运维的一般问答、当前能力范围内但不需要读取具体任务/日志/SQL/数据源的问题 => platform_question
如果用户的问题不属于湖仓平台、SQL、Flink、任务开发运维、日志、数据源、发布风险检查范围，intent=unsupported。`,
		},
	}
	if strings.TrimSpace(sourceContext) != "" {
		messages = append(messages, aiMessage{
			Role:    "system",
			Content: sourceContext,
		})
	}
	messages = append(messages, taskConsoleMemoryAIMessages(memory)...)
	messages = append(messages, aiMessage{
		Role:    "user",
		Content: strings.TrimSpace(message),
	})

	payload := aiRequest{
		Model:        s.cfg.AIModel,
		Stream:       false,
		EnableSearch: false,
		Messages:     messages,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return taskConsoleIntentResult{}, fmt.Errorf("marshal ai request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, s.cfg.AIAPIBaseURL, bytes.NewReader(body))
	if err != nil {
		return taskConsoleIntentResult{}, fmt.Errorf("create ai request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.cfg.AIAPIKey))
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return taskConsoleIntentResult{}, fmt.Errorf("request ai service: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return taskConsoleIntentResult{}, fmt.Errorf("read ai response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return taskConsoleIntentResult{}, fmt.Errorf("ai service returned %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	content, err := parseAIResponseContent(respBody)
	if err != nil {
		return taskConsoleIntentResult{}, err
	}
	content, err = extractTaskConsoleIntentJSON(content)
	if err != nil {
		return taskConsoleIntentResult{}, err
	}

	var result taskConsoleIntentResult
	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return taskConsoleIntentResult{}, fmt.Errorf("decode intent json: %w", err)
	}
	result.Intent = normalizeTaskConsoleIntent(result.Intent)
	result.EntityType = strings.TrimSpace(result.EntityType)
	result.Entity = strings.TrimSpace(result.Entity)
	return result, nil
}

func extractTaskConsoleIntentJSON(content string) (string, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return "", errors.New("ai returned empty intent")
	}

	if strings.HasPrefix(content, "```") {
		lines := strings.Split(content, "\n")
		if len(lines) >= 2 {
			lines = lines[1:]
			if strings.TrimSpace(lines[len(lines)-1]) == "```" {
				lines = lines[:len(lines)-1]
			}
			content = strings.TrimSpace(strings.Join(lines, "\n"))
		}
	}

	start := strings.Index(content, "{")
	end := strings.LastIndex(content, "}")
	if start < 0 || end < start {
		return "", fmt.Errorf("intent response is not json: %s", content)
	}
	return strings.TrimSpace(content[start : end+1]), nil
}

func (s *AISQLService) SummarizeTaskConsoleMemory(messages []domain.AIMessage) (string, error) {
	if strings.TrimSpace(s.cfg.AIAPIBaseURL) == "" || strings.TrimSpace(s.cfg.AIAPIKey) == "" {
		return "", errors.New("AI SQL 生成未配置，请先设置 AI_API_BASE_URL 和 AI_API_KEY")
	}

	payload := aiRequest{
		Model:        s.cfg.AIModel,
		Stream:       false,
		EnableSearch: false,
		Messages: []aiMessage{
			{
				Role: "system",
				Content: `你是湖仓平台 AI任务控制台的会话摘要器。
请把一段较长的历史对话压缩成后续对话可用的长期记忆。
必须保留：
- 用户正在讨论或反复提到的任务名、任务ID、数据源名、表名
- 已经识别过的意图、已执行或待确认的操作、关键结论
- 用户偏好、约束、未解决问题、后续需要继续处理的事项
安全要求：
- 不要保留 password、secret、token、authorization、credential、access key、secret key、AK、SK、连接密码、认证信息等敏感值
- 如果历史里出现敏感值，只写“某敏感信息已出现/需检查”，不要复述具体值
输出纯文本，控制在 1200 字以内。`,
			},
			{
				Role:    "user",
				Content: taskConsoleCompactionText(messages),
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal ai request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, s.cfg.AIAPIBaseURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create ai request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.cfg.AIAPIKey))
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("request ai service: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read ai response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("ai service returned %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	content, err := parseAIResponseContent(respBody)
	if err != nil {
		return "", err
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return "", errors.New("ai returned empty task console memory summary")
	}
	return content, nil
}

func (s *AISQLService) AnswerTaskConsoleChat(message string, memory []domain.AIMessage) (string, error) {
	if strings.TrimSpace(s.cfg.AIAPIBaseURL) == "" || strings.TrimSpace(s.cfg.AIAPIKey) == "" {
		return "", errors.New("AI SQL 生成未配置，请先设置 AI_API_BASE_URL 和 AI_API_KEY")
	}

	payload := aiRequest{
		Model:        s.cfg.AIModel,
		Stream:       false,
		EnableSearch: false,
		Messages:     taskConsoleChatMessages(message, memory),
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal ai request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, s.cfg.AIAPIBaseURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create ai request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.cfg.AIAPIKey))
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("request ai service: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read ai response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("ai service returned %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	content, err := parseAIResponseContent(respBody)
	if err != nil {
		return "", err
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return "", errors.New("ai returned empty task console chat")
	}
	return content, nil
}

func (s *AISQLService) StreamTaskConsoleChat(
	ctx context.Context,
	message string,
	memory []domain.AIMessage,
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
		Messages:     taskConsoleChatMessages(message, memory),
	}
	return s.streamAICompletion(ctx, payload, writer, flush, "ai returned empty task console chat")
}

func taskConsoleChatMessages(message string, memory []domain.AIMessage) []aiMessage {
	messages := []aiMessage{
		{
			Role: "system",
			Content: `你是湖仓平台 AI任务控制台。
用户问题已经通过意图识别，属于湖仓平台、SQL、Flink、任务开发运维、日志、数据源或发布风险检查范围。
这类普通问答不要注入新的任务上下文，不要假装读取了未提供的 SQL、日志、运行记录或数据源连接信息。
如果用户需要你针对具体任务、日志、SQL、数据源执行分析或操作，请提示用户提供任务名、任务 ID、数据源名或明确操作。
回答要直接、清楚、可执行；不要输出与湖仓平台无关的内容。`,
		},
	}
	messages = append(messages, taskConsoleMemoryAIMessages(memory)...)
	messages = append(messages, aiMessage{
		Role:    "user",
		Content: strings.TrimSpace(message),
	})
	return messages
}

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
				Role: "system",
				Content: `你是湖仓平台 Flink SQL 检查助手。
只检查用户提供的当前 SQL 和任务配置，不要假设未提供的外部状态。
重点检查：
- 公共字段 data_source, ingest_ts, cdc_op, cdc_op_ts, window_start, window_end, batch_id, dt 是否明显缺失
- overwrite 任务是否使用 INSERT OVERWRITE，incremental 任务是否使用 INSERT INTO
- 是否误把平台托管 bootstrap、连接密码、token、access key、secret key 写进用户 SQL
- 目标端为 ClickHouse 时，用户 SQL 是否试图手写平台应注入的连接信息
输出纯文本，简洁列出问题和建议；没有明显问题就说明未发现明显风险。不得输出敏感值。`,
			},
			{
				Role: "user",
				Content: fmt.Sprintf(`任务信息：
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
				),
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

	content, err := parseAIResponseContent(respBody)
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

func taskConsoleMemoryAIMessages(memory []domain.AIMessage) []aiMessage {
	if len(memory) == 0 {
		return nil
	}
	messages := make([]aiMessage, 0, len(memory))
	for _, item := range memory {
		role := "assistant"
		if item.Role == domain.AIMessageRoleUser {
			role = "user"
		} else if item.Role == domain.AIMessageRoleSystem {
			role = "system"
		}
		content := strings.TrimSpace(item.Content)
		if content == "" {
			continue
		}
		if item.Role == domain.AIMessageRoleSystem {
			content = "历史会话摘要：\n" + content
		}
		if len([]rune(content)) > 1200 {
			content = string([]rune(content)[:1200]) + "..."
		}
		if item.Intent != "" || item.EntityType != "" || item.EntityID != "" {
			content = fmt.Sprintf("[intent=%s entity=%s:%s]\n%s", item.Intent, item.EntityType, item.EntityID, content)
		}
		messages = append(messages, aiMessage{
			Role:    role,
			Content: content,
		})
	}
	return messages
}

func taskConsoleMemoryText(memory []domain.AIMessage) string {
	if len(memory) == 0 {
		return "无"
	}
	lines := make([]string, 0, len(memory))
	for _, item := range memory {
		role := "assistant"
		if item.Role == domain.AIMessageRoleUser {
			role = "user"
		} else if item.Role == domain.AIMessageRoleSystem {
			role = "summary"
		}
		content := strings.TrimSpace(item.Content)
		if content == "" {
			continue
		}
		if len([]rune(content)) > 800 {
			content = string([]rune(content)[:800]) + "..."
		}
		meta := ""
		if item.Intent != "" || item.EntityType != "" || item.EntityID != "" {
			meta = fmt.Sprintf(" intent=%s entity=%s:%s", item.Intent, item.EntityType, item.EntityID)
		}
		lines = append(lines, fmt.Sprintf("- %s%s: %s", role, meta, content))
	}
	if len(lines) == 0 {
		return "无"
	}
	return strings.Join(lines, "\n")
}

func taskConsoleCompactionText(messages []domain.AIMessage) string {
	if len(messages) == 0 {
		return "无历史对话。"
	}
	lines := make([]string, 0, len(messages))
	for _, item := range messages {
		role := "assistant"
		if item.Role == domain.AIMessageRoleUser {
			role = "user"
		} else if item.Role == domain.AIMessageRoleSystem {
			role = "summary"
		}
		content := strings.TrimSpace(item.Content)
		if content == "" {
			continue
		}
		if len([]rune(content)) > 1000 {
			content = string([]rune(content)[:1000]) + "..."
		}
		meta := ""
		if item.Intent != "" || item.EntityType != "" || item.EntityID != "" {
			meta = fmt.Sprintf(" intent=%s entity=%s:%s", item.Intent, item.EntityType, item.EntityID)
		}
		lines = append(lines, fmt.Sprintf("- %s%s: %s", role, meta, content))
	}
	if len(lines) == 0 {
		return "无有效历史对话。"
	}
	return strings.Join(lines, "\n")
}

func taskConsolePromptWithMemory(memory []domain.AIMessage, current string) string {
	current = strings.TrimSpace(current)
	if current == "" {
		current = "请继续处理当前请求。"
	}
	return fmt.Sprintf("最近 %d 条会话记忆：\n%s\n\n当前用户请求：\n%s", len(memory), taskConsoleMemoryText(memory), current)
}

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

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

type AISQLService struct {
	cfg          config.Config
	client       *http.Client
	streamClient *http.Client
}

type aiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type aiRequest struct {
	Model        string      `json:"model"`
	Messages     []aiMessage `json:"messages"`
	Stream       bool        `json:"stream"`
	EnableSearch bool        `json:"enable_search"`
}

type aiResponse struct {
	Choices []struct {
		Message struct {
			Content any `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func NewAISQLService(cfg config.Config) *AISQLService {
	return &AISQLService{
		cfg: cfg,
		client: &http.Client{
			Timeout: 120 * time.Second,
		},
		streamClient: &http.Client{},
	}
}

// Enabled reports whether the optional generic AI provider has the minimum
// configuration required by all AI SQL and diagnosis operations.
func (s *AISQLService) Enabled() bool {
	return s != nil && strings.TrimSpace(s.cfg.AIAPIBaseURL) != "" && strings.TrimSpace(s.cfg.AIAPIKey) != ""
}

func (s *AISQLService) Generate(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, baselineSQL string, userPrompt string) (string, error) {
	if strings.TrimSpace(s.cfg.AIAPIBaseURL) == "" || strings.TrimSpace(s.cfg.AIAPIKey) == "" {
		return "", errors.New("AI SQL 生成未配置，请先设置 AI_API_BASE_URL 和 AI_API_KEY")
	}

	payload := aiRequest{
		Model:        s.cfg.AIModel,
		Stream:       false,
		EnableSearch: s.cfg.AIEnableSearch,
		Messages: []aiMessage{
			{
				Role:    "system",
				Content: aiSystemPrompt(),
			},
			{
				Role:    "user",
				Content: s.buildUserPrompt(job, source, table, baselineSQL, userPrompt),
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

	payloadBody := normalizeAIResponseBody(respBody)

	var parsed aiResponse
	if err := json.Unmarshal(payloadBody, &parsed); err != nil {
		return "", fmt.Errorf("decode ai response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", errors.New(parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("ai response has no choices")
	}

	content, err := extractAIContent(parsed.Choices[0].Message.Content)
	if err != nil {
		return "", err
	}

	sql := cleanGeneratedSQL(content)
	if strings.TrimSpace(sql) == "" {
		return "", errors.New("ai returned empty sql")
	}
	return sql, nil
}

func (s *AISQLService) StreamGenerate(
	ctx context.Context,
	job domain.SyncJob,
	source domain.SourceInstance,
	table domain.SourceTable,
	baselineSQL string,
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
		EnableSearch: s.cfg.AIEnableSearch,
		Messages: []aiMessage{
			{
				Role:    "system",
				Content: aiSystemPrompt(),
			},
			{
				Role:    "user",
				Content: s.buildUserPrompt(job, source, table, baselineSQL, userPrompt),
			},
		},
	}
	return s.streamAICompletion(ctx, payload, writer, flush, "ai returned empty sql")
}

func (s *JobService) StreamAISQLSuggestion(
	ctx context.Context,
	auth AuthContext,
	id string,
	input GenerateAISQLInput,
	writer io.Writer,
	flush func(),
) error {
	if s.ai == nil {
		return errors.New("AI SQL 服务未启用")
	}

	job, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return err
	}
	source := domain.SourceInstance{}
	table := domain.SourceTable{}
	if isLakehouseEndpoint(job.TargetSourceID) {
		if !isLakehouseEndpoint(job.SourceID) {
			var loadErr error
			source, table, loadErr = s.loadUsableSourceTableForTemplate(auth, job.SourceID, job.SourceTableID)
			if loadErr != nil {
				return loadErr
			}
		}
	} else {
		var sourceErr error
		source, sourceErr = s.store.GetUsableSource(auth.CurrentTenantID, job.TargetSourceID)
		if sourceErr != nil {
			return sourceErr
		}
		table, err = s.resolveClickHouseTargetTable(auth, source, job.TargetDatabase, job.TargetTable)
		if err != nil {
			return err
		}
	}

	baselineSQL, err := s.baselineSQLForAI(job, source, table)
	if err != nil {
		return err
	}
	if strings.TrimSpace(input.CurrentSQL) != "" {
		baselineSQL = stripManagedBootstrapSQL(input.CurrentSQL)
	}

	return s.ai.StreamGenerate(ctx, job, source, table, baselineSQL, input.UserPrompt, writer, flush)
}

func (s *AISQLService) AnalyzeRuntimeLogs(job domain.SyncJob, logs domain.RuntimeLogSnapshot, userPrompt string) (domain.RuntimeLogAnalysis, error) {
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
				Content: aiLogSystemPrompt(),
			},
			{
				Role:    "user",
				Content: s.buildLogAnalysisPrompt(job, logs, userPrompt),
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
		return domain.RuntimeLogAnalysis{}, errors.New("ai returned empty analysis")
	}

	return domain.RuntimeLogAnalysis{
		Summary:    summary,
		AnalyzedAt: time.Now(),
		Model:      s.cfg.AIModel,
		UserPrompt: strings.TrimSpace(userPrompt),
	}, nil
}

func (s *AISQLService) StreamRuntimeLogAnalysis(
	ctx context.Context,
	job domain.SyncJob,
	logs domain.RuntimeLogSnapshot,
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
				Content: aiLogSystemPrompt(),
			},
			{
				Role:    "user",
				Content: s.buildLogAnalysisPrompt(job, logs, userPrompt),
			},
		},
	}
	return s.streamAICompletion(ctx, payload, writer, flush, "ai returned empty analysis")
}

func (s *AISQLService) buildUserPrompt(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, baselineSQL string, userPrompt string) string {
	var columns []string
	for _, column := range table.Columns {
		pk := "false"
		if column.IsPrimaryKey {
			pk = "true"
		}
		comment := strings.TrimSpace(column.Comment)
		if comment != "" {
			comment = fmt.Sprintf(" | comment=%s", comment)
		}
		columns = append(columns, fmt.Sprintf(
			"- %s | %s | nullable=%t | pk=%s%s",
			column.Name,
			column.DataType,
			column.Nullable,
			pk,
			comment,
		))
	}
	if len(columns) == 0 {
		columns = append(columns, "未提供源表字段，请优先参考当前 SQL 草稿。")
	}
	taskNote := "当前同步目标是湖仓：从外部源表读取并写入湖仓 Iceberg 表。"
	flowType := "external_to_lakehouse"
	if !isLakehouseEndpoint(job.TargetSourceID) {
		flowType = "lakehouse_to_clickhouse"
		taskNote = fmt.Sprintf(
			"当前同步源是湖仓：从湖仓表 %s.%s.%s 写入 ClickHouse Sink %s.%s；平台会注入 ClickHouse Sink DDL，不要自行补充连接信息。",
			job.SourceCatalog,
			job.SourceDatabase,
			job.SourceTable,
			job.TargetDatabase,
			job.TargetTable,
		)
	}

	return fmt.Sprintf(`请基于“当前 SQL 草稿”进行修改和增强，输出一份新的可执行 Flink SQL。

要求：
1. 严格参考当前 SQL 的结构和用户补充要求进行修改，不要输出解释，不要输出 Markdown 代码块，只返回 SQL。
2. 优先做“在原 SQL 基础上的增量调整”，不要无关重写。
3. 如果当前 SQL 里没有 catalog/source bootstrap，不要自行补充 CREATE CATALOG、平台注入段、敏感连接信息。
4. 不要使用 SET。
5. 必须保留生产规范里的公共字段：
   data_source, ingest_ts, cdc_op, cdc_op_ts, window_start, window_end, batch_id, dt
6. 全量覆盖使用 INSERT OVERWRITE；增量同步使用 INSERT INTO。
7. MySQL 源使用 com.mysql.cj.jdbc.Driver；ClickHouse 源使用 com.clickhouse.jdbc.ClickHouseDriver。
8. 生成结果要尽量沿用当前 SQL 的命名、结构、风格，但按生产规范优化字段类型、清洗与元数据处理。

任务信息：
- source_type: %s
- source_protocol: %s
- source_database: %s
- source_table: %s
- target_catalog: %s
- target_database: %s
- target_table: %s
- sync_mode: %s
- flow_type: %s
- task_note: %s

源表字段：
%s

用户补充要求：
%s

当前 SQL 草稿：
%s
`,
		source.Type,
		source.Protocol,
		effectiveSourceDatabase(source, table),
		table.TableName,
		job.TargetCatalog,
		job.TargetDatabase,
		job.TargetTable,
		job.SyncMode,
		flowType,
		taskNote,
		strings.Join(columns, "\n"),
		defaultUserPrompt(userPrompt, "未提供额外要求，请按当前平台最佳实践生成。"),
		baselineSQL,
	)
}

func aiSystemPrompt() string {
	return `你是一个企业数据平台里的 Flink SQL 生成器。

你必须严格遵守以下风格：
- 输出完整 statements.sql，不输出解释
- 必须兼容 Flink SqlRunner
- 不使用 SET
- 使用 Iceberg REST Catalog（Amoro）和 S3FileIO
- 保留生产字段 data_source / ingest_ts / cdc_op / cdc_op_ts / window_start / window_end / batch_id / dt
- 全量任务偏向 INSERT OVERWRITE，增量任务偏向 INSERT INTO
- MySQL URL 需要带 useSSL=false、allowPublicKeyRetrieval=true、serverTimezone=Asia/Shanghai、zeroDateTimeBehavior=convertToNull、tinyInt1isBit=false
- ClickHouse 用 JDBC URL 和 com.clickhouse.jdbc.ClickHouseDriver
- 尽量做 TRIM、CAST、时间字段兼容处理
- 返回结果必须是可直接执行的 SQL`
}

func aiLogSystemPrompt() string {
	return `你是一个企业数据平台里的 Flink 运行日志分析助手。

请根据用户给出的日志和上下文，输出简洁明确的分析结果，要求：
- 不要复述整段日志
- 优先指出根因、影响、修复建议
- 如果信息不足，要明确说缺什么
- 输出纯文本，不要 Markdown 代码块`
}

func (s *AISQLService) buildLogAnalysisPrompt(job domain.SyncJob, logs domain.RuntimeLogSnapshot, userPrompt string) string {
	return fmt.Sprintf(`请分析下面这份 Flink 运行日志。

任务信息：
- job_name: %s
- sync_mode: %s
- pod_name: %s
- container: %s
- collected_at: %s

用户补充要求：
%s

日志内容：
%s
`,
		job.Name,
		job.SyncMode,
		logs.PodName,
		logs.Container,
		logs.CollectedAt.Format(time.RFC3339),
		defaultUserPrompt(userPrompt, "请直接告诉我最可能的报错根因，并给出关键证据和必要的修复建议。"),
		logs.Content,
	)
}

func defaultUserPrompt(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func extractAIContent(raw any) (string, error) {
	switch value := raw.(type) {
	case string:
		return value, nil
	case []any:
		parts := make([]string, 0, len(value))
		for _, item := range value {
			part, ok := item.(map[string]any)
			if !ok {
				continue
			}
			text, _ := part["text"].(string)
			if text != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, "\n"), nil
	default:
		return "", errors.New("unsupported ai response content")
	}
}

func extractAIStreamContent(payload []byte) (string, error) {
	var parsed map[string]any
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return "", fmt.Errorf("decode ai stream payload: %w", err)
	}

	if errValue, ok := parsed["error"].(map[string]any); ok {
		if message, _ := errValue["message"].(string); strings.TrimSpace(message) != "" {
			return "", errors.New(message)
		}
	}

	choices, ok := parsed["choices"].([]any)
	if !ok || len(choices) == 0 {
		return "", nil
	}

	choice, _ := choices[0].(map[string]any)
	if choice == nil {
		return "", nil
	}

	if delta, ok := choice["delta"].(map[string]any); ok {
		if content, exists := delta["content"]; exists {
			return extractAIContent(content)
		}
	}

	if text, _ := choice["text"].(string); text != "" {
		return text, nil
	}

	if message, ok := choice["message"].(map[string]any); ok {
		if content, exists := message["content"]; exists {
			return extractAIContent(content)
		}
	}

	return "", nil
}

func cleanGeneratedSQL(value string) string {
	cleaned := strings.TrimSpace(value)
	cleaned = strings.TrimPrefix(cleaned, "```sql")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	return strings.TrimSpace(cleaned)
}

func normalizeAIResponseBody(body []byte) []byte {
	text := strings.TrimSpace(string(body))
	if !strings.HasPrefix(text, "data:") {
		return body
	}

	lines := strings.Split(text, "\n")
	last := ""
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if value == "" || value == "[DONE]" {
			continue
		}
		last = value
	}
	if last == "" {
		return body
	}
	return []byte(last)
}

func parseAIResponseContent(body []byte) (string, error) {
	payloadBody := normalizeAIResponseBody(body)

	var parsed aiResponse
	if err := json.Unmarshal(payloadBody, &parsed); err != nil {
		return "", fmt.Errorf("decode ai response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", errors.New(parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("ai response has no choices")
	}

	content, err := extractAIContent(parsed.Choices[0].Message.Content)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(content), nil
}

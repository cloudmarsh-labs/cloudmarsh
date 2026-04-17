package service

import (
	"bytes"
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
	cfg    config.Config
	client *http.Client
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
	}
}

func (s *AISQLService) Generate(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, baselineSQL string) (string, error) {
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
				Content: s.buildUserPrompt(job, source, table, baselineSQL),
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

func (s *AISQLService) buildUserPrompt(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, baselineSQL string) string {
	var columns []string
	for _, column := range table.Columns {
		pk := "false"
		if column.IsPrimaryKey {
			pk = "true"
		}
		columns = append(columns, fmt.Sprintf("- %s | %s | nullable=%t | pk=%s", column.Name, column.DataType, column.Nullable, pk))
	}

	return fmt.Sprintf(`请基于以下上下文生成一份可直接用于 Flink SqlRunner 的完整 statements.sql。

要求：
1. 严格参考我现有生产风格生成，不要输出解释，不要输出 Markdown 代码块，只返回 SQL。
2. 结果必须包含完整的 CREATE CATALOG、source snapshot DDL、sink DDL、INSERT 语句。
3. 不要使用 SET。
4. 必须保留生产规范里的公共字段：
   data_source, ingest_ts, cdc_op, cdc_op_ts, window_start, window_end, batch_id, dt
5. 全量覆盖使用 INSERT OVERWRITE；增量同步使用 INSERT INTO。
6. MySQL 源使用 com.mysql.cj.jdbc.Driver；ClickHouse 源使用 com.clickhouse.jdbc.ClickHouseDriver。
7. 生成结果要尽量沿用当前基础模板，但按生产规范优化字段类型、清洗与元数据注入。

任务信息：
- source_type: %s
- source_protocol: %s
- source_database: %s
- source_table: %s
- target_catalog: %s
- target_database: %s
- target_table: %s
- sync_mode: %s

源表字段：
%s

当前基础 SQL：
%s
`,
		source.Type,
		source.Protocol,
		source.DatabaseName,
		table.TableName,
		job.TargetCatalog,
		job.TargetDatabase,
		job.TargetTable,
		job.SyncMode,
		strings.Join(columns, "\n"),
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

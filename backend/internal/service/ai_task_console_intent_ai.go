package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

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
- intent: troubleshooting/runtime_log_analysis/sql_generation/sql_check/metadata_refresh/source_test/job_query/release_risk_check/fix_draft/resource_scale_up/platform_question/unsupported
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
- 用户明确表达要给任务扩容、加资源、调大内存、增加 slot、处理 OOM 扩容、network buffer 不足、网络内存不足、direct buffer 不足 => resource_scale_up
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

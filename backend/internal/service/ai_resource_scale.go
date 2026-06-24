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

	"lakehouse-platform/backend/internal/domain"
)

type resourceScaleDecision struct {
	IsOOM          bool     `json:"isOom"`
	RootCause      string   `json:"rootCause"`
	Summary        string   `json:"summary"`
	Evidence       []string `json:"evidence"`
	Recommendation string   `json:"recommendation"`
	Confidence     string   `json:"confidence"`
}

func (s *AISQLService) DecideResourceScaleUp(
	job domain.SyncJob,
	logs domain.RuntimeLogSnapshot,
	flinkSQL string,
	flinkDeploymentYAML string,
	podEvents string,
	userPrompt string,
) (resourceScaleDecision, error) {
	if strings.TrimSpace(s.cfg.AIAPIBaseURL) == "" || strings.TrimSpace(s.cfg.AIAPIKey) == "" {
		return resourceScaleDecision{}, errors.New("AI SQL 生成未配置，请先设置 AI_API_BASE_URL 和 AI_API_KEY")
	}

	payload := aiRequest{
		Model:        s.cfg.AIModel,
		Stream:       false,
		EnableSearch: false,
		Messages: []aiMessage{
			{
				Role:    "system",
				Content: aiResourceScaleDecisionSystemPrompt(),
			},
			{
				Role:    "user",
				Content: buildResourceScaleDecisionPrompt(job, logs, flinkSQL, flinkDeploymentYAML, podEvents, userPrompt),
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return resourceScaleDecision{}, fmt.Errorf("marshal ai request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, s.cfg.AIAPIBaseURL, bytes.NewReader(body))
	if err != nil {
		return resourceScaleDecision{}, fmt.Errorf("create ai request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.cfg.AIAPIKey))
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return resourceScaleDecision{}, fmt.Errorf("request ai service: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return resourceScaleDecision{}, fmt.Errorf("read ai response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return resourceScaleDecision{}, fmt.Errorf("ai service returned %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	content, err := parseAIResponseContent(respBody)
	if err != nil {
		return resourceScaleDecision{}, err
	}
	decision, err := parseResourceScaleDecision(content)
	if err != nil {
		return resourceScaleDecision{}, err
	}
	return decision, nil
}

func parseResourceScaleDecision(content string) (resourceScaleDecision, error) {
	jsonText, err := extractTaskConsoleIntentJSON(content)
	if err != nil {
		return resourceScaleDecision{}, err
	}
	var decision resourceScaleDecision
	if err := json.Unmarshal([]byte(jsonText), &decision); err != nil {
		return resourceScaleDecision{}, fmt.Errorf("decode resource scale decision json: %w", err)
	}
	decision.RootCause = strings.TrimSpace(decision.RootCause)
	decision.Summary = strings.TrimSpace(decision.Summary)
	decision.Recommendation = strings.TrimSpace(decision.Recommendation)
	decision.Confidence = strings.TrimSpace(decision.Confidence)
	if decision.RootCause == "" {
		decision.RootCause = "unknown"
	}
	if decision.Summary == "" {
		return resourceScaleDecision{}, errors.New("ai returned empty resource scale summary")
	}
	return decision, nil
}

func aiResourceScaleDecisionSystemPrompt() string {
	return `你是湖仓平台资源扩容前置诊断器。
只输出一个 JSON 对象，不要解释，不要 Markdown，不要代码块。
JSON 必须固定为：
{"isOom":false,"rootCause":"","summary":"","evidence":[],"recommendation":"","confidence":""}

判断规则：
- 只有当运行日志或 Pod事件显示任务失败根因明确是内存不足/OOM/OOMKilled/OutOfMemoryError/Java heap/direct buffer/memory cgroup killed，或 network buffer/network memory/buffer pool/insufficient number of network buffers 等网络缓冲区不足时，isOom 才能为 true。
- JVM 参数、正常资源配置、启动日志里的 MaxMetaspaceSize、jvm-metaspace.size、JVM Metaspace、heap.size 等只能说明配置存在，不能单独作为 OOM 证据。
- 如果任务成功、日志只是 INFO、或根因是 SQL/JAR/S3/连接/权限/字段类型/数据格式等，isOom=false。
- evidence 只能放支持结论的短证据，不要复述敏感值。
- rootCause 用短枚举：oom/network_buffer/sql_error/jar_missing/s3_error/connection_error/schema_error/data_error/permission_error/success_or_no_failure/unknown。
- summary 直接说明是否允许扩容，以及最可能根因。
- recommendation 给下一步处理建议。
- confidence 填 high/medium/low。`
}

func buildResourceScaleDecisionPrompt(
	job domain.SyncJob,
	logs domain.RuntimeLogSnapshot,
	flinkSQL string,
	flinkDeploymentYAML string,
	podEvents string,
	userPrompt string,
) string {
	return fmt.Sprintf(`用户请求资源扩容。请先判断这个任务失败根因是否明确为内存不足/OOM 或 network buffer 不足；只有明确属于这类资源不足才允许扩容。

任务信息：
- job_id: %s
- job_name: %s
- sync_mode: %s
- target: %s.%s.%s
- pod_name: %s
- container: %s
- logs_collected_at: %s

用户原始请求：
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
		defaultUserPrompt(userPrompt, "用户请求资源扩容，请判断是否符合内存或 network buffer 资源不足扩容条件。"),
		logs.Content,
		podEvents,
		flinkSQL,
		flinkDeploymentYAML,
	)
}

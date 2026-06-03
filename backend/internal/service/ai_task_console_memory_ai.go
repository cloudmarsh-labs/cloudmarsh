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

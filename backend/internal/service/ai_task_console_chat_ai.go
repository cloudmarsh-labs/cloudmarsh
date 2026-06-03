package service

import (
	"context"
	"errors"
	"io"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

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

	content, err := s.completeAIText(payload)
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

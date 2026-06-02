package service

import (
	"context"
	"fmt"
	"io"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

type AITaskConsoleStreamSession struct {
	Conversation domain.AIConversation
	UserMessage  domain.AIMessage
	Intent       string
}

type capturingStreamWriter struct {
	writer io.Writer
	buffer strings.Builder
}

func (w *capturingStreamWriter) Write(payload []byte) (int, error) {
	if len(payload) == 0 {
		return 0, nil
	}
	w.buffer.Write(payload)
	return w.writer.Write(payload)
}

func (w *capturingStreamWriter) String() string {
	return w.buffer.String()
}

func (s *AITaskConsoleService) BeginStreamMessage(auth AuthContext, input AITaskConsoleMessageInput) (AITaskConsoleStreamSession, aiTaskConsoleTurn, error) {
	turn, err := s.createMessageTurn(auth, input)
	if err != nil {
		return AITaskConsoleStreamSession{}, aiTaskConsoleTurn{}, err
	}
	return AITaskConsoleStreamSession{
		Conversation: turn.Conversation,
		UserMessage:  turn.UserMessage,
		Intent:       turn.Intent,
	}, turn, nil
}

func (s *AITaskConsoleService) CompleteStreamMessage(
	ctx context.Context,
	auth AuthContext,
	turn aiTaskConsoleTurn,
	writer io.Writer,
	flush func(),
) (AITaskConsoleResponse, error) {
	response, err := s.streamDispatchIntent(ctx, auth, turn, writer, flush)
	if err != nil {
		content := "处理失败：" + err.Error()
		_, _ = io.WriteString(writer, content)
		flush()
		assistant, addErr := s.addAssistantMessage(turn.Conversation, turn.Intent, "", "", content)
		if addErr != nil {
			return AITaskConsoleResponse{}, addErr
		}
		return AITaskConsoleResponse{
			Conversation:     turn.Conversation,
			UserMessage:      &turn.UserMessage,
			AssistantMessage: assistant,
			Intent:           turn.Intent,
		}, nil
	}
	response.UserMessage = &turn.UserMessage
	_ = s.compactConversationIfNeeded(auth, turn.Conversation)
	return response, nil
}

func (s *AITaskConsoleService) streamDispatchIntent(
	ctx context.Context,
	auth AuthContext,
	turn aiTaskConsoleTurn,
	writer io.Writer,
	flush func(),
) (AITaskConsoleResponse, error) {
	switch turn.Intent {
	case "troubleshooting":
		return s.streamJobDiagnosis(ctx, auth, turn, writer, flush)
	case "runtime_log_analysis":
		return s.streamRuntimeLogAnalysis(ctx, auth, turn, writer, flush)
	case "sql_generation":
		return s.streamSQLGeneration(ctx, auth, turn, writer, flush)
	case "sql_check":
		return s.streamSQLCheck(ctx, auth, turn, writer, flush)
	case "fix_draft":
		return s.streamFixDraft(ctx, auth, turn, writer, flush)
	case "platform_question":
		return s.streamPlatformQuestion(ctx, turn, writer, flush)
	default:
		response, err := s.dispatchIntent(auth, turn.Conversation, turn.UserMessage, turn.Context, turn.Memory, turn.Intent, turn.EntityHint, turn.MessageText)
		if err != nil {
			return AITaskConsoleResponse{}, err
		}
		_, _ = io.WriteString(writer, response.AssistantMessage.Content)
		flush()
		return response, nil
	}
}

func (s *AITaskConsoleService) streamPlatformQuestion(
	ctx context.Context,
	turn aiTaskConsoleTurn,
	writer io.Writer,
	flush func(),
) (AITaskConsoleResponse, error) {
	stream := &capturingStreamWriter{writer: writer}
	if err := s.ai.StreamTaskConsoleChat(ctx, turn.MessageText, turn.Memory, stream, flush); err != nil {
		return s.persistInterruptedStream(turn, "", "", stream, writer, flush, "AI 回复中断", err)
	}
	assistant, err := s.addAssistantMessage(turn.Conversation, turn.Intent, "", "", strings.TrimSpace(stream.String()))
	return AITaskConsoleResponse{Conversation: turn.Conversation, AssistantMessage: assistant, Intent: turn.Intent}, err
}

func (s *AITaskConsoleService) streamJobDiagnosis(
	ctx context.Context,
	auth AuthContext,
	turn aiTaskConsoleTurn,
	writer io.Writer,
	flush func(),
) (AITaskConsoleResponse, error) {
	job, candidates, err := s.resolveJob(auth, turn.EntityHint, turn.Context)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if len(candidates) > 0 {
		return s.streamSelectionResponse(turn.Conversation, turn.Intent, "job", candidates, writer, flush)
	}

	stream := &capturingStreamWriter{writer: writer}
	if err := s.jobs.StreamDiagnoseTask(ctx, auth, job.ID, AnalyzeRuntimeLogsInput{UserPrompt: taskConsolePromptWithMemory(turn.Memory, turn.MessageText)}, stream, flush); err != nil {
		return s.persistInterruptedStream(turn, "job", job.ID, stream, writer, flush, "AI 诊断中断", err)
	}
	assistant, err := s.addAssistantMessage(turn.Conversation, turn.Intent, "job", job.ID, strings.TrimSpace(stream.String()))
	return AITaskConsoleResponse{Conversation: turn.Conversation, AssistantMessage: assistant, Intent: turn.Intent, EntityType: "job", EntityID: job.ID}, err
}

func (s *AITaskConsoleService) streamRuntimeLogAnalysis(
	ctx context.Context,
	auth AuthContext,
	turn aiTaskConsoleTurn,
	writer io.Writer,
	flush func(),
) (AITaskConsoleResponse, error) {
	job, candidates, err := s.resolveJob(auth, turn.EntityHint, turn.Context)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if len(candidates) > 0 {
		return s.streamSelectionResponse(turn.Conversation, turn.Intent, "job", candidates, writer, flush)
	}

	stream := &capturingStreamWriter{writer: writer}
	if err := s.jobs.StreamRuntimeLogAnalysis(ctx, auth, job.ID, AnalyzeRuntimeLogsInput{UserPrompt: taskConsolePromptWithMemory(turn.Memory, turn.MessageText)}, stream, flush); err != nil {
		return s.persistInterruptedStream(turn, "job", job.ID, stream, writer, flush, "AI 分析中断", err)
	}
	assistant, err := s.addAssistantMessage(turn.Conversation, turn.Intent, "job", job.ID, strings.TrimSpace(stream.String()))
	return AITaskConsoleResponse{Conversation: turn.Conversation, AssistantMessage: assistant, Intent: turn.Intent, EntityType: "job", EntityID: job.ID}, err
}

func (s *AITaskConsoleService) streamSQLGeneration(
	ctx context.Context,
	auth AuthContext,
	turn aiTaskConsoleTurn,
	writer io.Writer,
	flush func(),
) (AITaskConsoleResponse, error) {
	return s.streamSQLDraft(ctx, auth, turn, writer, flush, turn.MessageText, "AI SQL 生成中断")
}

func (s *AITaskConsoleService) streamSQLCheck(
	ctx context.Context,
	auth AuthContext,
	turn aiTaskConsoleTurn,
	writer io.Writer,
	flush func(),
) (AITaskConsoleResponse, error) {
	job, candidates, err := s.resolveJob(auth, turn.EntityHint, turn.Context)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if len(candidates) > 0 {
		return s.streamSelectionResponse(turn.Conversation, turn.Intent, "job", candidates, writer, flush)
	}

	preview, err := s.jobs.Preview(auth, job.ID)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}

	stream := &capturingStreamWriter{writer: writer}
	if err := s.ai.StreamCheckFlinkSQL(ctx, job, preview, taskConsolePromptWithMemory(turn.Memory, turn.MessageText), stream, flush); err != nil {
		return s.persistInterruptedStream(turn, "job", job.ID, stream, writer, flush, "AI SQL 检查中断", err)
	}
	assistant, err := s.addAssistantMessage(turn.Conversation, turn.Intent, "job", job.ID, strings.TrimSpace(stream.String()))
	return AITaskConsoleResponse{Conversation: turn.Conversation, AssistantMessage: assistant, Intent: turn.Intent, EntityType: "job", EntityID: job.ID}, err
}

func (s *AITaskConsoleService) streamFixDraft(
	ctx context.Context,
	auth AuthContext,
	turn aiTaskConsoleTurn,
	writer io.Writer,
	flush func(),
) (AITaskConsoleResponse, error) {
	prompt := "请根据用户描述生成修复草稿，只输出 SQL 草稿，不要发布。用户描述：" + turn.MessageText
	return s.streamSQLDraft(ctx, auth, turn, writer, flush, prompt, "AI 修复草稿中断")
}

func (s *AITaskConsoleService) streamSQLDraft(
	ctx context.Context,
	auth AuthContext,
	turn aiTaskConsoleTurn,
	writer io.Writer,
	flush func(),
	prompt string,
	interruptLabel string,
) (AITaskConsoleResponse, error) {
	job, candidates, err := s.resolveJob(auth, turn.EntityHint, turn.Context)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if len(candidates) > 0 {
		return s.streamSelectionResponse(turn.Conversation, turn.Intent, "job", candidates, writer, flush)
	}

	preview, err := s.jobs.Preview(auth, job.ID)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}

	stream := &capturingStreamWriter{writer: writer}
	if _, err := stream.Write([]byte("```sql\n")); err != nil {
		return AITaskConsoleResponse{}, err
	}
	flush()

	if err := s.jobs.StreamAISQLSuggestion(ctx, auth, job.ID, GenerateAISQLInput{
		UserPrompt: taskConsolePromptWithMemory(turn.Memory, prompt),
		CurrentSQL: preview.SQL,
	}, stream, flush); err != nil {
		return s.persistInterruptedStream(turn, "job", job.ID, stream, writer, flush, interruptLabel, err)
	}

	if _, err := stream.Write([]byte("\n```")); err != nil {
		return AITaskConsoleResponse{}, err
	}
	flush()

	assistant, err := s.addAssistantMessage(turn.Conversation, turn.Intent, "job", job.ID, strings.TrimSpace(stream.String()))
	return AITaskConsoleResponse{Conversation: turn.Conversation, AssistantMessage: assistant, Intent: turn.Intent, EntityType: "job", EntityID: job.ID}, err
}

func (s *AITaskConsoleService) streamSelectionResponse(
	conversation domain.AIConversation,
	intent string,
	entityType string,
	candidates []AITaskConsoleCandidate,
	writer io.Writer,
	flush func(),
) (AITaskConsoleResponse, error) {
	response, err := s.selectionResponse(conversation, intent, entityType, candidates)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	_, _ = io.WriteString(writer, response.AssistantMessage.Content)
	flush()
	return response, nil
}

func (s *AITaskConsoleService) persistInterruptedStream(
	turn aiTaskConsoleTurn,
	entityType string,
	entityID string,
	stream *capturingStreamWriter,
	writer io.Writer,
	flush func(),
	label string,
	streamErr error,
) (AITaskConsoleResponse, error) {
	interruption := fmt.Sprintf("\n\n[%s]\n%s", label, strings.TrimSpace(streamErr.Error()))
	if _, err := io.WriteString(writer, interruption); err != nil {
		return AITaskConsoleResponse{}, err
	}
	stream.buffer.WriteString(interruption)
	flush()

	assistant, err := s.addAssistantMessage(turn.Conversation, turn.Intent, entityType, entityID, strings.TrimSpace(stream.String()))
	return AITaskConsoleResponse{
		Conversation:     turn.Conversation,
		AssistantMessage: assistant,
		Intent:           turn.Intent,
		EntityType:       entityType,
		EntityID:         entityID,
	}, err
}

package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type AITaskConsoleService struct {
	store   *store.Repository
	jobs    *JobService
	sources *SourceService
	ai      *AISQLService
}

const aiTaskConsoleMemoryLimit = 12
const aiTaskConsoleCompactionUserThreshold = 20

type AITaskConsoleContextInput struct {
	Page             string `json:"page"`
	SelectedJobID    string `json:"selectedJobId"`
	SelectedSourceID string `json:"selectedSourceId"`
	SelectedDAGID    string `json:"selectedDagId"`
	VisiblePanel     string `json:"visiblePanel"`
}

type AITaskConsoleMessageInput struct {
	ConversationID string                    `json:"conversationId"`
	Message        string                    `json:"message"`
	Context        AITaskConsoleContextInput `json:"context"`
}

type AITaskConsoleConfirmInput struct {
	ToolCallID string `json:"toolCallId"`
}

type AITaskConsoleCandidate struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
}

type AITaskConsoleResponse struct {
	Conversation      domain.AIConversation    `json:"conversation"`
	UserMessage       *domain.AIMessage        `json:"userMessage,omitempty"`
	AssistantMessage  domain.AIMessage         `json:"assistantMessage"`
	ToolCalls         []domain.AIToolCall      `json:"toolCalls"`
	Intent            string                   `json:"intent"`
	EntityType        string                   `json:"entityType,omitempty"`
	EntityID          string                   `json:"entityId,omitempty"`
	Candidates        []AITaskConsoleCandidate `json:"candidates,omitempty"`
	RequiresSelection bool                     `json:"requiresSelection"`
}

type aiTaskConsoleTurn struct {
	Conversation domain.AIConversation
	UserMessage  domain.AIMessage
	Context      AITaskConsoleContextInput
	Memory       []domain.AIMessage
	Intent       string
	EntityHint   string
	EntityType   string
	MessageText  string
}

func NewAITaskConsoleService(store *store.Repository, jobs *JobService, sources *SourceService, ai *AISQLService) *AITaskConsoleService {
	return &AITaskConsoleService{store: store, jobs: jobs, sources: sources, ai: ai}
}

func (s *AITaskConsoleService) ListConversations(auth AuthContext) ([]domain.AIConversation, error) {
	return s.store.ListAIConversations(auth.CurrentTenantID, auth.User.ID, 30)
}

func (s *AITaskConsoleService) ListMessages(auth AuthContext, conversationID string) ([]domain.AIMessage, error) {
	if _, err := s.getOwnedConversation(auth, conversationID); err != nil {
		return nil, err
	}
	return s.store.ListAIMessages(auth.CurrentTenantID, conversationID, 100)
}

func (s *AITaskConsoleService) ListToolCalls(auth AuthContext, conversationID string) ([]domain.AIToolCall, error) {
	if _, err := s.getOwnedConversation(auth, conversationID); err != nil {
		return nil, err
	}
	return s.store.ListAIToolCalls(auth.CurrentTenantID, conversationID, 100)
}

func (s *AITaskConsoleService) DeleteConversation(auth AuthContext, conversationID string) error {
	if _, err := s.getOwnedConversation(auth, conversationID); err != nil {
		return err
	}
	return s.store.DeleteAIConversation(auth.CurrentTenantID, conversationID)
}

func (s *AITaskConsoleService) SendMessage(auth AuthContext, input AITaskConsoleMessageInput) (AITaskConsoleResponse, error) {
	turn, err := s.createMessageTurn(auth, input)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}

	response, err := s.dispatchIntent(auth, turn.Conversation, turn.UserMessage, turn.Context, turn.Memory, turn.Intent, turn.EntityHint, turn.MessageText)
	if err != nil {
		assistant, addErr := s.addAssistantMessage(turn.Conversation, turn.Intent, "", "", fmt.Sprintf("处理失败：%s", err.Error()))
		if addErr != nil {
			return AITaskConsoleResponse{}, addErr
		}
		response = AITaskConsoleResponse{
			Conversation:     turn.Conversation,
			UserMessage:      &turn.UserMessage,
			AssistantMessage: assistant,
			Intent:           turn.Intent,
		}
		return response, nil
	}
	response.UserMessage = &turn.UserMessage
	_ = s.compactConversationIfNeeded(auth, turn.Conversation)
	return response, nil
}

func (s *AITaskConsoleService) createMessageTurn(auth AuthContext, input AITaskConsoleMessageInput) (aiTaskConsoleTurn, error) {
	messageText := strings.TrimSpace(input.Message)
	if messageText == "" {
		return aiTaskConsoleTurn{}, errors.New("请输入要处理的问题")
	}

	var conversation domain.AIConversation
	var memoryBefore []domain.AIMessage
	var err error
	if strings.TrimSpace(input.ConversationID) != "" {
		conversation, err = s.ensureConversation(auth, input.ConversationID, messageText, input.Context)
		if err != nil {
			return aiTaskConsoleTurn{}, err
		}
		memoryBefore, err = s.store.ListAIConversationMemory(auth.CurrentTenantID, conversation.ID, aiTaskConsoleMemoryLimit)
		if err != nil {
			return aiTaskConsoleTurn{}, err
		}
	}

	aiIntent, err := s.ai.ClassifyTaskConsoleMessage(messageText, memoryBefore, s.intentSourceContext(auth))
	if err != nil {
		return aiTaskConsoleTurn{}, err
	}
	intent := aiIntent.Intent
	if intent == "" {
		intent = "unsupported"
	}
	entityHint := strings.TrimSpace(aiIntent.Entity)
	if sourceID := explicitSourceID(messageText); sourceID != "" && isSourceToolIntent(intent) {
		entityHint = sourceID
	}
	if entityHint == "" {
		entityHint = s.inheritEntityHint(memoryBefore)
	}
	if entityHint == "" {
		entityHint = messageText
	}

	if conversation.ID == "" {
		conversation, err = s.ensureConversation(auth, input.ConversationID, messageText, input.Context)
		if err != nil {
			return aiTaskConsoleTurn{}, err
		}
	}

	userMessage, err := s.store.AddAIMessage(domain.AIMessage{
		ID:             store.NewID("aimsg"),
		ConversationID: conversation.ID,
		TenantID:       conversation.TenantID,
		ResourceScope:  conversation.ResourceScope,
		Role:           domain.AIMessageRoleUser,
		Content:        messageText,
		CreatedAt:      time.Now(),
	})
	if err != nil {
		return aiTaskConsoleTurn{}, err
	}

	return aiTaskConsoleTurn{
		Conversation: conversation,
		UserMessage:  userMessage,
		Context:      input.Context,
		Memory:       memoryBefore,
		Intent:       intent,
		EntityHint:   entityHint,
		EntityType:   strings.TrimSpace(aiIntent.EntityType),
		MessageText:  messageText,
	}, nil
}

func (s *AITaskConsoleService) ConfirmToolCall(auth AuthContext, input AITaskConsoleConfirmInput) (AITaskConsoleResponse, error) {
	callID := strings.TrimSpace(input.ToolCallID)
	if callID == "" {
		return AITaskConsoleResponse{}, errors.New("toolCallId 不能为空")
	}

	call, err := s.store.GetAIToolCall(auth.CurrentTenantID, callID)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if call.Status != domain.AIToolCallStatusPlanned {
		return AITaskConsoleResponse{}, errors.New("这个 AI 工具调用已经处理过了")
	}

	conversation, err := s.store.GetAIConversation(auth.CurrentTenantID, call.ConversationID)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if conversation.UserID != auth.User.ID {
		return AITaskConsoleResponse{}, errors.New("无权访问这个 AI 会话")
	}

	call.Status = domain.AIToolCallStatusRunning
	call.UpdatedAt = time.Now()
	if err := s.store.UpdateAIToolCall(call); err != nil {
		return AITaskConsoleResponse{}, err
	}

	content, outputJSON, execErr := s.executeConfirmedTool(auth, call)
	finishedAt := time.Now()
	call.FinishedAt = &finishedAt
	call.UpdatedAt = finishedAt
	if execErr != nil {
		call.Status = domain.AIToolCallStatusFailed
		call.Error = execErr.Error()
		call.OutputJSON = mustJSON(map[string]string{"error": execErr.Error()})
	} else {
		call.Status = domain.AIToolCallStatusSuccess
		call.OutputJSON = outputJSON
	}
	if err := s.store.UpdateAIToolCall(call); err != nil {
		return AITaskConsoleResponse{}, err
	}

	auditStatus := string(call.Status)
	resourceType, resourceID := toolResource(call)
	_, _ = s.store.CreateAIActionAudit(domain.AIActionAudit{
		ID:            store.NewID("aiaudit"),
		TenantID:      call.TenantID,
		ResourceScope: call.ResourceScope,
		UserID:        auth.User.ID,
		Action:        call.ToolName,
		ResourceType:  resourceType,
		ResourceID:    resourceID,
		Confirmed:     true,
		BeforeJSON:    call.InputJSON,
		AfterJSON:     call.OutputJSON,
		Status:        auditStatus,
		Error:         call.Error,
		CreatedAt:     time.Now(),
	})

	if execErr != nil {
		content = "执行失败：" + execErr.Error()
	}
	assistant, err := s.addAssistantMessage(conversation, "tool_confirm", resourceType, resourceID, content)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	return AITaskConsoleResponse{
		Conversation:     conversation,
		AssistantMessage: assistant,
		ToolCalls:        []domain.AIToolCall{call},
		Intent:           "tool_confirm",
		EntityType:       resourceType,
		EntityID:         resourceID,
	}, nil
}

func (s *AITaskConsoleService) ensureConversation(auth AuthContext, conversationID string, message string, context AITaskConsoleContextInput) (domain.AIConversation, error) {
	if strings.TrimSpace(conversationID) != "" {
		return s.getOwnedConversation(auth, conversationID)
	}

	tenantID, scope := auth.TenantScope()
	contextType, contextID := contextResource(context)
	now := time.Now()
	title := strings.TrimSpace(message)
	if len([]rune(title)) > 30 {
		title = string([]rune(title)[:30]) + "..."
	}
	conversation := domain.AIConversation{
		ID:            store.NewID("aicnv"),
		TenantID:      tenantID,
		ResourceScope: scope,
		UserID:        auth.User.ID,
		Title:         title,
		Page:          defaultString(strings.TrimSpace(context.Page), "ai_task_console"),
		ContextType:   contextType,
		ContextID:     contextID,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	return s.store.CreateAIConversation(conversation)
}

func (s *AITaskConsoleService) getOwnedConversation(auth AuthContext, conversationID string) (domain.AIConversation, error) {
	conversation, err := s.store.GetAIConversation(auth.CurrentTenantID, strings.TrimSpace(conversationID))
	if err != nil {
		return domain.AIConversation{}, err
	}
	if conversation.UserID != auth.User.ID {
		return domain.AIConversation{}, errors.New("无权访问这个 AI 会话")
	}
	return conversation, nil
}

func (s *AITaskConsoleService) resolveJob(auth AuthContext, hint string, context AITaskConsoleContextInput) (domain.SyncJob, []AITaskConsoleCandidate, error) {
	if strings.TrimSpace(context.SelectedJobID) != "" {
		job, err := s.store.GetJob(auth.CurrentTenantID, strings.TrimSpace(context.SelectedJobID))
		if err == nil {
			return job, nil, nil
		}
	}

	jobs, err := s.jobs.List(auth)
	if err != nil {
		return domain.SyncJob{}, nil, err
	}
	matches := matchJobs(jobs, hint)
	if len(matches) == 1 {
		return matches[0], nil, nil
	}
	if len(matches) > 1 {
		return domain.SyncJob{}, jobCandidates(matches), nil
	}
	return domain.SyncJob{}, nil, errors.New("没有找到匹配的任务，请提供任务名、任务 ID 或目标表名")
}

func (s *AITaskConsoleService) selectionResponse(conversation domain.AIConversation, intent string, entityType string, candidates []AITaskConsoleCandidate) (AITaskConsoleResponse, error) {
	lines := []string{"我找到了多个可能的对象，请补充更精确的名称或 ID："}
	for _, candidate := range candidates {
		lines = append(lines, fmt.Sprintf("- %s：%s（%s）", candidate.Type, candidate.Name, candidate.ID))
	}
	assistant, err := s.addAssistantMessage(conversation, intent, entityType, "", strings.Join(lines, "\n"))
	return AITaskConsoleResponse{
		Conversation:      conversation,
		AssistantMessage:  assistant,
		Intent:            intent,
		EntityType:        entityType,
		Candidates:        candidates,
		RequiresSelection: true,
	}, err
}

func (s *AITaskConsoleService) addAssistantMessage(conversation domain.AIConversation, intent string, entityType string, entityID string, content string) (domain.AIMessage, error) {
	return s.store.AddAIMessage(domain.AIMessage{
		ID:             store.NewID("aimsg"),
		ConversationID: conversation.ID,
		TenantID:       conversation.TenantID,
		ResourceScope:  conversation.ResourceScope,
		Role:           domain.AIMessageRoleAssistant,
		Content:        content,
		Intent:         intent,
		EntityType:     entityType,
		EntityID:       entityID,
		CreatedAt:      time.Now(),
	})
}

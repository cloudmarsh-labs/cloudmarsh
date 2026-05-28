package service

import (
	"encoding/json"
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

const aiTaskConsoleMemoryLimit = 50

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
		memoryBefore, err = s.store.ListAIMessages(auth.CurrentTenantID, conversation.ID, aiTaskConsoleMemoryLimit)
		if err != nil {
			return aiTaskConsoleTurn{}, err
		}
	}

	aiIntent, err := s.ai.ClassifyTaskConsoleMessage(messageText, memoryBefore)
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

func (s *AITaskConsoleService) dispatchIntent(
	auth AuthContext,
	conversation domain.AIConversation,
	userMessage domain.AIMessage,
	context AITaskConsoleContextInput,
	memory []domain.AIMessage,
	intent string,
	entityHint string,
	messageText string,
) (AITaskConsoleResponse, error) {
	switch intent {
	case "troubleshooting":
		return s.handleJobDiagnosis(auth, conversation, intent, entityHint, context, taskConsolePromptWithMemory(memory, messageText))
	case "runtime_log_analysis":
		return s.handleRuntimeLogAnalysis(auth, conversation, intent, entityHint, context, taskConsolePromptWithMemory(memory, messageText))
	case "sql_generation":
		return s.handleSQLGeneration(auth, conversation, intent, entityHint, context, taskConsolePromptWithMemory(memory, messageText))
	case "sql_check":
		return s.handleSQLCheck(auth, conversation, intent, entityHint, context, taskConsolePromptWithMemory(memory, messageText))
	case "metadata_refresh":
		return s.planSourceTool(auth, conversation, intent, entityHint, context, "discover_source_tables")
	case "source_test":
		return s.planSourceTool(auth, conversation, intent, entityHint, context, "test_source")
	case "job_query":
		return s.handleJobQuery(auth, conversation, intent, entityHint, context)
	case "release_risk_check":
		return s.handleReleaseRiskCheck(auth, conversation, intent, entityHint, context)
	case "fix_draft":
		return s.handleFixDraft(auth, conversation, intent, entityHint, context, taskConsolePromptWithMemory(memory, messageText))
	case "platform_question":
		fallthrough
	case "unsupported":
		fallthrough
	default:
		assistant, err := s.addAssistantMessage(conversation, "unsupported", "", "", supportedTaskConsoleText())
		return AITaskConsoleResponse{Conversation: conversation, AssistantMessage: assistant, Intent: "unsupported"}, err
	}
}

func (s *AITaskConsoleService) handleJobDiagnosis(auth AuthContext, conversation domain.AIConversation, intent string, entityHint string, context AITaskConsoleContextInput, prompt string) (AITaskConsoleResponse, error) {
	job, candidates, err := s.resolveJob(auth, entityHint, context)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if len(candidates) > 0 {
		return s.selectionResponse(conversation, intent, "job", candidates)
	}

	analysis, err := s.jobs.DiagnoseTask(auth, job.ID, AnalyzeRuntimeLogsInput{UserPrompt: prompt})
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	content := fmt.Sprintf("任务 `%s` 的 AI 诊断结果：\n\n%s", job.Name, analysis.Summary)
	assistant, err := s.addAssistantMessage(conversation, intent, "job", job.ID, content)
	return AITaskConsoleResponse{Conversation: conversation, AssistantMessage: assistant, Intent: intent, EntityType: "job", EntityID: job.ID}, err
}

func (s *AITaskConsoleService) handleRuntimeLogAnalysis(auth AuthContext, conversation domain.AIConversation, intent string, entityHint string, context AITaskConsoleContextInput, prompt string) (AITaskConsoleResponse, error) {
	job, candidates, err := s.resolveJob(auth, entityHint, context)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if len(candidates) > 0 {
		return s.selectionResponse(conversation, intent, "job", candidates)
	}

	analysis, err := s.jobs.AnalyzeRuntimeLogs(auth, job.ID, AnalyzeRuntimeLogsInput{UserPrompt: prompt})
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	content := fmt.Sprintf("任务 `%s` 的运行日志分析：\n\n%s", job.Name, analysis.Summary)
	assistant, err := s.addAssistantMessage(conversation, intent, "job", job.ID, content)
	return AITaskConsoleResponse{Conversation: conversation, AssistantMessage: assistant, Intent: intent, EntityType: "job", EntityID: job.ID}, err
}

func (s *AITaskConsoleService) handleSQLGeneration(auth AuthContext, conversation domain.AIConversation, intent string, entityHint string, context AITaskConsoleContextInput, prompt string) (AITaskConsoleResponse, error) {
	job, candidates, err := s.resolveJob(auth, entityHint, context)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if len(candidates) > 0 {
		return s.selectionResponse(conversation, intent, "job", candidates)
	}

	preview, err := s.jobs.Preview(auth, job.ID)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	suggestion, err := s.jobs.GenerateAISQLSuggestion(auth, job.ID, GenerateAISQLInput{
		UserPrompt: prompt,
		CurrentSQL: preview.SQL,
	})
	if err != nil {
		return AITaskConsoleResponse{}, err
	}

	content := fmt.Sprintf("任务 `%s` 的 SQL 草稿已生成。草稿不会自动覆盖当前 SQL。\n\n```sql\n%s\n```", job.Name, suggestion.GeneratedSQL)
	assistant, err := s.addAssistantMessage(conversation, intent, "job", job.ID, content)
	return AITaskConsoleResponse{Conversation: conversation, AssistantMessage: assistant, Intent: intent, EntityType: "job", EntityID: job.ID}, err
}

func (s *AITaskConsoleService) handleSQLCheck(auth AuthContext, conversation domain.AIConversation, intent string, entityHint string, context AITaskConsoleContextInput, prompt string) (AITaskConsoleResponse, error) {
	job, candidates, err := s.resolveJob(auth, entityHint, context)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if len(candidates) > 0 {
		return s.selectionResponse(conversation, intent, "job", candidates)
	}

	preview, err := s.jobs.Preview(auth, job.ID)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	analysis, err := s.ai.CheckFlinkSQL(job, preview, prompt)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	content := fmt.Sprintf("任务 `%s` 的 SQL 检查结果：\n\n%s", job.Name, analysis.Summary)
	assistant, err := s.addAssistantMessage(conversation, intent, "job", job.ID, content)
	return AITaskConsoleResponse{Conversation: conversation, AssistantMessage: assistant, Intent: intent, EntityType: "job", EntityID: job.ID}, err
}

func (s *AITaskConsoleService) handleJobQuery(auth AuthContext, conversation domain.AIConversation, intent string, entityHint string, context AITaskConsoleContextInput) (AITaskConsoleResponse, error) {
	job, candidates, err := s.resolveJob(auth, entityHint, context)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if len(candidates) > 0 {
		return s.selectionResponse(conversation, intent, "job", candidates)
	}

	runs, _ := s.store.ListJobRuns(auth.CurrentTenantID, job.ID, 5)
	releases, _ := s.store.ListReleases(auth.CurrentTenantID, job.ID)
	lines := []string{
		fmt.Sprintf("任务：%s", job.Name),
		fmt.Sprintf("状态：%s", job.Status),
		fmt.Sprintf("同步模式：%s", job.SyncMode),
		fmt.Sprintf("目标表：%s.%s.%s", job.TargetCatalog, job.TargetDatabase, job.TargetTable),
		fmt.Sprintf("调度：%s", scheduleSummary(job.Schedule)),
		fmt.Sprintf("最近运行数：%d", len(runs)),
		fmt.Sprintf("发布版本数：%d", len(releases)),
	}
	if len(runs) > 0 {
		lines = append(lines, fmt.Sprintf("最近一次运行：%s / %s", runs[0].Status, runs[0].TriggeredAt.Format(time.RFC3339)))
		if strings.TrimSpace(runs[0].ErrorSummary) != "" {
			lines = append(lines, "最近错误："+runs[0].ErrorSummary)
		}
	}
	assistant, err := s.addAssistantMessage(conversation, intent, "job", job.ID, strings.Join(lines, "\n"))
	return AITaskConsoleResponse{Conversation: conversation, AssistantMessage: assistant, Intent: intent, EntityType: "job", EntityID: job.ID}, err
}

func (s *AITaskConsoleService) handleReleaseRiskCheck(auth AuthContext, conversation domain.AIConversation, intent string, entityHint string, context AITaskConsoleContextInput) (AITaskConsoleResponse, error) {
	job, candidates, err := s.resolveJob(auth, entityHint, context)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if len(candidates) > 0 {
		return s.selectionResponse(conversation, intent, "job", candidates)
	}
	preview, err := s.jobs.Preview(auth, job.ID)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	lines := []string{
		fmt.Sprintf("任务 `%s` 发布前检查：", job.Name),
		"- SQL 已能生成预览产物。",
		fmt.Sprintf("- FlinkDeployment YAML 长度：%d 字符。", len(preview.FlinkDeploymentYAML)),
		fmt.Sprintf("- CronJob YAML 长度：%d 字符。", len(preview.CronJobYAML)),
		fmt.Sprintf("- 调度：%s。", scheduleSummary(job.Schedule)),
		"- 默认不会直接发布；请在同步任务页面确认产物后发布。",
	}
	if job.Schedule.Enabled && strings.TrimSpace(job.Schedule.Cron) == "" {
		lines = append(lines, "- 风险：调度已启用但 Cron 表达式为空。")
	}
	assistant, err := s.addAssistantMessage(conversation, intent, "job", job.ID, strings.Join(lines, "\n"))
	return AITaskConsoleResponse{Conversation: conversation, AssistantMessage: assistant, Intent: intent, EntityType: "job", EntityID: job.ID}, err
}

func (s *AITaskConsoleService) handleFixDraft(auth AuthContext, conversation domain.AIConversation, intent string, entityHint string, context AITaskConsoleContextInput, prompt string) (AITaskConsoleResponse, error) {
	job, candidates, err := s.resolveJob(auth, entityHint, context)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if len(candidates) > 0 {
		return s.selectionResponse(conversation, intent, "job", candidates)
	}
	preview, err := s.jobs.Preview(auth, job.ID)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	suggestion, err := s.jobs.GenerateAISQLSuggestion(auth, job.ID, GenerateAISQLInput{
		UserPrompt: "请根据用户描述生成修复草稿，只输出 SQL 草稿，不要发布。用户描述：" + prompt,
		CurrentSQL: preview.SQL,
	})
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	content := fmt.Sprintf("任务 `%s` 的修复草稿如下。它不会自动应用或发布。\n\n```sql\n%s\n```", job.Name, suggestion.GeneratedSQL)
	assistant, err := s.addAssistantMessage(conversation, intent, "job", job.ID, content)
	return AITaskConsoleResponse{Conversation: conversation, AssistantMessage: assistant, Intent: intent, EntityType: "job", EntityID: job.ID}, err
}

func (s *AITaskConsoleService) planSourceTool(auth AuthContext, conversation domain.AIConversation, intent string, entityHint string, context AITaskConsoleContextInput, toolName string) (AITaskConsoleResponse, error) {
	source, candidates, err := s.resolveSource(auth, entityHint, context)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if len(candidates) > 0 {
		return s.selectionResponse(conversation, intent, "source", candidates)
	}

	risk := domain.AIToolRiskMedium
	inputJSON := mustJSON(map[string]string{
		"sourceId":   source.ID,
		"sourceName": source.Name,
	})
	actionLabel := "测试连接"
	impact := "会访问数据源连接，不会修改任务或发布资源。"
	if toolName == "discover_source_tables" {
		actionLabel = "刷新库表"
		impact = "会更新平台保存的表结构快照，不会发布任务。"
	}
	content := fmt.Sprintf("准备对数据源 `%s` 执行%s。\n\n影响：%s\n\n请点击确认后执行。", source.Name, actionLabel, impact)
	assistant, err := s.addAssistantMessage(conversation, intent, "source", source.ID, content)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}

	now := time.Now()
	call, err := s.store.CreateAIToolCall(domain.AIToolCall{
		ID:             store.NewID("aitool"),
		ConversationID: conversation.ID,
		MessageID:      assistant.ID,
		TenantID:       conversation.TenantID,
		ResourceScope:  conversation.ResourceScope,
		ToolName:       toolName,
		RiskLevel:      risk,
		Status:         domain.AIToolCallStatusPlanned,
		InputJSON:      inputJSON,
		OutputJSON:     "{}",
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		return AITaskConsoleResponse{}, err
	}

	return AITaskConsoleResponse{
		Conversation:     conversation,
		AssistantMessage: assistant,
		ToolCalls:        []domain.AIToolCall{call},
		Intent:           intent,
		EntityType:       "source",
		EntityID:         source.ID,
	}, nil
}

func (s *AITaskConsoleService) executeConfirmedTool(auth AuthContext, call domain.AIToolCall) (string, string, error) {
	var input struct {
		SourceID   string `json:"sourceId"`
		SourceName string `json:"sourceName"`
	}
	if err := json.Unmarshal([]byte(call.InputJSON), &input); err != nil {
		return "", "{}", fmt.Errorf("decode tool input: %w", err)
	}

	switch call.ToolName {
	case "test_source":
		source, err := s.sources.Test(auth, input.SourceID)
		if err != nil {
			return "", "{}", err
		}
		output := map[string]any{
			"sourceId":     source.ID,
			"status":       source.Status,
			"lastTestedAt": source.LastTestedAt,
		}
		return fmt.Sprintf("数据源 `%s` 连接测试完成，当前状态：%s。", source.Name, source.Status), mustJSON(output), nil
	case "discover_source_tables":
		before, _ := s.store.ListUsableTables(auth.CurrentTenantID, input.SourceID)
		tables, err := s.sources.Discover(auth, input.SourceID)
		if err != nil {
			return "", "{}", err
		}
		summary := summarizeTableChanges(before, tables)
		output := map[string]any{
			"sourceId":   input.SourceID,
			"tableCount": len(tables),
			"summary":    summary,
		}
		return fmt.Sprintf("数据源 `%s` 库表刷新完成。\n\n%s", input.SourceName, summary), mustJSON(output), nil
	default:
		return "", "{}", fmt.Errorf("unsupported tool: %s", call.ToolName)
	}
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

func (s *AITaskConsoleService) resolveSource(auth AuthContext, hint string, context AITaskConsoleContextInput) (UsableSource, []AITaskConsoleCandidate, error) {
	if strings.TrimSpace(context.SelectedSourceID) != "" {
		sources, err := s.sources.ListUsable(auth)
		if err != nil {
			return UsableSource{}, nil, err
		}
		for _, source := range sources {
			if source.ID == strings.TrimSpace(context.SelectedSourceID) {
				return source, nil, nil
			}
		}
	}

	sources, err := s.sources.ListUsable(auth)
	if err != nil {
		return UsableSource{}, nil, err
	}

	if sourceID := explicitSourceID(hint); sourceID != "" {
		for _, source := range sources {
			if strings.EqualFold(source.ID, sourceID) {
				return source, nil, nil
			}
		}
		return UsableSource{}, nil, fmt.Errorf("没有找到 ID 为 %s 的数据源，请确认后重新输入", sourceID)
	}

	matches := matchSources(sources, hint)
	if len(matches) == 1 {
		return matches[0], nil, nil
	}
	if len(matches) > 1 {
		return UsableSource{}, sourceCandidates(matches), nil
	}
	return UsableSource{}, nil, errors.New("没有找到匹配的数据源，请提供数据源名或数据源 ID")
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

func (s *AITaskConsoleService) inheritEntityHint(memory []domain.AIMessage) string {
	for index := len(memory) - 1; index >= 0; index-- {
		message := memory[index]
		if strings.TrimSpace(message.EntityID) != "" {
			return strings.TrimSpace(message.EntityID)
		}
	}
	return ""
}

func isSourceToolIntent(intent string) bool {
	return intent == "metadata_refresh" || intent == "source_test"
}

func explicitSourceID(value string) string {
	for _, token := range identifierTokens(value) {
		if strings.HasPrefix(strings.ToLower(token), "src-") {
			return token
		}
	}
	return ""
}

func identifierTokens(value string) []string {
	return strings.FieldsFunc(value, func(item rune) bool {
		return !isIdentifierRune(item)
	})
}

func isIdentifierRune(item rune) bool {
	return (item >= 'a' && item <= 'z') ||
		(item >= 'A' && item <= 'Z') ||
		(item >= '0' && item <= '9') ||
		item == '-' ||
		item == '_'
}

func (s *AITaskConsoleService) classifyIntent(message string) string {
	lower := strings.ToLower(message)
	switch {
	case containsAny(lower, "为什么失败", "失败原因", "诊断", "排查", "报错", "挂了"):
		return "troubleshooting"
	case containsAny(lower, "日志", "log", "logs"):
		return "runtime_log_analysis"
	case containsAny(lower, "检查 sql", "sql 检查", "检查sql", "风险检查sql"):
		return "sql_check"
	case containsAny(lower, "生成 sql", "改写", "改成增量", "修复草稿", "sql 草稿"):
		return "sql_generation"
	case containsAny(lower, "刷新库表", "探表", "字段探测", "schema", "库表"):
		return "metadata_refresh"
	case containsAny(lower, "连接测试", "测试连接", "连通", "连不上"):
		return "source_test"
	case containsAny(lower, "发布前", "发布风险", "发布检查"):
		return "release_risk_check"
	case containsAny(lower, "查任务", "任务状态", "最近运行", "发布版本"):
		return "job_query"
	case containsAny(lower, "你能做什么", "可以做什么", "功能", "帮助"):
		return "platform_question"
	default:
		return "unsupported"
	}
}

func normalizeTaskConsoleIntent(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	switch value {
	case "troubleshooting", "runtime_log_analysis", "sql_generation", "sql_check", "metadata_refresh", "source_test", "job_query", "release_risk_check", "fix_draft", "platform_question":
		return value
	default:
		return "unsupported"
	}
}

func matchJobs(jobs []domain.SyncJob, hint string) []domain.SyncJob {
	keywords := searchKeywords(hint)
	if len(keywords) == 0 {
		return nil
	}
	matches := make([]domain.SyncJob, 0)
	for _, job := range jobs {
		haystack := strings.ToLower(strings.Join([]string{
			job.ID,
			job.Name,
			job.SourceTable,
			job.SourceDatabase,
			job.TargetTable,
			job.TargetDatabase,
			job.TargetCatalog + "." + job.TargetDatabase + "." + job.TargetTable,
		}, " "))
		if allKeywordsMatch(haystack, keywords) || anyExactMatch(job, keywords) {
			matches = append(matches, job)
		}
	}
	if len(matches) > 5 {
		return matches[:5]
	}
	return matches
}

func matchSources(sources []UsableSource, hint string) []UsableSource {
	keywords := searchKeywords(hint)
	if len(keywords) == 0 {
		return nil
	}
	matches := make([]UsableSource, 0)
	for _, source := range sources {
		haystack := strings.ToLower(strings.Join([]string{
			source.ID,
			source.Name,
			source.DatabaseName,
			string(source.Type),
		}, " "))
		if allKeywordsMatch(haystack, keywords) || strings.EqualFold(source.Name, strings.TrimSpace(hint)) || strings.EqualFold(source.ID, strings.TrimSpace(hint)) {
			matches = append(matches, source)
		}
	}
	if len(matches) > 5 {
		return matches[:5]
	}
	return matches
}

func jobCandidates(jobs []domain.SyncJob) []AITaskConsoleCandidate {
	candidates := make([]AITaskConsoleCandidate, 0, len(jobs))
	for _, job := range jobs {
		candidates = append(candidates, AITaskConsoleCandidate{
			ID:          job.ID,
			Name:        job.Name,
			Type:        "job",
			Description: fmt.Sprintf("%s.%s.%s", job.TargetCatalog, job.TargetDatabase, job.TargetTable),
		})
	}
	return candidates
}

func sourceCandidates(sources []UsableSource) []AITaskConsoleCandidate {
	candidates := make([]AITaskConsoleCandidate, 0, len(sources))
	for _, source := range sources {
		candidates = append(candidates, AITaskConsoleCandidate{
			ID:          source.ID,
			Name:        source.Name,
			Type:        "source",
			Description: fmt.Sprintf("%s / %s", source.Type, source.DatabaseName),
		})
	}
	return candidates
}

func searchKeywords(value string) []string {
	value = strings.ToLower(strings.TrimSpace(value))
	replacer := strings.NewReplacer("，", " ", "。", " ", "？", " ", "?", " ", "`", " ", "\"", " ", "'", " ", "：", " ", ":", " ")
	value = replacer.Replace(value)
	parts := strings.Fields(value)
	stop := map[string]struct{}{
		"这个": {}, "任务": {}, "数据源": {}, "为什么": {}, "失败": {}, "诊断": {}, "刷新": {}, "库表": {}, "帮我": {}, "一下": {},
		"sql": {}, "检查": {}, "生成": {}, "改写": {}, "连接": {}, "测试": {}, "the": {}, "a": {}, "an": {},
	}
	keywords := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, ok := stop[part]; ok {
			continue
		}
		keywords = append(keywords, part)
	}
	return keywords
}

func allKeywordsMatch(haystack string, keywords []string) bool {
	for _, keyword := range keywords {
		if !strings.Contains(haystack, keyword) {
			return false
		}
	}
	return len(keywords) > 0
}

func anyExactMatch(job domain.SyncJob, keywords []string) bool {
	for _, keyword := range keywords {
		if strings.EqualFold(job.ID, keyword) || strings.EqualFold(job.Name, keyword) || strings.EqualFold(job.TargetTable, keyword) {
			return true
		}
	}
	return false
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, strings.ToLower(needle)) {
			return true
		}
	}
	return false
}

func summarizeTableChanges(before []domain.SourceTable, after []domain.SourceTable) string {
	beforeByName := make(map[string]domain.SourceTable, len(before))
	afterByName := make(map[string]domain.SourceTable, len(after))
	for _, table := range before {
		beforeByName[table.TableName] = table
	}
	for _, table := range after {
		afterByName[table.TableName] = table
	}

	addedTables := 0
	removedTables := 0
	changedTables := 0
	for name, table := range afterByName {
		previous, exists := beforeByName[name]
		if !exists {
			addedTables++
			continue
		}
		if columnSignature(previous.Columns) != columnSignature(table.Columns) {
			changedTables++
		}
	}
	for name := range beforeByName {
		if _, exists := afterByName[name]; !exists {
			removedTables++
		}
	}
	return fmt.Sprintf("共发现 %d 张表，新增 %d 张，删除 %d 张，字段变化 %d 张。", len(after), addedTables, removedTables, changedTables)
}

func columnSignature(columns []domain.SourceColumn) string {
	parts := make([]string, 0, len(columns))
	for _, column := range columns {
		parts = append(parts, strings.ToLower(column.Name)+" "+strings.ToLower(column.DataType))
	}
	return strings.Join(parts, "|")
}

func scheduleSummary(schedule domain.ScheduleSpec) string {
	if !schedule.Enabled {
		return "单次执行"
	}
	return "Cron " + schedule.Cron
}

func contextResource(context AITaskConsoleContextInput) (string, string) {
	if strings.TrimSpace(context.SelectedJobID) != "" {
		return "job", strings.TrimSpace(context.SelectedJobID)
	}
	if strings.TrimSpace(context.SelectedSourceID) != "" {
		return "source", strings.TrimSpace(context.SelectedSourceID)
	}
	if strings.TrimSpace(context.SelectedDAGID) != "" {
		return "dag", strings.TrimSpace(context.SelectedDAGID)
	}
	return "", ""
}

func toolResource(call domain.AIToolCall) (string, string) {
	var input map[string]string
	_ = json.Unmarshal([]byte(call.InputJSON), &input)
	if sourceID := strings.TrimSpace(input["sourceId"]); sourceID != "" {
		return "source", sourceID
	}
	return "", ""
}

func defaultString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func mustJSON(value any) string {
	body, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(body)
}

func supportedTaskConsoleText() string {
	return "当前AI任务控制台可以帮你做：任务失败诊断、运行日志分析、SQL 草稿/检查、刷新库表、连接测试、字段探测、任务查询和发布前风险检查。请提供任务名、任务 ID、数据源名或目标表名。"
}

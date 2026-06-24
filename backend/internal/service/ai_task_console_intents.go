package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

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
		return s.planSourceTool(auth, conversation, intent, entityHint, context, messageText, "discover_source_tables")
	case "source_test":
		return s.planSourceTool(auth, conversation, intent, entityHint, context, messageText, "test_source")
	case "job_query":
		return s.handleJobQuery(auth, conversation, intent, entityHint, context)
	case "release_risk_check":
		return s.handleReleaseRiskCheck(auth, conversation, intent, entityHint, context)
	case "fix_draft":
		return s.handleFixDraft(auth, conversation, intent, entityHint, context, taskConsolePromptWithMemory(memory, messageText))
	case "resource_scale_up":
		return s.handleResourceScaleUp(auth, conversation, intent, entityHint, context, taskConsolePromptWithMemory(memory, messageText))
	case "platform_question":
		return s.handlePlatformQuestion(conversation, intent, memory, messageText)
	case "unsupported":
		fallthrough
	default:
		assistant, err := s.addAssistantMessage(conversation, "unsupported", "", "", supportedTaskConsoleText())
		return AITaskConsoleResponse{Conversation: conversation, AssistantMessage: assistant, Intent: "unsupported"}, err
	}
}

func (s *AITaskConsoleService) handlePlatformQuestion(conversation domain.AIConversation, intent string, memory []domain.AIMessage, messageText string) (AITaskConsoleResponse, error) {
	content, err := s.ai.AnswerTaskConsoleChat(messageText, memory)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	assistant, err := s.addAssistantMessage(conversation, intent, "", "", content)
	return AITaskConsoleResponse{Conversation: conversation, AssistantMessage: assistant, Intent: intent}, err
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
	assistant, err := s.addAssistantMessage(conversation, intent, "job", job.ID, analysis.Summary)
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
	assistant, err := s.addAssistantMessage(conversation, intent, "job", job.ID, analysis.Summary)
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

	content := fmt.Sprintf("```sql\n%s\n```", suggestion.GeneratedSQL)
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
	assistant, err := s.addAssistantMessage(conversation, intent, "job", job.ID, analysis.Summary)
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
	content := fmt.Sprintf("```sql\n%s\n```", suggestion.GeneratedSQL)
	assistant, err := s.addAssistantMessage(conversation, intent, "job", job.ID, content)
	return AITaskConsoleResponse{Conversation: conversation, AssistantMessage: assistant, Intent: intent, EntityType: "job", EntityID: job.ID}, err
}

func (s *AITaskConsoleService) handleResourceScaleUp(auth AuthContext, conversation domain.AIConversation, intent string, entityHint string, context AITaskConsoleContextInput, prompt string) (AITaskConsoleResponse, error) {
	job, candidates, err := s.resolveJob(auth, entityHint, context)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if len(candidates) > 0 {
		return s.selectionResponse(conversation, intent, "job", candidates)
	}

	result, err := s.jobs.PlanResourceScaleUpIfOOM(auth, job.ID, prompt)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	assistant, err := s.addAssistantMessage(conversation, intent, "job", job.ID, result.Message)
	if err != nil {
		return AITaskConsoleResponse{}, err
	}
	if result.RequiresConfirmation {
		now := time.Now()
		call, err := s.store.CreateAIToolCall(domain.AIToolCall{
			ID:             store.NewID("aitool"),
			ConversationID: conversation.ID,
			MessageID:      assistant.ID,
			TenantID:       conversation.TenantID,
			ResourceScope:  conversation.ResourceScope,
			ToolName:       "resource_scale_up_release",
			RiskLevel:      domain.AIToolRiskHigh,
			Status:         domain.AIToolCallStatusPlanned,
			InputJSON:      result.ToolInputJSON,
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
			EntityType:       "job",
			EntityID:         job.ID,
		}, nil
	}
	_, _ = s.store.CreateAIActionAudit(domain.AIActionAudit{
		ID:            store.NewID("aiaudit"),
		TenantID:      conversation.TenantID,
		ResourceScope: conversation.ResourceScope,
		UserID:        auth.User.ID,
		Action:        intent,
		ResourceType:  "job",
		ResourceID:    job.ID,
		Confirmed:     true,
		BeforeJSON:    result.BeforeJSON,
		AfterJSON:     result.AfterJSON,
		Status:        result.AuditStatus(),
		Error:         result.AuditError(),
		CreatedAt:     time.Now(),
	})
	return AITaskConsoleResponse{Conversation: conversation, AssistantMessage: assistant, Intent: intent, EntityType: "job", EntityID: job.ID}, nil
}

func (s *AITaskConsoleService) planSourceTool(auth AuthContext, conversation domain.AIConversation, intent string, entityHint string, context AITaskConsoleContextInput, messageText string, toolName string) (AITaskConsoleResponse, error) {
	source, candidates, err := s.resolveSourceForTool(auth, entityHint, context, messageText, toolName)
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
	switch call.ToolName {
	case "test_source":
		var input struct {
			SourceID   string `json:"sourceId"`
			SourceName string `json:"sourceName"`
		}
		if err := json.Unmarshal([]byte(call.InputJSON), &input); err != nil {
			return "", "{}", fmt.Errorf("decode tool input: %w", err)
		}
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
		var input struct {
			SourceID   string `json:"sourceId"`
			SourceName string `json:"sourceName"`
		}
		if err := json.Unmarshal([]byte(call.InputJSON), &input); err != nil {
			return "", "{}", fmt.Errorf("decode tool input: %w", err)
		}
		before, _ := s.store.ListUsableTables(auth.CurrentTenantID, input.SourceID)
		tables, err := s.sources.Discover(auth, input.SourceID, DiscoverSourceInput{})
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
	case "resource_scale_up_release":
		var input resourceScaleUpToolInput
		if err := json.Unmarshal([]byte(call.InputJSON), &input); err != nil {
			return "", "{}", fmt.Errorf("decode tool input: %w", err)
		}
		result, err := s.jobs.ConfirmResourceScaleUp(auth, input)
		if err != nil {
			return "", "{}", err
		}
		return result.Message, result.AfterJSON, nil
	default:
		return "", "{}", fmt.Errorf("unsupported tool: %s", call.ToolName)
	}
}

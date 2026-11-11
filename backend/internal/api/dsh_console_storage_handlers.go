package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/service"
	"lakehouse-platform/backend/internal/store"
)

type createDSHConversationInput struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type addDSHMessageInput struct {
	ID      string `json:"id"`
	Role    string `json:"role"`
	Content string `json:"content"`
}

type upsertDSHToolInput struct {
	ID        string          `json:"id"`
	MessageID string          `json:"messageId"`
	Title     string          `json:"title"`
	Name      string          `json:"name"`
	Kind      string          `json:"kind"`
	Status    string          `json:"status"`
	Content   string          `json:"content"`
	RawInput  json.RawMessage `json:"rawInput"`
	RawOutput json.RawMessage `json:"rawOutput"`
}

func (h *Handler) listDSHConsoleConversations(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	conversations, err := h.repo.ListAIConversations(authContext.CurrentTenantID, authContext.User.ID, 100)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, conversations)
}

func (h *Handler) createDSHConsoleConversation(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	var input createDSHConversationInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	id := strings.TrimSpace(input.ID)
	if id == "" {
		id = store.NewID("conv")
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = "新会话"
	}
	conversation, err := h.repo.CreateAIConversation(domain.AIConversation{
		ID:            id,
		TenantID:      authContext.CurrentTenantID,
		ResourceScope: consoleResourceScope(authContext.CurrentTenantID),
		UserID:        authContext.User.ID,
		Title:         title,
		Page:          "ai_task_console",
	})
	if err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	c.JSON(http.StatusCreated, conversation)
}

func (h *Handler) deleteDSHConsoleConversation(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	if _, err := h.ownDSHConversation(authContext, c.Param("id")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	if err := h.flinkSQLAgent.DeleteTaskConsoleConversation(c.Request.Context(), c.Param("id")); err != nil {
		writeError(c, http.StatusBadGateway, fmt.Errorf("清理 DSH 会话失败: %w", err))
		return
	}
	if err := h.repo.DeleteAIConversation(authContext.CurrentTenantID, c.Param("id")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) listDSHConsoleMessages(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	if _, err := h.ownDSHConversation(authContext, c.Param("id")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	messages, err := h.repo.ListAIMessages(authContext.CurrentTenantID, c.Param("id"), 200)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, messages)
}

func (h *Handler) listDSHConsoleTools(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	if _, err := h.ownDSHConversation(authContext, c.Param("id")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	tools, err := h.repo.ListAIToolCalls(authContext.CurrentTenantID, c.Param("id"), 200)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, tools)
}

func (h *Handler) addDSHConsoleMessage(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	conversation, err := h.ownDSHConversation(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	var input addDSHMessageInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	role := domain.AIMessageRole(strings.TrimSpace(input.Role))
	if role != domain.AIMessageRoleUser && role != domain.AIMessageRoleAssistant {
		writeError(c, http.StatusBadRequest, errors.New("role 不合法"))
		return
	}
	content := strings.TrimSpace(input.Content)
	if content == "" {
		writeError(c, http.StatusBadRequest, errors.New("content 不能为空"))
		return
	}
	id := strings.TrimSpace(input.ID)
	if id == "" {
		id = store.NewID("msg")
	}
	message, err := h.repo.AddAIMessage(domain.AIMessage{
		ID:             id,
		ConversationID: conversation.ID,
		TenantID:       authContext.CurrentTenantID,
		ResourceScope:  consoleResourceScope(authContext.CurrentTenantID),
		Role:           role,
		Content:        content,
	})
	if err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	if role == domain.AIMessageRoleUser && conversation.Title == "新会话" {
		conversation.Title = consoleTitle(content)
		_ = h.repo.UpdateAIConversation(conversation)
	}
	c.JSON(http.StatusCreated, message)
}

func (h *Handler) upsertDSHConsoleTool(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	conversation, err := h.ownDSHConversation(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	var input upsertDSHToolInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	id := strings.TrimSpace(input.ID)
	if id == "" {
		writeError(c, http.StatusBadRequest, errors.New("tool id 不能为空"))
		return
	}
	status := mapToolStatus(input.Status)
	risk := domain.AIToolRiskReadonly
	title := strings.TrimSpace(input.Title)
	if strings.Contains(title, "publish") || strings.Contains(title, "scale-apply") {
		risk = domain.AIToolRiskHigh
	}
	inputJSON, _ := json.Marshal(input.RawInput)
	outputJSON, _ := json.Marshal(map[string]any{
		"content":   input.Content,
		"title":     input.Title,
		"name":      input.Name,
		"kind":      input.Kind,
		"rawOutput": input.RawOutput,
	})
	call := domain.AIToolCall{
		ID:             id,
		ConversationID: conversation.ID,
		MessageID:      input.MessageID,
		TenantID:       authContext.CurrentTenantID,
		ResourceScope:  consoleResourceScope(authContext.CurrentTenantID),
		ToolName:       title,
		RiskLevel:      risk,
		Status:         status,
		InputJSON:      string(inputJSON),
		OutputJSON:     string(outputJSON),
	}
	if existing, err := h.repo.GetAIToolCall(authContext.CurrentTenantID, id); err == nil {
		call.CreatedAt = existing.CreatedAt
		if status == domain.AIToolCallStatusSuccess || status == domain.AIToolCallStatusFailed {
			now := time.Now()
			call.FinishedAt = &now
		}
		if err := h.repo.UpdateAIToolCall(call); err != nil {
			writeError(c, http.StatusBadRequest, err)
			return
		}
		c.JSON(http.StatusOK, call)
		return
	}
	created, err := h.repo.CreateAIToolCall(call)
	if err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (h *Handler) ownDSHConversation(authContext service.AuthContext, id string) (domain.AIConversation, error) {
	conversation, err := h.repo.GetAIConversation(authContext.CurrentTenantID, id)
	if err != nil {
		return domain.AIConversation{}, err
	}
	if conversation.UserID != authContext.User.ID {
		return domain.AIConversation{}, errors.New("会话不存在")
	}
	return conversation, nil
}

func mapToolStatus(status string) domain.AIToolCallStatus {
	switch strings.TrimSpace(status) {
	case "completed":
		return domain.AIToolCallStatusSuccess
	case "failed":
		return domain.AIToolCallStatusFailed
	case "in_progress":
		return domain.AIToolCallStatusRunning
	default:
		return domain.AIToolCallStatusPlanned
	}
}

func consoleTitle(content string) string {
	runes := []rune(strings.TrimSpace(content))
	if len(runes) <= 60 {
		return string(runes)
	}
	return string(runes[:60]) + "..."
}

func consoleResourceScope(tenantID string) domain.ResourceScope {
	if tenantID == domain.PlatformTenantID || tenantID == "" {
		return domain.ResourceScopePlatformInternal
	}
	return domain.ResourceScopeTenantPrivate
}

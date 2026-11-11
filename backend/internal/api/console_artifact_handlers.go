package api

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"lakehouse-platform/backend/internal/domain"
)

type registerConsoleArtifactRequest struct {
	TenantID       string `json:"tenantId"`
	ConversationID string `json:"conversationId"`
	ObjectKey      string `json:"objectKey"`
	FileName       string `json:"fileName"`
	ContentType    string `json:"contentType"`
	Size           int64  `json:"size"`
}

func (h *Handler) registerConsoleArtifact(c *gin.Context) {
	expected := strings.TrimSpace(os.Getenv("DSH_AGENT_SERVICE_TOKEN"))
	if expected == "" || c.GetHeader("Authorization") != "Bearer "+expected {
		writeError(c, http.StatusUnauthorized, errors.New("invalid DSH service token"))
		return
	}
	var request registerConsoleArtifactRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	request.TenantID = strings.TrimSpace(request.TenantID)
	request.ConversationID = strings.TrimSpace(request.ConversationID)
	request.ObjectKey = strings.TrimSpace(request.ObjectKey)
	request.FileName = strings.TrimSpace(request.FileName)
	if request.TenantID == "" || request.ConversationID == "" || request.ObjectKey == "" || request.FileName == "" {
		writeError(c, http.StatusBadRequest, errors.New("tenantId, conversationId, objectKey and fileName are required"))
		return
	}
	if !strings.HasPrefix(request.ObjectKey, "ai-artifacts/") {
		writeError(c, http.StatusBadRequest, errors.New("artifact objectKey must start with ai-artifacts/"))
		return
	}
	conversation, err := h.repo.GetAIConversation(request.TenantID, request.ConversationID)
	if err != nil {
		writeError(c, http.StatusNotFound, errors.New("会话不存在"))
		return
	}
	if request.ContentType == "" {
		request.ContentType = "application/octet-stream"
	}
	artifact := domain.ConsoleArtifact{
		ID:             "art-" + strings.ReplaceAll(uuid.NewString(), "-", ""),
		TenantID:       conversation.TenantID,
		ResourceScope:  conversation.ResourceScope,
		ConversationID: conversation.ID,
		UserID:         conversation.UserID,
		ObjectKey:      request.ObjectKey,
		FileName:       request.FileName,
		ContentType:    request.ContentType,
		Size:           request.Size,
		CreatedAt:      time.Now(),
		ExpiresAt:      time.Now().AddDate(0, 0, 30),
	}
	if err := h.repo.CreateConsoleArtifact(&artifact); err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusCreated, artifact)
}

func (h *Handler) findConsoleArtifact(c *gin.Context) (domain.ConsoleArtifact, bool) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return domain.ConsoleArtifact{}, false
	}
	artifact, err := h.repo.GetConsoleArtifact(authContext.CurrentTenantID, c.Param("id"))
	if err != nil {
		writeError(c, http.StatusNotFound, errors.New("artifact 不存在"))
		return domain.ConsoleArtifact{}, false
	}
	conversation, err := h.repo.GetAIConversation(authContext.CurrentTenantID, artifact.ConversationID)
	if err != nil || conversation.UserID != authContext.User.ID {
		writeError(c, http.StatusForbidden, errors.New("无权访问该 artifact"))
		return domain.ConsoleArtifact{}, false
	}
	return artifact, true
}

func (h *Handler) previewConsoleArtifact(c *gin.Context) {
	artifact, ok := h.findConsoleArtifact(c)
	if !ok {
		return
	}
	url, err := h.consoleArtifacts.Presign(c.Request.Context(), artifact, false)
	if err != nil {
		writeError(c, http.StatusBadGateway, fmt.Errorf("生成预览地址失败: %w", err))
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, url)
}

func (h *Handler) downloadConsoleArtifact(c *gin.Context) {
	artifact, ok := h.findConsoleArtifact(c)
	if !ok {
		return
	}
	url, err := h.consoleArtifacts.Presign(c.Request.Context(), artifact, true)
	if err != nil {
		writeError(c, http.StatusBadGateway, fmt.Errorf("生成下载地址失败: %w", err))
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, url)
}

package service

import (
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func (s *AITaskConsoleService) compactConversationIfNeeded(auth AuthContext, conversation domain.AIConversation) error {
	userCount, err := s.store.CountAIUserMessages(auth.CurrentTenantID, conversation.ID)
	if err != nil {
		return err
	}
	if userCount < aiTaskConsoleCompactionUserThreshold {
		return nil
	}

	messages, err := s.store.ListAllAIConversationMessages(auth.CurrentTenantID, conversation.ID)
	if err != nil {
		return err
	}
	latestUserIndex := -1
	for index, message := range messages {
		if message.Role == domain.AIMessageRoleUser {
			latestUserIndex = index
		}
	}
	if latestUserIndex <= 0 {
		return nil
	}

	compacted := messages[:latestUserIndex]
	kept := messages[latestUserIndex:]
	if countMessagesByRole(compacted, domain.AIMessageRoleUser) == 0 {
		return nil
	}

	summaryText, err := s.ai.SummarizeTaskConsoleMemory(compacted)
	if err != nil {
		return err
	}

	createdAt := time.Now()
	if len(kept) > 0 && !kept[0].CreatedAt.IsZero() {
		createdAt = kept[0].CreatedAt.Add(-time.Millisecond)
	}
	deleteIDs := make([]string, 0, len(compacted))
	for _, message := range compacted {
		deleteIDs = append(deleteIDs, message.ID)
	}

	return s.store.CompactAIConversationMessages(auth.CurrentTenantID, domain.AIMessage{
		ID:             store.NewID("aimsg"),
		ConversationID: conversation.ID,
		TenantID:       conversation.TenantID,
		ResourceScope:  conversation.ResourceScope,
		Role:           domain.AIMessageRoleSystem,
		Content:        summaryText,
		CreatedAt:      createdAt,
	}, deleteIDs)
}

func countMessagesByRole(messages []domain.AIMessage, role domain.AIMessageRole) int {
	count := 0
	for _, message := range messages {
		if message.Role == role {
			count++
		}
	}
	return count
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

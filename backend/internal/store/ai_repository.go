package store

import (
	"sort"
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

func (r *Repository) CreateAIConversation(conversation domain.AIConversation) (domain.AIConversation, error) {
	if err := r.db.Create(&conversation).Error; err != nil {
		return domain.AIConversation{}, err
	}
	return conversation, nil
}

func (r *Repository) GetAIConversation(tenantID, id string) (domain.AIConversation, error) {
	var conversation domain.AIConversation
	if err := applyResourceScope(r.db.Model(&domain.AIConversation{}), tenantID).
		First(&conversation, "id = ?", id).Error; err != nil {
		return domain.AIConversation{}, normalizeNotFound(err, "ai conversation")
	}
	return conversation, nil
}

func (r *Repository) UpdateAIConversation(conversation domain.AIConversation) error {
	return normalizeNotFound(r.db.Save(&conversation).Error, "ai conversation")
}

func (r *Repository) ListAIConversations(tenantID string, userID string, limit int) ([]domain.AIConversation, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	var conversations []domain.AIConversation
	if err := applyResourceScope(r.db.Model(&domain.AIConversation{}), tenantID).
		Where("user_id = ?", userID).
		Order("updated_at desc").
		Limit(limit).
		Find(&conversations).Error; err != nil {
		return nil, err
	}
	return conversations, nil
}

func (r *Repository) DeleteAIConversation(tenantID string, conversationID string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := applyResourceScope(tx.Model(&domain.AIToolCall{}), tenantID).
			Where("conversation_id = ?", conversationID).
			Delete(&domain.AIToolCall{}).Error; err != nil {
			return err
		}
		if err := applyResourceScope(tx.Model(&domain.AIMessage{}), tenantID).
			Where("conversation_id = ?", conversationID).
			Delete(&domain.AIMessage{}).Error; err != nil {
			return err
		}
		return applyResourceScope(tx.Model(&domain.AIConversation{}), tenantID).
			Where("id = ?", conversationID).
			Delete(&domain.AIConversation{}).Error
	})
}

func (r *Repository) AddAIMessage(message domain.AIMessage) (domain.AIMessage, error) {
	if err := r.db.Create(&message).Error; err != nil {
		return domain.AIMessage{}, err
	}
	if message.ConversationID != "" {
		_ = r.db.Model(&domain.AIConversation{}).
			Where("id = ?", message.ConversationID).
			Update("updated_at", time.Now()).Error
	}
	return message, nil
}

func (r *Repository) ListAIMessages(tenantID, conversationID string, limit int) ([]domain.AIMessage, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	var messages []domain.AIMessage
	if err := applyResourceScope(r.db.Model(&domain.AIMessage{}), tenantID).
		Where("conversation_id = ?", conversationID).
		Order("created_at desc").
		Limit(limit).
		Find(&messages).Error; err != nil {
		return nil, err
	}
	for left, right := 0, len(messages)-1; left < right; left, right = left+1, right-1 {
		messages[left], messages[right] = messages[right], messages[left]
	}
	return messages, nil
}

func (r *Repository) ListAIConversationMemory(tenantID, conversationID string, recentLimit int) ([]domain.AIMessage, error) {
	if recentLimit <= 0 {
		recentLimit = 12
	}
	if recentLimit > 50 {
		recentLimit = 50
	}

	var summary []domain.AIMessage
	if err := applyResourceScope(r.db.Model(&domain.AIMessage{}), tenantID).
		Where("conversation_id = ? AND role = ?", conversationID, domain.AIMessageRoleSystem).
		Order("created_at desc").
		Limit(1).
		Find(&summary).Error; err != nil {
		return nil, err
	}

	var recent []domain.AIMessage
	if err := applyResourceScope(r.db.Model(&domain.AIMessage{}), tenantID).
		Where("conversation_id = ? AND role <> ?", conversationID, domain.AIMessageRoleSystem).
		Order("created_at desc").
		Limit(recentLimit).
		Find(&recent).Error; err != nil {
		return nil, err
	}

	messages := append(summary, recent...)
	sort.SliceStable(messages, func(left, right int) bool {
		return messages[left].CreatedAt.Before(messages[right].CreatedAt)
	})
	return messages, nil
}

func (r *Repository) CountAIUserMessages(tenantID, conversationID string) (int64, error) {
	var count int64
	if err := applyResourceScope(r.db.Model(&domain.AIMessage{}), tenantID).
		Where("conversation_id = ? AND role = ?", conversationID, domain.AIMessageRoleUser).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *Repository) ListAllAIConversationMessages(tenantID, conversationID string) ([]domain.AIMessage, error) {
	var messages []domain.AIMessage
	if err := applyResourceScope(r.db.Model(&domain.AIMessage{}), tenantID).
		Where("conversation_id = ?", conversationID).
		Order("created_at asc").
		Find(&messages).Error; err != nil {
		return nil, err
	}
	return messages, nil
}

func (r *Repository) CompactAIConversationMessages(tenantID string, summary domain.AIMessage, deleteIDs []string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&summary).Error; err != nil {
			return err
		}
		if len(deleteIDs) == 0 {
			return nil
		}
		if err := applyResourceScope(tx.Model(&domain.AIToolCall{}), tenantID).
			Where("conversation_id = ? AND message_id IN ?", summary.ConversationID, deleteIDs).
			Delete(&domain.AIToolCall{}).Error; err != nil {
			return err
		}
		return applyResourceScope(tx.Model(&domain.AIMessage{}), tenantID).
			Where("conversation_id = ? AND id IN ?", summary.ConversationID, deleteIDs).
			Delete(&domain.AIMessage{}).Error
	})
}

func (r *Repository) CreateAIToolCall(call domain.AIToolCall) (domain.AIToolCall, error) {
	if err := r.db.Create(&call).Error; err != nil {
		return domain.AIToolCall{}, err
	}
	return call, nil
}

func (r *Repository) GetAIToolCall(tenantID, id string) (domain.AIToolCall, error) {
	var call domain.AIToolCall
	if err := applyResourceScope(r.db.Model(&domain.AIToolCall{}), tenantID).
		First(&call, "id = ?", id).Error; err != nil {
		return domain.AIToolCall{}, normalizeNotFound(err, "ai tool call")
	}
	return call, nil
}

func (r *Repository) UpdateAIToolCall(call domain.AIToolCall) error {
	return normalizeNotFound(r.db.Save(&call).Error, "ai tool call")
}

var aiToolCallListColumns = []string{
	"id",
	"conversation_id",
	"message_id",
	"tenant_id",
	"resource_scope",
	"tool_name",
	"risk_level",
	"status",
	"input_json",
	"error",
	"output_json",
	"created_at",
	"updated_at",
	"finished_at",
}

func (r *Repository) ListAIToolCalls(tenantID, conversationID string, limit int) ([]domain.AIToolCall, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	var calls []domain.AIToolCall
	if err := applyResourceScope(r.db.Model(&domain.AIToolCall{}), tenantID).
		Select(aiToolCallListColumns).
		Where("conversation_id = ?", conversationID).
		Order("created_at asc").
		Limit(limit).
		Find(&calls).Error; err != nil {
		return nil, err
	}
	return calls, nil
}

func (r *Repository) CreateAIActionAudit(audit domain.AIActionAudit) (domain.AIActionAudit, error) {
	if err := r.db.Create(&audit).Error; err != nil {
		return domain.AIActionAudit{}, err
	}
	return audit, nil
}

func (r *Repository) AIUsageCount(tenantID string) (int64, error) {
	var count int64
	if err := applyResourceScope(r.db.Model(&domain.AIMessage{}), tenantID).
		Where("role = ?", domain.AIMessageRoleUser).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *Repository) CreateConsoleArtifact(artifact *domain.ConsoleArtifact) error {
	return r.db.Create(artifact).Error
}

func (r *Repository) GetConsoleArtifact(tenantID, id string) (domain.ConsoleArtifact, error) {
	var artifact domain.ConsoleArtifact
	err := r.db.Where("tenant_id = ? AND id = ?", tenantID, id).First(&artifact).Error
	return artifact, err
}

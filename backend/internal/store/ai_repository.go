package store

import (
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

func (r *Repository) ListAIToolCalls(tenantID, conversationID string, limit int) ([]domain.AIToolCall, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	var calls []domain.AIToolCall
	if err := applyResourceScope(r.db.Model(&domain.AIToolCall{}), tenantID).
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

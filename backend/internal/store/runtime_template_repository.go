package store

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

func (r *Repository) GetDefaultRuntimeTemplate(templateType domain.RuntimeTemplateType) (domain.RuntimeTemplate, error) {
	var template domain.RuntimeTemplate
	if err := r.db.
		Where("type = ? AND enabled = ? AND is_default = ?", templateType, true, true).
		Order("updated_at desc").
		First(&template).Error; err != nil {
		return domain.RuntimeTemplate{}, normalizeNotFound(err, "runtime template")
	}
	return template, nil
}

func (r *Repository) UpdateRuntimeTemplateContent(id string, content string) error {
	return r.db.Model(&domain.RuntimeTemplate{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"content":    content,
			"updated_at": time.Now(),
		}).Error
}

func (r *Repository) EnsureDefaultRuntimeTemplate(template domain.RuntimeTemplate) (domain.RuntimeTemplate, error) {
	existing, err := r.GetDefaultRuntimeTemplate(template.Type)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) && err.Error() != "runtime template not found" {
		return domain.RuntimeTemplate{}, err
	}
	if err := r.db.Create(&template).Error; err != nil {
		return domain.RuntimeTemplate{}, err
	}
	return template, nil
}

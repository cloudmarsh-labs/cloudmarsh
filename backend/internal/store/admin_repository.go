package store

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

func (r *Repository) ListTenants() ([]domain.Tenant, error) {
	var tenants []domain.Tenant
	if err := r.db.Order("built_in desc, created_at asc").Find(&tenants).Error; err != nil {
		return nil, err
	}
	return tenants, nil
}

func (r *Repository) CreateTenant(tenant domain.Tenant) (domain.Tenant, error) {
	if err := r.db.Create(&tenant).Error; err != nil {
		return domain.Tenant{}, err
	}
	return tenant, nil
}

func (r *Repository) UpdateTenant(tenant domain.Tenant) error {
	return normalizeNotFound(r.db.Save(&tenant).Error, "tenant")
}

func (r *Repository) DeleteTenant(tenantID string) error {
	result := r.db.Delete(&domain.Tenant{}, "id = ?", tenantID)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *Repository) CountTenantMembers(tenantID string) (int64, error) {
	var count int64
	if err := r.db.Model(&domain.UserTenantMembership{}).Where("tenant_id = ?", tenantID).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *Repository) CountTenantSources(tenantID string) (int64, error) {
	var count int64
	query := r.db.Model(&domain.SourceInstance{})
	if tenantID == domain.PlatformTenantID {
		query = query.Where("resource_scope = ?", domain.ResourceScopePlatformInternal)
	} else {
		query = query.Where("resource_scope = ? AND tenant_id = ?", domain.ResourceScopeTenantPrivate, tenantID)
	}
	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *Repository) CountTenantJobs(tenantID string) (int64, error) {
	var count int64
	query := r.db.Model(&domain.SyncJob{})
	if tenantID == domain.PlatformTenantID {
		query = query.Where("resource_scope = ?", domain.ResourceScopePlatformInternal)
	} else {
		query = query.Where("resource_scope = ? AND tenant_id = ?", domain.ResourceScopeTenantPrivate, tenantID)
	}
	query = query.Where("clone_kind = ''")
	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *Repository) CountTenantPermissionGroups(tenantID string) (int64, error) {
	var count int64
	if err := r.db.Model(&domain.PermissionGroup{}).Where("tenant_id = ?", tenantID).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *Repository) ListUsers() ([]domain.AppUser, error) {
	var users []domain.AppUser
	if err := r.db.Order("created_at desc").Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

func (r *Repository) ListUsersByTenantID(tenantID string) ([]domain.AppUser, error) {
	var users []domain.AppUser
	if err := r.db.Model(&domain.AppUser{}).
		Distinct("app_users.*").
		Joins("JOIN user_tenant_memberships ON user_tenant_memberships.user_id = app_users.id").
		Where("user_tenant_memberships.tenant_id = ?", tenantID).
		Order("app_users.created_at desc").
		Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

func (r *Repository) ListMembershipsByUserIDs(userIDs []string) ([]domain.UserTenantMembership, error) {
	if len(userIDs) == 0 {
		return []domain.UserTenantMembership{}, nil
	}

	var memberships []domain.UserTenantMembership
	if err := r.db.Where("user_id IN ?", userIDs).Order("created_at asc").Find(&memberships).Error; err != nil {
		return nil, err
	}
	return memberships, nil
}

func (r *Repository) GetMembership(userID, tenantID string) (domain.UserTenantMembership, error) {
	var membership domain.UserTenantMembership
	if err := r.db.First(&membership, "user_id = ? AND tenant_id = ?", userID, tenantID).Error; err != nil {
		return domain.UserTenantMembership{}, normalizeNotFound(err, "membership")
	}
	return membership, nil
}

func (r *Repository) ReplaceUserMemberships(userID string, memberships []domain.UserTenantMembership) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&domain.UserTenantMembership{}).Error; err != nil {
			return err
		}
		if len(memberships) == 0 {
			return nil
		}
		return tx.Create(&memberships).Error
	})
}

func (r *Repository) UpdateUserMembership(userID, tenantID string, role domain.TenantRole) error {
	membership, err := r.GetMembership(userID, tenantID)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) && err.Error() != "membership not found" {
			return err
		}
		now := time.Now()
		return r.db.Create(&domain.UserTenantMembership{
			ID:        NewID("utm"),
			UserID:    userID,
			TenantID:  tenantID,
			Role:      role,
			CreatedAt: now,
			UpdatedAt: now,
		}).Error
	}

	membership.Role = role
	membership.UpdatedAt = time.Now()
	return r.db.Save(&membership).Error
}

func (r *Repository) DeleteUserMembership(userID, tenantID string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Delete(&domain.UserTenantMembership{}, "user_id = ? AND tenant_id = ?", userID, tenantID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Where("user_id = ? AND tenant_id = ?", userID, tenantID).Delete(&domain.UserPermissionGroup{}).Error
	})
}

package store

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

func (r *Repository) ListPermissionGroups(tenantID string) ([]domain.PermissionGroup, error) {
	var groups []domain.PermissionGroup
	query := r.db.Model(&domain.PermissionGroup{}).Order("created_at desc")
	if strings.TrimSpace(tenantID) != "" {
		query = query.Where("tenant_id = ?", strings.TrimSpace(tenantID))
	}
	if err := query.Find(&groups).Error; err != nil {
		return nil, err
	}
	return r.loadPermissionGroupDetails(groups)
}

func (r *Repository) GetPermissionGroup(tenantID, id string) (domain.PermissionGroup, error) {
	var group domain.PermissionGroup
	query := r.db.Where("id = ?", strings.TrimSpace(id))
	if strings.TrimSpace(tenantID) != "" {
		query = query.Where("tenant_id = ?", strings.TrimSpace(tenantID))
	}
	if err := query.First(&group).Error; err != nil {
		return domain.PermissionGroup{}, normalizeNotFound(err, "permission group")
	}
	groups, err := r.loadPermissionGroupDetails([]domain.PermissionGroup{group})
	if err != nil {
		return domain.PermissionGroup{}, err
	}
	return groups[0], nil
}

func (r *Repository) CreatePermissionGroup(group domain.PermissionGroup) (domain.PermissionGroup, error) {
	err := r.db.Create(&group).Error
	if err != nil {
		return domain.PermissionGroup{}, err
	}
	return r.GetPermissionGroup(group.TenantID, group.ID)
}

func (r *Repository) UpdatePermissionGroup(group domain.PermissionGroup) (domain.PermissionGroup, error) {
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var existing domain.PermissionGroup
		if err := tx.Where("id = ? AND tenant_id = ?", group.ID, group.TenantID).First(&existing).Error; err != nil {
			return err
		}
		existing.Name = group.Name
		existing.Description = group.Description
		existing.Rules = group.Rules
		existing.UpdatedAt = group.UpdatedAt
		return tx.Save(&existing).Error
	})
	if err != nil {
		return domain.PermissionGroup{}, normalizeNotFound(err, "permission group")
	}
	return r.GetPermissionGroup(group.TenantID, group.ID)
}

func (r *Repository) DeletePermissionGroup(tenantID, id string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Delete(&domain.PermissionGroup{}, "id = ? AND tenant_id = ?", strings.TrimSpace(id), strings.TrimSpace(tenantID))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Where("permission_group_id = ?", id).Delete(&domain.UserPermissionGroup{}).Error
	})
}

func (r *Repository) ListUserPermissionGroupIDs(userIDs []string) (map[string][]string, error) {
	result := make(map[string][]string, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}
	var rows []domain.UserPermissionGroup
	if err := r.db.Where("user_id IN ?", userIDs).Order("created_at asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.UserID] = append(result[row.UserID], row.PermissionGroupID)
	}
	return result, nil
}

// ListUserPermissionGroupMemberships returns the tenant-scoped memberships
// used when compiling identities for Trino access control. The tenant on the
// membership must never be discarded: a single platform username can be a
// member of different permission groups in different tenants.
func (r *Repository) ListUserPermissionGroupMemberships() ([]domain.UserPermissionGroup, error) {
	var rows []domain.UserPermissionGroup
	if err := r.db.Order("created_at asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repository) ListUserPermissionGroupIDsByTenant(userIDs []string, tenantID string, includeAllTenants bool) (map[string][]string, error) {
	result := make(map[string][]string, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}
	query := r.db.Where("user_id IN ?", userIDs)
	if !includeAllTenants {
		query = query.Where("tenant_id = ?", tenantID)
	}
	var rows []domain.UserPermissionGroup
	if err := query.Order("created_at asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.UserID] = append(result[row.UserID], row.PermissionGroupID)
	}
	return result, nil
}

// ListPermissionGroupsForUserTenant returns the effective permission groups for
// one user in one tenant. Keep the tenant predicate on both sides of the
// lookup so a stale or cross-tenant membership row cannot grant access.
func (r *Repository) ListPermissionGroupsForUserTenant(userID, tenantID string) ([]domain.PermissionGroup, error) {
	userID = strings.TrimSpace(userID)
	tenantID = strings.TrimSpace(tenantID)
	if userID == "" || tenantID == "" {
		return []domain.PermissionGroup{}, nil
	}
	var memberships []domain.UserPermissionGroup
	if err := r.db.Where("user_id = ? AND tenant_id = ?", userID, tenantID).Order("created_at asc").Find(&memberships).Error; err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(memberships))
	seen := make(map[string]struct{}, len(memberships))
	for _, membership := range memberships {
		if membership.PermissionGroupID == "" {
			continue
		}
		if _, ok := seen[membership.PermissionGroupID]; ok {
			continue
		}
		seen[membership.PermissionGroupID] = struct{}{}
		ids = append(ids, membership.PermissionGroupID)
	}
	if len(ids) == 0 {
		return []domain.PermissionGroup{}, nil
	}
	var groups []domain.PermissionGroup
	if err := r.db.Where("tenant_id = ? AND id IN ?", tenantID, ids).Find(&groups).Error; err != nil {
		return nil, err
	}
	byID := make(map[string]domain.PermissionGroup, len(groups))
	for _, group := range groups {
		byID[group.ID] = group
	}
	result := make([]domain.PermissionGroup, 0, len(groups))
	for _, id := range ids {
		if group, ok := byID[id]; ok {
			result = append(result, group)
		}
	}
	return result, nil
}

func (r *Repository) ReplaceUserPermissionGroups(userID, tenantID string, groupIDs []string) error {
	return r.replaceUserPermissionGroups(userID, tenantID, groupIDs)
}

func (r *Repository) ReplaceAllUserPermissionGroups(userID string, allowedTenants map[string]struct{}, groupIDs []string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&domain.UserPermissionGroup{}).Error; err != nil {
			return err
		}
		if len(groupIDs) == 0 {
			return nil
		}
		var groups []domain.PermissionGroup
		if err := tx.Where("id IN ?", groupIDs).Find(&groups).Error; err != nil {
			return err
		}
		if len(groups) != len(uniqueStrings(groupIDs)) {
			return errors.New("包含不存在的权限组")
		}
		now := time.Now()
		rows := make([]domain.UserPermissionGroup, 0, len(groups))
		for _, group := range groups {
			if _, ok := allowedTenants[group.TenantID]; !ok {
				return errors.New("权限组不属于用户已分配的租户")
			}
			rows = append(rows, domain.UserPermissionGroup{ID: NewID("upg"), UserID: userID, TenantID: group.TenantID, PermissionGroupID: group.ID, CreatedAt: now, UpdatedAt: now})
		}
		return tx.Create(&rows).Error
	})
}

func (r *Repository) replaceUserPermissionGroups(userID, tenantID string, groupIDs []string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ? AND tenant_id = ?", userID, tenantID).Delete(&domain.UserPermissionGroup{}).Error; err != nil {
			return err
		}
		if len(groupIDs) == 0 {
			return nil
		}
		var groups []domain.PermissionGroup
		if err := tx.Where("id IN ? AND tenant_id = ?", groupIDs, tenantID).Find(&groups).Error; err != nil {
			return err
		}
		if len(groups) != len(uniqueStrings(groupIDs)) {
			return errors.New("权限组不属于当前租户")
		}
		now := time.Now()
		rows := make([]domain.UserPermissionGroup, 0, len(groups))
		for _, group := range groups {
			rows = append(rows, domain.UserPermissionGroup{ID: NewID("upg"), UserID: userID, TenantID: tenantID, PermissionGroupID: group.ID, CreatedAt: now, UpdatedAt: now})
		}
		return tx.Create(&rows).Error
	})
}

func (r *Repository) loadPermissionGroupDetails(groups []domain.PermissionGroup) ([]domain.PermissionGroup, error) {
	if len(groups) == 0 {
		return groups, nil
	}
	ids := make([]string, 0, len(groups))
	for _, group := range groups {
		ids = append(ids, group.ID)
	}
	var members []domain.UserPermissionGroup
	if err := r.db.Where("permission_group_id IN ?", ids).Find(&members).Error; err != nil {
		return nil, err
	}
	memberCounts := make(map[string]int, len(groups))
	for _, member := range members {
		memberCounts[member.PermissionGroupID]++
	}
	for index := range groups {
		groups[index].MemberCount = memberCounts[groups[index].ID]
	}
	return groups, nil
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

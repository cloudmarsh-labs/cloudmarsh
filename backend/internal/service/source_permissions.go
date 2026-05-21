package service

import (
	"errors"

	"lakehouse-platform/backend/internal/domain"
)

func canManageSources(auth AuthContext) bool {
	return auth.GlobalRole == domain.GlobalRoleSuperAdmin || auth.CurrentTenantRole == domain.TenantRoleAdmin
}

func sourceManagePermissionError() error {
	return errors.New("权限不足，仅超级管理员或当前空间管理员可管理数据源")
}

package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type AdminService struct {
	store *store.Repository
}

type TenantSummary struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	BuiltIn     bool   `json:"builtIn"`
	MemberCount int    `json:"memberCount"`
	SourceCount int    `json:"sourceCount"`
	JobCount    int    `json:"jobCount"`
}

type CreateTenantInput struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type UpdateTenantInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type UserMembershipSummary struct {
	TenantID   string            `json:"tenantId"`
	TenantCode string            `json:"tenantCode"`
	TenantName string            `json:"tenantName"`
	Role       domain.TenantRole `json:"role"`
}

type ManagedUser struct {
	ID                  string                  `json:"id"`
	Username            string                  `json:"username"`
	DisplayName         string                  `json:"displayName"`
	GlobalRole          domain.GlobalRole       `json:"globalRole"`
	LastLoginAt         *time.Time              `json:"lastLoginAt,omitempty"`
	SessionNeverExpires bool                    `json:"sessionNeverExpires"`
	CreatedAt           time.Time               `json:"createdAt"`
	Memberships         []UserMembershipSummary `json:"memberships"`
	PermissionGroupIDs  []string                `json:"permissionGroupIds"`
}

type DataPermissionRule struct {
	ID                string                            `json:"id"`
	Database          string                            `json:"database"`
	Table             string                            `json:"table"`
	Actions           []string                          `json:"actions"`
	Columns           []domain.DataPermissionColumn     `json:"columns,omitempty"`
	Filter            string                            `json:"filter,omitempty"`
	FilterEnvironment *domain.DataPermissionEnvironment `json:"filterEnvironment,omitempty"`
}

type PermissionGroup struct {
	ID          string               `json:"id"`
	TenantID    string               `json:"tenantId"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Rules       []DataPermissionRule `json:"rules"`
	MemberCount int                  `json:"memberCount"`
	CreatedAt   time.Time            `json:"createdAt"`
	UpdatedAt   time.Time            `json:"updatedAt"`
}

type CreatePermissionGroupInput struct {
	TenantID    string               `json:"tenantId"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Rules       []DataPermissionRule `json:"rules"`
}

type UpdatePermissionGroupInput = CreatePermissionGroupInput

type MembershipInput struct {
	TenantID string            `json:"tenantId"`
	Role     domain.TenantRole `json:"role"`
}

type CreateUserInput struct {
	Username            string            `json:"username"`
	DisplayName         string            `json:"displayName"`
	Password            string            `json:"password"`
	GlobalRole          domain.GlobalRole `json:"globalRole"`
	SessionNeverExpires bool              `json:"sessionNeverExpires"`
	Memberships         []MembershipInput `json:"memberships"`
	PermissionGroupIDs  []string          `json:"permissionGroupIds"`
}

type UpdateUserInput struct {
	DisplayName         string            `json:"displayName"`
	Password            string            `json:"password"`
	GlobalRole          domain.GlobalRole `json:"globalRole"`
	SessionNeverExpires bool              `json:"sessionNeverExpires"`
	Memberships         []MembershipInput `json:"memberships"`
	PermissionGroupIDs  []string          `json:"permissionGroupIds"`
}

func NewAdminService(store *store.Repository) *AdminService {
	return &AdminService{store: store}
}

func (s *AdminService) ListTenants(auth AuthContext) ([]TenantSummary, error) {
	if err := requireSuperAdmin(auth); err != nil {
		return nil, err
	}

	tenants, err := s.store.ListTenants()
	if err != nil {
		return nil, err
	}

	result := make([]TenantSummary, 0, len(tenants))
	for _, tenant := range tenants {
		memberCount, err := s.store.CountTenantMembers(tenant.ID)
		if err != nil {
			return nil, err
		}
		sourceCount, err := s.store.CountTenantSources(tenant.ID)
		if err != nil {
			return nil, err
		}
		jobCount, err := s.store.CountTenantJobs(tenant.ID)
		if err != nil {
			return nil, err
		}
		result = append(result, TenantSummary{
			ID:          tenant.ID,
			Code:        tenant.Code,
			Name:        tenant.Name,
			Description: tenant.Description,
			BuiltIn:     tenant.BuiltIn,
			MemberCount: int(memberCount),
			SourceCount: int(sourceCount),
			JobCount:    int(jobCount),
		})
	}

	return result, nil
}

func (s *AdminService) CreateTenant(auth AuthContext, input CreateTenantInput) (TenantSummary, error) {
	if err := requireSuperAdmin(auth); err != nil {
		return TenantSummary{}, err
	}

	code := normalizeTenantCode(input.Code)
	if code == "" {
		return TenantSummary{}, errors.New("租户编码不能为空")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return TenantSummary{}, errors.New("租户名称不能为空")
	}

	tenant, err := s.store.CreateTenant(domain.Tenant{
		ID:          store.NewID("tenant"),
		Code:        code,
		Name:        name,
		Description: strings.TrimSpace(input.Description),
		BuiltIn:     false,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	})
	if err != nil {
		return TenantSummary{}, err
	}

	return TenantSummary{
		ID:          tenant.ID,
		Code:        tenant.Code,
		Name:        tenant.Name,
		Description: tenant.Description,
		BuiltIn:     tenant.BuiltIn,
	}, nil
}

func (s *AdminService) UpdateTenant(auth AuthContext, tenantID string, input UpdateTenantInput) (TenantSummary, error) {
	if err := requireSuperAdmin(auth); err != nil {
		return TenantSummary{}, err
	}

	tenant, err := s.store.GetTenant(tenantID)
	if err != nil {
		return TenantSummary{}, err
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		return TenantSummary{}, errors.New("租户名称不能为空")
	}

	tenant.Name = name
	tenant.Description = strings.TrimSpace(input.Description)
	tenant.UpdatedAt = time.Now()
	if err := s.store.UpdateTenant(tenant); err != nil {
		return TenantSummary{}, err
	}

	memberCount, err := s.store.CountTenantMembers(tenant.ID)
	if err != nil {
		return TenantSummary{}, err
	}
	sourceCount, err := s.store.CountTenantSources(tenant.ID)
	if err != nil {
		return TenantSummary{}, err
	}
	jobCount, err := s.store.CountTenantJobs(tenant.ID)
	if err != nil {
		return TenantSummary{}, err
	}

	return TenantSummary{
		ID:          tenant.ID,
		Code:        tenant.Code,
		Name:        tenant.Name,
		Description: tenant.Description,
		BuiltIn:     tenant.BuiltIn,
		MemberCount: int(memberCount),
		SourceCount: int(sourceCount),
		JobCount:    int(jobCount),
	}, nil
}

func (s *AdminService) DeleteTenant(auth AuthContext, tenantID string) error {
	if err := requireSuperAdmin(auth); err != nil {
		return err
	}

	tenant, err := s.store.GetTenant(tenantID)
	if err != nil {
		return err
	}
	if tenant.BuiltIn || tenant.ID == domain.PlatformTenantID {
		return errors.New("内置租户不允许删除")
	}

	memberCount, err := s.store.CountTenantMembers(tenant.ID)
	if err != nil {
		return err
	}
	sourceCount, err := s.store.CountTenantSources(tenant.ID)
	if err != nil {
		return err
	}
	jobCount, err := s.store.CountTenantJobs(tenant.ID)
	if err != nil {
		return err
	}
	permissionGroupCount, err := s.store.CountTenantPermissionGroups(tenant.ID)
	if err != nil {
		return err
	}
	if memberCount > 0 || sourceCount > 0 || jobCount > 0 || permissionGroupCount > 0 {
		return errors.New("租户下仍有成员或资源，无法删除")
	}

	return s.store.DeleteTenant(tenantID)
}

func (s *AdminService) ListUsers(auth AuthContext) ([]ManagedUser, error) {
	if err := requireTenantAdmin(auth); err != nil {
		return nil, err
	}

	var (
		users []domain.AppUser
		err   error
	)
	if auth.GlobalRole == domain.GlobalRoleSuperAdmin {
		users, err = s.store.ListUsers()
	} else {
		users, err = s.store.ListUsersByTenantID(auth.CurrentTenantID)
	}
	if err != nil {
		return nil, err
	}

	return s.buildManagedUsers(auth, users)
}

func (s *AdminService) ListPermissionGroups(auth AuthContext, tenantID string) ([]PermissionGroup, error) {
	if err := requireTenantAdmin(auth); err != nil {
		return nil, err
	}
	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		tenantID = auth.CurrentTenantID
	}
	groups, err := s.store.ListPermissionGroups(strings.TrimSpace(tenantID))
	if err != nil {
		return nil, err
	}
	return permissionGroupsFromDomain(groups), nil
}

func (s *AdminService) CreatePermissionGroup(auth AuthContext, input CreatePermissionGroupInput) (PermissionGroup, error) {
	if err := requireTenantAdmin(auth); err != nil {
		return PermissionGroup{}, err
	}
	tenantID := strings.TrimSpace(input.TenantID)
	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		tenantID = auth.CurrentTenantID
	}
	if _, err := s.store.GetTenant(tenantID); err != nil {
		return PermissionGroup{}, err
	}
	group, err := normalizePermissionGroupInput(tenantID, input)
	if err != nil {
		return PermissionGroup{}, err
	}
	group.CreatedBy = auth.User.ID
	created, err := s.store.CreatePermissionGroup(group)
	if err != nil {
		return PermissionGroup{}, err
	}
	return permissionGroupFromDomain(created), nil
}

func (s *AdminService) UpdatePermissionGroup(auth AuthContext, id string, input UpdatePermissionGroupInput) (PermissionGroup, error) {
	if err := requireTenantAdmin(auth); err != nil {
		return PermissionGroup{}, err
	}
	current, err := s.store.GetPermissionGroup(auth.CurrentTenantID, id)
	if auth.GlobalRole == domain.GlobalRoleSuperAdmin {
		current, err = s.store.GetPermissionGroup(strings.TrimSpace(input.TenantID), id)
		if strings.TrimSpace(input.TenantID) == "" {
			current, err = s.store.GetPermissionGroup("", id)
		}
	}
	if err != nil {
		return PermissionGroup{}, err
	}
	group, err := normalizePermissionGroupInput(current.TenantID, input)
	if err != nil {
		return PermissionGroup{}, err
	}
	group.ID = current.ID
	group.CreatedAt = current.CreatedAt
	group.UpdatedAt = time.Now()
	updated, err := s.store.UpdatePermissionGroup(group)
	if err != nil {
		return PermissionGroup{}, err
	}
	return permissionGroupFromDomain(updated), nil
}

func (s *AdminService) DeletePermissionGroup(auth AuthContext, id string) error {
	if err := requireTenantAdmin(auth); err != nil {
		return err
	}
	tenantID := auth.CurrentTenantID
	if auth.GlobalRole == domain.GlobalRoleSuperAdmin {
		group, err := s.store.GetPermissionGroup("", id)
		if err != nil {
			return err
		}
		tenantID = group.TenantID
	}
	return s.store.DeletePermissionGroup(tenantID, id)
}

func normalizePermissionGroupInput(tenantID string, input CreatePermissionGroupInput) (domain.PermissionGroup, error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return domain.PermissionGroup{}, errors.New("权限组必须归属租户")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return domain.PermissionGroup{}, errors.New("权限组名称不能为空")
	}
	if len(input.Rules) == 0 {
		return domain.PermissionGroup{}, errors.New("权限组至少需要一条库表规则")
	}
	allowedActions := map[string]bool{"select": true, "insert": true, "update": true, "delete": true, "drop": true}
	now := time.Now()
	rules := make([]domain.DataPermissionRule, 0, len(input.Rules))
	seen := make(map[string]struct{}, len(input.Rules))
	for _, rule := range input.Rules {
		database := strings.TrimSpace(rule.Database)
		table := strings.TrimSpace(rule.Table)
		if database == "" || table == "" {
			return domain.PermissionGroup{}, errors.New("权限规则缺少 database 或 table")
		}
		key := database + "\x00" + table
		if _, ok := seen[key]; ok {
			return domain.PermissionGroup{}, errors.New("权限组不能重复配置同一库表")
		}
		seen[key] = struct{}{}
		actions := make([]string, 0, len(rule.Actions))
		actionSeen := map[string]struct{}{}
		for _, action := range rule.Actions {
			action = strings.ToLower(strings.TrimSpace(action))
			if !allowedActions[action] {
				return domain.PermissionGroup{}, fmt.Errorf("不支持的权限操作: %s", action)
			}
			if _, ok := actionSeen[action]; !ok {
				actionSeen[action] = struct{}{}
				actions = append(actions, action)
			}
		}
		if len(actions) == 0 {
			return domain.PermissionGroup{}, errors.New("权限规则至少需要一个操作")
		}
		columns := make([]domain.DataPermissionColumn, 0, len(rule.Columns))
		columnSeen := make(map[string]struct{}, len(rule.Columns))
		for _, column := range rule.Columns {
			column.Name = strings.TrimSpace(column.Name)
			if column.Name == "" {
				return domain.PermissionGroup{}, errors.New("列权限缺少列名")
			}
			if _, exists := columnSeen[column.Name]; exists {
				return domain.PermissionGroup{}, fmt.Errorf("权限规则不能重复配置列: %s", column.Name)
			}
			columnSeen[column.Name] = struct{}{}
			column.Mask = strings.TrimSpace(column.Mask)
			if column.Allow != nil && !*column.Allow && column.Mask != "" {
				return domain.PermissionGroup{}, fmt.Errorf("列 %s 不能同时隐藏和脱敏", column.Name)
			}
			if column.MaskEnvironment != nil {
				column.MaskEnvironment.User = strings.TrimSpace(column.MaskEnvironment.User)
				if column.MaskEnvironment.User == "" {
					column.MaskEnvironment = nil
				}
			}
			columns = append(columns, column)
		}
		filter := strings.TrimSpace(rule.Filter)
		filterEnvironment := rule.FilterEnvironment
		if filterEnvironment != nil {
			filterEnvironment.User = strings.TrimSpace(filterEnvironment.User)
			if filterEnvironment.User == "" {
				filterEnvironment = nil
			}
		}
		typedActions := make([]domain.DataPermissionAction, 0, len(actions))
		for _, action := range actions {
			typedActions = append(typedActions, domain.DataPermissionAction(action))
		}
		rules = append(rules, domain.DataPermissionRule{
			ID: store.NewID("perm-rule"), Database: database, Table: table, Actions: typedActions,
			Columns: columns, Filter: filter, FilterEnvironment: filterEnvironment,
		})
	}
	group := domain.PermissionGroup{ID: store.NewID("perm-group"), TenantID: tenantID, CreatedBy: "", Name: name, Description: strings.TrimSpace(input.Description), Rules: rules, CreatedAt: now, UpdatedAt: now}
	return group, nil
}

func permissionGroupFromDomain(group domain.PermissionGroup) PermissionGroup {
	rules := make([]DataPermissionRule, 0, len(group.Rules))
	for _, rule := range group.Rules {
		actions := make([]string, 0, len(rule.Actions))
		for _, action := range rule.Actions {
			actions = append(actions, string(action))
		}
		rules = append(rules, DataPermissionRule{ID: rule.ID, Database: rule.Database, Table: rule.Table, Actions: actions, Columns: rule.Columns, Filter: rule.Filter, FilterEnvironment: rule.FilterEnvironment})
	}
	return PermissionGroup{ID: group.ID, TenantID: group.TenantID, Name: group.Name, Description: group.Description, Rules: rules, MemberCount: group.MemberCount, CreatedAt: group.CreatedAt, UpdatedAt: group.UpdatedAt}
}

func permissionGroupsFromDomain(groups []domain.PermissionGroup) []PermissionGroup {
	result := make([]PermissionGroup, 0, len(groups))
	for _, group := range groups {
		result = append(result, permissionGroupFromDomain(group))
	}
	return result
}

func (s *AdminService) replaceUserPermissionGroups(auth AuthContext, userID string, memberships []MembershipInput, groupIDs []string) error {
	allowedTenants := make(map[string]struct{}, len(memberships))
	for _, membership := range memberships {
		allowedTenants[strings.TrimSpace(membership.TenantID)] = struct{}{}
	}
	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		return s.store.ReplaceUserPermissionGroups(userID, auth.CurrentTenantID, groupIDs)
	}
	return s.store.ReplaceAllUserPermissionGroups(userID, allowedTenants, groupIDs)
}

func (s *AdminService) CreateUser(auth AuthContext, input CreateUserInput) (ManagedUser, error) {
	if err := requireTenantAdmin(auth); err != nil {
		return ManagedUser{}, err
	}

	username := strings.TrimSpace(input.Username)
	displayName := strings.TrimSpace(input.DisplayName)
	if username == "" {
		return ManagedUser{}, errors.New("用户名不能为空")
	}
	if displayName == "" {
		return ManagedUser{}, errors.New("显示名称不能为空")
	}
	if err := ValidateStrongPassword(input.Password); err != nil {
		return ManagedUser{}, err
	}

	if _, err := s.store.GetUserByUsername(username); err == nil {
		return ManagedUser{}, errors.New("用户名已存在")
	} else if !strings.Contains(strings.ToLower(err.Error()), "not found") {
		return ManagedUser{}, err
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return ManagedUser{}, fmt.Errorf("hash user password: %w", err)
	}

	memberships, err := s.resolveMembershipsForCreate(auth, input.Memberships)
	if err != nil {
		return ManagedUser{}, err
	}

	globalRole := domain.GlobalRoleUser
	if auth.GlobalRole == domain.GlobalRoleSuperAdmin && input.GlobalRole == domain.GlobalRoleSuperAdmin {
		globalRole = domain.GlobalRoleSuperAdmin
	}

	now := time.Now()
	user, err := s.store.CreateUser(domain.AppUser{
		ID:                  store.NewID("usr"),
		Username:            username,
		DisplayName:         displayName,
		GlobalRole:          globalRole,
		PasswordHash:        string(passwordHash),
		SessionNeverExpires: input.SessionNeverExpires,
		CreatedAt:           now,
		UpdatedAt:           now,
	})
	if err != nil {
		return ManagedUser{}, err
	}

	if err := s.store.ReplaceUserMemberships(user.ID, membershipsToDomain(user.ID, memberships)); err != nil {
		return ManagedUser{}, err
	}
	if err := s.replaceUserPermissionGroups(auth, user.ID, memberships, input.PermissionGroupIDs); err != nil {
		return ManagedUser{}, err
	}

	users, err := s.buildManagedUsers(auth, []domain.AppUser{user})
	if err != nil {
		return ManagedUser{}, err
	}
	if len(users) == 0 {
		return ManagedUser{}, errors.New("创建用户后未能读取用户信息")
	}
	return users[0], nil
}

func (s *AdminService) UpdateUser(auth AuthContext, userID string, input UpdateUserInput) (ManagedUser, error) {
	if err := requireTenantAdmin(auth); err != nil {
		return ManagedUser{}, err
	}

	user, err := s.store.GetUserByID(userID)
	if err != nil {
		return ManagedUser{}, err
	}

	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		if _, err := s.store.GetMembership(user.ID, auth.CurrentTenantID); err != nil {
			return ManagedUser{}, errors.New("只能管理当前租户内的成员")
		}
		if user.GlobalRole == domain.GlobalRoleSuperAdmin {
			return ManagedUser{}, errors.New("租户管理员不能修改超级管理员账号")
		}
	}

	displayName := strings.TrimSpace(input.DisplayName)
	if displayName == "" {
		return ManagedUser{}, errors.New("显示名称不能为空")
	}

	user.DisplayName = displayName
	user.SessionNeverExpires = input.SessionNeverExpires
	if auth.GlobalRole == domain.GlobalRoleSuperAdmin {
		if input.GlobalRole == domain.GlobalRoleSuperAdmin {
			user.GlobalRole = domain.GlobalRoleSuperAdmin
		} else {
			user.GlobalRole = domain.GlobalRoleUser
		}
	}
	if strings.TrimSpace(input.Password) != "" {
		if err := ValidateStrongPassword(input.Password); err != nil {
			return ManagedUser{}, err
		}
		passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
		if err != nil {
			return ManagedUser{}, fmt.Errorf("hash user password: %w", err)
		}
		user.PasswordHash = string(passwordHash)
	}
	user.UpdatedAt = time.Now()
	if err := s.store.UpdateUser(user); err != nil {
		return ManagedUser{}, err
	}

	if auth.GlobalRole == domain.GlobalRoleSuperAdmin {
		memberships, err := s.resolveMembershipsForCreate(auth, input.Memberships)
		if err != nil {
			return ManagedUser{}, err
		}
		if err := s.store.ReplaceUserMemberships(user.ID, membershipsToDomain(user.ID, memberships)); err != nil {
			return ManagedUser{}, err
		}
		if err := s.replaceUserPermissionGroups(auth, user.ID, memberships, input.PermissionGroupIDs); err != nil {
			return ManagedUser{}, err
		}
	} else {
		role := domain.TenantRoleMember
		for _, membership := range input.Memberships {
			if membership.TenantID == auth.CurrentTenantID {
				role = normalizeTenantRole(membership.Role)
				break
			}
		}
		if err := s.store.UpdateUserMembership(user.ID, auth.CurrentTenantID, role); err != nil {
			return ManagedUser{}, err
		}
		if err := s.store.ReplaceUserPermissionGroups(user.ID, auth.CurrentTenantID, input.PermissionGroupIDs); err != nil {
			return ManagedUser{}, err
		}
	}

	users, err := s.buildManagedUsers(auth, []domain.AppUser{user})
	if err != nil {
		return ManagedUser{}, err
	}
	if len(users) == 0 {
		return ManagedUser{}, errors.New("更新用户后未能读取用户信息")
	}
	return users[0], nil
}

func (s *AdminService) DeleteUser(auth AuthContext, userID string) error {
	if err := requireTenantAdmin(auth); err != nil {
		return err
	}
	if strings.TrimSpace(userID) == "" {
		return errors.New("用户 ID 不能为空")
	}
	if auth.User.ID == userID {
		return errors.New("当前登录账号不允许删除自己")
	}

	user, err := s.store.GetUserByID(userID)
	if err != nil {
		return err
	}
	if user.GlobalRole == domain.GlobalRoleSuperAdmin {
		return errors.New("超级管理员账号不允许直接删除")
	}

	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		if _, err := s.store.GetMembership(user.ID, auth.CurrentTenantID); err != nil {
			return errors.New("只能删除当前租户内的成员")
		}
		return s.store.DeleteUserMembership(user.ID, auth.CurrentTenantID)
	}

	return s.store.DeleteUser(user.ID)
}

func (s *AdminService) buildManagedUsers(auth AuthContext, users []domain.AppUser) ([]ManagedUser, error) {
	userIDs := make([]string, 0, len(users))
	for _, user := range users {
		userIDs = append(userIDs, user.ID)
	}

	memberships, err := s.store.ListMembershipsByUserIDs(userIDs)
	if err != nil {
		return nil, err
	}

	tenantIDs := make([]string, 0, len(memberships))
	tenantSeen := map[string]struct{}{}
	for _, membership := range memberships {
		if _, ok := tenantSeen[membership.TenantID]; ok {
			continue
		}
		tenantSeen[membership.TenantID] = struct{}{}
		tenantIDs = append(tenantIDs, membership.TenantID)
	}

	tenants, err := s.store.ListTenantsByIDs(tenantIDs)
	if err != nil {
		return nil, err
	}
	tenantByID := make(map[string]domain.Tenant, len(tenants))
	for _, tenant := range tenants {
		tenantByID[tenant.ID] = tenant
	}

	membershipMap := make(map[string][]UserMembershipSummary, len(users))
	for _, membership := range memberships {
		if auth.GlobalRole != domain.GlobalRoleSuperAdmin && membership.TenantID != auth.CurrentTenantID {
			continue
		}
		tenant, ok := tenantByID[membership.TenantID]
		if !ok {
			continue
		}
		membershipMap[membership.UserID] = append(membershipMap[membership.UserID], UserMembershipSummary{
			TenantID:   membership.TenantID,
			TenantCode: tenant.Code,
			TenantName: tenant.Name,
			Role:       membership.Role,
		})
	}
	permissionGroupMap, err := s.store.ListUserPermissionGroupIDsByTenant(userIDs, auth.CurrentTenantID, auth.GlobalRole == domain.GlobalRoleSuperAdmin)
	if err != nil {
		return nil, err
	}

	result := make([]ManagedUser, 0, len(users))
	for _, user := range users {
		visibleMemberships := membershipMap[user.ID]
		if visibleMemberships == nil {
			visibleMemberships = []UserMembershipSummary{}
		}
		if auth.GlobalRole != domain.GlobalRoleSuperAdmin && len(visibleMemberships) == 0 {
			continue
		}
		result = append(result, ManagedUser{
			ID:                  user.ID,
			Username:            user.Username,
			DisplayName:         user.DisplayName,
			GlobalRole:          user.GlobalRole,
			LastLoginAt:         user.LastLoginAt,
			SessionNeverExpires: user.SessionNeverExpires,
			CreatedAt:           user.CreatedAt,
			Memberships:         visibleMemberships,
			PermissionGroupIDs:  permissionGroupMap[user.ID],
		})
	}

	return result, nil
}

func (s *AdminService) resolveMembershipsForCreate(auth AuthContext, input []MembershipInput) ([]MembershipInput, error) {
	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		return []MembershipInput{{
			TenantID: auth.CurrentTenantID,
			Role:     normalizeTenantRole(roleFromCurrentTenant(input, auth.CurrentTenantID)),
		}}, nil
	}

	if len(input) == 0 {
		return nil, errors.New("请至少分配一个租户")
	}

	normalized := make([]MembershipInput, 0, len(input))
	seen := map[string]struct{}{}
	for _, membership := range input {
		tenantID := strings.TrimSpace(membership.TenantID)
		if tenantID == "" {
			return nil, errors.New("租户成员关系缺少 tenantId")
		}
		if _, ok := seen[tenantID]; ok {
			return nil, errors.New("同一用户不能重复分配到同一个租户")
		}
		if _, err := s.store.GetTenant(tenantID); err != nil {
			return nil, err
		}
		seen[tenantID] = struct{}{}
		normalized = append(normalized, MembershipInput{
			TenantID: tenantID,
			Role:     normalizeTenantRole(membership.Role),
		})
	}
	return normalized, nil
}

func membershipsToDomain(userID string, memberships []MembershipInput) []domain.UserTenantMembership {
	now := time.Now()
	result := make([]domain.UserTenantMembership, 0, len(memberships))
	for _, membership := range memberships {
		result = append(result, domain.UserTenantMembership{
			ID:        store.NewID("utm"),
			UserID:    userID,
			TenantID:  membership.TenantID,
			Role:      normalizeTenantRole(membership.Role),
			CreatedAt: now,
			UpdatedAt: now,
		})
	}
	return result
}

func requireSuperAdmin(auth AuthContext) error {
	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		return errors.New("权限不足，仅超级管理员可操作")
	}
	return nil
}

func requireTenantAdmin(auth AuthContext) error {
	if auth.GlobalRole == domain.GlobalRoleSuperAdmin || auth.CurrentTenantRole == domain.TenantRoleAdmin {
		return nil
	}
	return errors.New("权限不足，仅租户管理员可操作")
}

func normalizeTenantRole(role domain.TenantRole) domain.TenantRole {
	if role == domain.TenantRoleAdmin {
		return domain.TenantRoleAdmin
	}
	return domain.TenantRoleMember
}

func normalizeTenantCode(code string) string {
	code = strings.TrimSpace(strings.ToLower(code))
	code = strings.ReplaceAll(code, " ", "-")
	return code
}

func roleFromCurrentTenant(memberships []MembershipInput, tenantID string) domain.TenantRole {
	for _, membership := range memberships {
		if membership.TenantID == tenantID {
			return membership.Role
		}
	}
	return domain.TenantRoleMember
}

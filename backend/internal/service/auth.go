package service

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type AuthService struct {
	store *store.Repository
	cfg   config.Config
}

type LoginInput struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type AuthUser struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
}

type AuthTenant struct {
	ID   string            `json:"id"`
	Code string            `json:"code"`
	Name string            `json:"name"`
	Role domain.TenantRole `json:"role"`
}

type AuthContext struct {
	User              AuthUser          `json:"user"`
	GlobalRole        domain.GlobalRole `json:"globalRole"`
	CurrentTenantID   string            `json:"currentTenantId"`
	CurrentTenantCode string            `json:"currentTenantCode"`
	CurrentTenantName string            `json:"currentTenantName"`
	CurrentTenantRole domain.TenantRole `json:"currentTenantRole"`
	Tenants           []AuthTenant      `json:"tenants"`
}

type LoginResult struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
	TokenType string `json:"tokenType"`
	AuthContext
}

type AgentTokenResult struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
}

type AuthClaims struct {
	Username string `json:"username"`
	jwt.RegisteredClaims
}

func NewAuthService(store *store.Repository, cfg config.Config) *AuthService {
	return &AuthService{store: store, cfg: cfg}
}

func (s *AuthService) EnsureBootstrapUser() error {
	now := time.Now()
	if _, err := s.store.EnsureTenant(domain.Tenant{
		ID:          domain.PlatformTenantID,
		Code:        "platform",
		Name:        "平台空间",
		Description: "平台内部资源默认归属空间",
		BuiltIn:     true,
		CreatedAt:   now,
		UpdatedAt:   now,
	}); err != nil {
		return fmt.Errorf("ensure platform tenant: %w", err)
	}

	user, err := s.store.GetUserByUsername(s.cfg.BootstrapUsername)
	switch {
	case err == nil:
		if user.GlobalRole != domain.GlobalRoleSuperAdmin {
			user.GlobalRole = domain.GlobalRoleSuperAdmin
			user.UpdatedAt = time.Now()
			if err := s.store.UpdateUser(user); err != nil {
				return fmt.Errorf("upgrade bootstrap admin role: %w", err)
			}
		}
	case strings.Contains(strings.ToLower(err.Error()), "not found"):
		if err := ValidateStrongPassword(s.cfg.BootstrapPassword); err != nil {
			return fmt.Errorf("bootstrap admin password is too weak: %w", err)
		}

		passwordHash, hashErr := bcrypt.GenerateFromPassword([]byte(s.cfg.BootstrapPassword), bcrypt.DefaultCost)
		if hashErr != nil {
			return fmt.Errorf("hash bootstrap admin password: %w", hashErr)
		}

		user, err = s.store.CreateUser(domain.AppUser{
			ID:           store.NewID("usr"),
			Username:     s.cfg.BootstrapUsername,
			DisplayName:  s.cfg.BootstrapDisplayName,
			GlobalRole:   domain.GlobalRoleSuperAdmin,
			PasswordHash: string(passwordHash),
			CreatedAt:    now,
			UpdatedAt:    now,
		})
		if err != nil {
			return fmt.Errorf("create bootstrap admin user: %w", err)
		}
	default:
		return err
	}

	if err := s.store.EnsureMembership(user.ID, domain.PlatformTenantID, domain.TenantRoleAdmin); err != nil {
		return fmt.Errorf("ensure bootstrap admin platform membership: %w", err)
	}

	return nil
}

func (s *AuthService) Login(input LoginInput) (LoginResult, error) {
	user, err := s.store.GetUserByUsername(strings.TrimSpace(input.Username))
	if err != nil {
		return LoginResult{}, errors.New("用户名或密码错误")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)); err != nil {
		return LoginResult{}, errors.New("用户名或密码错误")
	}
	now := time.Now()
	user.LastLoginAt = &now
	if err := s.store.UpdateUser(user); err != nil {
		return LoginResult{}, fmt.Errorf("update last login time: %w", err)
	}

	authContext, err := s.CurrentContext(user.ID, "")
	if err != nil {
		return LoginResult{}, err
	}

	token, expiresAt, err := s.signToken(user)
	if err != nil {
		return LoginResult{}, err
	}

	return LoginResult{
		Token:       token,
		ExpiresAt:   formatTokenExpiry(expiresAt),
		TokenType:   "Bearer",
		AuthContext: authContext,
	}, nil
}

// IssueAgentToken implements the OAuth2 client-credentials grant for the
// automation CLI. The token is a normal short-lived platform JWT for the
// configured dedicated agent user, so existing authorization and audit paths
// continue to apply. Configure AGENT_AUTH_* only on the platform backend.
func (s *AuthService) IssueAgentToken(clientID, clientSecret string) (AgentTokenResult, error) {
	if strings.TrimSpace(s.cfg.AgentAuthClientID) == "" ||
		strings.TrimSpace(s.cfg.AgentAuthClientSecret) == "" ||
		strings.TrimSpace(s.cfg.AgentAuthUsername) == "" {
		return AgentTokenResult{}, errors.New("agent authentication is not configured")
	}
	if subtle.ConstantTimeCompare([]byte(clientID), []byte(s.cfg.AgentAuthClientID)) != 1 ||
		subtle.ConstantTimeCompare([]byte(clientSecret), []byte(s.cfg.AgentAuthClientSecret)) != 1 {
		return AgentTokenResult{}, errors.New("invalid client credentials")
	}

	user, err := s.store.GetUserByUsername(s.cfg.AgentAuthUsername)
	if err != nil {
		return AgentTokenResult{}, errors.New("agent user is not available")
	}
	if _, err := s.CurrentContext(user.ID, ""); err != nil {
		return AgentTokenResult{}, errors.New("agent user has no available tenant")
	}

	ttl := time.Duration(s.cfg.AgentAuthTokenTTLSeconds) * time.Second
	if ttl <= 0 || ttl > 24*time.Hour {
		ttl = 15 * time.Minute
	}
	token, _, err := s.signTokenWithTTL(user, ttl)
	if err != nil {
		return AgentTokenResult{}, err
	}
	return AgentTokenResult{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   int(ttl.Seconds()),
	}, nil
}

func (s *AuthService) CurrentContext(userID string, requestedTenantID string) (AuthContext, error) {
	user, err := s.store.GetUserByID(userID)
	if err != nil {
		return AuthContext{}, err
	}
	memberships, err := s.store.ListUserMemberships(user.ID)
	if err != nil {
		return AuthContext{}, err
	}
	if len(memberships) == 0 {
		return AuthContext{}, errors.New("当前账号尚未分配租户，请联系管理员")
	}

	tenantIDs := make([]string, 0, len(memberships))
	roleByTenantID := make(map[string]domain.TenantRole, len(memberships))
	for _, membership := range memberships {
		tenantIDs = append(tenantIDs, membership.TenantID)
		roleByTenantID[membership.TenantID] = membership.Role
	}

	tenants, err := s.store.ListTenantsByIDs(tenantIDs)
	if err != nil {
		return AuthContext{}, err
	}

	tenantByID := make(map[string]domain.Tenant, len(tenants))
	authTenants := make([]AuthTenant, 0, len(tenants))
	for _, tenant := range tenants {
		tenantByID[tenant.ID] = tenant
		authTenants = append(authTenants, AuthTenant{
			ID:   tenant.ID,
			Code: tenant.Code,
			Name: tenant.Name,
			Role: roleByTenantID[tenant.ID],
		})
	}
	if len(authTenants) == 0 {
		return AuthContext{}, errors.New("当前账号没有可用租户")
	}

	currentTenantID := pickCurrentTenantID(strings.TrimSpace(requestedTenantID), authTenants, user.GlobalRole)
	currentTenant, ok := tenantByID[currentTenantID]
	if !ok {
		return AuthContext{}, errors.New("当前租户不可用")
	}

	return AuthContext{
		User:              toAuthUser(user),
		GlobalRole:        user.GlobalRole,
		CurrentTenantID:   currentTenant.ID,
		CurrentTenantCode: currentTenant.Code,
		CurrentTenantName: currentTenant.Name,
		CurrentTenantRole: roleByTenantID[currentTenant.ID],
		Tenants:           authTenants,
	}, nil
}

func (s *AuthService) ParseToken(token string) (*AuthClaims, error) {
	parsed, err := jwt.ParseWithClaims(token, &AuthClaims{}, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method: %s", t.Method.Alg())
		}
		return []byte(s.cfg.JWTSecret), nil
	})
	if err != nil {
		return nil, err
	}

	claims, ok := parsed.Claims.(*AuthClaims)
	if !ok || !parsed.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

func ValidateStrongPassword(password string) error {
	if len(password) < 12 {
		return errors.New("密码长度至少 12 位")
	}

	var hasUpper, hasLower, hasDigit, hasSpecial bool
	for _, char := range password {
		switch {
		case unicode.IsUpper(char):
			hasUpper = true
		case unicode.IsLower(char):
			hasLower = true
		case unicode.IsDigit(char):
			hasDigit = true
		case unicode.IsPunct(char) || unicode.IsSymbol(char):
			hasSpecial = true
		case unicode.IsSpace(char):
			return errors.New("密码不能包含空格")
		}
	}

	switch {
	case !hasUpper:
		return errors.New("密码必须包含大写字母")
	case !hasLower:
		return errors.New("密码必须包含小写字母")
	case !hasDigit:
		return errors.New("密码必须包含数字")
	case !hasSpecial:
		return errors.New("密码必须包含特殊字符")
	default:
		return nil
	}
}

func (c AuthContext) TenantScope() (string, domain.ResourceScope) {
	if c.CurrentTenantID == domain.PlatformTenantID {
		return c.CurrentTenantID, domain.ResourceScopePlatformInternal
	}
	return c.CurrentTenantID, domain.ResourceScopeTenantPrivate
}

func (s *AuthService) signToken(user domain.AppUser) (string, time.Time, error) {
	if user.SessionNeverExpires {
		return s.signTokenWithoutExpiry(user)
	}
	return s.signTokenWithTTL(user, time.Duration(s.cfg.JWTExpireHours)*time.Hour)
}

func (s *AuthService) signTokenWithoutExpiry(user domain.AppUser) (string, time.Time, error) {
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, AuthClaims{
		Username: user.Username,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:  user.ID,
			Issuer:   s.cfg.JWTIssuer,
			IssuedAt: jwt.NewNumericDate(now),
		},
	})
	signed, err := token.SignedString([]byte(s.cfg.JWTSecret))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign jwt token: %w", err)
	}
	return signed, time.Time{}, nil
}

func (s *AuthService) signTokenWithTTL(user domain.AppUser, ttl time.Duration) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(ttl)
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, AuthClaims{
		Username: user.Username,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			Issuer:    s.cfg.JWTIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	})

	signed, err := token.SignedString([]byte(s.cfg.JWTSecret))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign jwt token: %w", err)
	}
	return signed, expiresAt, nil
}

func toAuthUser(user domain.AppUser) AuthUser {
	return AuthUser{
		ID:          user.ID,
		Username:    user.Username,
		DisplayName: user.DisplayName,
	}
}

func pickCurrentTenantID(requestedTenantID string, tenants []AuthTenant, globalRole domain.GlobalRole) string {
	if requestedTenantID != "" {
		for _, tenant := range tenants {
			if tenant.ID == requestedTenantID {
				return requestedTenantID
			}
		}
	}

	if globalRole == domain.GlobalRoleSuperAdmin {
		for _, tenant := range tenants {
			if tenant.ID == domain.PlatformTenantID {
				return tenant.ID
			}
		}
	}

	return tenants[0].ID
}

func formatTokenExpiry(expiresAt time.Time) string {
	if expiresAt.IsZero() {
		return ""
	}
	return expiresAt.Format(time.RFC3339)
}

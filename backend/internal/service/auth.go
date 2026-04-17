package service

import (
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

type LoginResult struct {
	Token     string   `json:"token"`
	ExpiresAt string   `json:"expiresAt"`
	User      AuthUser `json:"user"`
	TokenType string   `json:"tokenType"`
}

type AuthClaims struct {
	Username string `json:"username"`
	jwt.RegisteredClaims
}

func NewAuthService(store *store.Repository, cfg config.Config) *AuthService {
	return &AuthService{store: store, cfg: cfg}
}

func (s *AuthService) EnsureBootstrapUser() error {
	if _, err := s.store.GetUserByUsername(s.cfg.BootstrapUsername); err == nil {
		return nil
	} else if !strings.Contains(strings.ToLower(err.Error()), "not found") {
		return err
	}

	if err := ValidateStrongPassword(s.cfg.BootstrapPassword); err != nil {
		return fmt.Errorf("bootstrap admin password is too weak: %w", err)
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(s.cfg.BootstrapPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash bootstrap admin password: %w", err)
	}

	_, err = s.store.CreateUser(domain.AppUser{
		ID:           store.NewID("usr"),
		Username:     s.cfg.BootstrapUsername,
		DisplayName:  s.cfg.BootstrapDisplayName,
		PasswordHash: string(passwordHash),
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	})
	if err != nil {
		return fmt.Errorf("create bootstrap admin user: %w", err)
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

	token, expiresAt, err := s.signToken(user)
	if err != nil {
		return LoginResult{}, err
	}

	return LoginResult{
		Token:     token,
		ExpiresAt: expiresAt.Format(time.RFC3339),
		User:      toAuthUser(user),
		TokenType: "Bearer",
	}, nil
}

func (s *AuthService) CurrentUser(userID string) (AuthUser, error) {
	user, err := s.store.GetUserByID(userID)
	if err != nil {
		return AuthUser{}, err
	}
	return toAuthUser(user), nil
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

func (s *AuthService) signToken(user domain.AppUser) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(time.Duration(s.cfg.JWTExpireHours) * time.Hour)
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

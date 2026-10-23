package service

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

// GrafanaEmbedService issues short-lived, per-user JWTs for Grafana URL login.
// The private key stays in the backend; Grafana only needs the matching public key.
type GrafanaEmbedService struct {
	cfg        config.Config
	privateKey *rsa.PrivateKey
}

type grafanaJWTClaims struct {
	Email             string `json:"email"`
	Name              string `json:"name"`
	PreferredUsername string `json:"preferred_username"`
	Role              string `json:"role"`
	Tenant            string `json:"tenant,omitempty"`
	jwt.RegisteredClaims
}

type GrafanaEmbedURL struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
}

var grafanaJobNameSanitizer = regexp.MustCompile(`[^a-zA-Z0-9_]`)

// Flink/Prometheus expose the job_name label with non-word characters replaced by underscores.
// Keep the human-facing task name as-is, and only normalize the value passed to Grafana.
func normalizeGrafanaJobName(value string) string {
	return grafanaJobNameSanitizer.ReplaceAllString(strings.TrimSpace(value), "_")
}

func NewGrafanaEmbedService(cfg config.Config) (*GrafanaEmbedService, error) {
	service := &GrafanaEmbedService{cfg: cfg}
	keyFile := strings.TrimSpace(cfg.GrafanaJWTPrivateKeyFile)
	if keyFile == "" {
		return service, nil
	}

	keyPEM, err := os.ReadFile(keyFile)
	if err != nil {
		// A missing secret must not take down the whole platform; keep the feature disabled.
		if errors.Is(err, os.ErrNotExist) {
			return service, nil
		}
		return nil, fmt.Errorf("read grafana jwt private key: %w", err)
	}
	privateKey, err := jwt.ParseRSAPrivateKeyFromPEM(keyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse grafana jwt private key: %w", err)
	}
	if strings.TrimSpace(cfg.GrafanaBaseURL) == "" {
		return nil, errors.New("GRAFANA_BASE_URL is required when Grafana JWT SSO is enabled")
	}
	if strings.TrimSpace(cfg.GrafanaJWTIssuer) == "" {
		return nil, errors.New("GRAFANA_JWT_ISSUER is required when Grafana JWT SSO is enabled")
	}
	if strings.TrimSpace(cfg.GrafanaJWTAudience) == "" {
		return nil, errors.New("GRAFANA_JWT_AUDIENCE is required when Grafana JWT SSO is enabled")
	}

	service.privateKey = privateKey
	return service, nil
}

func (s *GrafanaEmbedService) Enabled() bool {
	return s != nil && s.privateKey != nil && strings.TrimSpace(s.cfg.GrafanaBaseURL) != ""
}

func (s *GrafanaEmbedService) BuildURL(auth AuthContext, job domain.SyncJob) (GrafanaEmbedURL, error) {
	if !s.Enabled() {
		return GrafanaEmbedURL{}, errors.New("Grafana JWT SSO 未配置")
	}

	subject := strings.TrimSpace(auth.User.ID)
	if subject == "" {
		subject = strings.TrimSpace(auth.User.Username)
	}
	if subject == "" {
		return GrafanaEmbedURL{}, errors.New("无法识别当前用户，不能签发 Grafana 访问凭证")
	}

	username := strings.TrimSpace(auth.User.Username)
	if username == "" {
		username = subject
	}
	displayName := strings.TrimSpace(auth.User.DisplayName)
	if displayName == "" {
		displayName = username
	}
	email := username
	if !strings.Contains(email, "@") {
		email += "@lakehouse.local"
	}
	role := strings.TrimSpace(s.cfg.GrafanaJWTRole)
	if role == "" {
		role = "Viewer"
	}
	ttl := s.cfg.GrafanaJWTTTLSeconds
	if ttl <= 0 {
		ttl = 60
	}

	now := time.Now()
	expiresAt := now.Add(time.Duration(ttl) * time.Second)
	claims := grafanaJWTClaims{
		Email:             email,
		Name:              displayName,
		PreferredUsername: username,
		Role:              role,
		Tenant:            auth.CurrentTenantCode,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.cfg.GrafanaJWTIssuer,
			Subject:   subject,
			Audience:  jwt.ClaimStrings{s.cfg.GrafanaJWTAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now.Add(-5 * time.Second)),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	signed, err := token.SignedString(s.privateKey)
	if err != nil {
		return GrafanaEmbedURL{}, fmt.Errorf("sign grafana jwt: %w", err)
	}

	jobName := strings.TrimSpace(job.Name)
	if jobName == "" {
		jobName = strings.TrimSpace(job.RuntimeName)
	}
	if jobName == "" {
		jobName = job.ID
	}
	jobName = normalizeGrafanaJobName(jobName)

	base := strings.TrimRight(strings.TrimSpace(s.cfg.GrafanaBaseURL), "/")
	dashboardUID := strings.TrimSpace(s.cfg.GrafanaDashboardUID)
	dashboardSlug := strings.TrimSpace(s.cfg.GrafanaDashboardSlug)
	if dashboardUID == "" {
		dashboardUID = "flink-cdc-lag"
	}
	if dashboardSlug == "" {
		dashboardSlug = "flink-cdc-e695b0-e68dae-e581a5-e5bab7"
	}

	embedURL, err := url.Parse(fmt.Sprintf(
		"%s/d/%s/%s",
		base,
		url.PathEscape(dashboardUID),
		url.PathEscape(dashboardSlug),
	))
	if err != nil {
		return GrafanaEmbedURL{}, fmt.Errorf("build grafana dashboard url: %w", err)
	}

	timeZone := strings.TrimSpace(s.cfg.AppTimeZone)
	if timeZone == "" {
		timeZone = "Asia/Shanghai"
	}
	query := embedURL.Query()
	query.Set("orgId", "1")
	query.Set("from", "now-3h")
	query.Set("to", "now")
	query.Set("timezone", timeZone)
	query.Set("var-job_name", jobName)
	query.Set("refresh", "30s")
	query.Set("auth_token", signed)
	embedURL.RawQuery = query.Encode() + "&kiosk"

	return GrafanaEmbedURL{URL: embedURL.String(), ExpiresAt: expiresAt}, nil
}

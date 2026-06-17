package mongodb

import (
	"errors"
	"net/url"
	"sort"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

const (
	SchemeStandard = "mongodb"
	SchemeSRV      = "mongodb+srv"
)

type ParsedURI struct {
	Scheme            string
	Hosts             string
	Username          string
	Password          string
	DatabaseNameHint  string
	ConnectionOptions string
}

func ParseConnectionURI(raw string) (ParsedURI, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ParsedURI{}, errors.New("MongoDB URI 不能为空")
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return ParsedURI{}, err
	}
	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	if scheme != SchemeStandard && scheme != SchemeSRV {
		return ParsedURI{}, errors.New("MongoDB URI 必须以 mongodb:// 或 mongodb+srv:// 开头")
	}
	if strings.TrimSpace(parsed.Host) == "" {
		return ParsedURI{}, errors.New("MongoDB URI 缺少 hosts")
	}

	values := parsed.Query()
	databaseHint := strings.Trim(strings.TrimSpace(parsed.Path), "/")
	if databaseHint != "" && values.Get("authSource") == "" {
		values.Set("authSource", databaseHint)
	}

	password := ""
	if parsed.User != nil {
		password, _ = parsed.User.Password()
	}

	return ParsedURI{
		Scheme:            scheme,
		Hosts:             parsed.Host,
		Username:          usernameFromURI(parsed),
		Password:          password,
		DatabaseNameHint:  databaseHint,
		ConnectionOptions: encodeConnectionOptions(values),
	}, nil
}

func BuildConnectionURI(source domain.SourceInstance) string {
	scheme := strings.ToLower(strings.TrimSpace(source.Protocol))
	if scheme != SchemeSRV {
		scheme = SchemeStandard
	}

	var builder strings.Builder
	builder.WriteString(scheme)
	builder.WriteString("://")
	if strings.TrimSpace(source.Username) != "" {
		if source.Password != "" {
			builder.WriteString(url.UserPassword(source.Username, source.Password).String())
		} else {
			builder.WriteString(url.User(source.Username).String())
		}
		builder.WriteString("@")
	}
	builder.WriteString(strings.TrimSpace(source.Host))
	if options := strings.TrimSpace(source.ConnectionOptions); options != "" {
		builder.WriteString("/?")
		builder.WriteString(options)
	}
	return builder.String()
}

func NormalizeConnectionOptions(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return raw
	}
	return encodeConnectionOptions(values)
}

func usernameFromURI(parsed *url.URL) string {
	if parsed == nil || parsed.User == nil {
		return ""
	}
	return parsed.User.Username()
}

func encodeConnectionOptions(values url.Values) string {
	if len(values) == 0 {
		return ""
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		if strings.TrimSpace(key) != "" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		for _, value := range values[key] {
			parts = append(parts, url.QueryEscape(key)+"="+url.QueryEscape(value))
		}
	}
	return strings.Join(parts, "&")
}

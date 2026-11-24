package service

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

type postgreSQLConnectionOptions struct {
	values          map[string]string
	normalizedInput string
}

var supportedPostgreSQLConnectionOptions = map[string]struct{}{
	"sslmode":                             {},
	"connect_timeout":                     {},
	"application_name":                    {},
	"statement_timeout":                   {},
	"lock_timeout":                        {},
	"idle_in_transaction_session_timeout": {},
	"options":                             {},
	"timezone":                            {},
}

func parsePostgreSQLConnectionOptions(raw string) (postgreSQLConnectionOptions, error) {
	result := postgreSQLConnectionOptions{values: map[string]string{}}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return result, nil
	}
	parts := strings.FieldsFunc(strings.TrimPrefix(raw, "?"), func(r rune) bool {
		return r == '&' || r == ';' || r == '\n' || r == '\r'
	})
	for _, part := range parts {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			return result, fmt.Errorf("PostgreSQL 连接参数 %q 格式错误，请使用 key=value", part)
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if key == "" {
			continue
		}
		if _, ok := supportedPostgreSQLConnectionOptions[key]; !ok {
			return result, fmt.Errorf("PostgreSQL 连接参数 %q 暂不支持", key)
		}
		if value == "" {
			return result, fmt.Errorf("PostgreSQL 连接参数 %q 不能为空", key)
		}
		if strings.HasSuffix(key, "_timeout") && key != "application_name" && key != "timezone" && key != "options" {
			if _, err := strconv.Atoi(value); err != nil {
				return result, fmt.Errorf("PostgreSQL 连接参数 %q 必须是秒数", key)
			}
		}
		result.values[key] = value
	}
	keys := make([]string, 0, len(result.values))
	for key := range result.values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts = parts[:0]
	for _, key := range keys {
		parts = append(parts, key+"="+result.values[key])
	}
	result.normalizedInput = strings.Join(parts, "\n")
	return result, nil
}

func buildPostgreSQLDSN(sourceHost string, sourcePort int, databaseName, username, password, rawOptions string) (string, error) {
	options, err := parsePostgreSQLConnectionOptions(rawOptions)
	if err != nil {
		return "", err
	}
	query := url.Values{}
	for key, value := range options.values {
		query.Set(key, value)
	}
	connectionURL := &url.URL{
		Scheme:   "postgres",
		Host:     fmt.Sprintf("%s:%d", sourceHost, sourcePort),
		Path:     "/" + strings.TrimSpace(databaseName),
		RawQuery: query.Encode(),
	}
	if strings.TrimSpace(username) != "" {
		connectionURL.User = url.UserPassword(username, password)
	}
	return connectionURL.String(), nil
}

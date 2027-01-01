package service

import (
	"errors"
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
		trimmed := strings.TrimSpace(part)
		key, value, ok := strings.Cut(trimmed, "=")
		key = strings.ToLower(strings.TrimSpace(key))
		if isPostgreSQLDeploymentConfigKey(key) {
			// POSTGRES_CDC_* belongs to platform deployment, not to a source
			// connection. Never echo the submitted key/value back to the user.
			return result, errors.New("这是平台部署配置，不能作为数据库连接参数")
		}
		if !ok || key == "" {
			return result, errors.New("PostgreSQL 连接参数格式错误，请使用 key=value")
		}
		value = strings.TrimSpace(value)
		if _, ok := supportedPostgreSQLConnectionOptions[key]; !ok {
			return result, errors.New("PostgreSQL 连接参数暂不支持该项")
		}
		if value == "" {
			return result, fmt.Errorf("PostgreSQL 连接参数 %q 不能为空", key)
		}
		if strings.HasSuffix(key, "_timeout") {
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
	normalized := make([]string, 0, len(keys))
	for _, key := range keys {
		normalized = append(normalized, key+"="+result.values[key])
	}
	result.normalizedInput = strings.Join(normalized, "\n")
	return result, nil
}

func isPostgreSQLDeploymentConfigKey(key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	return key == "postgres_cdc" || strings.HasPrefix(key, "postgres_cdc_")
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

func buildPostgreSQLJDBCURL(sourceHost string, sourcePort int, databaseName, rawOptions string) string {
	base := fmt.Sprintf("jdbc:postgresql://%s:%d/%s", sourceHost, sourcePort, databaseName)
	options, err := parsePostgreSQLConnectionOptions(rawOptions)
	if err != nil || len(options.values) == 0 {
		return base
	}
	query := url.Values{}
	for key, value := range options.values {
		query.Set(key, value)
	}
	return base + "?" + query.Encode()
}

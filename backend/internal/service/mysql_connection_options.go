package service

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

type mysqlConnectionOptions struct {
	values          map[string]string
	normalizedInput string
}

var supportedMySQLConnectionOptions = map[string]struct{}{
	"charset": {}, "parseTime": {}, "loc": {}, "timeout": {}, "readTimeout": {}, "writeTimeout": {}, "tls": {}, "allowCleartextPasswords": {},
}

func parseMySQLConnectionOptions(raw string) (mysqlConnectionOptions, error) {
	result := mysqlConnectionOptions{values: map[string]string{}}
	parts := strings.FieldsFunc(strings.TrimPrefix(strings.TrimSpace(raw), "?"), func(r rune) bool { return r == '&' || r == ';' || r == '\n' || r == '\r' })
	for _, part := range parts {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			return result, fmt.Errorf("MySQL 连接参数 %q 格式错误，请使用 key=value", part)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if _, ok := supportedMySQLConnectionOptions[key]; !ok {
			return result, fmt.Errorf("MySQL 连接参数 %q 暂不支持", key)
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

func mysqlConnectionOptionQuery(raw string) (string, error) {
	options, err := parseMySQLConnectionOptions(raw)
	if err != nil {
		return "", err
	}
	values := url.Values{}
	for key, value := range options.values {
		values.Set(key, value)
	}
	return values.Encode(), nil
}

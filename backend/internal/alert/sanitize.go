package alert

import (
	"regexp"
	"strings"
)

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func truncateRunes(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "..."
}

func redactSensitive(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}

	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?i)(password|passwd|pwd|secret|token|authorization|access[_ -]?key|secret[_ -]?key|ak|sk)\s*[:=]\s*['"]?[^'"\s,;]+`),
		regexp.MustCompile(`(?i)(bearer)\s+[a-z0-9._\-+/=]+`),
	}
	for _, pattern := range patterns {
		value = pattern.ReplaceAllString(value, "$1=***")
	}
	return value
}

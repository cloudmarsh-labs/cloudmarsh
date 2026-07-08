package service

import (
	"sort"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func normalizeRuntimeVariables(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	normalized := make(map[string]string, len(values))
	for key, value := range values {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		normalized[key] = value
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

func renderArtifactPreviewVariables(preview domain.ArtifactPreview, variables map[string]string) domain.ArtifactPreview {
	variables = normalizeRuntimeVariables(variables)
	if len(variables) == 0 {
		return preview
	}
	preview.SQL = renderRuntimeVariables(preview.SQL, variables)
	if len(preview.AdditionalFiles) > 0 {
		rendered := make(map[string]string, len(preview.AdditionalFiles))
		for name, content := range preview.AdditionalFiles {
			rendered[name] = renderRuntimeVariables(content, variables)
		}
		preview.AdditionalFiles = rendered
	}
	return preview
}

func renderRuntimeVariables(value string, variables map[string]string) string {
	if value == "" || len(variables) == 0 {
		return value
	}
	keys := make([]string, 0, len(variables))
	for key := range variables {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		replacement := variables[key]
		value = strings.ReplaceAll(value, "${"+key+"}", replacement)
		value = strings.ReplaceAll(value, "{{"+key+"}}", replacement)
	}
	return value
}

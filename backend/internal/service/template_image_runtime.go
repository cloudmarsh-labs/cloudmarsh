package service

import "strings"

// stripFlinkSharedArtifacts removes the legacy dependency PVC and downloader
// blocks when the configured Flink image already contains the fixed runtime
// dependencies. It deliberately keeps ConfigMap, rendered SQL and data-plane
// S3 settings intact.
func stripFlinkSharedArtifacts(input string) string {
	if strings.TrimSpace(input) == "" {
		return input
	}
	lines := strings.Split(input, "\n")
	output := make([]string, 0, len(lines))
	skipIndent := -1
	skipVolume := false
	for i, line := range lines {
		indent := len(line) - len(strings.TrimLeft(line, " "))
		trimmed := strings.TrimSpace(line)
		if skipIndent >= 0 {
			if trimmed == "" {
				continue
			} else if indent == skipIndent && strings.HasPrefix(trimmed, "- name:") {
				skipIndent = -1
			} else if indent < skipIndent {
				skipIndent = -1
			} else {
				continue
			}
		}
		if skipVolume {
			if indent >= 10 {
				continue
			}
			skipVolume = false
		}
		if indent >= 10 && strings.HasPrefix(trimmed, "- name:") &&
			!strings.Contains(trimmed, "shared-jars") {
			if i+2 < len(lines) && trimLeadingSpaceCount(lines, i+2) == indent+2 &&
				strings.TrimSpace(lines[i+1]) == "persistentVolumeClaim:" &&
				strings.TrimSpace(lines[i+2]) == "claimName: flink-jars-pvc" {
				skipIndent = indent
				continue
			}
		}
		if indent == 8 && strings.HasPrefix(trimmed, "- name:") &&
			i+1 < len(lines) && trimLeadingSpaceCount(lines, i+1) == 12 &&
			strings.TrimSpace(lines[i+1]) == "persistentVolumeClaim:" {
			skipVolume = true
			continue
		}
		if strings.HasPrefix(trimmed, "- name: shared-jars") {
			skipIndent = indent
			continue
		}
		if indent == 8 && trimmed == "- name: fetch-deps" {
			skipIndent = indent
			continue
		}
		if strings.HasPrefix(trimmed, "claimName: flink-jars-pvc") {
			continue
		}
		output = append(output, line)
	}
	return strings.Join(output, "\n")
}

func trimLeadingSpaceCount(lines []string, index int) int {
	if index < 0 || index >= len(lines) {
		return -1
	}
	return len(lines[index]) - len(strings.TrimLeft(lines[index], " "))
}

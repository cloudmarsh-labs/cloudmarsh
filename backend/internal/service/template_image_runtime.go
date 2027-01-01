package service

import "strings"

const legacyCDCMountComment = "            # The CDC connector factories are loaded from Flink's parent\n" +
	"            # classloader. Keep the distribution beside the connector\n" +
	"            # libraries so org.apache.flink.cdc.common classes are visible\n" +
	"            # when the Iceberg sink factory is discovered."

func isFlinkArtifactImageMode(mode string) bool {
	return strings.EqualFold(strings.TrimSpace(mode), "image")
}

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
	for i, line := range lines {
		indent := len(line) - len(strings.TrimLeft(line, " "))
		trimmed := strings.TrimSpace(line)
		if skipIndent >= 0 {
			switch {
			case trimmed == "":
				continue
			case indent < skipIndent || (indent == skipIndent &&
				(strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "#"))):
				skipIndent = -1
			default:
				continue
			}
		}
		item, _, _ := strings.Cut(trimmed, " #")
		item = strings.TrimSpace(item)
		if item == "- name: shared-jars" {
			if n := len(output); n >= 4 && strings.Join(output[n-4:], "\n") == legacyCDCMountComment {
				output = output[:n-4]
			}
			skipIndent = indent
			continue
		}
		if indent == 8 && item == "- name: fetch-deps" {
			skipIndent = indent
			continue
		}
		if strings.HasPrefix(item, "- name:") && i+2 < len(lines) &&
			(strings.HasPrefix(lines[i+2], strings.Repeat(" ", indent+2))) &&
			strings.TrimSpace(lines[i+1]) == "persistentVolumeClaim:" &&
			strings.TrimSpace(lines[i+2]) == "claimName: flink-jars-pvc" {
			skipIndent = indent
			continue
		}
		output = append(output, line)
	}
	// The key would otherwise describe a null list after fetch-deps is removed.
	kept := output[:0]
	for i, line := range output {
		if line == "      initContainers:" {
			next := i + 1
			for next < len(output) {
				sibling := strings.TrimSpace(output[next])
				if sibling != "" && !strings.HasPrefix(sibling, "#") {
					break
				}
				next++
			}
			if next == len(output) || !strings.HasPrefix(output[next], "        ") {
				continue
			}
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

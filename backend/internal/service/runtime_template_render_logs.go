package service

import (
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	renderSQLStatementsFile = "/rendered-sql/statements.sql"
	renderSQLConfigFile     = "/rendered-sql/config.yaml"
)

// normalizeRenderSQLLogCommands upgrades the platform's persisted render-sql
// init containers in memory. It edits only their literal script lines, so
// comments, key order, indentation, and other container scripts remain as
// stored.
func normalizeRenderSQLLogCommands(content string) string {
	if !strings.Contains(content, renderSQLInitContainerName) {
		return content
	}

	// Runtime templates are printf formats. Hide directives while parsing so
	// every node line still refers to the matching source line.
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(coverPrintfPercent(content)), &document); err != nil || len(document.Content) == 0 {
		return content
	}
	commands := renderSQLLiteralCommands(document.Content[0])
	if len(commands) == 0 {
		return content
	}
	lines := strings.SplitAfter(content, "\n")
	lineStarts := make([]int, len(lines))
	for index := 1; index < len(lines); index++ {
		lineStarts[index] = lineStarts[index-1] + len(lines[index-1])
	}
	remove := make([]bool, len(lines))
	for _, command := range commands {
		start, end, indent, ok := runtimeLogBlockScalarRange(content, command.Line)
		if !ok {
			continue
		}
		for index, lineStart := range lineStarts {
			if lineStart >= start && lineStart < end && isLegacyRenderSQLLogLine(strings.TrimSuffix(lines[index], "\n"), indent) {
				remove[index] = true
			}
		}
	}
	var normalized strings.Builder
	normalized.Grow(len(content))
	for index, line := range lines {
		if !remove[index] {
			normalized.WriteString(line)
		}
	}
	return normalized.String()
}

// normalizeFetchDepsTraceCommands removes xtrace debug output from managed
// fetch-deps init containers without touching custom init containers or the
// downloader's own status messages.
func normalizeFetchDepsTraceCommands(content string) string {
	if !strings.Contains(content, "fetch-deps") {
		return content
	}
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(coverPrintfPercent(content)), &document); err != nil || len(document.Content) == 0 {
		return content
	}
	commands := renderSQLLiteralCommandsForNames(document.Content[0], "fetch-deps")
	if len(commands) == 0 {
		return content
	}
	lines := strings.SplitAfter(content, "\n")
	lineStarts := make([]int, len(lines))
	for index := 1; index < len(lines); index++ {
		lineStarts[index] = lineStarts[index-1] + len(lines[index-1])
	}
	replacements := make(map[int]string)
	for _, command := range commands {
		start, end, indent, ok := runtimeLogBlockScalarRange(content, command.Line)
		if !ok {
			continue
		}
		for index, lineStart := range lineStarts {
			if lineStart < start || lineStart >= end {
				continue
			}
			line := strings.TrimSuffix(strings.TrimSuffix(lines[index], "\n"), "\r")
			if leadingSpaceCount(line) != indent {
				continue
			}
			switch body := line[indent:]; body {
			case "set -x", "set -eux":
				suffix := ""
				if strings.HasSuffix(lines[index], "\n") {
					suffix = "\n"
				}
				replacements[index] = strings.Repeat(" ", indent) + "set -eu" + suffix
			}
		}
	}
	if len(replacements) == 0 {
		return content
	}
	var normalized strings.Builder
	normalized.Grow(len(content))
	for index, line := range lines {
		if replacement, ok := replacements[index]; ok {
			normalized.WriteString(replacement)
			continue
		}
		normalized.WriteString(line)
	}
	return normalized.String()
}

func renderSQLLiteralCommandsForNames(root *yaml.Node, containerNames ...string) []*yaml.Node {
	allowed := make(map[string]struct{}, len(containerNames))
	for _, name := range containerNames {
		allowed[name] = struct{}{}
	}
	spec := runtimeLogMappingValue(root, "spec")
	if spec == nil {
		return nil
	}
	var commands []*yaml.Node
	for _, name := range []string{"podTemplate", "jobManager", "taskManager"} {
		podTemplate := runtimeLogMappingValue(spec, name)
		if podTemplate == nil {
			continue
		}
		podSpec := podTemplate
		if name == "podTemplate" {
			podSpec = runtimeLogMappingValue(podTemplate, "spec")
		}
		initContainers := runtimeLogMappingValue(podSpec, "initContainers")
		if initContainers == nil || initContainers.Kind != yaml.SequenceNode {
			continue
		}
		for _, container := range initContainers.Content {
			if nameNode := runtimeLogMappingValue(container, "name"); nameNode == nil {
				continue
			} else if _, ok := allowed[nameNode.Value]; !ok {
				continue
			}
			args := runtimeLogMappingValue(container, "args")
			if args == nil || args.Kind != yaml.SequenceNode || len(args.Content) != 1 || !runtimeLogBlockScalar(args.Content[0]) {
				continue
			}
			commands = append(commands, args.Content[0])
		}
	}
	return commands
}

func renderSQLLiteralCommands(root *yaml.Node) []*yaml.Node {
	spec := runtimeLogMappingValue(root, "spec")
	if spec == nil {
		return nil
	}
	var commands []*yaml.Node
	for _, name := range []string{"podTemplate", "jobManager", "taskManager"} {
		podTemplate := runtimeLogMappingValue(spec, name)
		if podTemplate == nil {
			continue
		}
		podSpec := podTemplate
		if name == "podTemplate" {
			podSpec = runtimeLogMappingValue(podTemplate, "spec")
		}
		initContainers := runtimeLogMappingValue(podSpec, "initContainers")
		if initContainers == nil || initContainers.Kind != yaml.SequenceNode {
			continue
		}
		for _, container := range initContainers.Content {
			if nameNode := runtimeLogMappingValue(container, "name"); nameNode == nil || nameNode.Value != renderSQLInitContainerName {
				continue
			}
			args := runtimeLogMappingValue(container, "args")
			if args == nil || args.Kind != yaml.SequenceNode || len(args.Content) != 1 || !runtimeLogBlockScalar(args.Content[0]) {
				continue
			}
			commands = append(commands, args.Content[0])
		}
	}
	return commands
}

func coverPrintfPercent(content string) string {
	return strings.ReplaceAll(content, "%%", "%")
}

func runtimeLogMappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for index := 0; index+1 < len(node.Content); index += 2 {
		if node.Content[index].Value == key {
			return node.Content[index+1]
		}
	}
	return nil
}

func runtimeLogBlockScalar(node *yaml.Node) bool {
	return node != nil && node.Kind == yaml.ScalarNode && node.Style&yaml.LiteralStyle != 0
}

// runtimeLogBlockScalarRange uses the node header line and the body's actual
// indentation to find its exact source range. A blank line belongs to the
// scalar even when the following mapping starts at column zero.
func runtimeLogBlockScalarRange(content string, headerLine int) (int, int, int, bool) {
	lines := strings.SplitAfter(content, "\n")
	if headerLine < 1 || headerLine > len(lines) {
		return 0, 0, 0, false
	}
	start := 0
	for index := 0; index < headerLine-1; index++ {
		start += len(lines[index])
	}
	end := start
	indent := -1
	for index := headerLine; index < len(lines); index++ {
		line := strings.TrimSuffix(strings.TrimSuffix(lines[index], "\n"), "\r")
		if strings.TrimSpace(line) == "" {
			end += len(lines[index])
			continue
		}
		lineIndent := leadingSpaceCount(line)
		if indent < 0 {
			if lineIndent == 0 {
				return 0, 0, 0, false
			}
			indent = lineIndent
		}
		if lineIndent < indent {
			break
		}
		end += len(lines[index])
	}
	return start, end, indent, indent >= 0
}

func leadingSpaceCount(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}

func isLegacyRenderSQLLogLine(line string, indent int) bool {
	if leadingSpaceCount(line) != indent {
		return false
	}
	switch body := line[indent:]; body {
	case "set -x", "set -eux", "cat " + renderSQLStatementsFile, "cat " + renderSQLConfigFile:
		return true
	default:
		return false
	}
}

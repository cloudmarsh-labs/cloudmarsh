package service

import (
	"fmt"
	"strconv"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

const (
	defaultRenderedCPU    = "0.1"
	defaultRenderedMemory = "1024m"
)

// renderResourceCPU returns the numeric scalar expected by the Flink
// Kubernetes Operator for spec.*Manager.resource.cpu. The database keeps the
// user-facing value as text, so both decimal CPUs (0.1) and Kubernetes milli
// CPUs (100m) are accepted here. The returned text is inserted as an unquoted
// YAML scalar by the resource renderer.
func renderResourceCPU(value string) string {
	raw := strings.Trim(strings.TrimSpace(value), `"`)
	if raw == "" {
		return defaultRenderedCPU
	}

	divisor := 1.0
	if strings.HasSuffix(strings.ToLower(raw), "m") {
		raw = strings.TrimSpace(raw[:len(raw)-1])
		divisor = 1000
	}
	parsed, err := strconv.ParseFloat(raw, 64)
	if err != nil || parsed <= 0 {
		return defaultRenderedCPU
	}
	parsed /= divisor
	return strconv.FormatFloat(parsed, 'f', -1, 64)
}

func renderResourceMemory(value string) string {
	value = strings.Trim(strings.TrimSpace(value), `"`)
	if value == "" {
		return defaultRenderedMemory
	}
	return value
}

// renderFlinkDeploymentTemplate keeps the long-standing positional arguments
// used by runtime_templates, while treating resource placeholders as managed
// fields. The templates are stored as fmt-style strings, so adding resource
// placeholders directly to the argument list would shift every later image,
// path, and secret argument when an older template is still in the database.
// Resource placeholders are therefore protected before formatting and the
// four resource fields are normalized after formatting.
func renderFlinkDeploymentTemplate(template string, resources domain.ResourceSpec, args ...any) string {
	protected := protectFlinkDeploymentResourcePlaceholders(template)
	rendered := fmt.Sprintf(protected, args...)
	return normalizeFlinkDeploymentResourceLines(rendered, resources)
}

const (
	flinkJobManagerCPUPlaceholder     = "__LAKEHOUSE_JOBMANAGER_CPU__"
	flinkJobManagerMemoryPlaceholder  = "__LAKEHOUSE_JOBMANAGER_MEMORY__"
	flinkTaskManagerCPUPlaceholder    = "__LAKEHOUSE_TASKMANAGER_CPU__"
	flinkTaskManagerMemoryPlaceholder = "__LAKEHOUSE_TASKMANAGER_MEMORY__"
)

type flinkResourceScan struct {
	manager        string
	managerIndent  int
	resourceIndent int
	inResource     bool
	seenCPU        bool
	seenMemory     bool
}

func (s *flinkResourceScan) resetResource() {
	s.resourceIndent = -1
	s.inResource = false
	s.seenCPU = false
	s.seenMemory = false
}

func (s *flinkResourceScan) resetManager() {
	s.manager = ""
	s.managerIndent = -1
	s.resetResource()
}

func (s *flinkResourceScan) finishResource(lines *[]string, jobManagerCPU, jobManagerMemory, taskManagerCPU, taskManagerMemory string) {
	if !s.inResource {
		return
	}
	cpuValue, memoryValue := jobManagerCPU, jobManagerMemory
	if s.manager == "taskManager" {
		cpuValue, memoryValue = taskManagerCPU, taskManagerMemory
	}
	indent := strings.Repeat(" ", s.resourceIndent+2)
	if !s.seenCPU {
		*lines = append(*lines, indent+"cpu: "+cpuValue+"\n")
	}
	if !s.seenMemory {
		*lines = append(*lines, indent+"memory: \""+memoryValue+"\"\n")
	}
	s.resetResource()
}

func splitFlinkYAMLLine(line string) (content, newline string) {
	if strings.HasSuffix(line, "\n") {
		return strings.TrimSuffix(line, "\n"), "\n"
	}
	return line, ""
}

func flinkYAMLIndent(content string) int {
	return len(content) - len(strings.TrimLeft(content, " \t"))
}

func flinkResourceField(content string) (field string, ok bool) {
	trimmed := strings.TrimSpace(content)
	for _, candidate := range []string{"cpu", "memory"} {
		if strings.HasPrefix(trimmed, candidate+":") {
			return candidate, true
		}
	}
	return "", false
}

func flinkResourcePlaceholderToken(manager, field string) string {
	switch {
	case manager == "jobManager" && field == "cpu":
		return flinkJobManagerCPUPlaceholder
	case manager == "jobManager" && field == "memory":
		return flinkJobManagerMemoryPlaceholder
	case manager == "taskManager" && field == "cpu":
		return flinkTaskManagerCPUPlaceholder
	case manager == "taskManager" && field == "memory":
		return flinkTaskManagerMemoryPlaceholder
	default:
		return ""
	}
}

func resourcePlaceholderScalar(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if comment := strings.Index(trimmed, " #"); comment >= 0 {
		trimmed = strings.TrimSpace(trimmed[:comment])
	}
	return trimmed == "%s" || trimmed == `"%s"` || trimmed == `'%s'`
}

// protectFlinkDeploymentResourcePlaceholders removes resource %s values from
// the positional fmt argument stream. It only touches cpu/memory fields under
// jobManager.resource and taskManager.resource, leaving shell %%s sequences
// and all other runtime template arguments unchanged.
func protectFlinkDeploymentResourcePlaceholders(template string) string {
	lines := strings.SplitAfter(template, "\n")
	state := flinkResourceScan{managerIndent: -1, resourceIndent: -1}
	for index, line := range lines {
		content, newline := splitFlinkYAMLLine(line)
		trimmed := strings.TrimSpace(content)
		if trimmed == "" {
			continue
		}
		indent := flinkYAMLIndent(content)

		if state.inResource && indent <= state.resourceIndent {
			state.resetResource()
		}
		if state.manager != "" && indent <= state.managerIndent {
			state.resetManager()
		}

		switch trimmed {
		case "jobManager:", "taskManager:":
			state.manager = strings.TrimSuffix(trimmed, ":")
			state.managerIndent = indent
			state.resetResource()
			continue
		case "resource:":
			if state.manager != "" && indent > state.managerIndent {
				state.resourceIndent = indent
				state.inResource = true
				state.seenCPU = false
				state.seenMemory = false
			}
			continue
		}

		if !state.inResource || indent <= state.resourceIndent {
			continue
		}
		field, ok := flinkResourceField(content)
		if !ok {
			continue
		}
		colon := strings.Index(content, ":")
		if colon < 0 || !resourcePlaceholderScalar(content[colon+1:]) {
			continue
		}
		token := flinkResourcePlaceholderToken(state.manager, field)
		if token == "" {
			continue
		}
		lines[index] = content[:colon+1] + " " + token + newline
	}
	return strings.Join(lines, "")
}

// normalizeFlinkDeploymentResourceLines writes the resource fields as the
// scalar types expected by the Flink Kubernetes Operator. It also fills the
// fields when a legacy database template still has hard-coded values.
func normalizeFlinkDeploymentResourceLines(input string, resources domain.ResourceSpec) string {
	jobManagerCPU := renderResourceCPU(resources.JobManagerCPU)
	jobManagerMemory := renderResourceMemory(resources.JobManagerMemory)
	taskManagerCPU := renderResourceCPU(resources.TaskManagerCPU)
	taskManagerMemory := renderResourceMemory(resources.TaskManagerMemory)

	inputLines := strings.SplitAfter(input, "\n")
	output := make([]string, 0, len(inputLines)+4)
	state := flinkResourceScan{managerIndent: -1, resourceIndent: -1}
	for _, line := range inputLines {
		content, newline := splitFlinkYAMLLine(line)
		trimmed := strings.TrimSpace(content)
		if trimmed != "" {
			indent := flinkYAMLIndent(content)
			if state.inResource && indent <= state.resourceIndent {
				state.finishResource(&output, jobManagerCPU, jobManagerMemory, taskManagerCPU, taskManagerMemory)
			}
			if state.manager != "" && indent <= state.managerIndent {
				state.resetManager()
			}

			switch trimmed {
			case "jobManager:", "taskManager:":
				state.manager = strings.TrimSuffix(trimmed, ":")
				state.managerIndent = indent
				state.resetResource()
				output = append(output, line)
				continue
			case "resource:":
				if state.manager != "" && indent > state.managerIndent {
					state.resourceIndent = indent
					state.inResource = true
					state.seenCPU = false
					state.seenMemory = false
				}
				output = append(output, line)
				continue
			}

			if state.inResource && indent > state.resourceIndent {
				if field, ok := flinkResourceField(content); ok {
					var value string
					switch {
					case state.manager == "jobManager" && field == "cpu":
						value = jobManagerCPU
					case state.manager == "jobManager" && field == "memory":
						value = `"` + jobManagerMemory + `"`
					case state.manager == "taskManager" && field == "cpu":
						value = taskManagerCPU
					case state.manager == "taskManager" && field == "memory":
						value = `"` + taskManagerMemory + `"`
					}
					if value != "" {
						colon := strings.Index(content, ":")
						output = append(output, content[:colon+1]+" "+value+newline)
						if field == "cpu" {
							state.seenCPU = true
						} else {
							state.seenMemory = true
						}
						continue
					}
				}
			}
		}
		output = append(output, line)
	}
	state.finishResource(&output, jobManagerCPU, jobManagerMemory, taskManagerCPU, taskManagerMemory)
	return strings.Join(output, "")
}

package service

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

const (
	defaultRenderedCPU    = "0.1"
	defaultRenderedMemory = "1024m"

	// Flink reserves JVM metaspace and JVM overhead outside total Flink
	// memory. Keeping both values explicit makes the derived overhead stable
	// for the small local profile and for larger production resources.
	flinkJVMMetaspaceMB           = 256
	flinkJVMOverheadBaseMB        = 256
	flinkJVMOverheadFraction      = 0.1
	flinkJVMOverheadFractionValue = "0.1"
	flinkJVMOverheadMin           = "192m"
	flinkJVMOverheadMax           = "1024m"
	flinkJVMOverheadMinMB         = 192
	flinkJVMOverheadMaxMB         = 1024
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

// normalizeFlinkRuntimeResources keeps generated Flink pods inside the memory
// envelope required by the operator. Older jobs can still contain the old
// 768m defaults, while Flink needs room for framework memory, JVM metaspace,
// and JVM overhead in addition to the configured Flink memory.
func normalizeFlinkRuntimeResources(resources domain.ResourceSpec) domain.ResourceSpec {
	resources.JobManagerMemory = minimumResourceMemory(resources.JobManagerMemory, 1024)
	resources.TaskManagerMemory = minimumResourceMemory(resources.TaskManagerMemory, 1280)
	return resources
}

func minimumResourceMemory(value string, minimumMB int) string {
	trimmed := strings.Trim(strings.TrimSpace(value), `"`)
	parsed, ok := configuredMemoryMB(trimmed)
	if !ok || parsed < minimumMB {
		return strconv.Itoa(minimumMB) + "m"
	}
	return trimmed
}

// configuredMemoryMB parses the memory units accepted by Kubernetes and
// Flink. It intentionally reports malformed values separately from a valid
// 1024m value because old jobs may contain empty or invalid resource JSON.
func configuredMemoryMB(value string) (int, bool) {
	trimmed := strings.Trim(strings.ToLower(strings.TrimSpace(value)), `"`)
	if trimmed == "" {
		return 0, false
	}
	multiplier := 1.0
	for _, suffix := range []struct {
		value  string
		factor float64
	}{
		{"ki", 1.0 / 1024},
		{"k", 1.0 / 1024},
		{"mi", 1},
		{"m", 1},
		{"gi", 1024},
		{"g", 1024},
		{"ti", 1024 * 1024},
		{"t", 1024 * 1024},
	} {
		if strings.HasSuffix(trimmed, suffix.value) {
			trimmed = strings.TrimSpace(strings.TrimSuffix(trimmed, suffix.value))
			multiplier = suffix.factor
			break
		}
	}
	parsed, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || parsed <= 0 {
		return 0, false
	}
	return int(math.Round(parsed * multiplier)), true
}

func flinkJVMOverheadForProcess(processMB int) int {
	overheadMB := int(math.Round(float64(processMB) * flinkJVMOverheadFraction))
	if overheadMB < flinkJVMOverheadBaseMB {
		overheadMB = flinkJVMOverheadBaseMB
	}
	if overheadMB < flinkJVMOverheadMinMB {
		overheadMB = flinkJVMOverheadMinMB
	}
	if overheadMB > flinkJVMOverheadMaxMB {
		overheadMB = flinkJVMOverheadMaxMB
	}
	return overheadMB
}

func flinkMemoryForProcess(processMemory string) string {
	processMB, ok := configuredMemoryMB(processMemory)
	if !ok {
		processMB = 1024
	}
	flinkMB := processMB - flinkJVMMetaspaceMB - flinkJVMOverheadForProcess(processMB)
	if flinkMB < 1 {
		flinkMB = 1
	}
	return strconv.Itoa(flinkMB) + "m"
}

// normalizeFlinkDeploymentMemoryConfiguration makes the relationship between
// resource.memory, process memory, total Flink memory, metaspace, and JVM
// overhead explicit. The local 1Gi/1.25Gi profile reserves 256m overhead,
// which leaves 512m/768m of usable Flink memory. Larger process resources
// retain their full size and use the normal 10% overhead fraction, bounded by
// Flink's default [192m, 1024m] range.
func normalizeFlinkDeploymentMemoryConfiguration(input string, resources domain.ResourceSpec) string {
	resources = normalizeFlinkRuntimeResources(resources)
	input = ensureFlinkConfigurationBlock(input)
	jobManagerProcess := renderResourceMemory(resources.JobManagerMemory)
	taskManagerProcess := renderResourceMemory(resources.TaskManagerMemory)
	entries := map[string]string{
		"jobmanager.memory.flink.size":             `"` + flinkMemoryForProcess(jobManagerProcess) + `"`,
		"jobmanager.memory.process.size":           `"` + jobManagerProcess + `"`,
		"jobmanager.memory.jvm-metaspace.size":     `"` + strconv.Itoa(flinkJVMMetaspaceMB) + `m"`,
		"jobmanager.memory.jvm-overhead.fraction":  `"` + flinkJVMOverheadFractionValue + `"`,
		"jobmanager.memory.jvm-overhead.min":       `"` + flinkJVMOverheadMin + `"`,
		"jobmanager.memory.jvm-overhead.max":       `"` + flinkJVMOverheadMax + `"`,
		"taskmanager.memory.flink.size":            `"` + flinkMemoryForProcess(taskManagerProcess) + `"`,
		"taskmanager.memory.process.size":          `"` + taskManagerProcess + `"`,
		"taskmanager.memory.jvm-metaspace.size":    `"` + strconv.Itoa(flinkJVMMetaspaceMB) + `m"`,
		"taskmanager.memory.jvm-overhead.fraction": `"` + flinkJVMOverheadFractionValue + `"`,
		"taskmanager.memory.jvm-overhead.min":      `"` + flinkJVMOverheadMin + `"`,
		"taskmanager.memory.jvm-overhead.max":      `"` + flinkJVMOverheadMax + `"`,
	}
	for _, key := range []string{
		"jobmanager.memory.flink.size",
		"jobmanager.memory.process.size",
		"jobmanager.memory.jvm-metaspace.size",
		"jobmanager.memory.jvm-overhead.fraction",
		"jobmanager.memory.jvm-overhead.min",
		"jobmanager.memory.jvm-overhead.max",
		"taskmanager.memory.flink.size",
		"taskmanager.memory.process.size",
		"taskmanager.memory.jvm-metaspace.size",
		"taskmanager.memory.jvm-overhead.fraction",
		"taskmanager.memory.jvm-overhead.min",
		"taskmanager.memory.jvm-overhead.max",
	} {
		input = upsertFlinkConfigurationEntry(input, key, entries[key])
	}
	return input
}

func ensureFlinkConfigurationBlock(input string) string {
	for _, line := range strings.Split(input, "\n") {
		if flinkYAMLIndent(line) == 2 && strings.TrimSpace(line) == "flinkConfiguration:" {
			return input
		}
	}
	lines := strings.Split(input, "\n")
	for index, line := range lines {
		if flinkYAMLIndent(line) == 2 && strings.TrimSpace(line) == "podTemplate:" {
			lines = append(lines[:index], append([]string{"  flinkConfiguration:"}, lines[index:]...)...)
			return strings.Join(lines, "\n")
		}
	}
	return strings.TrimRight(input, "\n") + "\n  flinkConfiguration:"
}

// renderFlinkDeploymentTemplate keeps the long-standing positional arguments
// used by runtime_templates, while treating resource placeholders as managed
// fields. The templates are stored as fmt-style strings, so adding resource
// placeholders directly to the argument list would shift every later image,
// path, and secret argument when an older template is still in the database.
// Resource placeholders are therefore protected before formatting and the
// four resource fields are normalized after formatting.
// renderFlinkDeploymentFormat keeps the long-standing positional arguments
// used by runtime_templates. Resource placeholders are managed separately, so
// their omissions do not affect image, path, and secret positions.
func renderFlinkDeploymentFormat(template string, resources domain.ResourceSpec, args ...any) string {
	formatArgs := append(args, flinkJobManagerCPUPlaceholder, flinkJobManagerMemoryPlaceholder, flinkTaskManagerCPUPlaceholder, flinkTaskManagerMemoryPlaceholder)
	protected := template
	if looksLikeFlinkDeploymentFormat(template) {
		protected = fmt.Sprintf(template, formatArgs...)
		if end := strings.LastIndex(protected, "%!(EXTRA "); end >= 0 {
			protected = protected[:end]
		}
	}
	protected = normalizeRenderSQLLogCommands(protected)
	protected = normalizeFetchDepsTraceCommands(protected)
	return strings.NewReplacer(
		flinkJobManagerCPUPlaceholder, renderResourceCPU(resources.JobManagerCPU),
		flinkJobManagerMemoryPlaceholder, renderResourceMemory(resources.JobManagerMemory),
		flinkTaskManagerCPUPlaceholder, renderResourceCPU(resources.TaskManagerCPU),
		flinkTaskManagerMemoryPlaceholder, renderResourceMemory(resources.TaskManagerMemory),
	).Replace(protected)
}

// looksLikeFlinkDeploymentFormat only opts in to format processing for YAML
// templates. A pasted complete deployment must remain byte-for-byte intact,
// including percent-escaped URL components.
func looksLikeFlinkDeploymentFormat(template string) bool {
	if !strings.Contains(template, "%") {
		return false
	}
	hasFormat := false
	for _, line := range strings.Split(template, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "apiVersion:") || strings.HasPrefix(trimmed, "kind:") {
			continue
		}
		if strings.Contains(trimmed, "%d") || strings.Contains(trimmed, "%q") ||
			strings.Contains(trimmed, "%v") || strings.Contains(trimmed, "%t") {
			hasFormat = true
		}
	}
	return hasFormat
}

func renderFlinkDeploymentTemplate(template string, resources domain.ResourceSpec, args ...any) string {
	return renderFlinkDeploymentTemplateWithMemoryTuning(template, resources, true, args...)
}

func renderFlinkDeploymentTemplateWithMemoryTuning(template string, resources domain.ResourceSpec, tuneMemory bool, args ...any) string {
	if tuneMemory {
		resources = normalizeFlinkRuntimeResources(resources)
	}
	// Upgrade the exact HA block emitted by the older built-in templates.
	// The Flink Operator requires a string map and cannot accept a nested map.
	template = strings.ReplaceAll(template,
		"    high-availability:\n      type: kubernetes\n      storageDir: %s\n",
		"    high-availability.type: kubernetes\n    high-availability.storageDir: %s\n")
	protected := protectFlinkDeploymentResourcePlaceholders(template)
	rendered := renderFlinkDeploymentFormat(protected, resources, args...)
	rendered = normalizeFlinkDeploymentResourceLines(rendered, resources)
	if tuneMemory {
		return normalizeFlinkDeploymentMemoryConfiguration(rendered, resources)
	}
	return rendered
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

			if state.inResource && indent <= state.resourceIndent && trimmed != "resource:" {
				state.finishResource(&output, jobManagerCPU, jobManagerMemory, taskManagerCPU, taskManagerMemory)
			}
			if state.manager != "" && indent <= state.managerIndent && trimmed != "jobManager:" && trimmed != "taskManager:" {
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

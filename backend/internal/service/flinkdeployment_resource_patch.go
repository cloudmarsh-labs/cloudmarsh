package service

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type flinkDeploymentResourceValues struct {
	JobManagerMemory  string `json:"jobManagerMemory"`
	TaskManagerMemory string `json:"taskManagerMemory"`
	JobManagerCPU     string `json:"jobManagerCpu"`
	TaskManagerCPU    string `json:"taskManagerCpu"`
	TaskSlots         string `json:"taskSlots"`
}

type flinkDeploymentResourcePatch struct {
	YAML    string
	Before  flinkDeploymentResourceValues
	After   flinkDeploymentResourceValues
	Changed bool
}

func patchFlinkDeploymentResources(input string) (flinkDeploymentResourcePatch, error) {
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(input), &root); err != nil {
		return flinkDeploymentResourcePatch{}, fmt.Errorf("解析 FlinkDeployment YAML 失败: %w", err)
	}
	doc := yamlDocumentMapping(&root)
	if doc == nil {
		return flinkDeploymentResourcePatch{}, errors.New("FlinkDeployment YAML 不是合法对象")
	}

	spec := ensureMappingChild(doc, "spec")
	jobResource := ensureMappingChild(ensureMappingChild(spec, "jobManager"), "resource")
	taskResource := ensureMappingChild(ensureMappingChild(spec, "taskManager"), "resource")
	flinkConfig := mappingChild(spec, "flinkConfiguration")

	before := flinkDeploymentResourceValues{
		JobManagerMemory:  getScalarValue(jobResource, "memory"),
		TaskManagerMemory: getScalarValue(taskResource, "memory"),
		JobManagerCPU:     getScalarValue(flinkConfig, "kubernetes.jobmanager.cpu.amount"),
		TaskManagerCPU:    getScalarValue(flinkConfig, "kubernetes.taskmanager.cpu.amount"),
		TaskSlots:         getScalarValue(flinkConfig, "taskmanager.numberOfTaskSlots"),
	}

	currentMemoryMB := parseMemoryMB(defaultString(before.TaskManagerMemory, "1024m"))
	targetMemoryMB := nextScaleMemoryMB(currentMemoryMB)
	targetMemory := before.TaskManagerMemory
	if targetMemoryMB > 0 {
		targetMemory = strconv.Itoa(targetMemoryMB) + "m"
	}
	targetSlots := nextTaskSlots(before.TaskSlots)
	memoryChanged := targetMemoryMB > 0 && strings.TrimSpace(targetMemory) != strings.TrimSpace(before.TaskManagerMemory)
	slotsChanged := strings.TrimSpace(targetSlots) != "" && strings.TrimSpace(targetSlots) != strings.TrimSpace(before.TaskSlots)
	if !memoryChanged && !slotsChanged {
		return flinkDeploymentResourcePatch{Before: before, After: before, Changed: false}, nil
	}
	if memoryChanged {
		setStringScalar(taskResource, "memory", targetMemory)
	}
	if slotsChanged {
		flinkConfig = ensureMappingChild(spec, "flinkConfiguration")
		setStringScalar(flinkConfig, "taskmanager.numberOfTaskSlots", targetSlots)
	}

	var output bytes.Buffer
	encoder := yaml.NewEncoder(&output)
	encoder.SetIndent(2)
	if err := encoder.Encode(&root); err != nil {
		_ = encoder.Close()
		return flinkDeploymentResourcePatch{}, fmt.Errorf("生成 FlinkDeployment YAML 失败: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return flinkDeploymentResourcePatch{}, fmt.Errorf("关闭 YAML encoder 失败: %w", err)
	}

	after := flinkDeploymentResourceValues{
		JobManagerMemory:  before.JobManagerMemory,
		TaskManagerMemory: targetMemory,
		JobManagerCPU:     before.JobManagerCPU,
		TaskManagerCPU:    before.TaskManagerCPU,
		TaskSlots:         defaultString(targetSlots, before.TaskSlots),
	}
	return flinkDeploymentResourcePatch{
		YAML:    strings.TrimSpace(output.String()),
		Before:  before,
		After:   after,
		Changed: true,
	}, nil
}

func nextScaleMemoryMB(current int) int {
	switch {
	case current < 2048:
		return 2048
	case current < 4096:
		return 4096
	default:
		return 0
	}
}

func nextTaskSlots(current string) string {
	slots, err := strconv.Atoi(strings.TrimSpace(strings.Trim(current, `"`)))
	if err != nil || slots < 8 {
		return "8"
	}
	return strings.TrimSpace(current)
}

func parseMemoryMB(value string) int {
	trimmed := strings.Trim(strings.ToLower(strings.TrimSpace(value)), `"`)
	if trimmed == "" {
		return 1024
	}
	multiplier := 1.0
	switch {
	case strings.HasSuffix(trimmed, "mi"):
		trimmed = strings.TrimSuffix(trimmed, "mi")
	case strings.HasSuffix(trimmed, "m"):
		trimmed = strings.TrimSuffix(trimmed, "m")
	case strings.HasSuffix(trimmed, "gi"):
		trimmed = strings.TrimSuffix(trimmed, "gi")
		multiplier = 1024
	case strings.HasSuffix(trimmed, "g"):
		trimmed = strings.TrimSuffix(trimmed, "g")
		multiplier = 1024
	}
	parsed, err := strconv.ParseFloat(strings.TrimSpace(trimmed), 64)
	if err != nil || parsed <= 0 {
		return 1024
	}
	return int(math.Round(parsed * multiplier))
}

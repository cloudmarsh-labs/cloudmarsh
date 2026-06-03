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
	flinkConfig := ensureMappingChild(spec, "flinkConfiguration")

	before := flinkDeploymentResourceValues{
		JobManagerMemory:  getScalarValue(jobResource, "memory"),
		TaskManagerMemory: getScalarValue(taskResource, "memory"),
		JobManagerCPU:     getScalarValue(flinkConfig, "kubernetes.jobmanager.cpu.amount"),
		TaskManagerCPU:    getScalarValue(flinkConfig, "kubernetes.taskmanager.cpu.amount"),
		TaskSlots:         getScalarValue(flinkConfig, "taskmanager.numberOfTaskSlots"),
	}

	currentMemoryMB := parseMemoryMB(defaultString(before.TaskManagerMemory, "1024m"))
	targetMemoryMB := nextScaleMemoryMB(currentMemoryMB)
	if targetMemoryMB == 0 {
		return flinkDeploymentResourcePatch{Before: before, After: before, Changed: false}, nil
	}

	targetMemory := strconv.Itoa(targetMemoryMB) + "m"
	jobCPU := scaleJobManagerCPU(before.JobManagerCPU, targetMemoryMB)
	taskCPU := scaleTaskManagerCPU(targetMemoryMB)

	setStringScalar(taskResource, "memory", targetMemory)
	setStringScalar(flinkConfig, "kubernetes.jobmanager.cpu.amount", jobCPU)
	setStringScalar(flinkConfig, "kubernetes.taskmanager.cpu.amount", taskCPU)
	setStringScalar(flinkConfig, "taskmanager.numberOfTaskSlots", "8")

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
		JobManagerCPU:     jobCPU,
		TaskManagerCPU:    taskCPU,
		TaskSlots:         "8",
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

func scaleJobManagerCPU(current string, targetMemoryMB int) string {
	if targetMemoryMB == 2048 {
		return "1"
	}
	if strings.TrimSpace(current) == "" {
		return "1"
	}
	return strings.TrimSpace(current)
}

func scaleTaskManagerCPU(targetMemoryMB int) string {
	return "1"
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

func yamlDocumentMapping(root *yaml.Node) *yaml.Node {
	if root == nil {
		return nil
	}
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		root = root.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return nil
	}
	return root
}

func ensureMappingChild(parent *yaml.Node, key string) *yaml.Node {
	if parent.Kind != yaml.MappingNode {
		parent.Kind = yaml.MappingNode
		parent.Tag = "!!map"
		parent.Content = nil
	}
	for index := 0; index+1 < len(parent.Content); index += 2 {
		if parent.Content[index].Value == key {
			child := parent.Content[index+1]
			if child.Kind != yaml.MappingNode {
				child.Kind = yaml.MappingNode
				child.Tag = "!!map"
				child.Value = ""
				child.Content = nil
			}
			return child
		}
	}
	keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	valueNode := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	parent.Content = append(parent.Content, keyNode, valueNode)
	return valueNode
}

func getScalarValue(parent *yaml.Node, key string) string {
	if parent == nil || parent.Kind != yaml.MappingNode {
		return ""
	}
	for index := 0; index+1 < len(parent.Content); index += 2 {
		if parent.Content[index].Value == key {
			return strings.TrimSpace(parent.Content[index+1].Value)
		}
	}
	return ""
}

func setStringScalar(parent *yaml.Node, key string, value string) {
	for index := 0; index+1 < len(parent.Content); index += 2 {
		if parent.Content[index].Value == key {
			parent.Content[index+1] = stringScalarNode(value)
			return
		}
	}
	parent.Content = append(parent.Content, stringScalarNode(key), stringScalarNode(value))
}

func stringScalarNode(value string) *yaml.Node {
	return &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!str",
		Value: value,
		Style: yaml.DoubleQuotedStyle,
	}
}

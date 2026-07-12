package service

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

const renderSQLInitContainerName = "render-sql"

type runtimeVariableEnvOverride struct {
	VariableName string
	EnvName      string
	Value        string
}

func injectFlinkDeploymentRuntimeVariableEnv(input string, variables map[string]string) (string, error) {
	overrides := runtimeVariableEnvOverrides(variables)
	if len(overrides) == 0 {
		return input, nil
	}

	var root yaml.Node
	if err := yaml.Unmarshal([]byte(input), &root); err != nil {
		return "", fmt.Errorf("解析 FlinkDeployment YAML 失败: %w", err)
	}
	doc := yamlDocumentMapping(&root)
	if doc == nil {
		return "", errors.New("FlinkDeployment YAML 不是合法对象")
	}
	if kind := getScalarValue(doc, "kind"); kind != "FlinkDeployment" {
		return "", fmt.Errorf("FlinkDeployment YAML kind 必须是 FlinkDeployment，当前是 %q", kind)
	}

	updated, err := injectRuntimeVariableEnvIntoNode(doc, overrides)
	if err != nil {
		return "", err
	}
	if updated == 0 {
		return "", errors.New("FlinkDeployment 缺少 render-sql initContainer，无法注入补数运行变量")
	}

	var output bytes.Buffer
	encoder := yaml.NewEncoder(&output)
	encoder.SetIndent(2)
	if err := encoder.Encode(&root); err != nil {
		_ = encoder.Close()
		return "", fmt.Errorf("生成 FlinkDeployment YAML 失败: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return "", fmt.Errorf("关闭 YAML encoder 失败: %w", err)
	}
	return strings.TrimSpace(output.String()), nil
}

func runtimeVariableEnvOverrides(variables map[string]string) []runtimeVariableEnvOverride {
	variables = normalizeRuntimeVariables(variables)
	candidates := []runtimeVariableEnvOverride{
		{VariableName: backfillTimeVariable, EnvName: "BACKFILL_TIME_OVERRIDE"},
		{VariableName: latestTimeVariable, EnvName: "LATEST_TIME_OVERRIDE"},
		{VariableName: lastFillTimeVariable, EnvName: "LAST_FILL_TIME_OVERRIDE"},
		{VariableName: windowStartVariable, EnvName: "WINDOW_START_OVERRIDE"},
		{VariableName: windowEndVariable, EnvName: "WINDOW_END_OVERRIDE"},
	}
	overrides := make([]runtimeVariableEnvOverride, 0, len(candidates))
	for _, candidate := range candidates {
		value := strings.TrimSpace(variables[candidate.VariableName])
		if value == "" {
			continue
		}
		candidate.Value = value
		overrides = append(overrides, candidate)
	}
	return overrides
}

func injectRuntimeVariableEnvIntoNode(node *yaml.Node, overrides []runtimeVariableEnvOverride) (int, error) {
	if node == nil {
		return 0, nil
	}
	updated := 0
	switch node.Kind {
	case yaml.DocumentNode, yaml.SequenceNode:
		for _, child := range node.Content {
			count, err := injectRuntimeVariableEnvIntoNode(child, overrides)
			if err != nil {
				return 0, err
			}
			updated += count
		}
	case yaml.MappingNode:
		for index := 0; index+1 < len(node.Content); index += 2 {
			key := node.Content[index]
			value := node.Content[index+1]
			if key.Value == "initContainers" {
				if value.Kind != yaml.SequenceNode {
					return 0, errors.New("FlinkDeployment initContainers 必须是数组")
				}
				for _, container := range value.Content {
					if getScalarValue(container, "name") != renderSQLInitContainerName {
						continue
					}
					if err := upsertRuntimeVariableContainerEnv(container, overrides); err != nil {
						return 0, err
					}
					updated++
				}
			}
			count, err := injectRuntimeVariableEnvIntoNode(value, overrides)
			if err != nil {
				return 0, err
			}
			updated += count
		}
	}
	return updated, nil
}

func upsertRuntimeVariableContainerEnv(container *yaml.Node, overrides []runtimeVariableEnvOverride) error {
	if container == nil || container.Kind != yaml.MappingNode {
		return errors.New("render-sql initContainer 配置不是合法对象")
	}
	env := mappingValueNode(container, "env")
	if env == nil {
		env = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		container.Content = append(container.Content, stringScalarNode("env"), env)
	} else if env.Kind != yaml.SequenceNode {
		return errors.New("render-sql initContainer env 必须是数组")
	}

	for _, override := range overrides {
		upsertRuntimeVariableEnvEntry(env, override.EnvName, override.Value)
	}
	return nil
}

func upsertRuntimeVariableEnvEntry(env *yaml.Node, name string, value string) {
	entries := make([]*yaml.Node, 0, len(env.Content)+1)
	found := false
	for _, entry := range env.Content {
		if getScalarValue(entry, "name") != name {
			entries = append(entries, entry)
			continue
		}
		if found {
			continue
		}
		removeMappingKey(entry, "valueFrom")
		setStringScalar(entry, "value", value)
		entries = append(entries, entry)
		found = true
	}
	if !found {
		entry := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		setStringScalar(entry, "name", name)
		setStringScalar(entry, "value", value)
		entries = append(entries, entry)
	}
	env.Content = entries
}

func mappingValueNode(parent *yaml.Node, key string) *yaml.Node {
	if parent == nil || parent.Kind != yaml.MappingNode {
		return nil
	}
	for index := 0; index+1 < len(parent.Content); index += 2 {
		if parent.Content[index].Value == key {
			return parent.Content[index+1]
		}
	}
	return nil
}

func removeMappingKey(parent *yaml.Node, key string) {
	if parent == nil || parent.Kind != yaml.MappingNode {
		return
	}
	for index := 0; index+1 < len(parent.Content); index += 2 {
		if parent.Content[index].Value != key {
			continue
		}
		parent.Content = append(parent.Content[:index], parent.Content[index+2:]...)
		return
	}
}

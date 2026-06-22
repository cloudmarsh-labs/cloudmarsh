package service

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

func patchFlinkDeploymentRestartNonce(input string, nonce int64) (string, error) {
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

	spec := ensureMappingChild(doc, "spec")
	setIntScalar(spec, "restartNonce", nonce)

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

func setIntScalar(parent *yaml.Node, key string, value int64) {
	node := &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!int",
		Value: fmt.Sprintf("%d", value),
	}
	for index := 0; index+1 < len(parent.Content); index += 2 {
		if parent.Content[index].Value == key {
			parent.Content[index+1] = node
			return
		}
	}
	parent.Content = append(parent.Content, stringScalarNode(key), node)
}

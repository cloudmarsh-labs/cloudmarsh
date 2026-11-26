package service

import (
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

func setPaimonAdapterJobRunner(deployment string, jarURI string, entryClass string) (string, error) {
	jarURI = strings.TrimSpace(jarURI)
	entryClass = strings.TrimSpace(entryClass)
	if jarURI == "" || entryClass == "" {
		return "", errors.New("Paimon adapter runner jar and entry class are required")
	}
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(deployment), &document); err != nil {
		return "", fmt.Errorf("parse FlinkDeployment YAML: %w", err)
	}
	doc := yamlDocumentMapping(&document)
	spec := mappingChild(doc, "spec")
	job := mappingChild(spec, "job")
	if job == nil {
		return "", errors.New("FlinkDeployment is missing job")
	}
	setStringScalar(job, "jarURI", jarURI)
	setStringScalar(job, "entryClass", entryClass)
	return marshalFlinkDeploymentYAML(&document)
}

func setPaimonAdapterJobArgs(deployment string) (string, error) {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(deployment), &document); err != nil {
		return "", fmt.Errorf("parse FlinkDeployment YAML: %w", err)
	}
	doc := yamlDocumentMapping(&document)
	spec := mappingChild(doc, "spec")
	job := mappingChild(spec, "job")
	args := mappingValueNode(job, "args")
	if args == nil || args.Kind != yaml.SequenceNode {
		return "", errors.New("FlinkDeployment job args must be a YAML list")
	}
	args.Content = nil
	for _, value := range []string{"--config", "file:///etc/lakehouse/paimon-to-iceberg.yaml", "--sql", "/rendered-sql/statements.sql"} {
		args.Content = append(args.Content, plainPaimonScalarNode(value))
	}
	return marshalFlinkDeploymentYAML(&document)
}

func setPaimonAdapterJobEnv(deployment string, adapterConfig string) (string, error) {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(deployment), &document); err != nil {
		return "", fmt.Errorf("parse FlinkDeployment YAML: %w", err)
	}
	doc := yamlDocumentMapping(&document)
	spec := mappingChild(doc, "spec")
	job := mappingChild(spec, "job")
	if job == nil {
		return "", errors.New("FlinkDeployment is missing job")
	}
	env := mappingValueNode(job, "env")
	if env == nil {
		env = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		job.Content = append(job.Content, plainPaimonScalarNode("env"), env)
	}
	if env.Kind != yaml.SequenceNode {
		return "", errors.New("FlinkDeployment job env must be a YAML list")
	}
	replaced := false
	for index, entry := range env.Content {
		if getScalarValue(entry, "name") == "PAIMON_TO_ICEBERG_CONFIG" {
			removeMappingKey(entry, "valueFrom")
			setStringScalar(entry, "value", adapterConfig)
			env.Content[index] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		entry := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		entry.Content = append(entry.Content,
			plainPaimonScalarNode("name"), plainPaimonScalarNode("PAIMON_TO_ICEBERG_CONFIG"),
			plainPaimonScalarNode("value"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: adapterConfig, Style: yaml.LiteralStyle},
		)
		env.Content = append(env.Content, entry)
	}
	return marshalFlinkDeploymentYAML(&document)
}

func plainPaimonScalarNode(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

func marshalFlinkDeploymentYAML(document *yaml.Node) (string, error) {
	output, err := yaml.Marshal(document)
	if err != nil {
		return "", fmt.Errorf("marshal FlinkDeployment YAML: %w", err)
	}
	return string(output), nil
}

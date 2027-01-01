package service

import (
	"errors"
	"strings"

	"gopkg.in/yaml.v3"

	"lakehouse-platform/backend/internal/domain"
)

const (
	legacyCDCJobJarURI = "local:///opt/flink/lib/flink-cdc-dist.jar"
	cdcJobJarURI       = "file:///opt/flink/lib/flink-cdc-dist.jar"
)

// validateCDCYAMLArtifacts validates the final CDC YAML artifacts immediately
// before they are saved or released. Reading old previews and resetting jobs
// intentionally bypass this check so operators can inspect and repair them.
func validateCDCYAMLArtifacts(job domain.SyncJob, preview domain.ArtifactPreview) error {
	if !isCDCYAMLJob(job) {
		return nil
	}
	if err := validateCDCYAMLFlinkDeploymentYAML(preview.FlinkDeploymentYAML); err != nil {
		return err
	}
	return validateCDCYAMLPipelineYAML(preview.SQL)
}

func validateCDCYAMLFlinkDeploymentYAML(content string) error {
	if strings.TrimSpace(content) == "" {
		return errors.New("CDC YAML 的 FlinkDeployment YAML 不能为空")
	}
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(content), &document); err != nil {
		return errors.New("CDC YAML 的 FlinkDeployment 不是有效的 YAML")
	}
	doc := yamlDocumentMapping(&document)
	if doc == nil {
		return errors.New("CDC YAML 的 FlinkDeployment 必须是 YAML 映射")
	}
	spec := mappingChild(doc, "spec")
	job := mappingChild(spec, "job")
	if job == nil {
		return nil
	}
	if getScalarValue(job, "jarURI") == legacyCDCJobJarURI {
		return errors.New("CDC YAML 的 FlinkDeployment 中 spec.job.jarURI 不能使用 local:///opt/flink/lib/flink-cdc-dist.jar，请改为 file:///opt/flink/lib/flink-cdc-dist.jar")
	}
	return nil
}

func validateCDCYAMLPipelineYAML(content string) error {
	if strings.TrimSpace(content) == "" {
		return nil
	}
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(content), &document); err != nil {
		return errors.New("CDC YAML 的 pipeline.yaml 不是有效的 YAML")
	}
	doc := yamlDocumentMapping(&document)
	if doc == nil {
		return nil
	}
	sink := yamlMappingValueNode(doc, "sink")
	if sink == nil {
		return nil
	}
	sinks := make([]*yaml.Node, 0, 1)
	switch sink.Kind {
	case yaml.MappingNode:
		sinks = append(sinks, sink)
	case yaml.SequenceNode:
		for _, item := range sink.Content {
			if item.Kind == yaml.MappingNode {
				sinks = append(sinks, item)
			}
		}
	default:
		return nil
	}
	for _, sinkNode := range sinks {
		if !strings.EqualFold(strings.TrimSpace(getScalarValue(sinkNode, "type")), "iceberg") {
			continue
		}
		for index := 0; index+1 < len(sinkNode.Content); index += 2 {
			if sinkNode.Content[index].Value == "database" {
				return errors.New("CDC YAML 的 Iceberg sink 不能包含 sink.database，请删除 sink.database，目标库表请使用 route[].sink-table")
			}
		}
	}
	return nil
}

func yamlMappingValueNode(parent *yaml.Node, key string) *yaml.Node {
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

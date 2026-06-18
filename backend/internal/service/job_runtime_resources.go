package service

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	apimachineryyaml "k8s.io/apimachinery/pkg/util/yaml"

	"lakehouse-platform/backend/internal/domain"
)

func newJobRuntimeName(jobID string) string {
	idPart := strings.TrimPrefix(k8sName(jobID), "job-")
	if idPart == "" || idPart == "lakehouse-job" {
		idPart = shortK8sSuffix(jobID)
	}
	return k8sJoinedName("sync", idPart, 40)
}

func (s *ArtifactTemplateService) resourceBaseName(job domain.SyncJob) string {
	runtimeName := strings.TrimSpace(job.RuntimeName)
	if runtimeName != "" {
		return trimK8sToken(k8sName(runtimeName), 40)
	}

	namePart := trimK8sToken(k8sName(job.Name), 28)
	if namePart == "" {
		namePart = "lakehouse-job"
	}
	suffix := shortK8sSuffix(job.ID)
	return k8sJoinedName(namePart, suffix, 40)
}

func (s *ArtifactTemplateService) ValidateRuntimeArtifactNames(job domain.SyncJob, flinkDeploymentYAML string, cronJobYAML string) error {
	resources := s.ResourceRefs(job)
	if err := validateManifestKindName(flinkDeploymentYAML, "FlinkDeployment", resources.FlinkDeploymentName); err != nil {
		return err
	}
	if shouldUseCronJobOverride(cronJobYAML) {
		if err := validateManifestKindName(cronJobYAML, "CronJob", resources.CronJobName); err != nil {
			return err
		}
	}
	return nil
}

func validateManifestKindName(manifest string, kind string, expectedName string) error {
	trimmed := strings.TrimSpace(manifest)
	if trimmed == "" {
		return nil
	}

	decoder := apimachineryyaml.NewYAMLOrJSONDecoder(bytes.NewBufferString(trimmed), 4096)
	found := false
	for {
		var item map[string]any
		if err := decoder.Decode(&item); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return fmt.Errorf("解析 %s YAML 失败: %w", kind, err)
		}
		if len(item) == 0 {
			continue
		}

		obj := &unstructured.Unstructured{Object: item}
		if obj.GetKind() != kind {
			continue
		}
		found = true
		actualName := strings.TrimSpace(obj.GetName())
		if actualName != expectedName {
			return fmt.Errorf("%s.metadata.name 必须是 %q，当前是 %q；运行资源名由平台固定管理，请不要修改 metadata.name", kind, expectedName, actualName)
		}
	}

	if !found {
		return fmt.Errorf("%s YAML 缺少 kind: %s", kind, kind)
	}
	return nil
}

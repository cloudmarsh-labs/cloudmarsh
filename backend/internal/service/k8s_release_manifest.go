package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	apimachineryyaml "k8s.io/apimachinery/pkg/util/yaml"
	"lakehouse-platform/backend/internal/domain"
)

func (s *KubernetesReleaseService) applyManifest(ctx context.Context, manifest string) error {
	decoder := apimachineryyaml.NewYAMLOrJSONDecoder(bytes.NewBufferString(manifest), 4096)
	for {
		var item map[string]any
		if err := decoder.Decode(&item); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if len(item) == 0 {
			continue
		}

		obj := &unstructured.Unstructured{Object: item}
		if obj.GetNamespace() == "" {
			obj.SetNamespace(s.namespace)
		}

		gvr, err := gvrFor(obj.GroupVersionKind())
		if err != nil {
			return err
		}

		resource := s.client.Resource(gvr).Namespace(obj.GetNamespace())
		existing, err := resource.Get(ctx, obj.GetName(), metav1.GetOptions{})
		if k8serrors.IsNotFound(err) {
			if _, err := resource.Create(ctx, obj, metav1.CreateOptions{}); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}

		obj.SetResourceVersion(existing.GetResourceVersion())
		if _, err := resource.Update(ctx, obj, metav1.UpdateOptions{}); err != nil {
			return err
		}
	}
}

func (s *KubernetesReleaseService) deleteIfExists(
	ctx context.Context,
	gvr schema.GroupVersionResource,
	namespace string,
	name string,
) error {
	if strings.TrimSpace(name) == "" {
		return nil
	}

	resource := s.client.Resource(gvr).Namespace(namespace)
	err := resource.Delete(ctx, name, metav1.DeleteOptions{})
	if err != nil && !k8serrors.IsNotFound(err) {
		return err
	}
	return nil
}

func (s *KubernetesReleaseService) resourceExists(
	ctx context.Context,
	gvr schema.GroupVersionResource,
	namespace string,
	name string,
) (bool, error) {
	if strings.TrimSpace(name) == "" {
		return false, nil
	}

	_, err := s.client.Resource(gvr).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if err == nil {
		return true, nil
	}
	if k8serrors.IsNotFound(err) {
		return false, nil
	}
	return false, err
}

func (s *KubernetesReleaseService) waitForReplaceableResources(
	ctx context.Context,
	resources domain.ArtifactResources,
	timeout time.Duration,
) error {
	namespace := resources.Namespace
	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}

	targets := []struct {
		label string
		gvr   schema.GroupVersionResource
		name  string
	}{
		{
			label: "flinkdeployment",
			gvr:   schema.GroupVersionResource{Group: "flink.apache.org", Version: "v1beta1", Resource: "flinkdeployments"},
			name:  resources.FlinkDeploymentName,
		},
		{
			label: "configmap",
			gvr:   schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"},
			name:  resources.ConfigMapName,
		},
		{
			label: "cronjob",
			gvr:   schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "cronjobs"},
			name:  resources.CronJobName,
		},
	}

	deadline := time.Now().Add(timeout)
	for {
		pending := make([]string, 0, len(targets))
		for _, target := range targets {
			exists, err := s.resourceExists(ctx, target.gvr, namespace, target.name)
			if err != nil {
				return fmt.Errorf("check deleting %s: %w", target.label, err)
			}
			if exists {
				pending = append(pending, target.label)
			}
		}
		if len(pending) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("旧 Kubernetes 资源仍在删除中，请稍后重试: %s", strings.Join(pending, ", "))
		}

		timer := time.NewTimer(300 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *KubernetesReleaseService) deleteLabeledResources(
	ctx context.Context,
	gvr schema.GroupVersionResource,
	namespace string,
	labelSelector string,
) error {
	if strings.TrimSpace(labelSelector) == "" {
		return nil
	}

	resource := s.client.Resource(gvr).Namespace(namespace)
	list, err := resource.List(ctx, metav1.ListOptions{LabelSelector: labelSelector})
	if err != nil {
		return err
	}
	for _, item := range list.Items {
		if err := resource.Delete(ctx, item.GetName(), metav1.DeleteOptions{}); err != nil && !k8serrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

func hasEnabledCronJob(value string) bool {
	trimmed := strings.TrimSpace(value)
	return trimmed != "" && !strings.HasPrefix(trimmed, "#")
}

func gvrFor(gvk schema.GroupVersionKind) (schema.GroupVersionResource, error) {
	switch {
	case gvk.Group == "" && gvk.Version == "v1" && gvk.Kind == "ConfigMap":
		return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}, nil
	case gvk.Group == "batch" && gvk.Version == "v1" && gvk.Kind == "CronJob":
		return schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "cronjobs"}, nil
	case gvk.Group == "flink.apache.org" && gvk.Version == "v1beta1" && gvk.Kind == "FlinkDeployment":
		return schema.GroupVersionResource{Group: "flink.apache.org", Version: "v1beta1", Resource: "flinkdeployments"}, nil
	default:
		return schema.GroupVersionResource{}, fmt.Errorf("unsupported resource kind: %s", gvk.String())
	}
}

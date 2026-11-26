package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	apimachineryyaml "k8s.io/apimachinery/pkg/util/yaml"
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

		if obj.GetKind() == "Secret" && s.core != nil {
			secretYAML, err := obj.MarshalJSON()
			if err != nil {
				return err
			}
			var secret corev1.Secret
			if err := json.Unmarshal(secretYAML, &secret); err != nil {
				return err
			}
			secrets := s.core.CoreV1().Secrets(obj.GetNamespace())
			existing, err := secrets.Get(ctx, obj.GetName(), metav1.GetOptions{})
			if k8serrors.IsNotFound(err) {
				if _, err := secrets.Create(ctx, &secret, metav1.CreateOptions{}); err != nil {
					return err
				}
				continue
			}
			if err != nil {
				return err
			}
			// This Secret is also writable by namespace users outside the
			// platform. Preserve their labels/annotations and server-managed
			// metadata when refreshing the platform-owned connection fields.
			secret.ResourceVersion = existing.ResourceVersion
			secret.CreationTimestamp = existing.CreationTimestamp
			secret.UID = existing.UID
			if secret.Labels == nil {
				secret.Labels = existing.Labels
			}
			if secret.Annotations == nil {
				secret.Annotations = existing.Annotations
			}
			if _, err := secrets.Update(ctx, &secret, metav1.UpdateOptions{}); err != nil {
				return err
			}
			continue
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
		// Creation time belongs to the existing object and is used by the
		// Doris scheduler to distinguish an unreleased update from an idle
		// deployment. Preserve it when a preview manifest is re-applied.
		obj.SetCreationTimestamp(existing.GetCreationTimestamp())
		obj.SetUID(existing.GetUID())
		if annotations := existing.GetAnnotations(); len(annotations) > 0 {
			merged := obj.GetAnnotations()
			if merged == nil {
				merged = make(map[string]string, len(annotations))
			}
			for key, value := range annotations {
				if _, exists := merged[key]; !exists {
					merged[key] = value
				}
			}
			obj.SetAnnotations(merged)
		}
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

func hasCronJobManifest(value string) bool {
	trimmed := strings.TrimSpace(value)
	return trimmed != "" && !strings.HasPrefix(trimmed, "#")
}

func gvrFor(gvk schema.GroupVersionKind) (schema.GroupVersionResource, error) {
	switch {
	case gvk.Group == "" && gvk.Version == "v1" && gvk.Kind == "ConfigMap":
		return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}, nil
	case gvk.Group == "" && gvk.Version == "v1" && gvk.Kind == "Secret":
		return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "secrets"}, nil
	case gvk.Group == "batch" && gvk.Version == "v1" && gvk.Kind == "CronJob":
		return schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "cronjobs"}, nil
	case gvk.Group == "flink.apache.org" && gvk.Version == "v1beta1" && gvk.Kind == "FlinkDeployment":
		return schema.GroupVersionResource{Group: "flink.apache.org", Version: "v1beta1", Resource: "flinkdeployments"}, nil
	default:
		return schema.GroupVersionResource{}, fmt.Errorf("unsupported resource kind: %s", gvk.String())
	}
}

package service

import (
	"context"
	"fmt"
	"strings"

	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var flinkDeploymentResource = schema.GroupVersionResource{
	Group:    "flink.apache.org",
	Version:  "v1beta1",
	Resource: "flinkdeployments",
}

func (s *KubernetesReleaseService) FlinkDeploymentExists(
	ctx context.Context,
	namespace string,
	name string,
) (bool, error) {
	if s == nil {
		return false, nil
	}
	if s.initErr != nil {
		return false, fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}
	if s.client == nil {
		return false, fmt.Errorf("kubernetes dynamic client is not initialized")
	}
	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return false, nil
	}

	_, err := s.client.Resource(flinkDeploymentResource).
		Namespace(namespace).
		Get(ctx, name, metav1.GetOptions{})
	if err == nil {
		return true, nil
	}
	if k8serrors.IsNotFound(err) {
		return false, nil
	}
	return false, err
}

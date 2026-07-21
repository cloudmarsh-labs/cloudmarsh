package service

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	apimachineryyaml "k8s.io/apimachinery/pkg/util/yaml"
)

func TestPatchFlinkDeploymentRestartNonce(t *testing.T) {
	input := `apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: sync-demo
spec:
  image: flink:1.20
  restartNonce: 1
`

	patched, err := patchFlinkDeploymentRestartNonce(input, 1781760000123)
	if err != nil {
		t.Fatalf("patchFlinkDeploymentRestartNonce() error = %v", err)
	}
	if !strings.Contains(patched, "restartNonce: 1781760000123") {
		t.Fatalf("patched FlinkDeployment missing restartNonce:\n%s", patched)
	}
	if strings.Contains(patched, "\n  restartNonce: 1\n") {
		t.Fatalf("patched FlinkDeployment kept old restartNonce:\n%s", patched)
	}
}

func TestPatchFlinkDeploymentForReleaseAddsStableRuntimeIdentity(t *testing.T) {
	input := `apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: sync-demo
  annotations:
    existing: keep-me
spec:
  image: flink:1.20
  restartNonce: 1
`
	releaseID := "rel-1781760000123456789"
	expectedNonce := flinkDeploymentReleaseNonce(releaseID)

	patched, err := patchFlinkDeploymentForRelease(input, releaseID)
	if err != nil {
		t.Fatalf("patchFlinkDeploymentForRelease() error = %v", err)
	}

	assertYAMLScalar(t, patched, releaseID, "metadata", "annotations", managedRunReleaseIDAnnotation)
	assertYAMLScalar(t, patched, "keep-me", "metadata", "annotations", "existing")
	assertYAMLScalar(t, patched, fmt.Sprintf("%d", expectedNonce), "spec", "restartNonce")

	second, err := patchFlinkDeploymentForRelease(input, releaseID)
	if err != nil {
		t.Fatalf("second patchFlinkDeploymentForRelease() error = %v", err)
	}
	assertYAMLScalar(t, second, fmt.Sprintf("%d", expectedNonce), "spec", "restartNonce")

	var manifest map[string]any
	decoder := apimachineryyaml.NewYAMLOrJSONDecoder(bytes.NewBufferString(patched), 4096)
	if err := decoder.Decode(&manifest); err != nil {
		t.Fatalf("decode patched manifest: %v", err)
	}
	if nonce, ok := nestedInt64Value(manifest, "spec", "restartNonce"); !ok || nonce != expectedNonce {
		t.Fatalf("decoded restartNonce = %d, %t, want exact release nonce", nonce, ok)
	}
}

func TestFlinkDeploymentReleaseNonceIsStableAndJSONSafe(t *testing.T) {
	first := flinkDeploymentReleaseNonce("release-alpha")
	second := flinkDeploymentReleaseNonce("release-alpha")
	if first <= 0 || first > 1<<53-1 || first != second {
		t.Fatalf("flinkDeploymentReleaseNonce() = %d and %d, want stable JSON-safe positive nonce", first, second)
	}
}

package service

import (
	"strings"
	"testing"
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

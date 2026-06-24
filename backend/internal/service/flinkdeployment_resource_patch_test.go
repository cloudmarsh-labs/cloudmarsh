package service

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestPatchFlinkDeploymentResourcesScalesFirstStep(t *testing.T) {
	patch, err := patchFlinkDeploymentResources(sampleScaleFlinkDeployment("1024m", "1024m", "0.5", "0.5", "1"))
	if err != nil {
		t.Fatalf("patchFlinkDeploymentResources() error = %v", err)
	}
	if !patch.Changed {
		t.Fatalf("patch should be changed")
	}
	if patch.After.JobManagerMemory != "1024m" || patch.After.TaskManagerMemory != "2048m" {
		t.Fatalf("memory = %#v, want job memory unchanged and task memory 2048m", patch.After)
	}
	if patch.After.JobManagerCPU != "0.5" || patch.After.TaskManagerCPU != "0.5" || patch.After.TaskSlots != "8" {
		t.Fatalf("resource config = %#v, want cpu unchanged and slots 8", patch.After)
	}
	assertYAMLScalar(t, patch.YAML, "1024m", "spec", "jobManager", "resource", "memory")
	assertYAMLScalar(t, patch.YAML, "0.1", "spec", "jobManager", "resource", "cpu")
	assertYAMLScalar(t, patch.YAML, "1", "spec", "taskManager", "replicas")
	assertYAMLScalar(t, patch.YAML, "2048m", "spec", "taskManager", "resource", "memory")
	assertYAMLScalar(t, patch.YAML, "0.2", "spec", "taskManager", "resource", "cpu")
	assertYAMLScalar(t, patch.YAML, "0.5", "spec", "flinkConfiguration", "kubernetes.jobmanager.cpu.amount")
	assertYAMLScalar(t, patch.YAML, "0.5", "spec", "flinkConfiguration", "kubernetes.taskmanager.cpu.amount")
	assertYAMLScalar(t, patch.YAML, "8", "spec", "flinkConfiguration", "taskmanager.numberOfTaskSlots")
}

func TestPatchFlinkDeploymentResourcesScalesSecondStep(t *testing.T) {
	patch, err := patchFlinkDeploymentResources(sampleScaleFlinkDeployment("2048m", "2048m", "1", "1", "8"))
	if err != nil {
		t.Fatalf("patchFlinkDeploymentResources() error = %v", err)
	}
	if patch.After.JobManagerMemory != "2048m" || patch.After.TaskManagerMemory != "4096m" {
		t.Fatalf("memory = %#v, want job memory unchanged and task memory 4096m", patch.After)
	}
	if patch.After.JobManagerCPU != "1" || patch.After.TaskManagerCPU != "1" || patch.After.TaskSlots != "8" {
		t.Fatalf("resource config = %#v, want cpu unchanged, slots 8", patch.After)
	}
	assertYAMLScalar(t, patch.YAML, "2048m", "spec", "jobManager", "resource", "memory")
	assertYAMLScalar(t, patch.YAML, "4096m", "spec", "taskManager", "resource", "memory")
	assertYAMLScalar(t, patch.YAML, "1", "spec", "flinkConfiguration", "kubernetes.jobmanager.cpu.amount")
	assertYAMLScalar(t, patch.YAML, "1", "spec", "flinkConfiguration", "kubernetes.taskmanager.cpu.amount")
}

func TestPatchFlinkDeploymentResourcesStopsAtLimit(t *testing.T) {
	patch, err := patchFlinkDeploymentResources(sampleScaleFlinkDeployment("4096m", "4096m", "1", "2", "8"))
	if err != nil {
		t.Fatalf("patchFlinkDeploymentResources() error = %v", err)
	}
	if patch.Changed {
		t.Fatalf("patch should not change resources above limit")
	}
}

func TestPatchFlinkDeploymentResourcesRaisesSlotsEvenAtMemoryLimit(t *testing.T) {
	patch, err := patchFlinkDeploymentResources(sampleScaleFlinkDeployment("4096m", "4096m", "2", "3", "4"))
	if err != nil {
		t.Fatalf("patchFlinkDeploymentResources() error = %v", err)
	}
	if !patch.Changed {
		t.Fatalf("patch should change slots even when memory is at limit")
	}
	if patch.After.TaskManagerMemory != "4096m" || patch.After.JobManagerCPU != "2" || patch.After.TaskManagerCPU != "3" || patch.After.TaskSlots != "8" {
		t.Fatalf("resource config = %#v, want only slots raised", patch.After)
	}
	assertYAMLScalar(t, patch.YAML, "4096m", "spec", "taskManager", "resource", "memory")
	assertYAMLScalar(t, patch.YAML, "2", "spec", "flinkConfiguration", "kubernetes.jobmanager.cpu.amount")
	assertYAMLScalar(t, patch.YAML, "3", "spec", "flinkConfiguration", "kubernetes.taskmanager.cpu.amount")
	assertYAMLScalar(t, patch.YAML, "8", "spec", "flinkConfiguration", "taskmanager.numberOfTaskSlots")
}

func TestPatchFlinkDeploymentResourcesDoesNotLowerSlots(t *testing.T) {
	patch, err := patchFlinkDeploymentResources(sampleScaleFlinkDeployment("4096m", "4096m", "2", "3", "16"))
	if err != nil {
		t.Fatalf("patchFlinkDeploymentResources() error = %v", err)
	}
	if patch.Changed {
		t.Fatalf("patch should not lower slots or change memory above limit")
	}
}

func TestPatchFlinkDeploymentResourcesDoesNotAddCPUConfiguration(t *testing.T) {
	patch, err := patchFlinkDeploymentResources(`apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: sample
spec:
  jobManager:
    resource:
      cpu: 0.1
      memory: "1024m"
  taskManager:
    replicas: 1
    resource:
      cpu: 0.2
      memory: "1024m"
`)
	if err != nil {
		t.Fatalf("patchFlinkDeploymentResources() error = %v", err)
	}
	if !patch.Changed {
		t.Fatalf("patch should change task memory and slots")
	}
	assertYAMLScalar(t, patch.YAML, "2048m", "spec", "taskManager", "resource", "memory")
	assertYAMLScalar(t, patch.YAML, "0.1", "spec", "jobManager", "resource", "cpu")
	assertYAMLScalar(t, patch.YAML, "0.2", "spec", "taskManager", "resource", "cpu")
	assertYAMLScalar(t, patch.YAML, "1", "spec", "taskManager", "replicas")
	assertYAMLScalar(t, patch.YAML, "", "spec", "flinkConfiguration", "kubernetes.jobmanager.cpu.amount")
	assertYAMLScalar(t, patch.YAML, "", "spec", "flinkConfiguration", "kubernetes.taskmanager.cpu.amount")
	assertYAMLScalar(t, patch.YAML, "8", "spec", "flinkConfiguration", "taskmanager.numberOfTaskSlots")
}

func sampleScaleFlinkDeployment(jobMemory string, taskMemory string, jobCPU string, taskCPU string, slots string) string {
	return `apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: sample
spec:
  jobManager:
    resource:
      cpu: 0.1
      memory: "` + jobMemory + `"
  taskManager:
    replicas: 1
    resource:
      cpu: 0.2
      memory: "` + taskMemory + `"
  flinkConfiguration:
    kubernetes.jobmanager.cpu.amount: "` + jobCPU + `"
    kubernetes.taskmanager.cpu.amount: "` + taskCPU + `"
    taskmanager.numberOfTaskSlots: "` + slots + `"
`
}

func assertYAMLScalar(t *testing.T, value string, expected string, path ...string) {
	t.Helper()
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(value), &root); err != nil {
		t.Fatalf("parse yaml: %v\n%s", err, value)
	}
	node := yamlDocumentMapping(&root)
	for _, key := range path {
		node = childByKey(node, key)
		if node == nil {
			if expected == "" {
				return
			}
			t.Fatalf("missing yaml path %s in:\n%s", strings.Join(path, "."), value)
		}
	}
	got := strings.TrimSpace(node.Value)
	if got != expected {
		t.Fatalf("yaml path %s = %q, want %q\n%s", strings.Join(path, "."), got, expected, value)
	}
}

func childByKey(parent *yaml.Node, key string) *yaml.Node {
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

func assertContainsAll(t *testing.T, value string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(value, part) {
			t.Fatalf("expected output to contain %q:\n%s", part, value)
		}
	}
}

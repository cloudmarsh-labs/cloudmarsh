package service

import (
	"strings"
	"testing"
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
	if patch.After.JobManagerCPU != "1" || patch.After.TaskManagerCPU != "1" || patch.After.TaskSlots != "8" {
		t.Fatalf("resource config = %#v, want cpu 1/1 slots 8", patch.After)
	}
	assertContainsAll(t, patch.YAML,
		`memory: "1024m"`,
		`memory: "2048m"`,
		`kubernetes.jobmanager.cpu.amount: "1"`,
		`kubernetes.taskmanager.cpu.amount: "1"`,
		`taskmanager.numberOfTaskSlots: "8"`,
	)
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
		t.Fatalf("resource config = %#v, want job cpu unchanged, task cpu 1, slots 8", patch.After)
	}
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

func sampleScaleFlinkDeployment(jobMemory string, taskMemory string, jobCPU string, taskCPU string, slots string) string {
	return `apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: sample
spec:
  jobManager:
    resource:
      memory: "` + jobMemory + `"
  taskManager:
    resource:
      memory: "` + taskMemory + `"
  flinkConfiguration:
    kubernetes.jobmanager.cpu.amount: "` + jobCPU + `"
    kubernetes.taskmanager.cpu.amount: "` + taskCPU + `"
    taskmanager.numberOfTaskSlots: "` + slots + `"
`
}

func assertContainsAll(t *testing.T, value string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(value, part) {
			t.Fatalf("expected output to contain %q:\n%s", part, value)
		}
	}
}

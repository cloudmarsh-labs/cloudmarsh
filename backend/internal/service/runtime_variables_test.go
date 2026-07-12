package service

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestInjectFlinkDeploymentRuntimeVariableEnvPreservesExistingEnv(t *testing.T) {
	input := `apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: sync-job
spec:
  podTemplate:
    spec:
      initContainers:
        - name: render-sql
          image: busybox
          env:
            - name: TZ
              value: CST-8
            - name: CUSTOM_ENV
              value: keep-me
            - name: BACKFILL_TIME_OVERRIDE
              valueFrom:
                fieldRef:
                  fieldPath: metadata.name
            - name: BACKFILL_TIME_OVERRIDE
              value: duplicate
        - name: fetch-deps
          image: busybox
          env:
            - name: FETCH_ENV
              value: keep-fetch
`

	patched, err := injectFlinkDeploymentRuntimeVariableEnv(input, map[string]string{
		backfillTimeVariable: "2026-06-20 00:00:00",
		latestTimeVariable:   "2026-07-12 18:30:00",
		lastFillTimeVariable: "2026-06-19 00:00:00",
		windowStartVariable:  "2026-06-20 00:00:00",
		windowEndVariable:    "2026-06-21 00:00:00",
	})
	if err != nil {
		t.Fatal(err)
	}

	containers := renderSQLInitContainers(t, patched)
	if len(containers) != 1 {
		t.Fatalf("render-sql containers = %d, want 1", len(containers))
	}
	env := mappingValueNode(containers[0], "env")
	want := map[string]string{
		"TZ":                      "CST-8",
		"CUSTOM_ENV":              "keep-me",
		"BACKFILL_TIME_OVERRIDE":  "2026-06-20 00:00:00",
		"LATEST_TIME_OVERRIDE":    "2026-07-12 18:30:00",
		"LAST_FILL_TIME_OVERRIDE": "2026-06-19 00:00:00",
		"WINDOW_START_OVERRIDE":   "2026-06-20 00:00:00",
		"WINDOW_END_OVERRIDE":     "2026-06-21 00:00:00",
	}
	counts := map[string]int{}
	for _, entry := range env.Content {
		name := getScalarValue(entry, "name")
		counts[name]++
		if expected, ok := want[name]; ok && getScalarValue(entry, "value") != expected {
			t.Fatalf("env %s = %q, want %q", name, getScalarValue(entry, "value"), expected)
		}
		if name == "BACKFILL_TIME_OVERRIDE" && mappingValueNode(entry, "valueFrom") != nil {
			t.Fatal("BACKFILL_TIME_OVERRIDE still contains valueFrom")
		}
	}
	for name := range want {
		if counts[name] != 1 {
			t.Fatalf("env %s count = %d, want 1", name, counts[name])
		}
	}
	if !strings.Contains(patched, "FETCH_ENV") || !strings.Contains(patched, "keep-fetch") {
		t.Fatal("unrelated initContainer env was changed")
	}
}

func TestInjectFlinkDeploymentRuntimeVariableEnvUpdatesEveryRenderSQLContainer(t *testing.T) {
	input := `apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
spec:
  jobManager:
    podTemplate:
      spec:
        initContainers:
          - name: render-sql
            image: busybox
  taskManager:
    podTemplate:
      spec:
        initContainers:
          - name: render-sql
            image: busybox
`
	patched, err := injectFlinkDeploymentRuntimeVariableEnv(input, map[string]string{
		backfillTimeVariable: "2026-06-20 00:00:00",
	})
	if err != nil {
		t.Fatal(err)
	}
	containers := renderSQLInitContainers(t, patched)
	if len(containers) != 2 {
		t.Fatalf("render-sql containers = %d, want 2", len(containers))
	}
	for _, container := range containers {
		env := mappingValueNode(container, "env")
		if env == nil || len(env.Content) != 1 {
			t.Fatalf("render-sql env = %#v, want one override", env)
		}
		if getScalarValue(env.Content[0], "name") != "BACKFILL_TIME_OVERRIDE" ||
			getScalarValue(env.Content[0], "value") != "2026-06-20 00:00:00" {
			t.Fatalf("unexpected runtime env: %#v", env.Content[0])
		}
	}
}

func TestInjectFlinkDeploymentRuntimeVariableEnvRequiresRenderSQL(t *testing.T) {
	_, err := injectFlinkDeploymentRuntimeVariableEnv(`apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
spec:
  podTemplate:
    spec:
      initContainers:
        - name: fetch-deps
          image: busybox
`, map[string]string{backfillTimeVariable: "2026-06-20 00:00:00"})
	if err == nil || !strings.Contains(err.Error(), "render-sql") {
		t.Fatalf("error = %v, want missing render-sql error", err)
	}
}

func TestInjectFlinkDeploymentRuntimeVariableEnvLeavesYAMLUntouchedWithoutOverrides(t *testing.T) {
	input := "kind: FlinkDeployment\n"
	patched, err := injectFlinkDeploymentRuntimeVariableEnv(input, nil)
	if err != nil {
		t.Fatal(err)
	}
	if patched != input {
		t.Fatalf("patched YAML = %q, want input unchanged", patched)
	}
}

func renderSQLInitContainers(t *testing.T, input string) []*yaml.Node {
	t.Helper()
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(input), &root); err != nil {
		t.Fatal(err)
	}
	containers := []*yaml.Node{}
	collectRenderSQLInitContainers(&root, &containers)
	return containers
}

func collectRenderSQLInitContainers(node *yaml.Node, result *[]*yaml.Node) {
	if node == nil {
		return
	}
	if node.Kind == yaml.MappingNode {
		for index := 0; index+1 < len(node.Content); index += 2 {
			value := node.Content[index+1]
			if node.Content[index].Value == "initContainers" && value.Kind == yaml.SequenceNode {
				for _, container := range value.Content {
					if getScalarValue(container, "name") == renderSQLInitContainerName {
						*result = append(*result, container)
					}
				}
			}
			collectRenderSQLInitContainers(value, result)
		}
		return
	}
	for _, child := range node.Content {
		collectRenderSQLInitContainers(child, result)
	}
}

package service

import (
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"lakehouse-platform/backend/internal/domain"
)

// Apply form changes to a saved deployment without replacing hand-tuned fields.
func updateFlinkOverrideResources(content string, before, after domain.ResourceSpec) string {
	before = normalizeFlinkRuntimeResources(before)
	after = normalizeFlinkRuntimeResources(after)
	if strings.TrimSpace(content) == "" || before == after {
		return content
	}
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(content), &root); err != nil {
		return content
	}
	spec := mappingChild(yamlDocumentMapping(&root), "spec")
	if spec == nil {
		return content
	}
	flinkConfig := mappingChild(spec, "flinkConfiguration")
	for _, manager := range []struct {
		apiKey, configKey, beforeCPU, afterCPU, beforeMemory, afterMemory string
	}{
		{"jobManager", "jobmanager", before.JobManagerCPU, after.JobManagerCPU, before.JobManagerMemory, after.JobManagerMemory},
		{"taskManager", "taskmanager", before.TaskManagerCPU, after.TaskManagerCPU, before.TaskManagerMemory, after.TaskManagerMemory},
	} {
		cpu := renderResourceCPU(manager.afterCPU)
		memory := renderResourceMemory(manager.afterMemory)
		if cpu != renderResourceCPU(manager.beforeCPU) {
			resource := ensureMappingChild(ensureMappingChild(spec, manager.apiKey), "resource")
			setStringScalar(resource, "cpu", cpu)
			for i := 0; i+1 < len(resource.Content); i += 2 {
				if resource.Content[i].Value == "cpu" {
					value, _ := strconv.ParseFloat(cpu, 64)
					_ = resource.Content[i+1].Encode(value)
					break
				}
			}
			key := "kubernetes." + manager.configKey + ".cpu.amount"
			if getScalarValue(flinkConfig, key) != "" {
				setStringScalar(flinkConfig, key, cpu)
			}
		}
		if memory != renderResourceMemory(manager.beforeMemory) {
			resource := ensureMappingChild(ensureMappingChild(spec, manager.apiKey), "resource")
			setStringScalar(resource, "memory", memory)
			for _, entry := range []struct{ key, value string }{
				{manager.configKey + ".memory.process.size", memory},
				{manager.configKey + ".memory.flink.size", flinkMemoryForProcess(memory)},
			} {
				if getScalarValue(flinkConfig, entry.key) != "" {
					setStringScalar(flinkConfig, entry.key, entry.value)
				}
			}
		}
	}
	if before.TaskManagerReplicas != after.TaskManagerReplicas {
		setIntScalar(ensureMappingChild(spec, "taskManager"), "replicas", int64(maxInt(after.TaskManagerReplicas, 1)))
	}
	if before.Parallelism != after.Parallelism {
		setIntScalar(ensureMappingChild(spec, "job"), "parallelism", int64(maxInt(after.Parallelism, 1)))
	}
	output, err := yaml.Marshal(&root)
	if err != nil {
		return content
	}
	return string(output)
}

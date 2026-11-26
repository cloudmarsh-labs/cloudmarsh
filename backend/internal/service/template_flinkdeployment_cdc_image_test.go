package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestGeneratedCDCYAMLImagePreservesRuntimeTuning(t *testing.T) {
	cfg := seedTestConfig()
	cfg.FlinkArtifactMode = "image"
	job := seedTestJob()
	job.JobType = domain.JobTypeCDCYAML
	job.CDCYAMLConfig = &domain.CDCYAMLJobConfig{CheckpointInterval: "45s"}

	for name, template := range map[string]string{
		"current": defaultCDCYAMLFlinkDeploymentYAMLTemplate(),
		"persisted": strings.Replace(
			defaultCDCYAMLFlinkDeploymentYAMLTemplate(),
			"    high-availability.type: kubernetes\n    high-availability.storageDir: %s\n",
			"    high-availability:\n      type: kubernetes\n      storageDir: %s\n",
			1,
		),
	} {
		t.Run(name, func(t *testing.T) {
			service := NewArtifactTemplateService(cfg)
			service.cdcYAMLFlinkDeploymentTemplate = template
			manifest := service.buildGeneratedFlinkDeployment(job)
			assertNoSharedRuntimeArtifacts(t, manifest)
			_, spec, configuration := decodeSeedManifest(t, manifest)
			for index := 1; index < len(configuration.Content); index += 2 {
				if value := configuration.Content[index]; value.Tag != "!!str" {
					t.Errorf("%s has YAML type %s, want string", configuration.Content[index-1].Value, value.Tag)
				}
			}
			assertSeedConfiguration(t, manifest, map[string]string{
				"execution.runtime-mode":                "STREAMING",
				"high-availability.type":                "kubernetes",
				"high-availability.storageDir":          cfg.FlinkStateRoot + "/ha/" + job.RuntimeName,
				"state.checkpoints.dir":                 cfg.FlinkStateRoot + "/checkpoints/" + job.RuntimeName,
				"execution.checkpointing.interval":      "45s",
				"restart-strategy.fixed-delay.attempts": "10",
				"restart-strategy.fixed-delay.delay":    "120s",
			})
			if got := getScalarValue(mappingChild(spec, "job"), "jarURI"); got != "file:///opt/flink/lib/flink-cdc-dist.jar" {
				t.Errorf("CDC image job JAR URI = %q", got)
			}
		})
	}
}

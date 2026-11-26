package service

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// isLegacyBatchTemplate limits automatic upgrades to untouched built-ins.
func isLegacyBatchTemplate(template string) bool {
	base := defaultFlinkDeploymentTemplate()
	if template == base || template == normalizeFlinkDeploymentFetchDepsTemplate(base) {
		return true
	}
	// Digest of the previous built-in, which was also used to seed lakehouse sync.
	const previousBuiltin = "a6a012e025810bb3f8668e71c68bc2444cb0070b7c90eff5a2e2dfb9b41c1cf4"
	return fmt.Sprintf("%x", sha256.Sum256([]byte(template))) == previousBuiltin
}

// withFlinkBatchTuning adapts the built-in SQL runtime to the production batch policy.
func withFlinkBatchTuning(template string) string {
	template = strings.NewReplacer(
		"    state.checkpoints.dir:", "    execution.checkpointing.dir:",
		"    state.savepoints.dir:", "    execution.checkpointing.savepoint-dir:",
	).Replace(template)
	template = removeFlinkConfigurationEntry(template, "kubernetes.taskmanager.cpu.amount")
	batchKeys := []struct {
		key   string
		value string
	}{
		{"kubernetes.operator.jm-deployment.shutdown-ttl", `"3 min"`},
		{"table.exec.iceberg.infer-source-parallelism", `"true"`},
		{"table.exec.iceberg.infer-source-parallelism.max", `"12"`},
		{"execution.runtime-mode", `BATCH`},
		{"parallelism.default", `"-1"`},
		{"table.exec.resource.default-parallelism", `"-1"`},
		{"kubernetes.jobmanager.cpu.limit-factor", `"20"`},
		{"kubernetes.taskmanager.cpu.limit-factor", `"20"`},
		{"jobmanager.scheduler", `AdaptiveBatch`},
		{"execution.batch.job-recovery.enabled", `"true"`},
		{"execution.batch.job-recovery.previous-worker.recovery.timeout", `"2 min"`},
		{"execution.batch.adaptive.auto-parallelism.enabled", `"true"`},
		{"execution.batch.adaptive.auto-parallelism.min-parallelism", `"2"`},
		{"execution.batch.adaptive.auto-parallelism.max-parallelism", `"12"`},
		{"execution.batch.adaptive.auto-parallelism.avg-data-volume-per-task", `"256mb"`},
		{"execution.batch.adaptive.auto-parallelism.default-source-parallelism", `"12"`},
		{"restart-strategy.type", `fixed-delay`},
		{"restart-strategy.fixed-delay.attempts", `"3"`},
		{"restart-strategy.fixed-delay.delay", `"120s"`},
	}
	for _, entry := range batchKeys {
		template = upsertFlinkConfigurationEntry(template, entry.key, entry.value)
	}
	if strings.Contains(template, "upgradeMode: savepoint") || strings.Contains(template, "upgradeMode: stateless") {
		return setFlinkUpgradeMode(template, "stateless")
	}
	return strings.Replace(template, "  job:\n", "  job:\n    upgradeMode: stateless\n", 1)
}

func setFlinkUpgradeMode(template, upgradeMode string) string {
	lines := strings.Split(template, "\n")
	for index, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "upgradeMode:") {
			lines[index] = "    upgradeMode: " + upgradeMode
			break
		}
	}
	return strings.Join(lines, "\n")
}

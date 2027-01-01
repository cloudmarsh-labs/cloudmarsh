package service

import (
	"fmt"
	"regexp"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) patchCDCDeploymentRuntime(yaml string) string {
	yaml = upsertFlinkConfigurationEntry(yaml, "execution.runtime-mode", "STREAMING")
	yaml = s.injectMySQLCDCConnectorJar(yaml)
	yaml = s.injectMongoDBCDCConnectorJar(yaml)
	if strings.EqualFold(strings.TrimSpace(s.cfg.FlinkArtifactMode), "image") {
		yaml = stripFlinkSharedArtifacts(yaml)
	}
	return yaml
}

func (s *ArtifactTemplateService) patchPostgreSQLCDCDeployment(job domain.SyncJob, yaml string) string {
	parallelism := job.Resources.Parallelism
	if parallelism < 1 {
		parallelism = 1
	}
	yaml = upsertFlinkConfigurationEntry(yaml, "execution.runtime-mode", "STREAMING")
	yaml = regexp.MustCompile(`(?m)^(\s*upgradeMode:\s*).*$`).ReplaceAllString(yaml, "${1}last-state")
	// Keep the SQL source parallelism identical to the preflight slot model:
	// one global slot plus one incremental snapshot slot per parallelism.
	yaml = upsertFlinkConfigurationEntry(yaml, "table.exec.resource.default-parallelism", fmt.Sprintf(`"%d"`, parallelism))
	yaml = upsertFlinkConfigurationEntry(yaml, "execution.checkpointing.externalized-checkpoint-retention", `"RETAIN_ON_CANCELLATION"`)
	yaml = upsertFlinkConfigurationEntry(yaml, "execution.checkpointing.tolerable-failed-checkpoints", `"10"`)
	yaml = upsertFlinkConfigurationEntry(yaml, "execution.checkpointing.min-pause", `"5s"`)
	// The PostgreSQL CDC image is approved only after it ships the connector
	// jar. Remove the generic downloader/PVC path so the runtime cannot fetch
	// conflicting MySQL/MongoDB jars or depend on a pre-populated volume.
	yaml = stripFlinkSharedArtifacts(yaml)
	return yaml
}

func (s *ArtifactTemplateService) injectMySQLCDCConnectorJar(yaml string) string {
	if strings.TrimSpace(s.cfg.FlinkMySQLCDCJarURL) == "" ||
		strings.Contains(yaml, "flink-sql-connector-mysql-cdc.jar") {
		return yaml
	}

	downloadAnchor := `              download_if_missing "${COREJARS_DIR}/mysql-connector-j.jar"`
	downloadLineEnd := findLineEndAfter(yaml, downloadAnchor)
	if downloadLineEnd >= 0 {
		insert := `              download_if_missing "${COREJARS_DIR}/flink-sql-connector-mysql-cdc.jar" "` + s.cfg.FlinkMySQLCDCJarURL + `"` + "\n"
		yaml = yaml[:downloadLineEnd] + insert + yaml[downloadLineEnd:]
	}

	mountAnchor := `            - name: shared-jars
              mountPath: /opt/flink/lib/mysql-connector-j.jar
              subPath: corejars/mysql-connector-j.jar`
	if strings.Contains(yaml, mountAnchor) {
		insert := mountAnchor + `
            - name: shared-jars
              mountPath: /opt/flink/lib/flink-sql-connector-mysql-cdc.jar
              subPath: corejars/flink-sql-connector-mysql-cdc.jar`
		yaml = strings.Replace(yaml, mountAnchor, insert, 1)
	}

	return yaml
}

func (s *ArtifactTemplateService) injectMongoDBCDCConnectorJar(yaml string) string {
	if strings.TrimSpace(s.cfg.FlinkMongoDBCDCJarURL) == "" ||
		strings.Contains(yaml, "flink-sql-connector-mongodb-cdc.jar") {
		return yaml
	}

	downloadAnchor := `              download_if_missing "${COREJARS_DIR}/flink-sql-connector-mysql-cdc.jar"`
	if !strings.Contains(yaml, downloadAnchor) {
		downloadAnchor = `              download_if_missing "${COREJARS_DIR}/mysql-connector-j.jar"`
	}
	downloadLineEnd := findLineEndAfter(yaml, downloadAnchor)
	if downloadLineEnd >= 0 {
		insert := `              download_if_missing "${COREJARS_DIR}/flink-sql-connector-mongodb-cdc.jar" "` + s.cfg.FlinkMongoDBCDCJarURL + `"` + "\n"
		yaml = yaml[:downloadLineEnd] + insert + yaml[downloadLineEnd:]
	}

	mountAnchor := `            - name: shared-jars
              mountPath: /opt/flink/lib/flink-sql-connector-mysql-cdc.jar
              subPath: corejars/flink-sql-connector-mysql-cdc.jar`
	if !strings.Contains(yaml, mountAnchor) {
		mountAnchor = `            - name: shared-jars
              mountPath: /opt/flink/lib/mysql-connector-j.jar
              subPath: corejars/mysql-connector-j.jar`
	}
	if strings.Contains(yaml, mountAnchor) {
		insert := mountAnchor + `
            - name: shared-jars
              mountPath: /opt/flink/lib/flink-sql-connector-mongodb-cdc.jar
              subPath: corejars/flink-sql-connector-mongodb-cdc.jar`
		yaml = strings.Replace(yaml, mountAnchor, insert, 1)
	}

	return yaml
}

func findLineEndAfter(value string, anchor string) int {
	index := strings.Index(value, anchor)
	if index < 0 {
		return -1
	}
	lineEnd := strings.IndexByte(value[index:], '\n')
	if lineEnd < 0 {
		return len(value)
	}
	return index + lineEnd + 1
}

package service

import "strings"

func (s *ArtifactTemplateService) patchKafkaDeploymentRuntime(yaml string) string {
	// Runtime templates can be edited by an operator and may quote the value or
	// omit it entirely. Upsert the managed setting instead of replacing one
	// exact spelling so every generated Kafka deployment is streaming.
	yaml = upsertFlinkConfigurationEntry(yaml, "execution.runtime-mode", "STREAMING")
	yaml = s.injectKafkaConnectorJar(yaml)
	if strings.EqualFold(strings.TrimSpace(s.cfg.FlinkArtifactMode), "image") {
		yaml = stripFlinkSharedArtifacts(yaml)
	}
	return yaml
}

func (s *ArtifactTemplateService) injectKafkaConnectorJar(yaml string) string {
	if strings.TrimSpace(s.cfg.FlinkKafkaConnectorJarURL) == "" || strings.Contains(yaml, "flink-sql-connector-kafka.jar") {
		return yaml
	}

	downloadAnchor := `              download_if_missing "${COREJARS_DIR}/flink-connector-jdbc.jar"`
	if !strings.Contains(yaml, downloadAnchor) {
		downloadAnchor = `              download_if_missing "${COREJARS_DIR}/mysql-connector-j.jar"`
	}
	downloadLineEnd := findLineEndAfter(yaml, downloadAnchor)
	if downloadLineEnd >= 0 {
		insert := `              download_if_missing "${COREJARS_DIR}/flink-sql-connector-kafka.jar" "` + s.cfg.FlinkKafkaConnectorJarURL + `"` + "\n"
		yaml = yaml[:downloadLineEnd] + insert + yaml[downloadLineEnd:]
	}
	mountAnchor := `            - name: shared-jars
              mountPath: /opt/flink/lib/flink-connector-jdbc.jar
              subPath: corejars/flink-connector-jdbc.jar`
	if !strings.Contains(yaml, mountAnchor) {
		mountAnchor = `            - name: shared-jars
              mountPath: /opt/flink/lib/mysql-connector-j.jar
              subPath: corejars/mysql-connector-j.jar`
	}
	if strings.Contains(yaml, mountAnchor) {
		insert := mountAnchor + `
            - name: shared-jars
              mountPath: /opt/flink/lib/flink-sql-connector-kafka.jar
              subPath: corejars/flink-sql-connector-kafka.jar`
		yaml = strings.Replace(yaml, mountAnchor, insert, 1)
	}

	return yaml
}

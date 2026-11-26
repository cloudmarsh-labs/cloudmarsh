package service

import "strings"

func (s *ArtifactTemplateService) patchCDCDeploymentRuntime(yaml string) string {
	yaml = strings.ReplaceAll(yaml, "execution.runtime-mode: BATCH", "execution.runtime-mode: STREAMING")
	yaml = s.injectMySQLCDCConnectorJar(yaml)
	yaml = s.injectMongoDBCDCConnectorJar(yaml)
	if strings.EqualFold(strings.TrimSpace(s.cfg.FlinkArtifactMode), "image") {
		yaml = stripFlinkSharedArtifacts(yaml)
	}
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

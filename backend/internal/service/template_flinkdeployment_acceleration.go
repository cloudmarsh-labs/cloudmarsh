package service

import "strings"

func defaultAccelerationFlinkDeploymentTemplate() string {
	return accelerationFlinkDeploymentTemplateFromBase(defaultFlinkDeploymentTemplate())
}

func accelerationFlinkDeploymentTemplateFromBase(base string) string {
	if strings.TrimSpace(base) == "" {
		base = defaultFlinkDeploymentTemplate()
	}

	base = upsertFlinkConfigurationEntry(base, "execution.runtime-mode", `"streaming"`)
	base = upsertFlinkConfigurationEntry(base, "table.dynamic-table-options.enabled", `"true"`)
	base = removeFlinkConfigurationEntry(base, "execution.batch.adaptive.auto-parallelism.enabled")
	base = upsertFlinkConfigurationEntry(base, "restart-strategy.fixed-delay.attempts", `"10"`)
	base = upsertFlinkConfigurationEntry(base, "restart-strategy.fixed-delay.delay", `"120s"`)
	base = replaceFlinkSQLRunnerJarNames(base, "lakehouse-acceleration-runner.jar")
	base = strings.ReplaceAll(base, "org.apache.flink.examples.SqlRunner", "com.lakehouse.flink.acceleration.AccelerationSqlRunner")
	base = isolateAccelerationRunnerUsrlib(base)
	base = rewriteAccelerationRenderSQLBlock(base)
	base = strings.ReplaceAll(base, "      - /rendered-sql/statements.sql", "      - /rendered-sql/config.yaml")
	base = strings.ReplaceAll(base, "/sql-template/acceleration.yaml", "/sql-template/config.yaml")
	base = strings.ReplaceAll(base, "/rendered-sql/acceleration.yaml", "/rendered-sql/config.yaml")
	return base
}

func replaceFlinkSQLRunnerJarNames(content string, replacement string) string {
	replacement = strings.TrimSpace(replacement)
	if replacement == "" {
		replacement = "lakehouse-acceleration-runner.jar"
	}
	knownRunnerNames := []string{
		"flink-sql-runner-example-1.2.0.jar",
		"flink-sql-runner-example.jar",
	}
	for _, name := range knownRunnerNames {
		content = strings.ReplaceAll(content, name, replacement)
	}
	return content
}

func isolateAccelerationRunnerUsrlib(base string) string {
	base = strings.ReplaceAll(base,
		`              rm -f "${USRLIB_DIR}"/lakehouse-acceleration-runner*.jar "${USRLIB_DIR}"/flink-sql-runner-example*.jar`+"\n",
		"",
	)
	base = strings.ReplaceAll(base,
		`              rm -f "${USRLIB_DIR}"/lakehouse-acceleration-runner*.jar "${USRLIB_DIR}"/flink-sql-runner-example*.jar`,
		"",
	)
	base = strings.ReplaceAll(base, "USRLIB_DIR=${SHARED_ROOT}/usrlib", "USRLIB_DIR=${SHARED_ROOT}/acceleration-usrlib")
	base = strings.ReplaceAll(base, "              subPath: usrlib", "              subPath: acceleration-usrlib")
	return base
}

func rewriteAccelerationRenderSQLBlock(base string) string {
	startMarker := "        - name: render-sql\n"
	endMarker := "        - name: fetch-deps"
	replacement := accelerationRenderSQLInitContainer() + "\n        - name: fetch-deps"
	start := strings.Index(base, startMarker)
	if start < 0 {
		return base
	}
	end := strings.Index(base[start+len(startMarker):], endMarker)
	if end < 0 {
		return base
	}
	end += start + len(startMarker)
	return base[:start] + replacement + base[end+len(endMarker):]
}

func accelerationRenderSQLInitContainer() string {
	return `        - name: render-sql
          image: %s
          imagePullPolicy: Always
          env:
            - name: TZ
              value: "CST-8"
          command: ["/bin/sh", "-lc"]
          args:
            - |
              set -eux
              # Acceleration artifacts do not rely on rolling batch windows.
              # Keep the placeholders populated with a stable current timestamp
              # and avoid GNU date flags that are not portable across images.
              WINDOW_END="$(date '+%%Y-%%m-%%d %%H:%%M:%%S')"
              WINDOW_START="${WINDOW_END}"

              sed \
                -e "s|\${WINDOW_START}|${WINDOW_START}|g" \
                -e "s|\${WINDOW_END}|${WINDOW_END}|g" \
                /sql-template/config.yaml > /rendered-sql/config.yaml

              sed \
                -e "s|\${WINDOW_START}|${WINDOW_START}|g" \
                -e "s|\${WINDOW_END}|${WINDOW_END}|g" \
                /sql-template/statements.sql > /rendered-sql/statements.sql

              echo "WINDOW_START=${WINDOW_START}"
              echo "WINDOW_END=${WINDOW_END}"
              cat /rendered-sql/config.yaml
              cat /rendered-sql/statements.sql
          volumeMounts:
            - name: sql-template
              mountPath: /sql-template
              readOnly: true
            - name: rendered-sql
              mountPath: /rendered-sql`
}

func upsertFlinkConfigurationEntry(template string, key string, value string) string {
	lines := strings.Split(template, "\n")
	targetPrefix := key + ":"
	replacement := "    " + key + ": " + value
	for index, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), targetPrefix) {
			lines[index] = replacement
			return strings.Join(lines, "\n")
		}
	}
	return strings.Join(insertFlinkConfigurationLine(lines, replacement), "\n")
}

func removeFlinkConfigurationEntry(template string, key string) string {
	lines := strings.Split(template, "\n")
	targetPrefix := key + ":"
	filtered := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), targetPrefix) {
			continue
		}
		filtered = append(filtered, line)
	}
	return strings.Join(filtered, "\n")
}

func insertFlinkConfigurationLine(lines []string, line string) []string {
	for index, current := range lines {
		if current == "  podTemplate:" {
			return append(lines[:index], append([]string{line}, lines[index:]...)...)
		}
	}
	return append(lines, line)
}

package service

import (
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func buildCDCYAMLSourceLines(
	source domain.SourceInstance,
	sourceDatabase string,
	sourceSelector string,
	config domain.CDCYAMLJobConfig,
	cdc domain.CDCConfig,
) ([]string, error) {
	switch source.Type {
	case domain.SourceTypeMySQL:
		options, err := effectiveMySQLConnectionOptions(source.ConnectionOptions, cdc.MySQLConnectionOptions)
		if err != nil {
			return nil, err
		}
		_, _, debeziumSSLMode := options.cdcSSLProperties()
		lines := []string{
			"source:",
			"  type: mysql",
			fmt.Sprintf("  name: %s", yamlString("mysql-source")),
			fmt.Sprintf("  hostname: %s", yamlString(source.Host)),
			fmt.Sprintf("  port: %d", source.Port),
			fmt.Sprintf("  username: %s", yamlString(source.Username)),
			fmt.Sprintf("  password: %s", yamlString(source.Password)),
			fmt.Sprintf("  tables: %s", yamlString(sourceSelector)),
			fmt.Sprintf("  server-id: %s", yamlString(config.ServerID)),
			fmt.Sprintf("  server-time-zone: %s", yamlString(cdc.ServerTimeZone)),
		}
		for _, property := range options.cdcJDBCProperties() {
			lines = append(lines, fmt.Sprintf("  jdbc.properties.%s: '%s'", property[0], property[1]))
		}
		lines = append(lines,
			fmt.Sprintf("  debezium.database.ssl.mode: '%s'", debeziumSSLMode),
			fmt.Sprintf("  treat-tinyint1-as-boolean.enabled: %s", yamlString("false")),
			fmt.Sprintf("  scan.startup.mode: %s", yamlString(string(cdc.StartupMode))),
		)
		if cdc.StartupMode == domain.CDCStartupModeTimestamp && cdc.StartupTimestampMillis != "" {
			lines = append(lines, fmt.Sprintf("  scan.startup.timestamp-millis: %s", yamlString(cdc.StartupTimestampMillis)))
		}
		if cdc.StartupMode == domain.CDCStartupModeSpecificOffset {
			lines = append(lines,
				fmt.Sprintf("  scan.startup.specific-offset.file: %s", yamlString(cdc.StartupOffsetFile)),
				fmt.Sprintf("  scan.startup.specific-offset.pos: %s", yamlString(cdc.StartupOffsetPos)),
			)
		}
		return lines, nil

	case domain.SourceTypeMongoDB:
		databaseName := valueOrDefault(strings.TrimSpace(sourceDatabase), strings.TrimSpace(source.DatabaseName))
		lines := []string{
			"source:",
			"  type: mongodb",
			fmt.Sprintf("  name: %s", yamlString("mongodb-source")),
			fmt.Sprintf("  hosts: %s", yamlString(source.Host)),
			fmt.Sprintf("  database: %s", yamlString(databaseName)),
			fmt.Sprintf("  collections: %s", yamlString(sourceSelector)),
		}
		lines = appendMongoDBConnectionOptions(lines, source)
		lines = append(lines, fmt.Sprintf("  scan.startup.mode: %s", yamlString(string(cdc.StartupMode))))
		if cdc.StartupMode == domain.CDCStartupModeTimestamp && cdc.StartupTimestampMillis != "" {
			lines = append(lines, fmt.Sprintf("  scan.startup.timestamp-millis: %s", yamlString(cdc.StartupTimestampMillis)))
		}
		return lines, nil

	default:
		return nil, fmt.Errorf("CDC 任务当前不支持源类型 %s", source.Type)
	}
}

func appendMongoDBConnectionOptions(lines []string, source domain.SourceInstance) []string {
	if strings.EqualFold(strings.TrimSpace(source.Protocol), "mongodb+srv") {
		lines = append(lines, fmt.Sprintf("  scheme: %s", yamlString("mongodb+srv")))
	}
	if strings.TrimSpace(source.Username) != "" {
		lines = append(lines, fmt.Sprintf("  username: %s", yamlString(source.Username)))
	}
	if source.Password != "" {
		lines = append(lines, fmt.Sprintf("  password: %s", yamlString(source.Password)))
	}
	if strings.TrimSpace(source.ConnectionOptions) != "" {
		lines = append(lines, fmt.Sprintf("  connection.options: %s", yamlString(source.ConnectionOptions)))
	}
	return lines
}

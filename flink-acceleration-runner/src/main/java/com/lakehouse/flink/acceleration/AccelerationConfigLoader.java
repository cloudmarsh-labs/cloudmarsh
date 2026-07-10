package com.lakehouse.flink.acceleration;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;

final class AccelerationConfigLoader {
    private AccelerationConfigLoader() {
    }

    static AccelerationConfig load(Path path) throws IOException {
        String content = Files.readString(path, StandardCharsets.UTF_8);
        AccelerationConfig config = new AccelerationConfig();
        String section = "";
        String subsection = "";
        String listTarget = "";
        boolean inSQL = false;
        StringBuilder sql = new StringBuilder();

        for (String rawLine : content.split("\\R", -1)) {
            if (inSQL) {
                if (rawLine.startsWith("  ")) {
                    sql.append(rawLine.substring(2)).append('\n');
                } else if (rawLine.trim().isEmpty()) {
                    sql.append('\n');
                } else {
                    inSQL = false;
                }
            }
            if (inSQL) {
                continue;
            }

            String line = stripComment(rawLine);
            if (line.trim().isEmpty()) {
                continue;
            }
            int indent = countLeadingSpaces(line);
            String trimmed = line.trim();

            if (indent == 0) {
                listTarget = "";
                subsection = "";
                if (trimmed.equals("iceberg:") || trimmed.equals("clickhouse:")
                        || trimmed.equals("sync:") || trimmed.equals("runtime:")) {
                    section = trimmed.substring(0, trimmed.length() - 1);
                    continue;
                }
                if (trimmed.equals("sql: |")) {
                    inSQL = true;
                    section = "";
                    continue;
                }
                KeyValue kv = parseKeyValue(trimmed);
                if (kv != null && kv.key.equals("mode")) {
                    config.mode = kv.value;
                } else if (kv != null && kv.key.equals("sqlFile")) {
                    config.sqlFile = kv.value;
                }
                continue;
            }

            if (indent == 2 && section.equals("iceberg") && trimmed.equals("properties:")) {
                subsection = "properties";
                continue;
            }
            if (indent == 2 && section.equals("sync") && (trimmed.equals("primaryKeys:") || trimmed.equals("columns:"))) {
                listTarget = trimmed.substring(0, trimmed.length() - 1);
                continue;
            }
            if (indent == 4 && section.equals("sync") && trimmed.startsWith("- ")) {
                String value = unquote(trimmed.substring(2).trim());
                if (listTarget.equals("primaryKeys")) {
                    config.sync.primaryKeys.add(value);
                } else if (listTarget.equals("columns")) {
                    config.sync.columns.add(value);
                }
                continue;
            }

            KeyValue kv = parseKeyValue(trimmed);
            if (kv == null) {
                continue;
            }
            if (section.equals("iceberg") && indent == 2) {
                applyIceberg(config.iceberg, kv);
            } else if (section.equals("iceberg") && indent == 4 && subsection.equals("properties")) {
                config.iceberg.properties.put(kv.key, kv.value);
            } else if (section.equals("clickhouse") && indent == 2) {
                applyClickHouse(config.clickhouse, kv);
            } else if (section.equals("sync") && indent == 2) {
                applySync(config.sync, kv);
            }
        }
        config.sql = sql.toString().trim();
        return config;
    }

    private static void applyIceberg(AccelerationConfig.IcebergConfig iceberg, KeyValue kv) {
        switch (kv.key) {
            case "catalogName" -> iceberg.catalogName = kv.value;
            case "catalogImpl" -> iceberg.catalogImpl = kv.value;
            case "database" -> iceberg.database = kv.value;
            case "table" -> iceberg.table = kv.value;
            default -> {
            }
        }
    }

    private static void applyClickHouse(AccelerationConfig.ClickHouseConfig clickhouse, KeyValue kv) {
        switch (kv.key) {
            case "jdbcUrl" -> clickhouse.jdbcUrl = kv.value;
            case "database" -> clickhouse.database = kv.value;
            case "table" -> clickhouse.table = kv.value;
            case "localTable" -> clickhouse.localTable = kv.value;
            case "cluster" -> clickhouse.cluster = kv.value;
            case "username" -> clickhouse.username = kv.value;
            case "password" -> clickhouse.password = kv.value;
            default -> {
            }
        }
    }

    private static void applySync(AccelerationConfig.SyncConfig sync, KeyValue kv) {
        switch (kv.key) {
            case "id" -> sync.id = kv.value;
            case "pollInterval" -> sync.pollInterval = kv.value;
            case "startMode" -> sync.startMode = kv.value;
            case "versionField" -> sync.versionField = kv.value;
            case "writeBatchSize" -> sync.writeBatchSize = parsePositiveInt(
                    kv.value,
                    AccelerationConfig.SyncConfig.DEFAULT_WRITE_BATCH_SIZE);
            case "snapshotId" -> sync.snapshotId = parseLong(kv.value);
            case "targetTable" -> sync.targetTable = kv.value;
            default -> {
            }
        }
    }

    private static KeyValue parseKeyValue(String line) {
        int index = line.indexOf(':');
        if (index < 0) {
            return null;
        }
        String key = line.substring(0, index).trim();
        String value = unquote(line.substring(index + 1).trim());
        return new KeyValue(key, value);
    }

    private static String stripComment(String line) {
        boolean inQuote = false;
        for (int i = 0; i < line.length(); i++) {
            char ch = line.charAt(i);
            if (ch == '"' && (i == 0 || line.charAt(i - 1) != '\\')) {
                inQuote = !inQuote;
            }
            if (!inQuote && ch == '#') {
                return line.substring(0, i);
            }
        }
        return line;
    }

    private static int countLeadingSpaces(String value) {
        int count = 0;
        while (count < value.length() && value.charAt(count) == ' ') {
            count++;
        }
        return count;
    }

    private static String unquote(String value) {
        String trimmed = value.trim();
        if (trimmed.length() >= 2 && trimmed.startsWith("\"") && trimmed.endsWith("\"")) {
            return trimmed.substring(1, trimmed.length() - 1)
                    .replace("\\\"", "\"")
                    .replace("\\\\", "\\");
        }
        return trimmed;
    }

    private static long parseLong(String value) {
        try {
            return Long.parseLong(value.trim());
        } catch (Exception ignored) {
            return 0L;
        }
    }

    private static int parsePositiveInt(String value, int fallback) {
        try {
            int parsed = Integer.parseInt(value.trim());
            if (parsed > 0) {
                return parsed;
            }
        } catch (Exception ignored) {
        }
        return fallback;
    }

    private record KeyValue(String key, String value) {
    }
}

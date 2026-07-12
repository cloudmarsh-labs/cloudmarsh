package com.lakehouse.flink.acceleration;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Map;
import org.yaml.snakeyaml.LoaderOptions;
import org.yaml.snakeyaml.Yaml;
import org.yaml.snakeyaml.constructor.SafeConstructor;

final class AccelerationConfigLoader {
    private AccelerationConfigLoader() {
    }

    static AccelerationConfig load(Path path) throws IOException {
        String content = Files.readString(path, StandardCharsets.UTF_8);
        AccelerationConfig config = new AccelerationConfig();
        Yaml yaml = new Yaml(new SafeConstructor(new LoaderOptions()));
        Object loaded = yaml.load(content);
        if (!(loaded instanceof Map<?, ?> root)) {
            return config;
        }
        applyRoot(config, root);
        return config;
    }

    private static void applyRoot(AccelerationConfig config, Map<?, ?> root) {
        applyString(root, "mode", value -> config.mode = value);
        applyString(root, "sqlFile", value -> config.sqlFile = value);
        applyString(root, "sql", value -> config.sql = value.trim());

        Map<?, ?> iceberg = mapValue(root, "iceberg");
        if (iceberg != null) {
            applyIceberg(config.iceberg, iceberg);
        }
        Map<?, ?> clickhouse = mapValue(root, "clickhouse");
        if (clickhouse != null) {
            applyClickHouse(config.clickhouse, clickhouse);
        }
        Map<?, ?> sync = mapValue(root, "sync");
        if (sync != null) {
            applySync(config.sync, sync);
        }
    }

    private static void applyIceberg(AccelerationConfig.IcebergConfig iceberg, Map<?, ?> values) {
        applyString(values, "catalogName", value -> iceberg.catalogName = value);
        applyString(values, "catalogImpl", value -> iceberg.catalogImpl = value);
        applyString(values, "database", value -> iceberg.database = value);
        applyString(values, "table", value -> iceberg.table = value);
        Map<?, ?> properties = mapValue(values, "properties");
        if (properties != null) {
            for (Map.Entry<?, ?> entry : properties.entrySet()) {
                if (entry.getKey() != null) {
                    iceberg.properties.put(valueAsString(entry.getKey()), valueAsString(entry.getValue()));
                }
            }
        }
    }

    private static void applyClickHouse(AccelerationConfig.ClickHouseConfig clickhouse, Map<?, ?> values) {
        applyString(values, "jdbcUrl", value -> clickhouse.jdbcUrl = value);
        applyString(values, "database", value -> clickhouse.database = value);
        applyString(values, "table", value -> clickhouse.table = value);
        applyString(values, "localTable", value -> clickhouse.localTable = value);
        applyString(values, "cluster", value -> clickhouse.cluster = value);
        applyString(values, "username", value -> clickhouse.username = value);
        applyString(values, "password", value -> clickhouse.password = value);
    }

    private static void applySync(AccelerationConfig.SyncConfig sync, Map<?, ?> values) {
        applyString(values, "id", value -> sync.id = value);
        applyString(values, "pollInterval", value -> sync.pollInterval = value);
        applyString(values, "startMode", value -> sync.startMode = value);
        applyString(values, "versionField", value -> sync.versionField = value);
        applyString(values, "targetTable", value -> sync.targetTable = value);
        applyStringList(values, "primaryKeys", sync.primaryKeys);
        applyStringList(values, "columns", sync.columns);

        Object writeBatchSize = values.get("writeBatchSize");
        if (writeBatchSize != null) {
            sync.writeBatchSize = parsePositiveInt(
                    writeBatchSize,
                    AccelerationConfig.SyncConfig.DEFAULT_WRITE_BATCH_SIZE);
        }
        Object writeParallelism = values.get("writeParallelism");
        if (writeParallelism != null) {
            sync.writeParallelism = parsePositiveInt(writeParallelism, 0);
        }
        Object snapshotId = values.get("snapshotId");
        if (snapshotId != null) {
            sync.snapshotId = parseLong(snapshotId);
        }
    }

    private static void applyString(Map<?, ?> values, String key, StringSetter setter) {
        if (values.containsKey(key)) {
            setter.set(valueAsString(values.get(key)));
        }
    }

    private static void applyStringList(Map<?, ?> values, String key, List<String> target) {
        Object value = values.get(key);
        if (value instanceof List<?> list) {
            target.clear();
            for (Object item : list) {
                target.add(valueAsString(item));
            }
        }
    }

    private static Map<?, ?> mapValue(Map<?, ?> values, String key) {
        Object value = values.get(key);
        if (value instanceof Map<?, ?> map) {
            return map;
        }
        return null;
    }

    private static String valueAsString(Object value) {
        return value == null ? "" : value.toString();
    }

    private static long parseLong(Object value) {
        if (value instanceof Number number) {
            return number.longValue();
        }
        try {
            return Long.parseLong(valueAsString(value).trim());
        } catch (Exception ignored) {
            return 0L;
        }
    }

    private static int parsePositiveInt(Object value, int fallback) {
        if (value instanceof Number number) {
            long parsed = number.longValue();
            if (parsed > 0 && parsed <= Integer.MAX_VALUE) {
                return (int) parsed;
            }
            return fallback;
        }
        try {
            int parsed = Integer.parseInt(valueAsString(value).trim());
            if (parsed > 0) {
                return parsed;
            }
        } catch (Exception ignored) {
        }
        return fallback;
    }

    private interface StringSetter {
        void set(String value);
    }
}

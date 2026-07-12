package com.lakehouse.flink.acceleration;

import org.apache.flink.api.common.eventtime.WatermarkStrategy;
import org.apache.flink.streaming.api.environment.StreamExecutionEnvironment;

final class StreamingSnapshotAccelerationJob {
    private final AccelerationConfig config;

    StreamingSnapshotAccelerationJob(AccelerationConfig config) {
        this.config = config;
    }

    void execute() throws Exception {
        validate();
        StreamExecutionEnvironment env = StreamExecutionEnvironment.getExecutionEnvironment();
        config.sync.writeParallelism = resolveWriteParallelism(config.sync.writeParallelism);
        log("ClickHouse write parallelism: " + config.sync.writeParallelism);

        // Snapshot discovery and table activation remain single-coordinator operations.
        env.setParallelism(1);
        env.fromSource(
                        new SnapshotPollingSource(config),
                        WatermarkStrategy.noWatermarks(),
                        "iceberg-snapshot-polling-source")
                .setParallelism(1)
                .addSink(new SnapshotRefreshSink(config))
                .name("clickhouse-shadow-refresh-sink")
                .setParallelism(1);
        env.execute(jobName());
    }

    static int resolveWriteParallelism(int configuredWriteParallelism) {
        if (configuredWriteParallelism <= 0) {
            return 1;
        }
        return Math.min(configuredWriteParallelism, AccelerationConfig.SyncConfig.MAX_WRITE_PARALLELISM);
    }

    private void validate() {
        require(config.iceberg.database, "iceberg.database");
        require(config.iceberg.table, "iceberg.table");
        require(config.clickhouse.jdbcUrl, "clickhouse.jdbcUrl");
        require(config.clickhouse.database, "clickhouse.database");
        require(config.clickhouse.table, "clickhouse.table");
        require(config.clickhouse.localTable, "clickhouse.localTable");
        if (config.sync.columns == null || config.sync.columns.isEmpty()) {
            log("sync.columns is empty; the runner will read all Iceberg table columns.");
        }
    }

    private String jobName() {
        String syncID = config.sync.id == null || config.sync.id.isBlank()
                ? config.iceberg.database + "." + config.iceberg.table
                : config.sync.id.trim();
        return "lakehouse-acceleration-" + syncID;
    }

    private static void require(String value, String name) {
        if (value == null || value.isBlank()) {
            throw new IllegalArgumentException(name + " is required.");
        }
    }

    private static void log(String message) {
        System.out.println("[StreamingSnapshotAccelerationJob] " + message);
    }
}

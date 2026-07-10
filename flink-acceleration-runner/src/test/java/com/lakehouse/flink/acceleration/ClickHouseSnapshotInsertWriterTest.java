package com.lakehouse.flink.acceleration;

import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;

class ClickHouseSnapshotInsertWriterTest {
    @Test
    void distributedWritesUseForegroundInsertBeforeShadowActivation() {
        assertEquals("SET distributed_foreground_insert = 1",
                ClickHouseSnapshotInsertWriter.distributedForegroundInsertSQL());
    }

    @Test
    void writeBatchSizeUsesConfiguredPositiveValue() {
        AccelerationConfig config = new AccelerationConfig();
        config.sync.writeBatchSize = 100_000;
        ClickHouseSnapshotInsertWriter writer = new ClickHouseSnapshotInsertWriter(
                config,
                new ClickHouseConnectionFactory(config.clickhouse));

        assertEquals(100_000, writer.writeBatchSize());
    }

    @Test
    void writeBatchSizeFallsBackWhenConfiguredValueIsInvalid() {
        AccelerationConfig config = new AccelerationConfig();
        config.sync.writeBatchSize = 0;
        ClickHouseSnapshotInsertWriter writer = new ClickHouseSnapshotInsertWriter(
                config,
                new ClickHouseConnectionFactory(config.clickhouse));

        assertEquals(AccelerationConfig.SyncConfig.DEFAULT_WRITE_BATCH_SIZE, writer.writeBatchSize());
    }
}

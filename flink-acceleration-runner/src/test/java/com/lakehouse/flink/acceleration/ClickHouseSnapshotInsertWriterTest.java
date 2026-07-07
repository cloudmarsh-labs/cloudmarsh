package com.lakehouse.flink.acceleration;

import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;

class ClickHouseSnapshotInsertWriterTest {
    @Test
    void distributedWritesUseForegroundInsertBeforeShadowActivation() {
        assertEquals("SET distributed_foreground_insert = 1",
                ClickHouseSnapshotInsertWriter.distributedForegroundInsertSQL());
    }
}

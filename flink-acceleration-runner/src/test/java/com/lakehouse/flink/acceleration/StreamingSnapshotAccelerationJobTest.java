package com.lakehouse.flink.acceleration;

import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;

class StreamingSnapshotAccelerationJobTest {
    @Test
    void explicitWriteParallelismControlsClickHouseWorkersWithinBounds() {
        assertEquals(6, StreamingSnapshotAccelerationJob.resolveWriteParallelism(6));
        assertEquals(1, StreamingSnapshotAccelerationJob.resolveWriteParallelism(0));
        assertEquals(1, StreamingSnapshotAccelerationJob.resolveWriteParallelism(-1));
        assertEquals(
                AccelerationConfig.SyncConfig.MAX_WRITE_PARALLELISM,
                StreamingSnapshotAccelerationJob.resolveWriteParallelism(Integer.MAX_VALUE));
    }
}

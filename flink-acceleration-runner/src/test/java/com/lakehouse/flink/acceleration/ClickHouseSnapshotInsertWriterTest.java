package com.lakehouse.flink.acceleration;

import org.junit.jupiter.api.Test;

import java.lang.reflect.Proxy;
import java.sql.PreparedStatement;
import java.sql.Statement;
import java.util.List;
import java.util.concurrent.atomic.AtomicInteger;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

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

    @Test
    void writeBatchSizeCapsExcessiveValues() {
        AccelerationConfig config = new AccelerationConfig();
        config.sync.writeBatchSize = Integer.MAX_VALUE;
        ClickHouseSnapshotInsertWriter writer = new ClickHouseSnapshotInsertWriter(
                config,
                new ClickHouseConnectionFactory(config.clickhouse));

        assertEquals(AccelerationConfig.SyncConfig.MAX_WRITE_BATCH_SIZE, writer.writeBatchSize());
    }

    @Test
    void writeParallelismUsesConfiguredValueAndCapsIt() {
        AccelerationConfig config = new AccelerationConfig();
        config.sync.writeParallelism = 4;
        ClickHouseSnapshotInsertWriter writer = new ClickHouseSnapshotInsertWriter(
                config,
                new ClickHouseConnectionFactory(config.clickhouse));

        assertEquals(4, writer.writeParallelism());
        config.sync.writeParallelism = Integer.MAX_VALUE;
        assertEquals(AccelerationConfig.SyncConfig.MAX_WRITE_PARALLELISM, writer.writeParallelism());
    }

    @Test
    void batchExecutionAlwaysClearsDriverBatch() throws Exception {
        AtomicInteger added = new AtomicInteger();
        AtomicInteger executed = new AtomicInteger();
        AtomicInteger cleared = new AtomicInteger();
        PreparedStatement statement = (PreparedStatement) Proxy.newProxyInstance(
                PreparedStatement.class.getClassLoader(),
                new Class[]{PreparedStatement.class},
                (proxy, method, args) -> switch (method.getName()) {
                    case "setObject" -> null;
                    case "addBatch" -> {
                        added.incrementAndGet();
                        yield null;
                    }
                    case "executeBatch" -> {
                        executed.incrementAndGet();
                        yield new int[]{1, 1};
                    }
                    case "clearBatch" -> {
                        cleared.incrementAndGet();
                        yield null;
                    }
                    default -> throw new UnsupportedOperationException(method.getName());
                });

        int rows = ClickHouseBatchInsertExecutor.executeBatch(
                statement,
                List.of(new Object[]{1L, "a"}, new Object[]{2L, "b"}));

        assertEquals(2, rows);
        assertEquals(2, added.get());
        assertEquals(1, executed.get());
        assertEquals(1, cleared.get());
    }

    @Test
    void batchExecutionRejectsFailedRows() {
        PreparedStatement statement = preparedStatementReturning(new int[]{1, Statement.EXECUTE_FAILED});

        assertThrows(IllegalStateException.class, () -> ClickHouseBatchInsertExecutor.executeBatch(
                statement,
                List.of(new Object[]{1L}, new Object[]{2L})));
    }

    @Test
    void batchExecutionRejectsResultCountMismatch() {
        PreparedStatement statement = preparedStatementReturning(new int[]{1});

        assertThrows(IllegalStateException.class, () -> ClickHouseBatchInsertExecutor.executeBatch(
                statement,
                List.of(new Object[]{1L}, new Object[]{2L})));
    }

    private static PreparedStatement preparedStatementReturning(int[] batchResult) {
        return (PreparedStatement) Proxy.newProxyInstance(
                PreparedStatement.class.getClassLoader(),
                new Class[]{PreparedStatement.class},
                (proxy, method, args) -> switch (method.getName()) {
                    case "setObject", "addBatch", "clearBatch" -> null;
                    case "executeBatch" -> batchResult;
                    default -> throw new UnsupportedOperationException(method.getName());
                });
    }
}

package com.lakehouse.flink.acceleration;

import org.apache.iceberg.Table;
import org.apache.iceberg.data.IcebergGenerics;
import org.apache.iceberg.data.Record;
import org.apache.iceberg.io.CloseableIterable;
import org.apache.iceberg.types.Types;

import java.math.BigDecimal;
import java.nio.ByteBuffer;
import java.sql.Timestamp;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.OffsetDateTime;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;

final class ClickHouseSnapshotInsertWriter {
    private final AccelerationConfig config;
    private final ClickHouseConnectionFactory connections;

    ClickHouseSnapshotInsertWriter(AccelerationConfig config, ClickHouseConnectionFactory connections) {
        this.config = config;
        this.connections = connections;
    }

    long writeSnapshot(long snapshotId, String targetTable) throws Exception {
        List<String> columns = outputColumns();
        String insertSQL = insertSQL(targetTable, columns);
        Table table = new IcebergTableLoader(config.iceberg).load();

        long rows = 0L;
        try (CloseableIterable<Record> records = IcebergGenerics.read(table)
                .useSnapshot(snapshotId)
                .select(columns)
                .build();
             ClickHouseBatchInsertExecutor executor = new ClickHouseBatchInsertExecutor(
                     connections,
                     insertSQL,
                     writeParallelism())) {
            int writeBatchSize = writeBatchSize();
            List<Object[]> batch = new ArrayList<>(writeBatchSize);
            for (Record record : records) {
                batch.add(toRow(record, columns));
                rows++;
                if (batch.size() >= writeBatchSize) {
                    executor.submit(batch);
                    batch = new ArrayList<>(writeBatchSize);
                }
            }
            if (!batch.isEmpty()) {
                executor.submit(batch);
            }
            long writtenRows = executor.finish();
            if (writtenRows != rows) {
                throw new IllegalStateException(
                        "ClickHouse batch row count mismatch: expected " + rows + ", wrote " + writtenRows);
            }
        }
        return rows;
    }

    int writeBatchSize() {
        if (config.sync.writeBatchSize <= 0) {
            return AccelerationConfig.SyncConfig.DEFAULT_WRITE_BATCH_SIZE;
        }
        return Math.min(config.sync.writeBatchSize, AccelerationConfig.SyncConfig.MAX_WRITE_BATCH_SIZE);
    }

    int writeParallelism() {
        if (config.sync.writeParallelism <= 0) {
            return 1;
        }
        return Math.min(config.sync.writeParallelism, AccelerationConfig.SyncConfig.MAX_WRITE_PARALLELISM);
    }

    static String distributedForegroundInsertSQL() {
        return "SET distributed_foreground_insert = 1";
    }

    private List<String> outputColumns() throws Exception {
        if (config.sync.columns != null && !config.sync.columns.isEmpty()) {
            return new ArrayList<>(config.sync.columns);
        }
        Table table = new IcebergTableLoader(config.iceberg).load();
        List<String> columns = new ArrayList<>();
        for (Types.NestedField field : table.schema().columns()) {
            columns.add(field.name());
        }
        return columns;
    }

    private String insertSQL(String targetTable, List<String> columns) {
        StringBuilder builder = new StringBuilder();
        builder.append("INSERT INTO ")
                .append(SqlIdentifiers.quote(required(config.clickhouse.database, "clickhouse.database")))
                .append(".")
                .append(SqlIdentifiers.quote(required(targetTable, "targetTable")))
                .append(" (");
        for (int index = 0; index < columns.size(); index++) {
            if (index > 0) {
                builder.append(", ");
            }
            builder.append(SqlIdentifiers.quote(columns.get(index)));
        }
        builder.append(") VALUES (");
        for (int index = 0; index < columns.size(); index++) {
            if (index > 0) {
                builder.append(", ");
            }
            builder.append("?");
        }
        builder.append(")");
        return builder.toString();
    }

    private static Object[] toRow(Record record, List<String> columns) {
        Object[] row = new Object[columns.size()];
        for (int index = 0; index < columns.size(); index++) {
            row[index] = normalize(record.getField(columns.get(index)));
        }
        return row;
    }

    private static Object normalize(Object value) {
        if (value == null) {
            return null;
        }
        if (value instanceof LocalDateTime localDateTime) {
            return Timestamp.valueOf(localDateTime);
        }
        if (value instanceof OffsetDateTime offsetDateTime) {
            return Timestamp.from(offsetDateTime.toInstant());
        }
        if (value instanceof Instant instant) {
            return Timestamp.from(instant);
        }
        if (value instanceof LocalDate || value instanceof LocalTime || value instanceof BigDecimal
                || value instanceof Number || value instanceof Boolean || value instanceof String) {
            return value;
        }
        if (value instanceof UUID uuid) {
            return uuid.toString();
        }
        if (value instanceof byte[] bytes) {
            return bytes.clone();
        }
        if (value instanceof ByteBuffer buffer) {
            ByteBuffer copy = buffer.slice();
            byte[] bytes = new byte[copy.remaining()];
            copy.get(bytes);
            return bytes;
        }
        return value.toString();
    }

    private static String required(String value, String name) {
        if (value == null || value.isBlank()) {
            throw new IllegalArgumentException(name + " is required.");
        }
        return value.trim();
    }
}

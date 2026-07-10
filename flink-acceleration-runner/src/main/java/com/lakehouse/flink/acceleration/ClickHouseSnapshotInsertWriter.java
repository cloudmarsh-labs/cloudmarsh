package com.lakehouse.flink.acceleration;

import org.apache.iceberg.Table;
import org.apache.iceberg.data.IcebergGenerics;
import org.apache.iceberg.data.Record;
import org.apache.iceberg.io.CloseableIterable;
import org.apache.iceberg.types.Types;

import java.math.BigDecimal;
import java.nio.ByteBuffer;
import java.sql.Connection;
import java.sql.PreparedStatement;
import java.sql.Statement;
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
             Connection connection = connections.open();
             PreparedStatement statement = connection.prepareStatement(insertSQL)) {
            applySessionSettings(connection);
            int writeBatchSize = writeBatchSize();
            int batchRows = 0;
            for (Record record : records) {
                bind(statement, record, columns);
                statement.addBatch();
                rows++;
                batchRows++;
                if (batchRows >= writeBatchSize) {
                    statement.executeBatch();
                    batchRows = 0;
                }
            }
            if (batchRows > 0) {
                statement.executeBatch();
            }
        }
        return rows;
    }

    int writeBatchSize() {
        if (config.sync.writeBatchSize > 0) {
            return config.sync.writeBatchSize;
        }
        return AccelerationConfig.SyncConfig.DEFAULT_WRITE_BATCH_SIZE;
    }

    private static void applySessionSettings(Connection connection) throws Exception {
        try (Statement statement = connection.createStatement()) {
            statement.execute(distributedForegroundInsertSQL());
        }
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

    private static void bind(PreparedStatement statement, Record record, List<String> columns) throws Exception {
        for (int index = 0; index < columns.size(); index++) {
            statement.setObject(index + 1, normalize(record.getField(columns.get(index))));
        }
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

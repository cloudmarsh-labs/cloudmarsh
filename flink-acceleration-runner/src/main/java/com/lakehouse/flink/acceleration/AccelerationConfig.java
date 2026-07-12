package com.lakehouse.flink.acceleration;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.io.Serializable;

final class AccelerationConfig implements Serializable {
    private static final long serialVersionUID = 1L;

    String mode = "append_sql";
    String sql = "";
    String sqlFile = "";
    final IcebergConfig iceberg = new IcebergConfig();
    final ClickHouseConfig clickhouse = new ClickHouseConfig();
    final SyncConfig sync = new SyncConfig();

    static final class IcebergConfig implements Serializable {
        private static final long serialVersionUID = 1L;

        String catalogName = "lakehouse";
        String catalogImpl = "org.apache.iceberg.rest.RESTCatalog";
        String database;
        String table;
        final Map<String, String> properties = new LinkedHashMap<>();
    }

    static final class ClickHouseConfig implements Serializable {
        private static final long serialVersionUID = 1L;

        String jdbcUrl;
        String database;
        String table;
        String localTable;
        String cluster;
        String username;
        String password;
    }

    static final class SyncConfig implements Serializable {
        private static final long serialVersionUID = 1L;
        static final int DEFAULT_WRITE_BATCH_SIZE = 10_000;
        static final int MAX_WRITE_BATCH_SIZE = 100_000;
        static final int MAX_WRITE_PARALLELISM = 32;

        String id = "";
        String pollInterval = "30s";
        String startMode = "table_scan_then_incremental";
        String versionField = "";
        int writeBatchSize = DEFAULT_WRITE_BATCH_SIZE;
        int writeParallelism = 0;
        long snapshotId;
        String targetTable = "";
        final List<String> primaryKeys = new ArrayList<>();
        final List<String> columns = new ArrayList<>();
    }
}

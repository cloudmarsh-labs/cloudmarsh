package com.lakehouse.flink.acceleration;

import org.junit.jupiter.api.Test;

import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

class AccelerationSqlRunnerTest {
    @Test
    void splitStatementsKeepsSemicolonsInsideQuotedValuesAndHints() {
        String sql = """
                CREATE CATALOG lakehouse WITH (
                  'uri' = 'http://example/catalog;v1'
                );
                -- a comment with ;
                CREATE TABLE sink (
                  name STRING
                ) WITH (
                  'connector' = 'jdbc'
                );
                INSERT INTO sink
                SELECT name
                FROM src /*+ OPTIONS('streaming'='true', 'monitor-interval'='30s') */;
                """;

        List<String> statements = AccelerationSqlRunner.splitStatements(sql);

        assertEquals(3, statements.size());
        assertEquals("CREATE CATALOG lakehouse WITH (\n  'uri' = 'http://example/catalog;v1'\n)", statements.get(0));
        assertEquals("-- a comment with ;\nCREATE TABLE sink (\n  name STRING\n) WITH (\n  'connector' = 'jdbc'\n)", statements.get(1));
        assertEquals("INSERT INTO sink\nSELECT name\nFROM src /*+ OPTIONS('streaming'='true', 'monitor-interval'='30s') */", statements.get(2));
    }

    @Test
    void configLoaderReadsRunnerSyncIdAndColumns() throws Exception {
        Path configFile = Files.createTempFile("acceleration-runner", ".yaml");
        Files.writeString(configFile, """
                version: 1
                mode: "upsert_latest"
                sqlFile: "/rendered-sql/statements.sql"
                iceberg:
                  catalogName: "lakehouse"
                  catalogImpl: "org.apache.iceberg.rest.RESTCatalog"
                  database: "analytics"
                  table: "orders"
                  properties:
                    uri: "http://amoro.example"
                clickhouse:
                  jdbcUrl: "jdbc:clickhouse://clickhouse.example:8123/analytics"
                  database: "analytics"
                  table: "orders"
                  localTable: "orders_local"
                  cluster: "lakehouse-ck-ha"
                  username: "default"
                  password: ""
                sync:
                  id: "lakehouse.analytics.orders.analytics.orders"
                  pollInterval: "30s"
                  startMode: "table_scan_then_incremental"
                  versionField: "biz_time"
                  writeBatchSize: 5000
                  writeParallelism: 4
                  snapshotId: 2207957646565755605
                  targetTable: "orders__shadow_2207957646565755605"
                  primaryKeys:
                    - "order_id"
                  columns:
                    - "order_id"
                    - "biz_time"
                sql: |
                  INSERT INTO sink SELECT * FROM source
                """);

        AccelerationConfig config = AccelerationConfigLoader.load(configFile);

        assertEquals("upsert_latest", config.mode);
        assertEquals("/rendered-sql/statements.sql", config.sqlFile);
        assertEquals("orders_local", config.clickhouse.localTable);
        assertEquals("lakehouse-ck-ha", config.clickhouse.cluster);
        assertEquals("lakehouse.analytics.orders.analytics.orders", config.sync.id);
        assertEquals(5000, config.sync.writeBatchSize);
        assertEquals(4, config.sync.writeParallelism);
        assertEquals(2207957646565755605L, config.sync.snapshotId);
        assertEquals("orders__shadow_2207957646565755605", config.sync.targetTable);
        assertEquals(List.of("order_id"), config.sync.primaryKeys);
        assertEquals(List.of("order_id", "biz_time"), config.sync.columns);
        assertEquals("INSERT INTO sink SELECT * FROM source", config.sql);
    }

    @Test
    void configLoaderReadsFourSpaceIndentedSyncWriteSettings() throws Exception {
        Path configFile = Files.createTempFile("acceleration-runner-four-space", ".yaml");
        Files.writeString(configFile, """
                version: 1
                mode: "upsert_latest"
                iceberg:
                    database: "analytics"
                    table: "orders"
                    properties:
                        uri: "http://amoro.example"
                clickhouse:
                    jdbcUrl: "jdbc:clickhouse://clickhouse.example:8123/analytics"
                    database: "analytics"
                    table: "orders"
                    localTable: "orders_local"
                sync:
                    writeBatchSize: 7500
                    writeParallelism: 6
                    primaryKeys:
                        - "order_id"
                    columns:
                        - "order_id"
                        - "biz_time"
                sql: |
                    INSERT INTO sink SELECT * FROM source
                """);

        AccelerationConfig config = AccelerationConfigLoader.load(configFile);

        assertEquals(7500, config.sync.writeBatchSize);
        assertEquals(6, config.sync.writeParallelism);
        assertEquals("http://amoro.example", config.iceberg.properties.get("uri"));
        assertEquals(List.of("order_id"), config.sync.primaryKeys);
        assertEquals(List.of("order_id", "biz_time"), config.sync.columns);
        assertEquals("INSERT INTO sink SELECT * FROM source", config.sql);
    }

    @Test
    void detectsRunnerConfigByContentWhenFileNameIsNotYaml() {
        String config = """
                version: 1
                mode: "upsert_latest"
                iceberg:
                  database: "analytics"
                clickhouse:
                  database: "analytics"
                sync:
                  id: "orders-sync"
                """;

        assertTrue(AccelerationSqlRunner.looksLikeRunnerConfig(config));
        assertFalse(AccelerationSqlRunner.looksLikeRunnerConfig("SELECT * FROM source"));
    }
}

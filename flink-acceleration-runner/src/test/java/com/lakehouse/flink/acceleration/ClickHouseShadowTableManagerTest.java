package com.lakehouse.flink.acceleration;

import org.junit.jupiter.api.Test;

import java.lang.reflect.InvocationHandler;
import java.lang.reflect.Proxy;
import java.sql.Connection;
import java.sql.Driver;
import java.sql.DriverManager;
import java.sql.DriverPropertyInfo;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Statement;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Properties;
import java.util.logging.Logger;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

class ClickHouseShadowTableManagerTest {

    @Test
    void buildShadowTableNameAppendsSnapshotSuffix() {
        String shadow = ClickHouseShadowTableManager.buildShadowTableName("orders_local", 12345L);

        assertEquals("orders_local__shadow_12345", shadow);
    }

    @Test
    void buildShadowTableNameStripsExistingSnapshotSuffix() {
        String shadow = ClickHouseShadowTableManager.buildShadowTableName("orders_local__shadow_1001", 1002L);

        assertEquals("orders_local__shadow_1002", shadow);
    }

    @Test
    void buildShadowTableNameAppendsSanitizedAttemptToken() {
        String shadow = ClickHouseShadowTableManager.buildShadowTableName(
                "orders_local__shadow_1001",
                1002L,
                "attempt-a");

        assertEquals("orders_local__shadow_1002_attempt_a", shadow);
    }

    @Test
    void buildShadowTableNameKeepsSnapshotSuffixWhenBaseIsTruncated() {
        String longBase = "x".repeat(260);

        String shadow = ClickHouseShadowTableManager.buildShadowTableName(longBase, 42L);

        assertEquals(255, shadow.length());
        assertTrue(shadow.endsWith("__shadow_42"), shadow);
    }

    @Test
    void rewriteCreateTableNameRemovesUuidAndReplacesQualifiedName() {
        String createSQL = """
                CREATE TABLE `analytics`.`orders_local` UUID '8d7d6c3b-7c4a-4f6a-bb01-001122334455'
                ON CLUSTER `main`
                (
                  `id` Int64
                )
                ENGINE = ReplicatedMergeTree('/clickhouse/{installation}/{cluster}/tables/{shard}/{database}/{table}', '{replica}')
                ORDER BY (`id`)
                """;

        String rewritten = ClickHouseShadowTableManager.rewriteCreateTableName(
                createSQL,
                "orders_local",
                "orders_local__shadow_12345");

        assertTrue(rewritten.startsWith("CREATE TABLE `analytics`.`orders_local__shadow_12345`"), rewritten);
        assertFalse(rewritten.contains("UUID '8d7d6c3b-7c4a-4f6a-bb01-001122334455'"), rewritten);
    }

    @Test
    void rewriteReplicatedEnginePathUsesShadowTablePathWhenOriginalPathIsConcrete() {
        String createSQL = """
                CREATE TABLE test_database.`collector_20260629_local__shadow_5094869142600246174`
                (
                    `server` String,
                    `timestmp` DateTime64(3)
                )
                ENGINE = ReplicatedReplacingMergeTree('/clickhouse/{installation}/{cluster}/tables/{shard}/test_database/collector_20260629_local', '{replica}', timestmp)
                PARTITION BY tuple()
                ORDER BY (server, timestmp)
                """;

        String rewritten = ClickHouseShadowTableManager.rewriteReplicatedEnginePath(
                createSQL,
                "collector_20260629_local",
                "collector_20260629_local__shadow_5094869142600246174");

        assertTrue(
                rewritten.contains("/test_database/collector_20260629_local__shadow_5094869142600246174'"),
                rewritten);
        assertFalse(
                rewritten.contains("/test_database/collector_20260629_local'"),
                rewritten);
    }

    @Test
    void rewriteReplicatedEnginePathLeavesTableMacroPathForClickHouseExpansion() {
        String createSQL = """
                CREATE TABLE `analytics`.`orders_local__shadow_12345`
                (
                  `id` Int64
                )
                ENGINE = ReplicatedMergeTree('/clickhouse/{installation}/{cluster}/tables/{shard}/{database}/{table}', '{replica}')
                ORDER BY (`id`)
                """;

        String rewritten = ClickHouseShadowTableManager.rewriteReplicatedEnginePath(
                createSQL,
                "orders_local",
                "orders_local__shadow_12345");

        assertEquals(createSQL, rewritten);
    }

    @Test
    void rewriteReplicatedPathValueReplacesPreviousShadowPathSegment() {
        String rewritten = ClickHouseShadowTableManager.rewriteReplicatedPathValue(
                "/clickhouse/ch-prod/main/tables/{shard}/test_database/collector_20260629_local__shadow_1001",
                "collector_20260629_local__shadow_1001",
                "collector_20260629_local__shadow_1002");

        assertEquals(
                "/clickhouse/ch-prod/main/tables/{shard}/test_database/collector_20260629_local__shadow_1002",
                rewritten);
    }

    @Test
    void rewriteReplicatedPathValueRemovesNestedShadowSegmentsFromPreviousBug() {
        String rewritten = ClickHouseShadowTableManager.rewriteReplicatedPathValue(
                "/clickhouse/ch-prod/main/tables/{shard}/test_database/collector_20260629_local__shadow_1001/collector_20260629_local__shadow_1001",
                "collector_20260629_local",
                "collector_20260629_local__shadow_1002");

        assertEquals(
                "/clickhouse/ch-prod/main/tables/{shard}/test_database/collector_20260629_local__shadow_1002",
                rewritten);
    }

    @Test
    void rewriteDistributedLocalReferencePointsToShadowLocalTable() {
        String createSQL = """
                CREATE TABLE `analytics`.`orders`
                ON CLUSTER `main`
                AS `analytics`.`orders_local`
                ENGINE = Distributed(
                  'main',
                  'analytics',
                  'orders_local',
                  cityHash64(`id`)
                )
                """;

        String rewritten = ClickHouseShadowTableManager.rewriteDistributedLocalReference(
                createSQL,
                "analytics",
                "orders_local",
                "orders_local__shadow_12345");

        assertTrue(rewritten.contains("'orders_local__shadow_12345'"), rewritten);
        assertFalse(rewritten.contains("'orders_local',"), rewritten);
        assertTrue(rewritten.contains("AS `analytics`.`orders_local__shadow_12345`"), rewritten);
    }

    @Test
    void rewriteDistributedLocalReferenceHandlesLowerCaseEngineKeyword() {
        String createSQL = """
                CREATE TABLE `analytics`.`orders`
                ENGINE=distributed(
                  'main',
                  'analytics',
                  'orders_local',
                  cityHash64(`id`)
                )
                """;

        String rewritten = ClickHouseShadowTableManager.rewriteDistributedLocalReference(
                createSQL,
                "analytics",
                "orders_local",
                "orders_local__shadow_12345");

        assertTrue(rewritten.contains("'orders_local__shadow_12345'"), rewritten);
        assertEquals("orders_local__shadow_12345",
                ClickHouseShadowTableManager.extractDistributedLocalTable(rewritten));
    }

    @Test
    void rewriteDistributedLocalReferenceFailsWhenDistributedStillPointsToOnlineLocal() {
        String createSQL = """
                CREATE TABLE `analytics`.`orders`
                ENGINE = Distributed(
                  'main',
                  'analytics',
                  'different_local',
                  cityHash64(`id`)
                )
                """;

        IllegalStateException error = assertThrows(IllegalStateException.class,
                () -> ClickHouseShadowTableManager.rewriteDistributedLocalReference(
                        createSQL,
                        "analytics",
                        "orders_local",
                        "orders_local__shadow_12345"));

        assertTrue(error.getMessage().contains("different_local"), error.getMessage());
    }

    @Test
    void rewriteOnClusterClauseInsertsClusterWhenShowCreateOmitsIt() {
        String createSQL = """
                CREATE TABLE `analytics`.`orders_local`
                (
                  `id` Int64
                )
                ENGINE = MergeTree
                ORDER BY (`id`)
                """;

        String rewritten = ClickHouseShadowTableManager.rewriteOnClusterClause(createSQL, "{cluster}");

        assertTrue(
                rewritten.startsWith("CREATE TABLE `analytics`.`orders_local` ON CLUSTER '{cluster}'"),
                rewritten);
    }

    @Test
    void prepareCreatesShadowTablesFromOnlineDefinitions() throws Exception {
        FakeJdbcDriver driver = new FakeJdbcDriver();
        driver.addQueryResult(
                "SHOW CREATE TABLE `business_data_agg`.`orders`",
                "CREATE TABLE business_data_agg.orders ON CLUSTER `lakehouse-ck-ha` AS business_data_agg.orders_local "
                        + "ENGINE = Distributed('{cluster}', 'business_data_agg', 'orders_local', cityHash64(id))");
        driver.addQueryResult(
                "SHOW CREATE TABLE `business_data_agg`.`orders_local`",
                "CREATE TABLE business_data_agg.orders_local UUID 'f5a2f2fc-6ca9-4a9f-8b4c-85c76d8a5344' "
                        + "ON CLUSTER `lakehouse-ck-ha` (id UInt64) "
                        + "ENGINE = ReplicatedReplacingMergeTree('/clickhouse/ch-prod/main/tables/{shard}/business_data_agg/orders_local', '{replica}', id) "
                        + "ORDER BY id");
        AccelerationConfig config = newConfig(driver.url());

        ShadowRefreshPlan plan;
        DriverManager.registerDriver(driver);
        try {
            ClickHouseShadowTableManager manager =
                    newManager(config);
            plan = manager.prepare(42L);
        } finally {
            DriverManager.deregisterDriver(driver);
        }

        assertEquals("orders", plan.onlineDistributedTable());
        assertEquals("orders_local", plan.onlineLocalTable());
        assertEquals("orders_local__shadow_42_attempt_a", plan.shadowLocalTable());
        assertEquals("orders__shadow_42_attempt_a", plan.shadowDistributedTable());

        List<String> executed = driver.executedSql();
        assertEquals(4, executed.size(), executed.toString());
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders__shadow_42_attempt_a` ON CLUSTER '{cluster}' SYNC",
                executed.get(0));
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders_local__shadow_42_attempt_a` ON CLUSTER '{cluster}' SYNC",
                executed.get(1));
        assertTrue(executed.get(2).contains("CREATE TABLE business_data_agg.`orders_local__shadow_42_attempt_a`"), executed.get(2));
        assertTrue(executed.get(2).contains("ON CLUSTER '{cluster}'"), executed.get(2));
        assertFalse(executed.get(2).contains(" UUID "), executed.get(2));
        assertTrue(
                executed.get(2).contains("/business_data_agg/orders_local__shadow_42_attempt_a'"),
                executed.get(2));
        assertFalse(
                executed.get(2).contains("/business_data_agg/orders_local'"),
                executed.get(2));
        assertTrue(executed.get(3).contains("CREATE TABLE business_data_agg.`orders__shadow_42_attempt_a`"), executed.get(3));
        assertTrue(executed.get(3).contains("ON CLUSTER '{cluster}'"), executed.get(3));
        assertTrue(executed.get(3).contains("Distributed('{cluster}'"), executed.get(3));
        assertTrue(executed.get(3).contains("'orders_local__shadow_42_attempt_a'"), executed.get(3));
        assertTrue(driver.queryLog().contains("SHOW CREATE TABLE `business_data_agg`.`orders`"), driver.queryLog().toString());
        assertTrue(driver.queryLog().contains("SHOW CREATE TABLE `business_data_agg`.`orders_local`"), driver.queryLog().toString());
        assertNoClusterTopologyQueries(driver.queryLog());
    }

    @Test
    void prepareUsesCurrentDistributedLocalButStableBaseShadowName() throws Exception {
        FakeJdbcDriver driver = new FakeJdbcDriver();
        driver.addQueryResultSequence(
                "SHOW CREATE TABLE `business_data_agg`.`orders`",
                "CREATE TABLE business_data_agg.orders ON CLUSTER `lakehouse-ck-ha` "
                        + "AS business_data_agg.orders_local__shadow_1001 "
                        + "ENGINE = Distributed('{cluster}', 'business_data_agg', 'orders_local__shadow_1001', cityHash64(id))",
                "CREATE TABLE business_data_agg.orders ON CLUSTER `lakehouse-ck-ha` "
                        + "AS business_data_agg.orders_local "
                        + "ENGINE = Distributed('{cluster}', 'business_data_agg', 'orders_local', cityHash64(id))");
        driver.addQueryResult(
                "SHOW CREATE TABLE `business_data_agg`.`orders_local__shadow_1001`",
                "CREATE TABLE business_data_agg.orders_local__shadow_1001 "
                        + "ON CLUSTER `lakehouse-ck-ha` (id UInt64) "
                        + "ENGINE = ReplicatedReplacingMergeTree('/clickhouse/ch-prod/main/tables/{shard}/business_data_agg/orders_local__shadow_1001', '{replica}', id) "
                        + "ORDER BY id");
        AccelerationConfig config = newConfig(driver.url());
        config.clickhouse.localTable = "orders_local";

        ShadowRefreshPlan plan;
        DriverManager.registerDriver(driver);
        try {
            ClickHouseShadowTableManager manager =
                    newManager(config);
            plan = manager.prepare(1002L);
        } finally {
            DriverManager.deregisterDriver(driver);
        }

        assertEquals("orders", plan.onlineDistributedTable());
        assertEquals("orders_local__shadow_1001", plan.onlineLocalTable());
        assertEquals("orders_local__shadow_1002_attempt_a", plan.shadowLocalTable());
        assertEquals("orders__shadow_1002_attempt_a", plan.shadowDistributedTable());

        List<String> executed = driver.executedSql();
        assertEquals(4, executed.size(), executed.toString());
        assertTrue(executed.get(2).contains("CREATE TABLE business_data_agg.`orders_local__shadow_1002_attempt_a`"), executed.get(2));
        assertTrue(
                executed.get(2).contains("/business_data_agg/orders_local__shadow_1002_attempt_a'"),
                executed.get(2));
        assertFalse(
                executed.get(2).contains("orders_local__shadow_1001/orders_local__shadow_1002_attempt_a"),
                executed.get(2));
        assertTrue(executed.get(3).contains("'orders_local__shadow_1002_attempt_a'"), executed.get(3));
        assertFalse(executed.get(3).contains("'orders_local__shadow_1001'"), executed.get(3));
    }

    @Test
    void prepareFallsBackToConfiguredBaseLocalWhenOnlineShadowLocalIsMissing() throws Exception {
        FakeJdbcDriver driver = new FakeJdbcDriver();
        driver.addQueryResultSequence(
                "SHOW CREATE TABLE `business_data_agg`.`orders`",
                "CREATE TABLE business_data_agg.orders ON CLUSTER `lakehouse-ck-ha` "
                        + "AS business_data_agg.orders_local__shadow_1001 "
                        + "ENGINE = Distributed('{cluster}', 'business_data_agg', 'orders_local__shadow_1001', cityHash64(id))",
                "CREATE TABLE business_data_agg.orders ON CLUSTER `lakehouse-ck-ha` "
                        + "AS business_data_agg.orders_local "
                        + "ENGINE = Distributed('{cluster}', 'business_data_agg', 'orders_local', cityHash64(id))");
        driver.addQueryResult(
                "SHOW CREATE TABLE `business_data_agg`.`orders_local`",
                "CREATE TABLE business_data_agg.orders_local "
                        + "ON CLUSTER `lakehouse-ck-ha` (id UInt64) "
                        + "ENGINE = ReplicatedReplacingMergeTree('/clickhouse/ch-prod/main/tables/{shard}/business_data_agg/orders_local', '{replica}', id) "
                        + "ORDER BY id");
        AccelerationConfig config = newConfig(driver.url());
        config.clickhouse.localTable = "orders_local";

        ShadowRefreshPlan plan;
        DriverManager.registerDriver(driver);
        try {
            ClickHouseShadowTableManager manager =
                    newManager(config);
            plan = manager.prepare(1002L);
        } finally {
            DriverManager.deregisterDriver(driver);
        }

        assertEquals("orders_local__shadow_1001", plan.onlineLocalTable());
        assertEquals("orders_local__shadow_1002_attempt_a", plan.shadowLocalTable());
        assertTrue(driver.queryLog().contains(
                "SHOW CREATE TABLE `business_data_agg`.`orders_local__shadow_1001`"),
                driver.queryLog().toString());
        assertTrue(driver.queryLog().contains(
                "SHOW CREATE TABLE `business_data_agg`.`orders_local`"),
                driver.queryLog().toString());

        List<String> executed = driver.executedSql();
        assertEquals(4, executed.size(), executed.toString());
        assertTrue(executed.get(2).contains("CREATE TABLE business_data_agg.`orders_local__shadow_1002_attempt_a`"), executed.get(2));
        assertTrue(
                executed.get(2).contains("/business_data_agg/orders_local__shadow_1002_attempt_a'"),
                executed.get(2));
        assertTrue(executed.get(3).contains("'orders_local__shadow_1002_attempt_a'"), executed.get(3));
        assertFalse(executed.get(3).contains("'orders_local__shadow_1001'"), executed.get(3));
    }

    @Test
    void prepareFallsBackToConfiguredLocalTableWhenDistributedDefinitionDoesNotExposeIt() throws Exception {
        FakeJdbcDriver driver = new FakeJdbcDriver();
        driver.addQueryResult(
                "SHOW CREATE TABLE `business_data_agg`.`orders`",
                "CREATE TABLE business_data_agg.orders ON CLUSTER `lakehouse-ck-ha` (id UInt64) ENGINE = MergeTree ORDER BY id");
        driver.addQueryResult(
                "SHOW CREATE TABLE `business_data_agg`.`orders_local_fallback`",
                "CREATE TABLE business_data_agg.orders_local_fallback ON CLUSTER `lakehouse-ck-ha` "
                        + "(id UInt64) ENGINE = MergeTree ORDER BY id");
        AccelerationConfig config = newConfig(driver.url());
        config.clickhouse.localTable = "orders_local_fallback";

        DriverManager.registerDriver(driver);
        try {
            ClickHouseShadowTableManager manager =
                    newManager(config);
            ShadowRefreshPlan plan = manager.prepare(7L);

            assertEquals("orders_local_fallback", plan.onlineLocalTable());
            assertTrue(driver.queryLog().contains("SHOW CREATE TABLE `business_data_agg`.`orders`"), driver.queryLog().toString());
            assertTrue(driver.queryLog().contains("SHOW CREATE TABLE `business_data_agg`.`orders_local_fallback`"), driver.queryLog().toString());
            assertNoClusterTopologyQueries(driver.queryLog());
        } finally {
            DriverManager.deregisterDriver(driver);
        }
    }

    @Test
    void activateExchangesOnlineAndShadowTablesThenDropsShadowTables() throws Exception {
        FakeJdbcDriver driver = new FakeJdbcDriver();
        driver.addQueryResult(
                "SHOW CREATE TABLE `business_data_agg`.`orders_local`",
                "CREATE TABLE business_data_agg.orders_local ON CLUSTER `lakehouse-ck-ha` "
                        + "(id UInt64) ENGINE = ReplicatedReplacingMergeTree('/clickhouse/ch-prod/main/tables/{shard}/business_data_agg/orders_local', '{replica}', id) "
                        + "ORDER BY id");
        AccelerationConfig config = newConfig(driver.url());
        ShadowRefreshPlan plan = new ShadowRefreshPlan(
                "orders",
                "orders_local",
                "orders_local__shadow_42_attempt_a",
                "orders__shadow_42_attempt_a");

        DriverManager.registerDriver(driver);
        try {
            ClickHouseShadowTableManager manager =
                    newManager(config);
            manager.activate(plan);
        } finally {
            DriverManager.deregisterDriver(driver);
        }

        List<String> executed = driver.executedSql();
        assertEquals(3, executed.size(), executed.toString());
        assertEquals(
                "EXCHANGE TABLES `business_data_agg`.`orders_local` AND `business_data_agg`.`orders_local__shadow_42_attempt_a` "
                        + "ON CLUSTER '{cluster}'",
                executed.get(0));
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders__shadow_42_attempt_a` ON CLUSTER '{cluster}' SYNC",
                executed.get(1));
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders_local__shadow_42_attempt_a` ON CLUSTER '{cluster}' SYNC",
                executed.get(2));
    }

    @Test
    void activateKeepsConfiguredBaseLocalTableAfterShadowSwitch() throws Exception {
        FakeJdbcDriver driver = new FakeJdbcDriver();
        driver.addQueryResult(
                "SHOW CREATE TABLE `business_data_agg`.`orders_local`",
                "CREATE TABLE business_data_agg.orders_local ON CLUSTER `lakehouse-ck-ha` "
                        + "(id UInt64) ENGINE = ReplicatedReplacingMergeTree('/clickhouse/ch-prod/main/tables/{shard}/business_data_agg/orders_local', '{replica}', id) "
                        + "ORDER BY id");
        AccelerationConfig config = newConfig(driver.url());
        config.clickhouse.localTable = "orders_local";
        ShadowRefreshPlan plan = new ShadowRefreshPlan(
                "orders",
                "orders_local",
                "orders_local__shadow_42_attempt_a",
                "orders__shadow_42_attempt_a");

        DriverManager.registerDriver(driver);
        try {
            ClickHouseShadowTableManager manager =
                    newManager(config);
            manager.activate(plan);
        } finally {
            DriverManager.deregisterDriver(driver);
        }

        List<String> executed = driver.executedSql();
        assertEquals(3, executed.size(), executed.toString());
        assertEquals(
                "EXCHANGE TABLES `business_data_agg`.`orders_local` AND `business_data_agg`.`orders_local__shadow_42_attempt_a` "
                        + "ON CLUSTER '{cluster}'",
                executed.get(0));
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders__shadow_42_attempt_a` ON CLUSTER '{cluster}' SYNC",
                executed.get(1));
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders_local__shadow_42_attempt_a` ON CLUSTER '{cluster}' SYNC",
                executed.get(2));
    }

    @Test
    void activateDoesNotFailWhenPostExchangeCleanupFails() throws Exception {
        FakeJdbcDriver driver = new FakeJdbcDriver();
        driver.addQueryResult(
                "SHOW CREATE TABLE `business_data_agg`.`orders_local`",
                "CREATE TABLE business_data_agg.orders_local ON CLUSTER `lakehouse-ck-ha` "
                        + "(id UInt64) ENGINE = ReplicatedReplacingMergeTree('/clickhouse/ch-prod/main/tables/{shard}/business_data_agg/orders_local', '{replica}', id) "
                        + "ORDER BY id");
        driver.failOnExecuteContaining(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders_local__shadow_42_attempt_a`",
                new SQLException("shadow local already gone"));
        AccelerationConfig config = newConfig(driver.url());
        ShadowRefreshPlan plan = new ShadowRefreshPlan(
                "orders",
                "orders_local",
                "orders_local__shadow_42_attempt_a",
                "orders__shadow_42_attempt_a");

        DriverManager.registerDriver(driver);
        try {
            ClickHouseShadowTableManager manager =
                    newManager(config);
            assertDoesNotThrow(() -> manager.activate(plan));
        } finally {
            DriverManager.deregisterDriver(driver);
        }

        List<String> executed = driver.executedSql();
        assertEquals(5, executed.size(), executed.toString());
        assertEquals(
                "EXCHANGE TABLES `business_data_agg`.`orders_local` AND `business_data_agg`.`orders_local__shadow_42_attempt_a` "
                        + "ON CLUSTER '{cluster}'",
                executed.get(0));
    }

    @Test
    void activateSwitchesDistributedTableBackToStableLocalWhenOnlinePointsToPreviousShadow() throws Exception {
        FakeJdbcDriver driver = new FakeJdbcDriver();
        driver.addQueryResult(
                "SHOW CREATE TABLE `business_data_agg`.`orders_local`",
                "CREATE TABLE business_data_agg.orders_local ON CLUSTER `lakehouse-ck-ha` "
                        + "(id UInt64) ENGINE = ReplicatedReplacingMergeTree('/clickhouse/ch-prod/main/tables/{shard}/business_data_agg/orders_local', '{replica}', id) "
                        + "ORDER BY id");
        driver.addQueryResult(
                "SHOW CREATE TABLE `business_data_agg`.`orders`",
                "CREATE TABLE business_data_agg.orders ON CLUSTER `lakehouse-ck-ha` "
                        + "AS business_data_agg.orders_local__shadow_1001 "
                        + "ENGINE = Distributed('{cluster}', 'business_data_agg', 'orders_local__shadow_1001', cityHash64(id))");
        AccelerationConfig config = newConfig(driver.url());
        config.clickhouse.localTable = "orders_local";
        ShadowRefreshPlan plan = new ShadowRefreshPlan(
                "orders",
                "orders_local__shadow_1001",
                "orders_local__shadow_1002_attempt_a",
                "orders__shadow_1002_attempt_a");

        DriverManager.registerDriver(driver);
        try {
            ClickHouseShadowTableManager manager =
                    newManager(config);
            manager.activate(plan);
        } finally {
            DriverManager.deregisterDriver(driver);
        }

        List<String> executed = driver.executedSql();
        assertEquals(7, executed.size(), executed.toString());
        assertEquals(
                "EXCHANGE TABLES `business_data_agg`.`orders_local` AND `business_data_agg`.`orders_local__shadow_1002_attempt_a` "
                        + "ON CLUSTER '{cluster}'",
                executed.get(0));
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders__shadow_1002_attempt_a` ON CLUSTER '{cluster}' SYNC",
                executed.get(1));
        assertTrue(executed.get(2).contains("CREATE TABLE business_data_agg.`orders__shadow_1002_attempt_a`"), executed.get(2));
        assertTrue(executed.get(2).contains("'orders_local'"), executed.get(2));
        assertFalse(executed.get(2).contains("'orders_local__shadow_1001'"), executed.get(2));
        assertEquals(
                "EXCHANGE TABLES `business_data_agg`.`orders` AND `business_data_agg`.`orders__shadow_1002_attempt_a` "
                        + "ON CLUSTER '{cluster}'",
                executed.get(3));
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders__shadow_1002_attempt_a` ON CLUSTER '{cluster}' SYNC",
                executed.get(4));
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders_local__shadow_1001` ON CLUSTER '{cluster}' SYNC",
                executed.get(5));
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders_local__shadow_1002_attempt_a` ON CLUSTER '{cluster}' SYNC",
                executed.get(6));
    }

    @Test
    void cleanupContinuesWhenDroppingDistributedShadowFails() throws Exception {
        FakeJdbcDriver driver = new FakeJdbcDriver();
        driver.failOnExecuteContaining("`orders__shadow_42_attempt_a`", new SQLException("distributed drop failed"));
        AccelerationConfig config = newConfig(driver.url());
        ShadowRefreshPlan plan = new ShadowRefreshPlan(
                "orders",
                "orders_local",
                "orders_local__shadow_42_attempt_a",
                "orders__shadow_42_attempt_a");

        DriverManager.registerDriver(driver);
        try {
            ClickHouseShadowTableManager manager =
                    newManager(config);
            assertDoesNotThrow(() -> manager.cleanup(plan));
        } finally {
            DriverManager.deregisterDriver(driver);
        }

        List<String> executed = driver.executedSql();
        assertEquals(4, executed.size(), executed.toString());
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders__shadow_42_attempt_a` ON CLUSTER '{cluster}' SYNC",
                executed.get(0));
        assertEquals(executed.get(0), executed.get(1));
        assertEquals(executed.get(0), executed.get(2));
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders_local__shadow_42_attempt_a` ON CLUSTER '{cluster}' SYNC",
                executed.get(3));
    }

    @Test
    void cleanupStaleShadowsDropsDistributedFirstAndProtectsActiveLocal() throws Exception {
        FakeJdbcDriver driver = new FakeJdbcDriver();
        driver.addQueryResult(
                "SHOW CREATE TABLE `business_data_agg`.`orders`",
                "CREATE TABLE business_data_agg.orders "
                        + "ENGINE = Distributed('{cluster}', 'business_data_agg', 'orders_local__shadow_active')");
        driver.addQueryResults(
                "SELECT name FROM system.tables WHERE database = 'business_data_agg' "
                        + "AND (startsWith(name, 'orders__shadow_') OR startsWith(name, 'orders_local__shadow_'))",
                List.of(
                        "orders_local__shadow_stale",
                        "orders__shadow_stale",
                        "orders_local__shadow_active"));
        AccelerationConfig config = newConfig(driver.url());
        config.clickhouse.localTable = "orders_local";

        DriverManager.registerDriver(driver);
        try {
            newManager(config).cleanupStaleShadows();
        } finally {
            DriverManager.deregisterDriver(driver);
        }

        List<String> executed = driver.executedSql();
        assertEquals(2, executed.size(), executed.toString());
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders__shadow_stale` ON CLUSTER '{cluster}' SYNC",
                executed.get(0));
        assertEquals(
                "DROP TABLE IF EXISTS `business_data_agg`.`orders_local__shadow_stale` ON CLUSTER '{cluster}' SYNC",
                executed.get(1));
    }

    @Test
    void prepareFailsWhenShowCreateIsMissing() throws Exception {
        FakeJdbcDriver driver = new FakeJdbcDriver();
        AccelerationConfig config = newConfig(driver.url());

        DriverManager.registerDriver(driver);
        try {
            ClickHouseShadowTableManager manager =
                    newManager(config);
            IllegalStateException error = assertThrows(IllegalStateException.class, () -> manager.prepare(1L));
            assertTrue(error.getMessage().contains("SHOW CREATE returned no rows"), error.getMessage());
        } finally {
            DriverManager.deregisterDriver(driver);
        }
    }

    private static AccelerationConfig newConfig(String jdbcUrl) {
        AccelerationConfig config = new AccelerationConfig();
        config.clickhouse.jdbcUrl = jdbcUrl;
        config.clickhouse.database = "business_data_agg";
        config.clickhouse.table = "orders";
        config.clickhouse.cluster = "{cluster}";
        return config;
    }

    private static ClickHouseShadowTableManager newManager(AccelerationConfig config) {
        return new ClickHouseShadowTableManager(
                config,
                new ClickHouseConnectionFactory(config.clickhouse),
                () -> "attempt_a",
                millis -> {
                });
    }

    private static void assertNoClusterTopologyQueries(List<String> queries) {
        for (String query : queries) {
            assertFalse(query.contains("clusterAllReplicas"), queries.toString());
            assertFalse(query.contains("system.clusters"), queries.toString());
        }
    }

    private static final class FakeJdbcDriver implements Driver {
        private final Map<String, List<String>> queryResults = new HashMap<>();
        private final Map<String, List<List<String>>> queryResultSequences = new HashMap<>();
        private final Map<String, Integer> queryResultSequenceIndexes = new HashMap<>();
        private final Map<String, SQLException> executeFailures = new HashMap<>();
        private final List<String> executedSql = new ArrayList<>();
        private final List<String> queryLog = new ArrayList<>();

        String url() {
            return "jdbc:fake-clickhouse:shadow-tests";
        }

        void addQueryResult(String sql, String value) {
            queryResults.put(sql, List.of(value));
        }

        void addQueryResults(String sql, List<String> values) {
            queryResults.put(sql, values);
        }

        void addQueryResultSequence(String sql, String... values) {
            List<List<String>> sequence = new ArrayList<>();
            for (String value : values) {
                sequence.add(List.of(value));
            }
            queryResultSequences.put(sql, sequence);
        }

        void failOnExecuteContaining(String token, SQLException error) {
            executeFailures.put(token, error);
        }

        List<String> executedSql() {
            return executedSql;
        }

        List<String> queryLog() {
            return queryLog;
        }

        @Override
        public Connection connect(String url, Properties info) {
            if (!acceptsURL(url)) {
                return null;
            }
            return newConnectionProxy();
        }

        @Override
        public boolean acceptsURL(String url) {
            return url != null && url.startsWith(url());
        }

        @Override
        public DriverPropertyInfo[] getPropertyInfo(String url, Properties info) {
            return new DriverPropertyInfo[0];
        }

        @Override
        public int getMajorVersion() {
            return 1;
        }

        @Override
        public int getMinorVersion() {
            return 0;
        }

        @Override
        public boolean jdbcCompliant() {
            return false;
        }

        @Override
        public Logger getParentLogger() {
            return Logger.getGlobal();
        }

        private Connection newConnectionProxy() {
            InvocationHandler handler = (proxy, method, args) -> {
                String name = method.getName();
                if ("createStatement".equals(name)) {
                    return newStatementProxy();
                }
                if ("close".equals(name)) {
                    return null;
                }
                if ("isClosed".equals(name)) {
                    return false;
                }
                if ("unwrap".equals(name)) {
                    return null;
                }
                if ("isWrapperFor".equals(name)) {
                    return false;
                }
                throw new UnsupportedOperationException("Connection method not implemented in test: " + name);
            };
            return (Connection) Proxy.newProxyInstance(
                    Connection.class.getClassLoader(),
                    new Class[]{Connection.class},
                    handler);
        }

        private Statement newStatementProxy() {
            InvocationHandler handler = (proxy, method, args) -> {
                String name = method.getName();
                if ("executeQuery".equals(name)) {
                    String sql = (String) args[0];
                    queryLog.add(sql);
                    List<String> rows = queryResult(sql);
                    return newResultSetProxy(rows);
                }
                if ("execute".equals(name) || "executeUpdate".equals(name)) {
                    String sql = (String) args[0];
                    executedSql.add(sql);
                    for (Map.Entry<String, SQLException> entry : executeFailures.entrySet()) {
                        if (sql.contains(entry.getKey())) {
                            throw entry.getValue();
                        }
                    }
                    return "executeUpdate".equals(name) ? 0 : false;
                }
                if ("close".equals(name)) {
                    return null;
                }
                if ("unwrap".equals(name)) {
                    return null;
                }
                if ("isWrapperFor".equals(name)) {
                    return false;
                }
                throw new UnsupportedOperationException("Statement method not implemented in test: " + name);
            };
            return (Statement) Proxy.newProxyInstance(
                    Statement.class.getClassLoader(),
                    new Class[]{Statement.class},
                    handler);
        }

        private List<String> defaultQueryResult(String sql) {
            return List.of();
        }

        private List<String> queryResult(String sql) {
            List<List<String>> sequence = queryResultSequences.get(sql);
            if (sequence != null && !sequence.isEmpty()) {
                int index = queryResultSequenceIndexes.getOrDefault(sql, 0);
                queryResultSequenceIndexes.put(sql, index + 1);
                return sequence.get(Math.min(index, sequence.size() - 1));
            }
            return queryResults.getOrDefault(sql, defaultQueryResult(sql));
        }

        private ResultSet newResultSetProxy(List<String> rows) {
            InvocationHandler handler = new InvocationHandler() {
                private int index = -1;

                @Override
                public Object invoke(Object proxy, java.lang.reflect.Method method, Object[] args) {
                    String name = method.getName();
                    if ("next".equals(name)) {
                        index += 1;
                        return index < rows.size();
                    }
                    if ("getString".equals(name)) {
                        return rows.get(index);
                    }
                    if ("close".equals(name)) {
                        return null;
                    }
                    if ("unwrap".equals(name)) {
                        return null;
                    }
                    if ("isWrapperFor".equals(name)) {
                        return false;
                    }
                    throw new UnsupportedOperationException("ResultSet method not implemented in test: " + name);
                }
            };
            return (ResultSet) Proxy.newProxyInstance(
                    ResultSet.class.getClassLoader(),
                    new Class[]{ResultSet.class},
                    handler);
        }
    }
}

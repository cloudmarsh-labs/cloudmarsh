package com.lakehouse.flink.acceleration;

import org.junit.jupiter.api.Test;

import java.lang.reflect.Proxy;
import java.sql.Connection;
import java.sql.Driver;
import java.sql.DriverManager;
import java.sql.DriverPropertyInfo;
import java.sql.PreparedStatement;
import java.sql.Statement;
import java.util.Collections;
import java.util.Properties;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.logging.Logger;

import static org.junit.jupiter.api.Assertions.assertEquals;

class ClickHouseBatchInsertExecutorTest {
    @Test
    void finishCountsBatchesCompletedDuringSubmitBackpressure() throws Exception {
        String jdbcUrl = "jdbc:clickhouse-batch-executor-test";
        Driver driver = fakeDriver(jdbcUrl);
        DriverManager.registerDriver(driver);

        try {
            AccelerationConfig.ClickHouseConfig config = new AccelerationConfig.ClickHouseConfig();
            config.jdbcUrl = jdbcUrl;
            ClickHouseConnectionFactory connections = new ClickHouseConnectionFactory(config);

            try (ClickHouseBatchInsertExecutor executor = new ClickHouseBatchInsertExecutor(
                    connections,
                    "INSERT INTO test VALUES (?)",
                    1)) {
                executor.submit(Collections.nCopies(10_000, new Object[]{1L}));
                executor.submit(Collections.nCopies(10_000, new Object[]{2L}));
                executor.submit(Collections.nCopies(5_006, new Object[]{3L}));

                assertEquals(25_006L, executor.finish());
            }
        } finally {
            DriverManager.deregisterDriver(driver);
        }
    }

    private static Driver fakeDriver(String jdbcUrl) {
        return new Driver() {
            @Override
            public Connection connect(String url, Properties info) {
                return acceptsURL(url) ? fakeConnection() : null;
            }

            @Override
            public boolean acceptsURL(String url) {
                return jdbcUrl.equals(url);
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
        };
    }

    private static Connection fakeConnection() {
        AtomicInteger pendingRows = new AtomicInteger();
        PreparedStatement preparedStatement = (PreparedStatement) Proxy.newProxyInstance(
                PreparedStatement.class.getClassLoader(),
                new Class[]{PreparedStatement.class},
                (proxy, method, args) -> switch (method.getName()) {
                    case "setObject", "close" -> null;
                    case "addBatch" -> {
                        pendingRows.incrementAndGet();
                        yield null;
                    }
                    case "executeBatch" -> new int[pendingRows.get()];
                    case "clearBatch" -> {
                        pendingRows.set(0);
                        yield null;
                    }
                    default -> throw new UnsupportedOperationException(method.getName());
                });
        Statement statement = (Statement) Proxy.newProxyInstance(
                Statement.class.getClassLoader(),
                new Class[]{Statement.class},
                (proxy, method, args) -> switch (method.getName()) {
                    case "execute" -> true;
                    case "close" -> null;
                    default -> throw new UnsupportedOperationException(method.getName());
                });

        return (Connection) Proxy.newProxyInstance(
                Connection.class.getClassLoader(),
                new Class[]{Connection.class},
                (proxy, method, args) -> switch (method.getName()) {
                    case "createStatement" -> statement;
                    case "prepareStatement" -> preparedStatement;
                    case "close" -> null;
                    default -> throw new UnsupportedOperationException(method.getName());
                });
    }
}

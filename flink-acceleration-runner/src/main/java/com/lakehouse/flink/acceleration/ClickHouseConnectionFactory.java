package com.lakehouse.flink.acceleration;

import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.SQLException;
import java.util.Properties;

final class ClickHouseConnectionFactory {
    private final AccelerationConfig.ClickHouseConfig config;

    ClickHouseConnectionFactory(AccelerationConfig.ClickHouseConfig config) {
        this.config = config;
    }

    Connection open() throws SQLException {
        return DriverManager.getConnection(config.jdbcUrl, properties());
    }

    private Properties properties() {
        Properties properties = new Properties();
        if (config.username != null && !config.username.isBlank()) {
            properties.setProperty("user", config.username);
        }
        if (config.password != null) {
            properties.setProperty("password", config.password);
        }
        return properties;
    }
}

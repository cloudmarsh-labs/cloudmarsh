package com.lakehouse.flink.acceleration;

final class SqlIdentifiers {
    private SqlIdentifiers() {
    }

    static String quote(String value) {
        return "`" + value.replace("`", "``") + "`";
    }
}

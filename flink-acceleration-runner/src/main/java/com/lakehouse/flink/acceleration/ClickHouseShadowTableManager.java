package com.lakehouse.flink.acceleration;

import java.sql.Connection;
import java.sql.ResultSet;
import java.sql.Statement;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.ThreadLocalRandom;
import java.util.function.Supplier;

final class ClickHouseShadowTableManager implements ShadowTableManager {
    private static final String UUID_MARKER = " UUID '";
    private static final String ENGINE_DISTRIBUTED_MARKER = "Distributed(";
    private static final String ENGINE_REPLICATED_MARKER = "ENGINE = Replicated";
    private static final int DROP_ATTEMPTS = 3;
    private static final long DROP_RETRY_INITIAL_DELAY_MILLIS = 250L;

    private final AccelerationConfig config;
    private final ClickHouseConnectionFactory connections;
    private final Supplier<String> shadowAttemptTokens;
    private final Sleeper sleeper;

    ClickHouseShadowTableManager(AccelerationConfig config, ClickHouseConnectionFactory connections) {
        this(config, connections, ClickHouseShadowTableManager::newShadowAttemptToken, Thread::sleep);
    }

    ClickHouseShadowTableManager(
            AccelerationConfig config,
            ClickHouseConnectionFactory connections,
            Supplier<String> shadowAttemptTokens) {
        this(config, connections, shadowAttemptTokens, Thread::sleep);
    }

    ClickHouseShadowTableManager(
            AccelerationConfig config,
            ClickHouseConnectionFactory connections,
            Supplier<String> shadowAttemptTokens,
            Sleeper sleeper) {
        this.config = config;
        this.connections = connections;
        this.shadowAttemptTokens = shadowAttemptTokens;
        this.sleeper = sleeper;
    }

    @Override
    public void cleanupStaleShadows() {
        String onlineDistributedTable = required(config.clickhouse.table, "clickhouse.table");
        String baseLocalTable = required(config.clickhouse.localTable, "clickhouse.localTable");
        String activeLocalTable = "";
        try {
            activeLocalTable = extractDistributedLocalTable(showCreate(onlineDistributedTable));
        } catch (Exception error) {
            log("Skip active local lookup before stale shadow cleanup: " + error.getMessage());
            return;
        }
        if (activeLocalTable.isBlank()) {
            log("Skip stale shadow cleanup because the active local table could not be resolved.");
            return;
        }

        try {
            List<String> staleTables = listShadowTables(onlineDistributedTable, baseLocalTable);
            dropStaleTables(staleTables, activeLocalTable, onlineDistributedTable, baseLocalTable);
        } catch (Exception error) {
            log("Stale shadow cleanup failed: " + error.getMessage());
        }
    }

    @Override
    public ShadowRefreshPlan prepare(long snapshotId) throws Exception {
        String onlineDistributedTable = required(config.clickhouse.table, "clickhouse.table");
        String onlineDistributedCreate = showCreate(onlineDistributedTable);
        String onlineLocalTable = resolveOnlineLocalTable(onlineDistributedTable, onlineDistributedCreate);
        LocalTableCreate onlineLocalCreate = showCreateOnlineLocalTable(onlineLocalTable);
        String baseLocalTable = resolveBaseLocalTable(onlineLocalTable);
        String shadowAttempt = shadowAttemptTokens.get();
        String shadowLocalTable = buildShadowTableName(baseLocalTable, snapshotId, shadowAttempt);
        String shadowDistributedTable = buildShadowTableName(onlineDistributedTable, snapshotId, shadowAttempt);

        try {
            dropIfExists(shadowDistributedTable);
            dropIfExists(shadowLocalTable);

            String localCreate = rewriteCreateTableName(
                    onlineLocalCreate.createSQL(),
                    onlineLocalCreate.table(),
                    shadowLocalTable);
            localCreate = rewriteReplicatedEnginePath(localCreate, onlineLocalCreate.table(), shadowLocalTable);
            localCreate = rewriteOnClusterClause(localCreate, config.clickhouse.cluster);
            String distributedCreate = rewriteCreateTableName(onlineDistributedCreate, onlineDistributedTable, shadowDistributedTable);
            distributedCreate = rewriteDistributedLocalReference(
                    distributedCreate,
                    config.clickhouse.database,
                    onlineLocalTable,
                    shadowLocalTable);
            distributedCreate = rewriteDistributedClusterReference(distributedCreate, config.clickhouse.cluster);
            distributedCreate = rewriteOnClusterClause(distributedCreate, config.clickhouse.cluster);

            execute(localCreate);
            execute(distributedCreate);
            return new ShadowRefreshPlan(onlineDistributedTable, onlineLocalTable, shadowLocalTable, shadowDistributedTable);
        } catch (Exception error) {
            dropBestEffort(shadowDistributedTable, "failed shadow distributed");
            dropBestEffort(shadowLocalTable, "failed shadow local");
            throw error;
        }
    }

    @Override
    public void activate(ShadowRefreshPlan plan) throws Exception {
        String stableLocalTable = resolveStableLocalTable(plan.onlineLocalTable());
        ensureLocalTableExists(stableLocalTable, plan.shadowLocalTable());
        execute(exchangeTablesSQL(stableLocalTable, plan.shadowLocalTable()));

        if (!stableLocalTable.equals(plan.onlineLocalTable())) {
            boolean switched = switchDistributedTableToStableLocal(plan, stableLocalTable);
            if (switched) {
                dropBestEffort(plan.onlineLocalTable(), "previous active local");
            } else {
                log("Keep previous active local table " + plan.onlineLocalTable()
                        + " because the online Distributed table pointer could not be verified.");
            }
        } else {
            dropBestEffort(plan.shadowDistributedTable(), "write shadow distributed");
        }
        dropBestEffort(plan.shadowLocalTable(), "exchanged shadow local");
    }

    @Override
    public void cleanup(ShadowRefreshPlan plan) {
        if (plan == null) {
            return;
        }
        dropBestEffort(plan.shadowDistributedTable(), "failed refresh shadow distributed");
        dropBestEffort(plan.shadowLocalTable(), "failed refresh shadow local");
    }

    private String resolveOnlineLocalTable(String onlineDistributedTable, String onlineDistributedCreate) {
        String inferredLocalTable = extractDistributedLocalTable(onlineDistributedCreate);
        if (!inferredLocalTable.isBlank()) {
            return inferredLocalTable;
        }
        if (config.clickhouse.localTable != null && !config.clickhouse.localTable.isBlank()) {
            return config.clickhouse.localTable.trim();
        }
        return onlineDistributedTable + "_local";
    }

    private String resolveBaseLocalTable(String onlineLocalTable) {
        if (config.clickhouse.localTable != null && !config.clickhouse.localTable.isBlank()) {
            return config.clickhouse.localTable.trim();
        }
        return stripShadowSuffix(onlineLocalTable);
    }

    private String resolveStableLocalTable(String onlineLocalTable) {
        String configuredLocalTable = config.clickhouse.localTable == null ? "" : config.clickhouse.localTable.trim();
        if (!configuredLocalTable.isBlank()) {
            return configuredLocalTable;
        }
        return stripShadowSuffix(onlineLocalTable);
    }

    private void ensureLocalTableExists(String table, String templateTable) throws Exception {
        if (tableExists(table)) {
            return;
        }
        String createSQL = rewriteCreateTableName(showCreate(templateTable), templateTable, table);
        createSQL = rewriteReplicatedEnginePath(createSQL, templateTable, table);
        createSQL = rewriteOnClusterClause(createSQL, config.clickhouse.cluster);
        execute(createSQL);
    }

    private boolean tableExists(String table) {
        try {
            showCreate(table);
            return true;
        } catch (Exception ignored) {
            return false;
        }
    }

    private boolean switchDistributedTableToStableLocal(ShadowRefreshPlan plan, String stableLocalTable) throws Exception {
        dropIfExists(plan.shadowDistributedTable());
        String distributedCreate = rewriteCreateTableName(
                showCreate(plan.onlineDistributedTable()),
                plan.onlineDistributedTable(),
                plan.shadowDistributedTable());
        distributedCreate = rewriteDistributedLocalReference(
                distributedCreate,
                config.clickhouse.database,
                plan.onlineLocalTable(),
                stableLocalTable);
        distributedCreate = rewriteDistributedClusterReference(distributedCreate, config.clickhouse.cluster);
        distributedCreate = rewriteOnClusterClause(distributedCreate, config.clickhouse.cluster);
        execute(distributedCreate);
        execute(exchangeTablesSQL(plan.onlineDistributedTable(), plan.shadowDistributedTable()));
        dropBestEffort(plan.shadowDistributedTable(), "previous online distributed");
        return distributedTablePointsToLocal(plan.onlineDistributedTable(), stableLocalTable);
    }

    private boolean distributedTablePointsToLocal(String distributedTable, String expectedLocalTable) {
        try {
            String actualLocalTable = extractDistributedLocalTable(showCreate(distributedTable));
            return expectedLocalTable.equals(actualLocalTable);
        } catch (Exception error) {
            log("Verify online Distributed table pointer failed: " + error.getMessage());
            return false;
        }
    }

    private LocalTableCreate showCreateOnlineLocalTable(String onlineLocalTable) throws Exception {
        Exception onlineLocalError = null;
        try {
            return new LocalTableCreate(onlineLocalTable, showCreate(onlineLocalTable));
        } catch (Exception error) {
            onlineLocalError = error;
        }

        String configuredLocalTable = config.clickhouse.localTable == null ? "" : config.clickhouse.localTable.trim();
        if (!configuredLocalTable.isBlank() && !configuredLocalTable.equals(onlineLocalTable)) {
            log("Online distributed table points to local table " + onlineLocalTable
                    + ", but SHOW CREATE failed: " + onlineLocalError.getMessage()
                    + ". Falling back to configured local table " + configuredLocalTable + ".");
            try {
                return new LocalTableCreate(configuredLocalTable, showCreate(configuredLocalTable));
            } catch (Exception fallbackError) {
                fallbackError.addSuppressed(onlineLocalError);
                throw fallbackError;
            }
        }

        throw onlineLocalError;
    }

    private String showCreate(String table) throws Exception {
        String sql = "SHOW CREATE TABLE "
                + SqlIdentifiers.quote(config.clickhouse.database)
                + "."
                + SqlIdentifiers.quote(table);
        try (Connection connection = connections.open();
             Statement statement = connection.createStatement();
             ResultSet resultSet = statement.executeQuery(sql)) {
            if (!resultSet.next()) {
                throw new IllegalStateException("SHOW CREATE returned no rows for table " + table);
            }
            return resultSet.getString(1);
        }
    }

    private void execute(String sql) throws Exception {
        try (Connection connection = connections.open();
             Statement statement = connection.createStatement()) {
            log("Executing: " + sql);
            statement.executeUpdate(sql);
        }
    }

    private void dropIfExists(String table) throws Exception {
        String sql = "DROP TABLE IF EXISTS "
                + SqlIdentifiers.quote(config.clickhouse.database)
                + "."
                + SqlIdentifiers.quote(table);
        if (config.clickhouse.cluster != null && !config.clickhouse.cluster.isBlank()) {
            sql += " ON CLUSTER " + clusterExpression(config.clickhouse.cluster);
        }
        sql += " SYNC";
        execute(sql);
    }

    private void dropBestEffort(String table, String label) {
        Exception lastError = null;
        for (int attempt = 1; attempt <= DROP_ATTEMPTS; attempt++) {
            try {
                dropIfExists(table);
                return;
            } catch (Exception error) {
                lastError = error;
                if (attempt < DROP_ATTEMPTS) {
                    log("Drop " + label + " table failed on attempt " + attempt
                            + ", retrying: " + error.getMessage());
                    sleepBeforeRetry(attempt);
                }
            }
        }
        log("Drop " + label + " table failed after " + DROP_ATTEMPTS
                + " attempts: " + (lastError == null ? "unknown error" : lastError.getMessage()));
    }

    private List<String> listShadowTables(String distributedTable, String localTable) throws Exception {
        String distributedPrefix = stripShadowSuffix(distributedTable) + "__shadow_";
        String localPrefix = stripShadowSuffix(localTable) + "__shadow_";
        String sql = "SELECT name FROM system.tables WHERE database = "
                + quoteString(config.clickhouse.database)
                + " AND (startsWith(name, " + quoteString(distributedPrefix)
                + ") OR startsWith(name, " + quoteString(localPrefix) + "))";
        List<String> tables = new ArrayList<>();
        try (Connection connection = connections.open();
             Statement statement = connection.createStatement();
             ResultSet resultSet = statement.executeQuery(sql)) {
            while (resultSet.next()) {
                tables.add(resultSet.getString(1));
            }
        }
        return tables;
    }

    private void dropStaleTables(
            List<String> tables,
            String activeLocalTable,
            String distributedTable,
            String localTable) {
        String distributedPrefix = stripShadowSuffix(distributedTable) + "__shadow_";
        String localPrefix = stripShadowSuffix(localTable) + "__shadow_";
        for (String table : tables) {
            if (table != null && table.startsWith(distributedPrefix)) {
                dropBestEffort(table, "stale shadow distributed");
            }
        }
        for (String table : tables) {
            if (table == null || !table.startsWith(localPrefix) || table.equals(activeLocalTable)) {
                continue;
            }
            dropBestEffort(table, "stale shadow local");
        }
    }

    private void sleepBeforeRetry(int failedAttempt) {
        long delayMillis = DROP_RETRY_INITIAL_DELAY_MILLIS * (1L << Math.max(0, failedAttempt - 1));
        try {
            sleeper.sleep(delayMillis);
        } catch (InterruptedException interrupted) {
            Thread.currentThread().interrupt();
        }
    }

    private String exchangeTablesSQL(String leftTable, String rightTable) {
        String sql = "EXCHANGE TABLES "
                + SqlIdentifiers.quote(config.clickhouse.database)
                + "."
                + SqlIdentifiers.quote(leftTable)
                + " AND "
                + SqlIdentifiers.quote(config.clickhouse.database)
                + "."
                + SqlIdentifiers.quote(rightTable);
        if (config.clickhouse.cluster != null && !config.clickhouse.cluster.isBlank()) {
            sql += " ON CLUSTER " + clusterExpression(config.clickhouse.cluster);
        }
        return sql;
    }

    static String buildShadowTableName(String table, long snapshotId) {
        return buildShadowTableName(table, snapshotId, "");
    }

    static String buildShadowTableName(String table, long snapshotId, String attemptToken) {
        String base = table == null ? "" : table.trim();
        if (base.isEmpty()) {
            base = "lakehouse_acceleration";
        }
        base = stripShadowSuffix(base);
        String safeAttemptToken = sanitizeShadowAttemptToken(attemptToken);
        String suffix = "__shadow_" + snapshotId;
        if (!safeAttemptToken.isBlank()) {
            suffix += "_" + safeAttemptToken;
        }
        String value = base + suffix;
        if (value.length() <= 255) {
            return value;
        }
        int maxBaseLength = Math.max(1, 255 - suffix.length());
        return base.substring(0, Math.min(base.length(), maxBaseLength)) + suffix;
    }

    static String rewriteCreateTableName(String createSQL, String oldTable, String newTable) {
        String sanitized = stripUUIDClause(createSQL);
        String oldQualified = extractQualifiedTableName(sanitized);
        String oldIdentifier = SqlIdentifiers.quote(oldTable);
        String newIdentifier = SqlIdentifiers.quote(newTable);
        String newQualified = oldQualified.substring(0, oldQualified.lastIndexOf('.') + 1) + newIdentifier;
        return replaceOnce(sanitized, oldQualified, newQualified);
    }

    static String rewriteDistributedLocalReference(
            String createSQL,
            String database,
            String oldLocalTable,
            String newLocalTable) {
        if (indexOfIgnoreCase(createSQL, ENGINE_DISTRIBUTED_MARKER) < 0) {
            return createSQL;
        }
        String rewritten = replaceIfPresent(createSQL, "'" + oldLocalTable + "'", "'" + newLocalTable + "'");
        String quotedQualifiedOld = SqlIdentifiers.quote(database) + "." + SqlIdentifiers.quote(oldLocalTable);
        String quotedQualifiedNew = SqlIdentifiers.quote(database) + "." + SqlIdentifiers.quote(newLocalTable);
        rewritten = replaceIfPresent(rewritten, quotedQualifiedOld, quotedQualifiedNew);
        String plainQualifiedOld = database + "." + oldLocalTable;
        String plainQualifiedNew = database + "." + SqlIdentifiers.quote(newLocalTable);
        rewritten = replaceIfPresent(rewritten, plainQualifiedOld, plainQualifiedNew);
        String resolvedLocalTable = extractDistributedLocalTable(rewritten);
        if (!resolvedLocalTable.isBlank() && !resolvedLocalTable.equals(newLocalTable)) {
            throw new IllegalStateException("Shadow Distributed table still points to "
                    + resolvedLocalTable + " instead of " + newLocalTable);
        }
        return rewritten;
    }

    static String rewriteDistributedClusterReference(String createSQL, String cluster) {
        String clusterName = cluster == null ? "" : cluster.trim();
        if (clusterName.isEmpty()) {
            return createSQL;
        }
        int markerIndex = indexOfIgnoreCase(createSQL, ENGINE_DISTRIBUTED_MARKER);
        if (markerIndex < 0) {
            return createSQL;
        }
        int pathStartQuote = findNextSingleQuote(createSQL, markerIndex + ENGINE_DISTRIBUTED_MARKER.length());
        if (pathStartQuote < 0) {
            return createSQL;
        }
        int pathEndQuote = findStringLiteralEnd(createSQL, pathStartQuote + 1);
        if (pathEndQuote < 0) {
            return createSQL;
        }
        return createSQL.substring(0, pathStartQuote + 1)
                + clusterName.replace("'", "''")
                + createSQL.substring(pathEndQuote);
    }

    static String rewriteOnClusterClause(String createSQL, String cluster) {
        String clusterName = cluster == null ? "" : cluster.trim();
        if (clusterName.isEmpty()) {
            return createSQL;
        }
        String marker = "ON CLUSTER";
        int markerIndex = indexOfIgnoreCase(createSQL, marker);
        if (markerIndex < 0) {
            return insertOnClusterClause(createSQL, clusterName);
        }
        int valueStart = markerIndex + marker.length();
        while (valueStart < createSQL.length() && Character.isWhitespace(createSQL.charAt(valueStart))) {
            valueStart++;
        }
        int valueEnd = valueStart;
        if (valueEnd < createSQL.length() && createSQL.charAt(valueEnd) == '\'') {
            int stringEnd = findStringLiteralEnd(createSQL, valueEnd + 1);
            if (stringEnd >= 0) {
                valueEnd = stringEnd + 1;
            }
        } else if (valueEnd < createSQL.length() && createSQL.charAt(valueEnd) == '`') {
            int identifierEnd = createSQL.indexOf('`', valueEnd + 1);
            if (identifierEnd >= 0) {
                valueEnd = identifierEnd + 1;
            }
        } else {
            while (valueEnd < createSQL.length()) {
                char current = createSQL.charAt(valueEnd);
                if (Character.isWhitespace(current) || current == '(') {
                    break;
                }
                valueEnd++;
            }
        }
        return createSQL.substring(0, valueStart)
                + clusterExpression(clusterName)
                + createSQL.substring(valueEnd);
    }

    private static String insertOnClusterClause(String createSQL, String clusterName) {
        String qualifiedTableName = extractQualifiedTableName(createSQL);
        int tableIndex = createSQL.indexOf(qualifiedTableName);
        if (tableIndex < 0) {
            return createSQL;
        }
        int insertIndex = tableIndex + qualifiedTableName.length();
        return createSQL.substring(0, insertIndex)
                + " ON CLUSTER "
                + clusterExpression(clusterName)
                + createSQL.substring(insertIndex);
    }

    static String rewriteReplicatedEnginePath(String createSQL, String oldTable, String newTable) {
        int markerIndex = createSQL.indexOf(ENGINE_REPLICATED_MARKER);
        if (markerIndex < 0) {
            return createSQL;
        }
        int openParenIndex = createSQL.indexOf('(', markerIndex + ENGINE_REPLICATED_MARKER.length());
        if (openParenIndex < 0) {
            return createSQL;
        }
        int pathStartQuote = findNextSingleQuote(createSQL, openParenIndex + 1);
        if (pathStartQuote < 0) {
            return createSQL;
        }
        int pathEndQuote = findStringLiteralEnd(createSQL, pathStartQuote + 1);
        if (pathEndQuote < 0) {
            return createSQL;
        }

        String path = createSQL.substring(pathStartQuote + 1, pathEndQuote);
        String rewrittenPath = rewriteReplicatedPathValue(path, oldTable, newTable);
        if (rewrittenPath.equals(path)) {
            return createSQL;
        }
        return createSQL.substring(0, pathStartQuote + 1)
                + rewrittenPath
                + createSQL.substring(pathEndQuote);
    }

    static String rewriteReplicatedPathValue(String path, String oldTable, String newTable) {
        if (path.contains("{table}")) {
            return path;
        }
        String shadowPrefix = stripShadowSuffix(oldTable) + "__shadow_";
        String replaced = replacePathSegmentOrShadowSuffix(path, oldTable, shadowPrefix, newTable);
        if (!replaced.equals(path)) {
            return replaced;
        }
        String separator = path.endsWith("/") ? "" : "/";
        return path + separator + newTable;
    }

    static String stripUUIDClause(String createSQL) {
        int markerIndex = createSQL.indexOf(UUID_MARKER);
        if (markerIndex < 0) {
            return createSQL;
        }
        int uuidValueStart = markerIndex + UUID_MARKER.length();
        int uuidValueEnd = findStringLiteralEnd(createSQL, uuidValueStart);
        if (uuidValueEnd < 0) {
            return createSQL;
        }
        return createSQL.substring(0, markerIndex) + createSQL.substring(uuidValueEnd + 1);
    }

    static String extractQualifiedTableName(String createSQL) {
        String marker = "CREATE TABLE ";
        int start = createSQL.indexOf(marker);
        if (start < 0) {
            throw new IllegalArgumentException("SHOW CREATE output missing CREATE TABLE prefix.");
        }
        start += marker.length();
        while (start < createSQL.length() && Character.isWhitespace(createSQL.charAt(start))) {
            start++;
        }
        int end = start;
        while (end < createSQL.length()) {
            char current = createSQL.charAt(end);
            if (current == '\n' || current == ' ' || current == '\t') {
                break;
            }
            end++;
        }
        String qualified = createSQL.substring(start, end).trim();
        if (!qualified.contains(".")) {
            throw new IllegalArgumentException("SHOW CREATE output missing qualified table name.");
        }
        return qualified;
    }

    static String extractDistributedLocalTable(String createSQL) {
        int markerIndex = indexOfIgnoreCase(createSQL, ENGINE_DISTRIBUTED_MARKER);
        if (markerIndex < 0) {
            return "";
        }

        int quotedValuesFound = 0;
        for (int index = markerIndex; index < createSQL.length(); index++) {
            if (createSQL.charAt(index) != '\'') {
                continue;
            }
            int valueStart = index + 1;
            int valueEnd = createSQL.indexOf('\'', valueStart);
            if (valueEnd < 0) {
                break;
            }
            quotedValuesFound++;
            if (quotedValuesFound == 3) {
                return createSQL.substring(valueStart, valueEnd).trim();
            }
            index = valueEnd;
        }
        return "";
    }

    private static int indexOfIgnoreCase(String value, String needle) {
        if (value == null || needle == null || needle.isEmpty()) {
            return -1;
        }
        int max = value.length() - needle.length();
        for (int index = 0; index <= max; index++) {
            if (value.regionMatches(true, index, needle, 0, needle.length())) {
                return index;
            }
        }
        return -1;
    }

    private static int findNextSingleQuote(String value, int start) {
        for (int index = Math.max(0, start); index < value.length(); index++) {
            if (value.charAt(index) == '\'') {
                return index;
            }
        }
        return -1;
    }

    private static int findStringLiteralEnd(String value, int start) {
        boolean escaped = false;
        for (int index = start; index < value.length(); index++) {
            char current = value.charAt(index);
            if (escaped) {
                escaped = false;
                continue;
            }
            if (current == '\\') {
                escaped = true;
                continue;
            }
            if (current == '\'') {
                return index;
            }
        }
        return -1;
    }

    private static String replacePathSegmentOrShadowSuffix(
            String path,
            String oldTable,
            String shadowPrefix,
            String newTable) {
        if (oldTable == null || oldTable.isBlank()) {
            return path;
        }
        int segmentStart = 0;
        while (segmentStart <= path.length()) {
            int segmentEnd = path.indexOf('/', segmentStart);
            if (segmentEnd < 0) {
                segmentEnd = path.length();
            }
            String segment = path.substring(segmentStart, segmentEnd);
            if (segment.equals(oldTable) || segment.startsWith(shadowPrefix)) {
                return path.substring(0, segmentStart) + newTable;
            }
            if (segmentEnd == path.length()) {
                return path;
            }
            segmentStart = segmentEnd + 1;
        }
        return path;
    }

    private static String stripShadowSuffix(String table) {
        if (table == null) {
            return "";
        }
        String trimmed = table.trim();
        int index = trimmed.indexOf("__shadow_");
        if (index < 0) {
            return trimmed;
        }
        return trimmed.substring(0, index);
    }

    private static String newShadowAttemptToken() {
        String millis = Long.toUnsignedString(System.currentTimeMillis(), 36);
        String random = Long.toUnsignedString(ThreadLocalRandom.current().nextLong(), 36);
        return sanitizeShadowAttemptToken(millis + "_" + random);
    }

    private static String sanitizeShadowAttemptToken(String value) {
        if (value == null || value.isBlank()) {
            return "";
        }
        StringBuilder builder = new StringBuilder();
        for (int index = 0; index < value.length(); index++) {
            char current = value.charAt(index);
            if ((current >= 'a' && current <= 'z')
                    || (current >= 'A' && current <= 'Z')
                    || (current >= '0' && current <= '9')
                    || current == '_') {
                builder.append(current);
            } else {
                builder.append('_');
            }
            if (builder.length() >= 48) {
                break;
            }
        }
        return builder.toString();
    }

    private static String replaceOnce(String value, String from, String to) {
        int index = value.indexOf(from);
        if (index < 0) {
            throw new IllegalArgumentException("Expected fragment not found: " + from);
        }
        return value.substring(0, index) + to + value.substring(index + from.length());
    }

    private static String replaceIfPresent(String value, String from, String to) {
        int index = value.indexOf(from);
        if (index < 0) {
            return value;
        }
        return value.substring(0, index) + to + value.substring(index + from.length());
    }

    private static String required(String value, String name) {
        if (value == null || value.isBlank()) {
            throw new IllegalArgumentException(name + " is required.");
        }
        return value.trim();
    }

    private static String quoteString(String value) {
        return "'" + value.replace("'", "''") + "'";
    }

    private static String clusterExpression(String value) {
        return quoteString(required(value, "clickhouse.cluster"));
    }

    private static void log(String message) {
        System.out.println("[ClickHouseShadowTableManager] " + message);
    }

    @FunctionalInterface
    interface Sleeper {
        void sleep(long millis) throws InterruptedException;
    }

    private record LocalTableCreate(String table, String createSQL) {
    }
}

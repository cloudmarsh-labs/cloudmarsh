package com.lakehouse.flink.acceleration;

import org.apache.flink.streaming.api.environment.StreamExecutionEnvironment;
import org.apache.flink.table.api.TableResult;
import org.apache.flink.table.api.bridge.java.StreamTableEnvironment;

import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

public final class AccelerationSqlRunner {
    private static final Pattern SET_STATEMENT = Pattern.compile(
            "(?is)^\\s*SET\\s+([^=\\s]+)\\s*=\\s*('([^']*)'|\"([^\"]*)\"|([^\\s;]+))\\s*$");

    private AccelerationSqlRunner() {
    }

    public static void main(String[] args) throws Exception {
        if (args.length != 1 || args[0] == null || args[0].trim().isEmpty()) {
            throw new IllegalArgumentException("Usage: AccelerationSqlRunner <sql-or-config-file>");
        }

        Path inputFile = Path.of(args[0]);
        String content = Files.readString(inputFile, StandardCharsets.UTF_8);
        if (isConfigFile(inputFile, content)) {
            AccelerationConfig config = AccelerationConfigLoader.load(inputFile);
            if ("upsert_latest".equalsIgnoreCase(config.mode)) {
                loadExternalSQL(config, inputFile);
                new StreamingSnapshotAccelerationJob(config).execute();
                return;
            }
            loadExternalSQL(config, inputFile);
            runSQL(config.sql);
            return;
        }

        runSQL(content);
    }

    private static boolean isConfigFile(Path path, String content) {
        String name = path.getFileName().toString().toLowerCase(Locale.ROOT);
        return name.endsWith(".yaml") || name.endsWith(".yml") || looksLikeRunnerConfig(content);
    }

    static boolean looksLikeRunnerConfig(String content) {
        String normalized = content == null ? "" : content.trim();
        return normalized.startsWith("version:")
                && normalized.contains("\nmode:")
                && normalized.contains("\niceberg:")
                && normalized.contains("\nclickhouse:")
                && normalized.contains("\nsync:");
    }

    private static void runSQL(String sql) throws Exception {
        List<String> statements = splitStatements(sql);
        if (statements.isEmpty()) {
            throw new IllegalArgumentException("SQL is empty.");
        }

        StreamExecutionEnvironment env = StreamExecutionEnvironment.getExecutionEnvironment();

        StreamTableEnvironment tableEnv = StreamTableEnvironment.create(env);
        tableEnv.getConfig().getConfiguration().setString("execution.runtime-mode", "streaming");
        tableEnv.getConfig().getConfiguration().setString("table.dynamic-table-options.enabled", "true");

        int insertCount = 0;
        TableResult streamingResult = null;
        for (String statement : statements) {
            String trimmed = statement.trim();
            if (trimmed.isEmpty()) {
                continue;
            }
            if (streamingResult != null) {
                throw new IllegalArgumentException("Acceleration runner does not accept statements after the streaming INSERT.");
            }
            if (applySet(tableEnv, trimmed)) {
                continue;
            }
            if (isInsert(trimmed)) {
                insertCount++;
                if (insertCount > 1) {
                    throw new IllegalArgumentException("Acceleration runner currently accepts one streaming INSERT statement per job.");
                }
                log("Executing streaming INSERT:\n" + trimmed);
                streamingResult = tableEnv.executeSql(trimmed);
                continue;
            }
            log("Executing statement:\n" + trimmed);
            tableEnv.executeSql(trimmed).await();
        }

        if (streamingResult == null) {
            throw new IllegalArgumentException("SQL file must contain one INSERT statement for the acceleration streaming job.");
        }
        streamingResult.await();
    }

    static List<String> splitStatements(String sql) {
        List<String> statements = new ArrayList<>();
        StringBuilder current = new StringBuilder();
        boolean inSingleQuote = false;
        boolean inDoubleQuote = false;
        boolean inLineComment = false;
        boolean inBlockComment = false;

        for (int i = 0; i < sql.length(); i++) {
            char ch = sql.charAt(i);
            char next = i + 1 < sql.length() ? sql.charAt(i + 1) : '\0';

            if (inLineComment) {
                current.append(ch);
                if (ch == '\n' || ch == '\r') {
                    inLineComment = false;
                }
                continue;
            }
            if (inBlockComment) {
                current.append(ch);
                if (ch == '*' && next == '/') {
                    current.append(next);
                    i++;
                    inBlockComment = false;
                }
                continue;
            }
            if (!inSingleQuote && !inDoubleQuote && ch == '-' && next == '-') {
                current.append(ch).append(next);
                i++;
                inLineComment = true;
                continue;
            }
            if (!inSingleQuote && !inDoubleQuote && ch == '/' && next == '*') {
                current.append(ch).append(next);
                i++;
                inBlockComment = true;
                continue;
            }
            if (ch == '\'' && !inDoubleQuote) {
                current.append(ch);
                if (inSingleQuote && next == '\'') {
                    current.append(next);
                    i++;
                } else {
                    inSingleQuote = !inSingleQuote;
                }
                continue;
            }
            if (ch == '"' && !inSingleQuote) {
                current.append(ch);
                inDoubleQuote = !inDoubleQuote;
                continue;
            }
            if (ch == ';' && !inSingleQuote && !inDoubleQuote) {
                addStatement(statements, current);
                current.setLength(0);
                continue;
            }
            current.append(ch);
        }
        addStatement(statements, current);
        return statements;
    }

    private static void addStatement(List<String> statements, StringBuilder current) {
        String statement = current.toString().trim();
        if (!statement.isEmpty()) {
            statements.add(statement);
        }
    }

    private static boolean applySet(StreamTableEnvironment tableEnv, String statement) {
        String[] keyValue = parseSet(statement);
        if (keyValue == null) {
            return false;
        }
        tableEnv.getConfig().getConfiguration().setString(keyValue[0], keyValue[1]);
        log("Applied config: " + keyValue[0] + "=" + keyValue[1]);
        return true;
    }

    private static String[] parseSet(String statement) {
        Matcher matcher = SET_STATEMENT.matcher(statement);
        if (!matcher.matches()) {
            return null;
        }
        String key = matcher.group(1).trim();
        String value = firstNonNull(matcher.group(3), matcher.group(4), matcher.group(5));
        return new String[]{key, value};
    }

    private static boolean isInsert(String statement) {
        return statement.trim().toUpperCase(Locale.ROOT).startsWith("INSERT ");
    }

    private static String firstNonNull(String... values) {
        for (String value : values) {
            if (value != null) {
                return value;
            }
        }
        return "";
    }

    private static void log(String message) {
        System.out.println("[AccelerationSqlRunner] " + message);
    }

    private static void loadExternalSQL(AccelerationConfig config, Path configFile) throws Exception {
        if (config.sql != null && !config.sql.isBlank()) {
            return;
        }
        if (config.sqlFile == null || config.sqlFile.isBlank()) {
            return;
        }
        Path sqlPath = Path.of(config.sqlFile);
        if (!sqlPath.isAbsolute()) {
            Path parent = configFile.toAbsolutePath().getParent();
            sqlPath = parent == null ? sqlPath : parent.resolve(sqlPath).normalize();
        }
        config.sql = Files.readString(sqlPath, StandardCharsets.UTF_8);
        log("Loaded external SQL file: " + sqlPath);
    }
}

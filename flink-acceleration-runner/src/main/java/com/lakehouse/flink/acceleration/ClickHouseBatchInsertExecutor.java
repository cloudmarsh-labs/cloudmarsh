package com.lakehouse.flink.acceleration;

import java.sql.Connection;
import java.sql.PreparedStatement;
import java.sql.Statement;
import java.util.List;
import java.util.Queue;
import java.util.concurrent.CompletionService;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorCompletionService;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.ThreadFactory;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;

final class ClickHouseBatchInsertExecutor implements AutoCloseable {
    private static final long SHUTDOWN_TIMEOUT_SECONDS = 10L;

    private final ClickHouseConnectionFactory connections;
    private final String insertSQL;
    private final int parallelism;
    private final ExecutorService workers;
    private final CompletionService<Integer> completions;
    private final ThreadLocal<WriterSession> localSession = new ThreadLocal<>();
    private final Queue<WriterSession> sessions = new ConcurrentLinkedQueue<>();
    private int inFlight;
    private long writtenRows;

    ClickHouseBatchInsertExecutor(
            ClickHouseConnectionFactory connections,
            String insertSQL,
            int parallelism) {
        this.connections = connections;
        this.insertSQL = insertSQL;
        this.parallelism = Math.max(1, parallelism);
        this.workers = Executors.newFixedThreadPool(this.parallelism, workerThreadFactory());
        this.completions = new ExecutorCompletionService<>(workers);
    }

    void submit(List<Object[]> rows) throws Exception {
        if (rows == null || rows.isEmpty()) {
            return;
        }
        while (inFlight >= parallelism) {
            awaitOneAndAccumulate();
        }
        completions.submit(() -> session().write(rows));
        inFlight++;
    }

    long finish() throws Exception {
        while (inFlight > 0) {
            awaitOneAndAccumulate();
        }
        return writtenRows;
    }

    private void awaitOneAndAccumulate() throws Exception {
        writtenRows += awaitOne();
    }

    private int awaitOne() throws Exception {
        Future<Integer> completed = completions.take();
        inFlight--;
        try {
            return completed.get();
        } catch (ExecutionException error) {
            Throwable cause = error.getCause();
            if (cause instanceof Exception exception) {
                throw exception;
            }
            throw new RuntimeException("ClickHouse batch write failed.", cause);
        }
    }

    private WriterSession session() throws Exception {
        WriterSession existing = localSession.get();
        if (existing != null) {
            return existing;
        }
        WriterSession created = new WriterSession(connections.open(), insertSQL);
        localSession.set(created);
        sessions.add(created);
        return created;
    }

    @Override
    public void close() throws Exception {
        workers.shutdownNow();
        boolean interrupted = false;
        try {
            if (!workers.awaitTermination(SHUTDOWN_TIMEOUT_SECONDS, TimeUnit.SECONDS)) {
                workers.shutdownNow();
            }
        } catch (InterruptedException error) {
            interrupted = true;
            workers.shutdownNow();
        }

        Exception closeError = null;
        for (WriterSession session : sessions) {
            try {
                session.close();
            } catch (Exception error) {
                if (closeError == null) {
                    closeError = error;
                } else {
                    closeError.addSuppressed(error);
                }
            }
        }
        if (interrupted) {
            Thread.currentThread().interrupt();
            InterruptedException error = new InterruptedException("Interrupted while closing ClickHouse batch writers.");
            if (closeError != null) {
                error.addSuppressed(closeError);
            }
            throw error;
        }
        if (closeError != null) {
            throw closeError;
        }
    }

    static int executeBatch(PreparedStatement statement, List<Object[]> rows) throws Exception {
        try {
            for (Object[] row : rows) {
                for (int index = 0; index < row.length; index++) {
                    statement.setObject(index + 1, row[index]);
                }
                statement.addBatch();
            }
            int[] results = statement.executeBatch();
            validateBatchResults(results, rows.size());
            return rows.size();
        } finally {
            statement.clearBatch();
        }
    }

    private static void validateBatchResults(int[] results, int expectedRows) {
        if (results == null) {
            throw new IllegalStateException("ClickHouse JDBC driver returned null batch result.");
        }
        if (results.length != expectedRows) {
            throw new IllegalStateException(
                    "ClickHouse JDBC batch result count mismatch: expected " + expectedRows
                            + ", got " + results.length);
        }
        for (int index = 0; index < results.length; index++) {
            if (results[index] == Statement.EXECUTE_FAILED) {
                throw new IllegalStateException("ClickHouse JDBC batch failed at row " + index + ".");
            }
        }
    }

    private static ThreadFactory workerThreadFactory() {
        AtomicInteger sequence = new AtomicInteger();
        return runnable -> {
            Thread thread = new Thread(runnable, "clickhouse-batch-writer-" + sequence.incrementAndGet());
            thread.setDaemon(true);
            return thread;
        };
    }

    private static final class WriterSession implements AutoCloseable {
        private final Connection connection;
        private final PreparedStatement statement;

        private WriterSession(Connection connection, String insertSQL) throws Exception {
            this.connection = connection;
            try {
                try (Statement settings = connection.createStatement()) {
                    settings.execute(ClickHouseSnapshotInsertWriter.distributedForegroundInsertSQL());
                }
                this.statement = connection.prepareStatement(insertSQL);
            } catch (Exception error) {
                try {
                    connection.close();
                } catch (Exception closeError) {
                    error.addSuppressed(closeError);
                }
                throw error;
            }
        }

        private int write(List<Object[]> rows) throws Exception {
            return executeBatch(statement, rows);
        }

        @Override
        public void close() throws Exception {
            Exception closeError = null;
            try {
                statement.close();
            } catch (Exception error) {
                closeError = error;
            }
            try {
                connection.close();
            } catch (Exception error) {
                if (closeError == null) {
                    closeError = error;
                } else {
                    closeError.addSuppressed(error);
                }
            }
            if (closeError != null) {
                throw closeError;
            }
        }
    }
}

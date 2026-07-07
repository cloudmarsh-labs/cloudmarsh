package com.lakehouse.flink.acceleration;

import org.apache.flink.api.connector.source.SplitEnumerator;
import org.apache.flink.api.connector.source.SplitEnumeratorContext;
import org.apache.flink.api.connector.source.SplitsAssignment;
import org.apache.iceberg.Snapshot;
import org.apache.iceberg.Table;

import java.io.IOException;
import java.time.Duration;
import java.util.ArrayDeque;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Queue;

final class SnapshotPollingEnumerator implements SplitEnumerator<SnapshotSplit, SnapshotEnumeratorState> {
    private final SplitEnumeratorContext<SnapshotSplit> context;
    private final AccelerationConfig config;
    private final Queue<SnapshotSplit> pending;
    private final long pollMillis;
    private Table table;
    private volatile long lastSnapshotId;

    SnapshotPollingEnumerator(
            SplitEnumeratorContext<SnapshotSplit> context,
            AccelerationConfig config,
            SnapshotEnumeratorState state) {
        this.context = context;
        this.config = config;
        SnapshotEnumeratorState actualState = state == null ? SnapshotEnumeratorState.empty() : state;
        this.pending = new ArrayDeque<>();
        SnapshotSplitCoalescer.latest(actualState.pendingSplits()).ifPresent(this.pending::add);
        this.lastSnapshotId = actualState.lastSnapshotId();
        this.pollMillis = Math.max(
                1_000L,
                DurationParser.parse(config.sync.pollInterval, Duration.ofSeconds(30)).toMillis());
    }

    @Override
    public void start() {
        table = new IcebergTableLoader(config.iceberg).load();
        context.callAsync(this::pollSnapshot, this::handlePollResult, 0L, pollMillis);
    }

    @Override
    public void handleSplitRequest(int subtaskId, String requesterHostname) {
        assignPending();
    }

    @Override
    public void addSplitsBack(List<SnapshotSplit> splits, int subtaskId) {
        SnapshotSplitCoalescer.latest(splits).ifPresent(this::addPending);
        assignPending();
    }

    @Override
    public void addReader(int subtaskId) {
        assignPending();
    }

    @Override
    public SnapshotEnumeratorState snapshotState(long checkpointId) {
        return new SnapshotEnumeratorState(lastSnapshotId, List.copyOf(pending));
    }

    @Override
    public void close() throws IOException {
    }

    private Optional<SnapshotSplit> pollSnapshot() {
        table.refresh();
        Snapshot current = table.currentSnapshot();
        if (current == null || current.snapshotId() == lastSnapshotId) {
            return Optional.empty();
        }
        return Optional.of(new SnapshotSplit(
                current.snapshotId(),
                current.timestampMillis(),
                current.operation()));
    }

    private void handlePollResult(Optional<SnapshotSplit> result, Throwable error) {
        if (error != null) {
            throw new RuntimeException("Iceberg snapshot polling failed.", error);
        }
        result.ifPresent(split -> {
            if (lastSnapshotId == 0L && startsFromLatest()) {
                lastSnapshotId = split.snapshotId();
                log("Start from latest snapshot without replay: " + lastSnapshotId);
                return;
            }
            if (split.snapshotId() == lastSnapshotId) {
                return;
            }
            lastSnapshotId = split.snapshotId();
            addPending(split);
            log("Discovered snapshot " + split.snapshotId()
                    + " operation=" + split.operation()
                    + " committedAt=" + split.timestampMillis());
        });
        assignPending();
    }

    private void addPending(SnapshotSplit split) {
        SnapshotSplit latest = SnapshotSplitCoalescer.latest(pending.peek(), split);
        pending.clear();
        if (latest != null) {
            pending.add(latest);
        }
    }

    private void assignPending() {
        Map<Integer, ?> readers = context.registeredReaders();
        if (readers.isEmpty()) {
            return;
        }
        while (!pending.isEmpty()) {
            Integer reader = readers.keySet().iterator().next();
            context.assignSplits(new SplitsAssignment<>(Map.of(reader, List.of(pending.poll()))));
        }
    }

    private boolean startsFromLatest() {
        return "latest".equalsIgnoreCase(config.sync.startMode);
    }

    private static void log(String message) {
        System.out.println("[SnapshotPollingEnumerator] " + message);
    }
}

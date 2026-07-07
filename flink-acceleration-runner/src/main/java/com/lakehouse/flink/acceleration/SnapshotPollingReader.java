package com.lakehouse.flink.acceleration;

import org.apache.flink.api.connector.source.ReaderOutput;
import org.apache.flink.api.connector.source.SourceReader;
import org.apache.flink.api.connector.source.SourceReaderContext;
import org.apache.flink.core.io.InputStatus;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.List;
import java.util.Queue;
import java.util.concurrent.CompletableFuture;

final class SnapshotPollingReader implements SourceReader<SnapshotTrigger, SnapshotSplit> {
    private final SourceReaderContext context;
    private final Queue<SnapshotSplit> assigned = new ArrayDeque<>();
    private CompletableFuture<Void> available = new CompletableFuture<>();

    SnapshotPollingReader(SourceReaderContext context) {
        this.context = context;
    }

    @Override
    public void start() {
        context.sendSplitRequest();
    }

    @Override
    public InputStatus pollNext(ReaderOutput<SnapshotTrigger> output) {
        SnapshotSplit split = assigned.poll();
        if (split == null) {
            context.sendSplitRequest();
            if (available.isDone()) {
                available = new CompletableFuture<>();
            }
            return InputStatus.NOTHING_AVAILABLE;
        }
        output.collect(split.trigger());
        if (assigned.isEmpty()) {
            if (available.isDone()) {
                available = new CompletableFuture<>();
            }
            return InputStatus.NOTHING_AVAILABLE;
        }
        return InputStatus.MORE_AVAILABLE;
    }

    @Override
    public List<SnapshotSplit> snapshotState(long checkpointId) {
        return new ArrayList<>(assigned);
    }

    @Override
    public CompletableFuture<Void> isAvailable() {
        return assigned.isEmpty() ? available : CompletableFuture.completedFuture(null);
    }

    @Override
    public void addSplits(List<SnapshotSplit> splits) {
        SnapshotSplitCoalescer.latest(splits).ifPresent(split -> {
            SnapshotSplit latest = SnapshotSplitCoalescer.latest(assigned.peek(), split);
            assigned.clear();
            if (latest != null) {
                assigned.add(latest);
                available.complete(null);
            }
        });
    }

    @Override
    public void notifyNoMoreSplits() {
    }

    @Override
    public void close() {
    }
}

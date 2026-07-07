package com.lakehouse.flink.acceleration;

import org.apache.flink.api.connector.source.SourceSplit;

import java.io.Serializable;

record SnapshotSplit(long snapshotId, long timestampMillis, String operation)
        implements SourceSplit, Serializable {
    private static final long serialVersionUID = 1L;

    @Override
    public String splitId() {
        return Long.toString(snapshotId);
    }

    SnapshotTrigger trigger() {
        return new SnapshotTrigger(snapshotId, timestampMillis, operation);
    }
}

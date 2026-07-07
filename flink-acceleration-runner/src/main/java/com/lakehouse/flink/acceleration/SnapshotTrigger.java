package com.lakehouse.flink.acceleration;

import java.io.Serializable;
import java.util.Objects;

public class SnapshotTrigger implements Serializable {
    private static final long serialVersionUID = 1L;

    private long snapshotId;
    private long timestampMillis;
    private String operation;

    public SnapshotTrigger() {
    }

    SnapshotTrigger(long snapshotId, long timestampMillis, String operation) {
        this.snapshotId = snapshotId;
        this.timestampMillis = timestampMillis;
        this.operation = operation;
    }

    public long getSnapshotId() {
        return snapshotId;
    }

    public void setSnapshotId(long snapshotId) {
        this.snapshotId = snapshotId;
    }

    public long getTimestampMillis() {
        return timestampMillis;
    }

    public void setTimestampMillis(long timestampMillis) {
        this.timestampMillis = timestampMillis;
    }

    public String getOperation() {
        return operation;
    }

    public void setOperation(String operation) {
        this.operation = operation;
    }

    long snapshotId() {
        return snapshotId;
    }

    long timestampMillis() {
        return timestampMillis;
    }

    String operation() {
        return operation;
    }

    @Override
    public boolean equals(Object other) {
        if (this == other) {
            return true;
        }
        if (!(other instanceof SnapshotTrigger that)) {
            return false;
        }
        return snapshotId == that.snapshotId
                && timestampMillis == that.timestampMillis
                && Objects.equals(operation, that.operation);
    }

    @Override
    public int hashCode() {
        return Objects.hash(snapshotId, timestampMillis, operation);
    }

    @Override
    public String toString() {
        return "SnapshotTrigger{"
                + "snapshotId=" + snapshotId
                + ", timestampMillis=" + timestampMillis
                + ", operation='" + operation + '\''
                + '}';
    }
}

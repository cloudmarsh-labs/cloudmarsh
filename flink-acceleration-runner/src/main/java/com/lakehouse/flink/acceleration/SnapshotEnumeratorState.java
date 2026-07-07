package com.lakehouse.flink.acceleration;

import java.io.Serializable;
import java.util.ArrayList;
import java.util.List;

record SnapshotEnumeratorState(long lastSnapshotId, List<SnapshotSplit> pendingSplits)
        implements Serializable {
    private static final long serialVersionUID = 1L;

    static SnapshotEnumeratorState empty() {
        return new SnapshotEnumeratorState(0L, List.of());
    }

    SnapshotEnumeratorState {
        pendingSplits = List.copyOf(pendingSplits == null ? new ArrayList<>() : pendingSplits);
    }
}

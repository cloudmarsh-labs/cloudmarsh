package com.lakehouse.flink.acceleration;

import java.util.Collection;
import java.util.Comparator;
import java.util.Optional;

final class SnapshotSplitCoalescer {
    private static final Comparator<SnapshotSplit> LATEST_FIRST = Comparator
            .comparingLong(SnapshotSplit::timestampMillis)
            .thenComparingLong(SnapshotSplit::snapshotId)
            .reversed();

    private SnapshotSplitCoalescer() {
    }

    static Optional<SnapshotSplit> latest(Collection<SnapshotSplit> splits) {
        if (splits == null || splits.isEmpty()) {
            return Optional.empty();
        }
        return splits.stream().min(LATEST_FIRST);
    }

    static SnapshotSplit latest(SnapshotSplit left, SnapshotSplit right) {
        if (left == null) {
            return right;
        }
        if (right == null) {
            return left;
        }
        return LATEST_FIRST.compare(left, right) <= 0 ? left : right;
    }
}

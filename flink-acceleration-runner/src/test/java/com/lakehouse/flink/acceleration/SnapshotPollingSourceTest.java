package com.lakehouse.flink.acceleration;

import org.apache.flink.api.connector.source.Boundedness;
import org.junit.jupiter.api.Test;

import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;

class SnapshotPollingSourceTest {
    @Test
    void sourceIsContinuousUnbounded() {
        SnapshotPollingSource source = new SnapshotPollingSource(new AccelerationConfig());

        assertEquals(Boundedness.CONTINUOUS_UNBOUNDED, source.getBoundedness());
    }

    @Test
    void splitSerializerRoundTripsSnapshotTrigger() throws Exception {
        SnapshotSplit split = new SnapshotSplit(9003991755415082745L, 1783009222000L, "replace");
        SnapshotSplitSerializer serializer = new SnapshotSplitSerializer();

        SnapshotSplit restored = serializer.deserialize(
                serializer.getVersion(),
                serializer.serialize(split));

        assertEquals(split, restored);
        assertEquals("9003991755415082745", restored.splitId());
        assertEquals(new SnapshotTrigger(9003991755415082745L, 1783009222000L, "replace"), restored.trigger());
    }

    @Test
    void enumeratorStateSerializerRoundTripsPendingSplits() throws Exception {
        SnapshotEnumeratorState state = new SnapshotEnumeratorState(
                101L,
                List.of(
                        new SnapshotSplit(102L, 2000L, "append"),
                        new SnapshotSplit(103L, 3000L, "overwrite")));
        SnapshotEnumeratorStateSerializer serializer = new SnapshotEnumeratorStateSerializer();

        SnapshotEnumeratorState restored = serializer.deserialize(
                serializer.getVersion(),
                serializer.serialize(state));

        assertEquals(state.lastSnapshotId(), restored.lastSnapshotId());
        assertEquals(state.pendingSplits(), restored.pendingSplits());
    }

    @Test
    void splitCoalescerKeepsLatestSnapshotByCommitTimestamp() {
        SnapshotSplit oldByTime = new SnapshotSplit(900L, 1000L, "append");
        SnapshotSplit latest = new SnapshotSplit(100L, 2000L, "replace");
        SnapshotSplit oldById = new SnapshotSplit(2000L, 1500L, "overwrite");

        assertEquals(latest, SnapshotSplitCoalescer.latest(List.of(oldByTime, latest, oldById)).orElseThrow());
        assertEquals(latest, SnapshotSplitCoalescer.latest(oldById, latest));
    }
}

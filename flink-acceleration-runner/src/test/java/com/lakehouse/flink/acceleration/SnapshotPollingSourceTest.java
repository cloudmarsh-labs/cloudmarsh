package com.lakehouse.flink.acceleration;

import org.apache.flink.api.connector.source.Boundedness;
import org.apache.flink.api.connector.source.SourceEvent;
import org.apache.flink.api.connector.source.ReaderOutput;
import org.apache.flink.api.connector.source.SourceReaderContext;
import org.apache.flink.configuration.Configuration;
import org.apache.flink.metrics.MetricGroup;
import org.apache.flink.core.io.InputStatus;
import org.junit.jupiter.api.Test;

import java.util.ArrayList;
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

    @Test
    void readerEmitsLatestAssignedSnapshotOnlyOnce() {
        RecordingReaderContext readerContext = new RecordingReaderContext();
        SnapshotPollingReader reader = new SnapshotPollingReader(readerContext);
        RecordingReaderOutput output = new RecordingReaderOutput();
        SnapshotSplit first = new SnapshotSplit(101L, 1000L, "append");
        SnapshotSplit superseded = new SnapshotSplit(102L, 2000L, "overwrite");
        SnapshotSplit latest = new SnapshotSplit(103L, 3000L, "replace");

        reader.start();
        reader.addSplits(List.of(first));
        reader.addSplits(List.of(superseded, latest));

        assertEquals(InputStatus.NOTHING_AVAILABLE, reader.pollNext(output));
        assertEquals(InputStatus.NOTHING_AVAILABLE, reader.pollNext(output));
        assertEquals(List.of(latest.trigger()), output.triggers);
        assertEquals(3, readerContext.splitRequests);
    }

    private static final class RecordingReaderContext implements SourceReaderContext {
        private int splitRequests;

        @Override
        public MetricGroup metricGroup() {
            throw new UnsupportedOperationException("Not used by this test.");
        }

        @Override
        public Configuration readerConfig() {
            return new Configuration();
        }

        @Override
        public int getIndexOfSubtask() {
            return 0;
        }

        @Override
        public String getLocalHostName() {
            return "localhost";
        }

        @Override
        public void sendSplitRequest() {
            splitRequests++;
        }

        @Override
        public void sendSourceEventToCoordinator(SourceEvent event) {
            throw new UnsupportedOperationException("Not used by this test.");
        }
    }

    private static final class RecordingReaderOutput implements ReaderOutput<SnapshotTrigger> {
        private final List<SnapshotTrigger> triggers = new ArrayList<>();

        @Override
        public void collect(SnapshotTrigger trigger) {
            triggers.add(trigger);
        }

        @Override
        public void collect(SnapshotTrigger trigger, long timestamp) {
            collect(trigger);
        }

        @Override
        public void markIdle() {
        }

        @Override
        public void markActive() {
        }

        @Override
        public void createOutputForSplit(String splitId) {
        }

        @Override
        public void releaseOutputForSplit(String splitId) {
        }
    }
}

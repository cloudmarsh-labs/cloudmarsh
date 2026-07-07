package com.lakehouse.flink.acceleration;

import org.apache.flink.api.connector.source.Boundedness;
import org.apache.flink.api.connector.source.Source;
import org.apache.flink.api.connector.source.SourceReader;
import org.apache.flink.api.connector.source.SourceReaderContext;
import org.apache.flink.api.connector.source.SplitEnumerator;
import org.apache.flink.api.connector.source.SplitEnumeratorContext;
import org.apache.flink.core.io.SimpleVersionedSerializer;

final class SnapshotPollingSource
        implements Source<SnapshotTrigger, SnapshotSplit, SnapshotEnumeratorState> {
    private static final long serialVersionUID = 1L;

    private final AccelerationConfig config;

    SnapshotPollingSource(AccelerationConfig config) {
        this.config = config;
    }

    @Override
    public Boundedness getBoundedness() {
        return Boundedness.CONTINUOUS_UNBOUNDED;
    }

    @Override
    public SourceReader<SnapshotTrigger, SnapshotSplit> createReader(SourceReaderContext readerContext) {
        return new SnapshotPollingReader(readerContext);
    }

    @Override
    public SplitEnumerator<SnapshotSplit, SnapshotEnumeratorState> createEnumerator(
            SplitEnumeratorContext<SnapshotSplit> enumContext) {
        return new SnapshotPollingEnumerator(enumContext, config, SnapshotEnumeratorState.empty());
    }

    @Override
    public SplitEnumerator<SnapshotSplit, SnapshotEnumeratorState> restoreEnumerator(
            SplitEnumeratorContext<SnapshotSplit> enumContext,
            SnapshotEnumeratorState checkpoint) {
        return new SnapshotPollingEnumerator(enumContext, config, checkpoint);
    }

    @Override
    public SimpleVersionedSerializer<SnapshotSplit> getSplitSerializer() {
        return new SnapshotSplitSerializer();
    }

    @Override
    public SimpleVersionedSerializer<SnapshotEnumeratorState> getEnumeratorCheckpointSerializer() {
        return new SnapshotEnumeratorStateSerializer();
    }
}

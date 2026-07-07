package com.lakehouse.flink.acceleration;

import org.apache.flink.core.io.SimpleVersionedSerializer;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.util.ArrayList;
import java.util.List;

final class SnapshotEnumeratorStateSerializer implements SimpleVersionedSerializer<SnapshotEnumeratorState> {
    private static final int VERSION = 1;
    private final SnapshotSplitSerializer splitSerializer = new SnapshotSplitSerializer();

    @Override
    public int getVersion() {
        return VERSION;
    }

    @Override
    public byte[] serialize(SnapshotEnumeratorState state) throws IOException {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        try (DataOutputStream out = new DataOutputStream(bytes)) {
            out.writeLong(state.lastSnapshotId());
            out.writeInt(state.pendingSplits().size());
            for (SnapshotSplit split : state.pendingSplits()) {
                byte[] serializedSplit = splitSerializer.serialize(split);
                out.writeInt(serializedSplit.length);
                out.write(serializedSplit);
            }
        }
        return bytes.toByteArray();
    }

    @Override
    public SnapshotEnumeratorState deserialize(int version, byte[] serialized) throws IOException {
        if (version != VERSION) {
            throw new IOException("Unsupported SnapshotEnumeratorState serializer version: " + version);
        }
        try (DataInputStream in = new DataInputStream(new ByteArrayInputStream(serialized))) {
            long lastSnapshotId = in.readLong();
            int count = in.readInt();
            List<SnapshotSplit> pending = new ArrayList<>(count);
            for (int index = 0; index < count; index++) {
                byte[] splitBytes = in.readNBytes(in.readInt());
                pending.add(splitSerializer.deserialize(splitSerializer.getVersion(), splitBytes));
            }
            return new SnapshotEnumeratorState(lastSnapshotId, pending);
        }
    }
}

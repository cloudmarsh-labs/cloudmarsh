package com.lakehouse.flink.acceleration;

import org.apache.flink.core.io.SimpleVersionedSerializer;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.IOException;

final class SnapshotSplitSerializer implements SimpleVersionedSerializer<SnapshotSplit> {
    private static final int VERSION = 1;

    @Override
    public int getVersion() {
        return VERSION;
    }

    @Override
    public byte[] serialize(SnapshotSplit split) throws IOException {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        try (DataOutputStream out = new DataOutputStream(bytes)) {
            out.writeLong(split.snapshotId());
            out.writeLong(split.timestampMillis());
            out.writeUTF(split.operation() == null ? "" : split.operation());
        }
        return bytes.toByteArray();
    }

    @Override
    public SnapshotSplit deserialize(int version, byte[] serialized) throws IOException {
        if (version != VERSION) {
            throw new IOException("Unsupported SnapshotSplit serializer version: " + version);
        }
        try (DataInputStream in = new DataInputStream(new ByteArrayInputStream(serialized))) {
            return new SnapshotSplit(in.readLong(), in.readLong(), in.readUTF());
        }
    }
}

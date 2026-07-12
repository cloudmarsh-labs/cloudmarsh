package com.lakehouse.flink.acceleration;

import org.apache.flink.configuration.Configuration;
import org.apache.flink.api.common.state.ListState;
import org.apache.flink.api.common.state.ListStateDescriptor;
import org.apache.flink.runtime.state.FunctionInitializationContext;
import org.apache.flink.runtime.state.FunctionSnapshotContext;
import org.apache.flink.streaming.api.checkpoint.CheckpointedFunction;
import org.apache.flink.streaming.api.functions.sink.RichSinkFunction;

final class SnapshotRefreshSink extends RichSinkFunction<SnapshotTrigger> implements CheckpointedFunction {
    private static final long serialVersionUID = 1L;

    private final AccelerationConfig config;
    private transient ShadowTableManager shadowTables;
    private transient ClickHouseSnapshotInsertWriter insertWriter;
    private transient ListState<Long> activatedSnapshotState;
    private transient long lastActivatedSnapshotId;

    SnapshotRefreshSink(AccelerationConfig config) {
        this.config = config;
    }

    @Override
    public void open(Configuration parameters) {
        ClickHouseConnectionFactory connectionFactory = new ClickHouseConnectionFactory(config.clickhouse);
        this.shadowTables = new ClickHouseShadowTableManager(config, connectionFactory);
        this.insertWriter = new ClickHouseSnapshotInsertWriter(config, connectionFactory);
        this.shadowTables.cleanupStaleShadows();
    }

    @Override
    public void invoke(SnapshotTrigger trigger, Context context) throws Exception {
        if (trigger.snapshotId() <= 0 || trigger.snapshotId() == lastActivatedSnapshotId) {
            return;
        }
        log("Refreshing ClickHouse shadow table for snapshot "
                + trigger.snapshotId() + " operation=" + trigger.operation());
        ShadowRefreshPlan plan = shadowTables.prepare(trigger.snapshotId());
        boolean activated = false;
        try {
            long rows = insertWriter.writeSnapshot(trigger.snapshotId(), plan.shadowDistributedTable());
            log("Wrote " + rows + " rows to shadow table " + plan.shadowDistributedTable()
                    + " for snapshot " + trigger.snapshotId());
            shadowTables.activate(plan);
            activated = true;
            lastActivatedSnapshotId = trigger.snapshotId();
            log("Activated ClickHouse shadow table for snapshot " + trigger.snapshotId());
        } finally {
            if (!activated) {
                shadowTables.cleanup(plan);
            }
        }
    }

    @Override
    public void snapshotState(FunctionSnapshotContext context) throws Exception {
        activatedSnapshotState.clear();
        activatedSnapshotState.add(lastActivatedSnapshotId);
    }

    @Override
    public void initializeState(FunctionInitializationContext context) throws Exception {
        activatedSnapshotState = context.getOperatorStateStore().getListState(
                new ListStateDescriptor<>("activated-snapshot-id", Long.class));
        lastActivatedSnapshotId = 0L;
        for (Long snapshotId : activatedSnapshotState.get()) {
            if (snapshotId != null && snapshotId > lastActivatedSnapshotId) {
                lastActivatedSnapshotId = snapshotId;
            }
        }
    }

    private static void log(String message) {
        System.out.println("[SnapshotRefreshSink] " + message);
    }
}

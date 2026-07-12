package com.lakehouse.flink.acceleration;

interface ShadowTableManager {
    void cleanupStaleShadows();

    ShadowRefreshPlan prepare(long snapshotId) throws Exception;

    void activate(ShadowRefreshPlan plan) throws Exception;

    void cleanup(ShadowRefreshPlan plan);
}

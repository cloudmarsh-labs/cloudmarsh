package com.lakehouse.flink.acceleration;

record ShadowRefreshPlan(
        String onlineDistributedTable,
        String onlineLocalTable,
        String shadowLocalTable,
        String shadowDistributedTable
) {
}

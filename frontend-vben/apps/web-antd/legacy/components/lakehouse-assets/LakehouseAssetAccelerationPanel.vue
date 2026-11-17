<template>
  <section class="lakehouse-asset-section">
    <div class="lakehouse-asset-section-head">
      <div>
        <h3>加速版本</h3>
        <p class="lakehouse-asset-section-copy">在线分布式表保持固定，后台构建新版本并完成切换后再对外生效。</p>
      </div>
      <a-space v-if="acceleration.enabled" :size="8">
        <a-button size="small" ghost>立即构建</a-button>
        <a-button size="small">回滚上一版本</a-button>
      </a-space>
    </div>

    <div v-if="acceleration.enabled" class="acceleration-panel">
      <div class="acceleration-summary-grid">
        <div class="acceleration-summary-card">
          <span class="acceleration-summary-label">当前在线版本</span>
          <strong>{{ acceleration.onlineVersion || '未生成' }}</strong>
          <span>{{ acceleration.onlineDistributedTable || '-' }}</span>
        </div>
        <div class="acceleration-summary-card">
          <span class="acceleration-summary-label">最近切换</span>
          <strong>{{ formatDateTime(acceleration.onlineSwitchedAt) }}</strong>
          <span>snapshot {{ acceleration.lastSnapshotId || '-' }}</span>
        </div>
        <div class="acceleration-summary-card">
          <span class="acceleration-summary-label">运行资源</span>
          <strong>{{ acceleration.deploymentName || '未绑定' }}</strong>
          <span>{{ acceleration.statusLabel }}</span>
        </div>
      </div>

      <div class="acceleration-split-grid">
        <div class="acceleration-block">
          <div class="acceleration-block-head">
            <h4>版本切换</h4>
            <span>{{ (acceleration.versions?.length ?? 0) }} 个版本</span>
          </div>

          <div v-if="acceleration.versions?.length" class="acceleration-version-list">
            <div
              v-for="version in acceleration.versions"
              :key="version.id"
              class="acceleration-version-row"
            >
              <div class="acceleration-version-main">
                <div class="acceleration-version-head">
                  <strong>{{ version.label }}</strong>
                  <a-tag :color="qualityColor(version.statusTone)">{{ version.statusLabel }}</a-tag>
                </div>
                <span class="acceleration-version-meta">{{ version.distributedTable }}</span>
                <span class="acceleration-version-meta">{{ version.localTable }}</span>
              </div>
              <div class="acceleration-version-side">
                <span>{{ formatDateTime(version.switchedAt) }}</span>
                <span>snapshot {{ version.snapshotId }}</span>
              </div>
            </div>
          </div>
          <a-empty v-else description="暂无版本信息" />
        </div>

        <div class="acceleration-block">
          <div class="acceleration-block-head">
            <h4>构建记录</h4>
            <span>{{ (acceleration.buildHistory?.length ?? 0) }} 次</span>
          </div>

          <div v-if="acceleration.buildHistory?.length" class="acceleration-build-list">
            <div
              v-for="build in acceleration.buildHistory"
              :key="build.id"
              class="acceleration-build-row"
            >
              <div class="acceleration-build-main">
                <div class="acceleration-version-head">
                  <strong>{{ build.label }}</strong>
                  <a-tag :color="qualityColor(build.statusTone)">{{ build.statusLabel }}</a-tag>
                </div>
                <span class="acceleration-version-meta">版本 {{ build.versionId || '-' }}</span>
                <span class="acceleration-version-meta">rows {{ build.rowsDisplay }}</span>
                <span v-if="build.message" class="acceleration-version-meta">{{ build.message }}</span>
              </div>
              <div class="acceleration-version-side">
                <span>{{ formatDateTime(build.finishedAt || build.startedAt) }}</span>
                <span>snapshot {{ build.snapshotId }}</span>
              </div>
            </div>
          </div>
          <a-empty v-else description="暂无构建记录" />
        </div>
      </div>
    </div>

    <a-empty v-else description="当前资产未开启加速" />
  </section>
</template>

<script setup lang="ts">
import type { LakehouseAssetAcceleration } from './lakehouseAssetPresentation'
import { qualityColor } from './lakehouseAssetPresentation'

defineProps<{
  acceleration: LakehouseAssetAcceleration
}>()

function formatDateTime(value?: string) {
  if (!value) return '-'
  const timestamp = new Date(value).getTime()
  if (Number.isNaN(timestamp)) return value
  return new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false
  }).format(new Date(timestamp))
}
</script>

<style scoped>
.acceleration-panel {
  display: grid;
  gap: 12px;
}

.acceleration-summary-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}

.acceleration-summary-card {
  min-width: 0;
  display: grid;
  gap: 4px;
  padding: 12px 14px;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #fff;
}

.acceleration-summary-card strong,
.acceleration-version-head strong {
  color: #0f172a;
  font-size: 13px;
}

.acceleration-summary-card span,
.acceleration-version-meta,
.acceleration-version-side {
  color: #64748b;
  font-size: 12px;
}

.acceleration-summary-label {
  color: #94a3b8;
  font-size: 12px;
}

.acceleration-split-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 12px;
}

.acceleration-block {
  min-width: 0;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  padding: 12px 14px;
  background: #fff;
}

.acceleration-block-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 10px;
}

.acceleration-block-head h4 {
  margin: 0;
  font-size: 13px;
  color: #0f172a;
}

.acceleration-block-head span {
  color: #64748b;
  font-size: 12px;
}

.acceleration-version-list,
.acceleration-build-list {
  display: grid;
  gap: 10px;
}

.acceleration-version-row,
.acceleration-build-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 12px;
  padding-top: 10px;
  border-top: 1px solid #eef2f7;
}

.acceleration-version-row:first-child,
.acceleration-build-row:first-child {
  border-top: 0;
  padding-top: 0;
}

.acceleration-version-main,
.acceleration-build-main,
.acceleration-version-side {
  display: grid;
  gap: 4px;
  min-width: 0;
}

.acceleration-version-head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex-wrap: wrap;
}

.acceleration-version-side {
  text-align: right;
  justify-items: end;
}

@media (max-width: 900px) {
  .acceleration-summary-grid,
  .acceleration-split-grid,
  .acceleration-version-row,
  .acceleration-build-row {
    grid-template-columns: minmax(0, 1fr);
  }

  .acceleration-version-side {
    text-align: left;
    justify-items: start;
  }
}
</style>

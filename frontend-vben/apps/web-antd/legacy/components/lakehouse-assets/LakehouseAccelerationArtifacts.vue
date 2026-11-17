<template>
  <div class="lakehouse-acceleration-artifacts">
    <a-tabs v-model:active-key="currentKey" size="small">
      <a-tab-pane v-for="artifact in artifacts" :key="artifact.key" :tab="artifact.label" />
    </a-tabs>

    <div v-if="currentArtifact" class="lakehouse-acceleration-artifact-panel">
      <div class="lakehouse-acceleration-artifact-meta">
        <span>{{ currentArtifactDescription }}</span>
        <strong>{{ currentArtifact.language.toUpperCase() }}</strong>
      </div>
      <pre class="lakehouse-acceleration-artifact-code">{{ currentArtifactContent }}</pre>
    </div>

    <div v-else class="lakehouse-acceleration-artifact-empty">暂无产物预览</div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { LakehouseAccelerationArtifact } from './lakehouseAssetAcceleration'
import type { JobAccelerationArtifact } from '../../types/job-acceleration'

type ArtifactItem = LakehouseAccelerationArtifact | JobAccelerationArtifact

const props = defineProps<{
  artifacts: ArtifactItem[]
}>()

const currentKey = ref<ArtifactItem['key']>('ck-ddl')

const currentArtifact = computed(() => props.artifacts.find((artifact) => artifact.key === currentKey.value) ?? props.artifacts[0] ?? null)
const currentArtifactDescription = computed(() => redactSensitiveText(currentArtifact.value?.description || ''))
const currentArtifactContent = computed(() => redactSensitiveText(currentArtifact.value?.content || ''))

watch(
  () => props.artifacts.map((artifact) => artifact.key).join('|'),
  (value) => {
    const keys = value
      .split('|')
      .map((item) => item.trim())
      .filter(Boolean)
    if (!keys.includes(currentKey.value)) {
      currentKey.value = (keys[0] as ArtifactItem['key'] | undefined) ?? 'ck-ddl'
    }
  },
  { immediate: true }
)

const inlineSecretPattern = /((?:username|password)\s*[:=]\s*)(["']?)[^\s"']+\2/gi
const quotedSecretPattern = /((?:username|password)'\s*=\s*)'[^']*'/gi

function redactSensitiveText(value: string) {
  return value
    .replace(inlineSecretPattern, (_, prefix, quote) => `${prefix}${quote}***${quote}`)
    .replace(quotedSecretPattern, (_, prefix) => `${prefix}'***'`)
}
</script>

<style scoped>
.lakehouse-acceleration-artifacts {
  display: grid;
  gap: 12px;
  min-width: 0;
}

.lakehouse-acceleration-artifact-panel {
  min-width: 0;
}

.lakehouse-acceleration-artifact-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 8px;
  color: #64748b;
  font-size: 12px;
}

.lakehouse-acceleration-artifact-meta span,
.lakehouse-acceleration-artifact-meta strong {
  min-width: 0;
  word-break: break-word;
}

.lakehouse-acceleration-artifact-meta strong {
  color: #0f172a;
  font-size: 11px;
  flex-shrink: 0;
}

.lakehouse-acceleration-artifact-code,
.lakehouse-acceleration-artifact-empty {
  margin: 0;
  border: 1px solid #dbe3ef;
  border-radius: 8px;
  background: #0f172a;
  color: #dbeafe;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
  line-height: 1.62;
  max-height: 360px;
  overflow: auto;
  padding: 12px;
  white-space: pre;
}

.lakehouse-acceleration-artifact-empty {
  background: #f8fafc;
  color: #64748b;
}

@media (max-width: 900px) {
  .lakehouse-acceleration-artifact-meta {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>

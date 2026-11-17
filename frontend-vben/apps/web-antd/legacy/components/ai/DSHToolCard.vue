<template>
  <section class="dsh-tool-card" :class="statusClass">
    <header>
      <div class="dsh-tool-title">
        <span class="dsh-tool-dot" />
        <strong>{{ displayTitle }}</strong>
      </div>
      <span class="dsh-tool-status">{{ statusLabel }}</span>
    </header>

    <p v-if="command && !sqlDiff && !resourceDiff && !proposedSql" class="dsh-tool-command"><code>{{ command }}</code></p>

    <div v-if="resourceDiff" class="dsh-resource-diff">
      <div class="dsh-resource-row">
        <span>TaskManager 内存</span>
        <code>{{ resourceDiff.memoryBefore }}</code>
        <span class="dsh-arrow">→</span>
        <code>{{ resourceDiff.memoryAfter }}</code>
      </div>
      <div class="dsh-resource-row">
        <span>TaskManager slots</span>
        <code>{{ resourceDiff.slotsBefore }}</code>
        <span class="dsh-arrow">→</span>
        <code>{{ resourceDiff.slotsAfter }}</code>
      </div>
      <p class="dsh-resource-note">平台限制：内存最高 4096m，slots 最高 8。</p>
    </div>

    <div v-if="sqlDiff" class="dsh-sql-diff">
      <p class="dsh-diff-title">FlinkSQL 变更</p>
      <pre><code v-for="line in sqlDiff" :key="line.key" :class="`is-${line.type}`">{{ line.prefix }}{{ line.text }}</code></pre>
    </div>

    <div v-else-if="proposedSql" class="dsh-sql-diff">
      <p class="dsh-diff-title">FlinkSQL 修改 · {{ proposedSql.lines }} 行</p>
      <pre><code v-for="line in proposedSql.code" :key="line.key" class="is-add">+ {{ line.text }}</code></pre>
    </div>

  </section>
</template>

<script setup lang="ts">
// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import { computed } from 'vue'

import type { DSHConsoleToolEvent } from '../../api/dshConsole'

const props = defineProps<{ event: DSHConsoleToolEvent }>()

const displayTitle = computed(() => {
  if (sqlDiff.value) return 'FlinkSQL 修改'
  if (proposedSql.value) return 'FlinkSQL 修改'
  if (resourceDiff.value) return '资源扩容'
  return props.event.title || props.event.name || '平台工具'
})

const statusClass = computed(() => {
  if (props.event.status === 'completed') return 'is-success'
  if (props.event.status === 'failed') return 'is-failed'
  if (props.event.status === 'in_progress') return 'is-running'
  return 'is-pending'
})

const statusLabel = computed(() => {
  switch (props.event.status) {
    case 'pending': return '待执行'
    case 'in_progress': return '执行中'
    case 'completed': return '已完成'
    case 'failed': return '失败'
    default: return props.event.status || '工具调用'
  }
})

function parseMaybeJSON(value: unknown): unknown {
  if (typeof value !== 'string') return value
  const text = value.trim()
  if (!text || (!text.startsWith('{') && !text.startsWith('['))) return value
  try {
    return JSON.parse(text)
  } catch {
    return value
  }
}

const output = computed(() => {
  const raw = parseMaybeJSON(props.event.rawOutput)
  if (raw && typeof raw === 'object') return raw
  const content = typeof props.event.content === 'string' ? props.event.content : ''
  const start = content.indexOf('{')
  const end = content.lastIndexOf('}')
  if (start >= 0 && end > start) {
    const parsed = parseMaybeJSON(content.slice(start, end + 1))
    if (parsed && typeof parsed === 'object') return parsed
  }
  return raw
})
const input = computed(() => parseMaybeJSON(props.event.rawInput))

const command = computed(() => {
  const value = input.value
  if (!value || typeof value !== 'object') return ''
  const commandValue = (value as { command?: unknown; cmd?: unknown }).command
    ?? (value as { cmd?: unknown }).cmd
  return typeof commandValue === 'string' ? commandValue.slice(0, 500) : ''
})

const resourceDiff = computed(() => {
  const outer = output.value
  if (!outer || typeof outer !== 'object') return null
  const record = outer as Record<string, unknown>
  const before = parseMaybeJSON(record.before)
  const after = parseMaybeJSON(record.after)
  if (!before || !after || typeof before !== 'object' || typeof after !== 'object') return null
  const beforeResources = (before as { resources?: Record<string, string> }).resources
  const afterResources = (after as { resources?: Record<string, string> }).resources
  if (!beforeResources || !afterResources) return null
  return {
    memoryBefore: beforeResources.taskManagerMemory || '1024m',
    memoryAfter: afterResources.taskManagerMemory || beforeResources.taskManagerMemory || '1024m',
    slotsBefore: beforeResources.taskSlots || '1',
    slotsAfter: afterResources.taskSlots || beforeResources.taskSlots || '1'
  }
})

type DiffLine = { key: number; type: 'same' | 'add' | 'remove'; prefix: string; text: string }

function buildLineDiff(before: string, after: string): DiffLine[] {
  const base = before.replace(/\r\n?/g, '\n').split('\n')
  const next = after.replace(/\r\n?/g, '\n').split('\n')
  const dp = Array.from({ length: base.length + 1 }, () => new Array<number>(next.length + 1).fill(0))
  for (let i = base.length - 1; i >= 0; i -= 1) {
    for (let j = next.length - 1; j >= 0; j -= 1) {
      dp[i][j] = base[i] === next[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1])
    }
  }
  const lines: Omit<DiffLine, 'key'>[] = []
  let i = 0
  let j = 0
  while (i < base.length || j < next.length) {
    if (i < base.length && j < next.length && base[i] === next[j]) {
      lines.push({ type: 'same', prefix: '  ', text: base[i] })
      i += 1
      j += 1
    } else if (j < next.length && (i >= base.length || dp[i + 1][j] < dp[i][j + 1])) {
      lines.push({ type: 'add', prefix: '+ ', text: next[j] })
      j += 1
    } else {
      lines.push({ type: 'remove', prefix: '- ', text: base[i] })
      i += 1
    }
  }
  return lines.map((line, index) => ({ ...line, key: index }))
}

const proposedSql = computed(() => {
  if (resourceDiff.value) return null
  const outer = output.value
  if (!outer || typeof outer !== 'object') return null
  const record = outer as Record<string, unknown>
  if (typeof record.before === 'string' && record.before.trim()) return null
  const after = record.after
  if (typeof after !== 'string' || !after.trim()) return null
  const code = after.replace(/\r\n?/g, '\n').split('\n')
  return {
    lines: code.length,
    code: code.map((text, index) => ({ key: index, text }))
  }
})

const sqlDiff = computed(() => {
  if (resourceDiff.value) return null
  const outer = output.value
  if (!outer || typeof outer !== 'object') return null
  const record = outer as Record<string, unknown>
  const before = record.before
  const after = record.after
  if (typeof before !== 'string' || typeof after !== 'string') return null
  if (!/\b(SELECT|INSERT|CREATE|WITH|UPDATE)\b/i.test(before + after)) return null
  return buildLineDiff(before, after)
})
</script>

<style scoped>
.dsh-tool-card {
  display: grid;
  gap: 9px;
  padding: 11px 12px;
  border: 1px solid hsl(var(--border));
  border-radius: 10px;
  background: hsl(var(--card));
}

.dsh-tool-card.is-running {
  border-color: hsl(var(--primary) / 0.45);
  background: hsl(var(--primary) / 0.06);
}

.dsh-tool-card.is-success {
  border-color: hsl(var(--success) / 0.45);
  background: hsl(var(--success) / 0.08);
}

.dsh-tool-card.is-failed {
  border-color: hsl(var(--destructive) / 0.45);
  background: hsl(var(--destructive) / 0.08);
}

.dsh-tool-card header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.dsh-tool-title {
  display: flex;
  align-items: center;
  gap: 7px;
  color: hsl(var(--foreground));
  font-size: 0.82rem;
}

.dsh-tool-dot {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: hsl(var(--muted-foreground));
}

.is-running .dsh-tool-dot { background: hsl(var(--primary)); }
.is-success .dsh-tool-dot { background: hsl(var(--success)); }
.is-failed .dsh-tool-dot { background: hsl(var(--destructive)); }

.dsh-tool-status {
  color: hsl(var(--muted-foreground));
  font-size: 0.72rem;
}

.dsh-tool-command {
  margin: 0;
  overflow-wrap: anywhere;
  color: hsl(var(--muted-foreground));
  font-size: 0.74rem;
}

.dsh-tool-command code {
  padding: 3px 6px;
  border-radius: 5px;
  background: hsl(var(--muted));
  color: hsl(var(--foreground));
}

.dsh-resource-diff {
  display: grid;
  gap: 6px;
  padding: 9px;
  border-radius: 8px;
  background: hsl(var(--muted) / 0.55);
}

.dsh-resource-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 7px;
  color: hsl(var(--muted-foreground));
  font-size: 0.76rem;
}

.dsh-resource-row code {
  color: hsl(var(--primary));
}

.dsh-arrow { color: hsl(var(--muted-foreground)); }

.dsh-resource-note {
  margin: 0;
  color: hsl(var(--muted-foreground));
  font-size: 0.7rem;
}

.dsh-tool-output,
.dsh-tool-details pre {
  max-height: 190px;
  margin: 0;
  overflow: auto;
  padding: 8px;
  border-radius: 7px;
  background: hsl(var(--sidebar-deep));
  color: hsl(var(--sidebar-foreground, var(--foreground)));
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 0.72rem;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.dsh-tool-details summary {
  cursor: pointer;
  color: hsl(var(--muted-foreground));
  font-size: 0.72rem;
}

.dsh-tool-details[open] summary {
  margin-bottom: 6px;
}

.dsh-sql-diff {
  display: grid;
  gap: 6px;
}

.dsh-diff-title {
  margin: 0;
  color: hsl(var(--muted-foreground));
  font-size: 0.76rem;
}

.dsh-sql-diff pre {
  max-height: 260px;
  margin: 0;
  overflow: auto;
  padding: 8px;
  border-radius: 7px;
  background: hsl(var(--muted) / 0.55);
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 0.72rem;
  line-height: 1.5;
}

.dsh-sql-diff code {
  display: block;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.dsh-sql-diff code.is-add { color: hsl(var(--success)); background: hsl(var(--success) / 0.1); }
.dsh-sql-diff code.is-remove { color: hsl(var(--destructive)); background: hsl(var(--destructive) / 0.1); }
.dsh-sql-diff code.is-same { color: hsl(var(--muted-foreground)); }
</style>

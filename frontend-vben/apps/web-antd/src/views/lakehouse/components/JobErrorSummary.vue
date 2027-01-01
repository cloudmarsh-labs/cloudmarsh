<script lang="ts" setup>
import { computed } from 'vue';
import { Popover } from 'ant-design-vue';

import { extractJobErrorSummary } from '../utils/jobErrorSummary';

const props = defineProps<{
  value?: null | string;
}>();

const raw = computed(() => (typeof props.value === 'string' ? props.value : ''));
const hasRaw = computed(() => raw.value.trim().length > 0);
const SUMMARY_MAX_CHARS = 20;
const summary = computed(() => {
  const extracted = extractJobErrorSummary(raw.value);
  if (!extracted) return '-';
  const chars = Array.from(extracted);
  return chars.length > SUMMARY_MAX_CHARS
    ? `${chars.slice(0, SUMMARY_MAX_CHARS).join('')}…`
    : extracted;
});
</script>

<template>
  <Popover
    v-if="hasRaw"
    :mouse-enter-delay="0.15"
    :mouse-leave-delay="0.2"
    :overlay-class-name="'job-error-summary-popover'"
    :overlay-style="{ maxWidth: 'min(560px, calc(100vw - 32px))' }"
    placement="topLeft"
    :trigger="['hover', 'focus']"
  >
    <template #content>
      <div
        class="job-error-summary-popover-content"
        tabindex="0"
        aria-label="完整错误原文"
      >
        <pre class="job-error-summary-popover-pre">{{ raw }}</pre>
      </div>
    </template>
    <button
      type="button"
      class="job-error-summary-trigger"
      :aria-label="`错误摘要：${summary}，悬停或聚焦查看完整原文`"
    >
      {{ summary }}
    </button>
  </Popover>
  <span
    v-else
    class="job-error-summary-trigger is-empty"
    aria-label="错误摘要为空"
  >
    -
  </span>
</template>

<style scoped>
.job-error-summary-trigger {
  display: block;
  width: 100%;
  min-width: 0;
  max-width: 100%;
  padding: 0;
  overflow: hidden;
  border: 0;
  background: transparent;
  color: hsl(var(--destructive));
  font: inherit;
  font-size: 12px;
  line-height: 20px;
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: default;
}

.job-error-summary-trigger:focus-visible {
  border-radius: 2px;
  outline: 2px solid hsl(var(--ring));
  outline-offset: 2px;
}

.job-error-summary-trigger.is-empty {
  color: hsl(var(--destructive));
}

.job-error-summary-popover-content {
  box-sizing: border-box;
  max-width: min(560px, calc(100vw - 48px));
  max-height: min(360px, 60vh);
  overflow: auto;
  color: hsl(var(--popover-foreground));
  font-size: 12px;
  line-height: 1.6;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  word-break: break-word;
  cursor: text;
  user-select: text;
}

.job-error-summary-popover-pre {
  margin: 0;
  font: inherit;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  word-break: break-word;
  user-select: text;
}
</style>

<style>
.job-error-summary-popover .ant-popover-inner {
  border: 1px solid hsl(var(--border));
  background: hsl(var(--popover));
  color: hsl(var(--popover-foreground));
  box-shadow: 0 12px 32px rgb(0 0 0 / 0.24);
}

.job-error-summary-popover .ant-popover-inner-content {
  padding: 12px 14px;
}

.job-error-summary-popover .ant-popover-arrow::before {
  background: hsl(var(--popover));
}
</style>

<script lang="ts" setup>
import { ref, watch } from 'vue';

import { Collapse, CollapsePanel } from 'ant-design-vue';

import type { AmoroGroupContainerKind } from '../utils/amoroGroupProperties';

const props = defineProps<{
  containerKind: AmoroGroupContainerKind;
  cpuFactor: null | number;
  disabled?: boolean;
  jvmHeapRatio: null | number;
  memory: null | number;
  resetKey?: null | number | string;
}>();

const emit = defineEmits<{
  (event: 'update:cpu-factor', value: null | number): void;
  (event: 'update:jvm-heap-ratio', value: null | number): void;
  (event: 'update:memory', value: null | number): void;
}>();

const advancedKeys = ref<string[]>([]);

watch(
  () => [props.resetKey, props.containerKind] as const,
  () => {
    advancedKeys.value = [];
  },
);

function toNumberOrNull(value: null | number | string | undefined): null | number {
  if (typeof value === 'number') return Number.isFinite(value) ? value : null;
  if (typeof value === 'string' && value.trim()) {
    const parsed = Number(value);
    return Number.isFinite(parsed) ? parsed : null;
  }
  return null;
}

function updateMemory(value: null | number | string | undefined) {
  emit('update:memory', toNumberOrNull(value));
}

function updateCpuFactor(value: null | number | string | undefined) {
  emit('update:cpu-factor', toNumberOrNull(value));
}

function updateJvmHeapRatio(value: null | number | string | undefined) {
  emit('update:jvm-heap-ratio', toNumberOrNull(value));
}

function updateAdvancedKeys(keys: unknown) {
  if (Array.isArray(keys)) {
    advancedKeys.value = keys.map((key) => String(key));
    return;
  }
  advancedKeys.value = keys === null || keys === undefined ? [] : [String(keys)];
}
</script>

<template>
  <template v-if="containerKind !== 'other'">
    <a-form-item label="每并行内存（MiB）" required>
      <a-input-number
        :disabled="disabled"
        :min="1"
        :precision="0"
        :step="1"
        :value="memory"
        placeholder="请输入正整数"
        style="width: 100%"
        @update:value="updateMemory"
      />
    </a-form-item>
    <template v-if="containerKind === 'kubernetes'">
      <a-form-item label="CPU 系数" required>
        <a-input-number
          :disabled="disabled"
          :min="0"
          :step="0.1"
          :value="cpuFactor"
          placeholder="请输入正数"
          style="width: 100%"
          @update:value="updateCpuFactor"
        />
      </a-form-item>
      <Collapse :active-key="advancedKeys" ghost @update:active-key="updateAdvancedKeys">
        <CollapsePanel key="advanced" header="高级设置">
          <a-form-item label="JVM 堆比例" required>
            <a-input-number
              :disabled="disabled"
              :max="1"
              :min="0"
              :step="0.05"
              :value="jvmHeapRatio"
              placeholder="0 到 1"
              style="width: 100%"
              @update:value="updateJvmHeapRatio"
            />
          </a-form-item>
        </CollapsePanel>
      </Collapse>
    </template>
  </template>
</template>

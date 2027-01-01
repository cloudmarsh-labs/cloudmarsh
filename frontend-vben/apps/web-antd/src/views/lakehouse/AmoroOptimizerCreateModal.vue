<script lang="ts" setup>
import { computed, reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import {
  api,
  type AmoroNativeOptimizerGroup,
  type AmoroOptimizerCreatePayload,
} from '#/lakehouse-api';

import AmoroGroupResourceFields from './components/AmoroGroupResourceFields.vue';
import {
  amoroGroupContainerKind,
  amoroGroupNeedsResourceSave,
  amoroGroupResourceDefaults,
  amoroGroupResourceSignature,
  amoroGroupUpdateId,
  buildAmoroGroupProperties,
  formatAmoroResourceNumber,
  parseAmoroPositiveInteger,
  parseAmoroPositiveNumber,
  validateAmoroGroupResourceValues,
} from './utils/amoroGroupProperties';

const props = defineProps<{
  open: boolean;
  groups: AmoroNativeOptimizerGroup[];
  defaultGroup?: string;
}>();

const emit = defineEmits<{
  (event: 'update:open', value: boolean): void;
  (event: 'submitted', payload: AmoroOptimizerCreatePayload): void;
  (event: 'group-updated', group: AmoroNativeOptimizerGroup): void;
}>();

const submitting = ref(false);
const savedGroupSignature = ref<null | string>(null);
const form = reactive<{
  optimizerGroup: string;
  parallelism: number | null;
  memory: number | null;
  cpuFactor: number | null;
  jvmHeapRatio: number | null;
}>({
  optimizerGroup: '',
  parallelism: 1,
  memory: 1024,
  cpuFactor: 1,
  jvmHeapRatio: 0.8,
});

const selectedGroup = computed(
  () => props.groups.find((group) => group.name === form.optimizerGroup) ?? null,
);
const containerKind = computed(() => amoroGroupContainerKind(selectedGroup.value?.container));
const isKubernetes = computed(() => containerKind.value === 'kubernetes');

const groupNeedsSave = computed(() => {
  const group = selectedGroup.value;
  if (!group || containerKind.value === 'other') return false;
  const values = {
    memory: form.memory,
    cpuFactor: form.cpuFactor,
    jvmHeapRatio: form.jvmHeapRatio,
  };
  const signature = amoroGroupResourceSignature(containerKind.value, values);
  if (savedGroupSignature.value && savedGroupSignature.value === signature) return false;
  return amoroGroupNeedsResourceSave(containerKind.value, group.properties, values);
});

const okText = computed(() => (groupNeedsSave.value ? '保存组配置并创建' : '提交'));

const totalCpu = computed(() => {
  const parallelism = parseAmoroPositiveInteger(form.parallelism);
  const cpuFactor = parseAmoroPositiveNumber(form.cpuFactor);
  if (parallelism === null || cpuFactor === null) return '-';
  return formatAmoroResourceNumber(Math.ceil(parallelism * cpuFactor));
});

const totalMemory = computed(() => {
  const parallelism = parseAmoroPositiveInteger(form.parallelism);
  const memory = parseAmoroPositiveInteger(form.memory);
  if (parallelism === null || memory === null) return '-';
  return `${formatAmoroResourceNumber(parallelism * memory)} MiB`;
});

function findGroup(name: string) {
  return props.groups.find((group) => group.name === name) ?? null;
}

function applyResourceDefaults(group: AmoroNativeOptimizerGroup | null) {
  const defaults = amoroGroupResourceDefaults(group?.properties);
  form.memory = defaults.memory;
  form.cpuFactor = defaults.cpuFactor;
  form.jvmHeapRatio = defaults.jvmHeapRatio;
}

function resetForGroup(name: string) {
  form.optimizerGroup = name;
  form.parallelism = 1;
  savedGroupSignature.value = null;
  applyResourceDefaults(findGroup(name));
}

function resetForm() {
  const candidate =
    props.defaultGroup && props.groups.some((group) => group.name === props.defaultGroup)
      ? props.defaultGroup
      : props.groups[0]?.name ?? '';
  resetForGroup(candidate);
}

function handleGroupChange(value: string) {
  if (submitting.value) return;
  resetForGroup(value);
}

watch(
  () => props.open,
  (open) => {
    if (open) resetForm();
  },
  { immediate: true },
);

watch(
  () => props.groups,
  (groups) => {
    if (!props.open) return;
    if (!groups.some((group) => group.name === form.optimizerGroup)) resetForm();
  },
);

async function submitOptimizer() {
  if (submitting.value) return;
  const optimizerGroup = form.optimizerGroup.trim();
  const group = selectedGroup.value;
  if (!optimizerGroup || !group) {
    message.warning('请选择优化组');
    return;
  }
  const parallelism = parseAmoroPositiveInteger(form.parallelism);
  if (parallelism === null) {
    message.warning('并行度必须为正整数');
    return;
  }
  const kind = amoroGroupContainerKind(group.container);
  const values = {
    memory: form.memory,
    cpuFactor: form.cpuFactor,
    jvmHeapRatio: form.jvmHeapRatio,
  };
  const validationError = validateAmoroGroupResourceValues(kind, values);
  if (validationError) {
    message.warning(validationError);
    return;
  }
  const signature = amoroGroupResourceSignature(kind, values);
  const needsGroupSave =
    kind !== 'other' &&
    !(savedGroupSignature.value && savedGroupSignature.value === signature) &&
    amoroGroupNeedsResourceSave(kind, group.properties, values);
  submitting.value = true;
  try {
    if (needsGroupSave) {
      const properties = buildAmoroGroupProperties(kind, values);
      const updated = await api.updateAmoroNativeOptimizerGroup(amoroGroupUpdateId(group), {
        name: group.name,
        container: group.container || '',
        properties,
      });
      savedGroupSignature.value = signature;
      emit('group-updated', {
        ...group,
        ...(updated ?? {}),
        properties: {
          ...(group.properties ?? {}),
          ...properties,
          ...(updated?.properties ?? {}),
        },
      });
    }
    await api.createAmoroOptimizer({ optimizerGroup: group.name, parallelism });
    message.success('已提交创建，等待执行器上线');
    emit('submitted', { optimizerGroup: group.name, parallelism });
    emit('update:open', false);
  } catch {
    // 通用请求拦截器已提示错误，这里不再重复弹出 toast。
  } finally {
    submitting.value = false;
  }
}

function closeModal() {
  if (submitting.value) return;
  emit('update:open', false);
}
</script>

<template>
  <a-modal
    :confirm-loading="submitting"
    :mask-closable="!submitting"
    :ok-text="okText"
    :open="open"
    title="创建优化器"
    :width="460"
    cancel-text="取消"
    @cancel="closeModal"
    @ok="submitOptimizer"
  >
    <a-form layout="vertical">
      <a-form-item label="优化组" required>
        <a-select
          :disabled="submitting"
          :value="form.optimizerGroup"
          placeholder="请选择优化组"
          style="width: 100%"
          @change="handleGroupChange"
        >
          <a-select-option v-for="group in groups" :key="group.name" :value="group.name">
            {{ group.name }}
          </a-select-option>
        </a-select>
      </a-form-item>
      <div v-if="containerKind !== 'other'" class="resource-scope">
        优化组配置
      </div>
      <AmoroGroupResourceFields
        :container-kind="containerKind"
        :cpu-factor="form.cpuFactor"
        :disabled="submitting"
        :jvm-heap-ratio="form.jvmHeapRatio"
        :memory="form.memory"
        :reset-key="form.optimizerGroup"
        @update:cpu-factor="form.cpuFactor = $event"
        @update:jvm-heap-ratio="form.jvmHeapRatio = $event"
        @update:memory="form.memory = $event"
      />
      <a-form-item label="并行度" required>
        <a-input-number
          v-model:value="form.parallelism"
          :disabled="submitting"
          :min="1"
          :precision="0"
          :step="1"
          placeholder="请输入正整数"
          style="width: 100%"
        />
        <template v-if="isKubernetes" #extra>
          <span class="resource-total">
            合计 CPU {{ totalCpu }}，内存 {{ totalMemory }}
          </span>
        </template>
      </a-form-item>
    </a-form>
  </a-modal>
</template>

<style scoped>
.resource-scope {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  margin-bottom: 8px;
}
.resource-total {
  font-variant-numeric: tabular-nums;
}
</style>

<script lang="ts" setup>
import { computed, reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import {
  api,
  type AmoroGroupMutationPayload,
  type AmoroNativeOptimizerGroup,
} from '#/lakehouse-api';

import AmoroGroupResourceFields from './components/AmoroGroupResourceFields.vue';
import {
  amoroGroupContainerKind,
  amoroGroupResourceDefaults,
  buildAmoroGroupProperties,
  validateAmoroGroupResourceValues,
} from './utils/amoroGroupProperties';

const props = defineProps<{
  open: boolean;
  group: AmoroNativeOptimizerGroup | null;
  containers: string[];
  containerLoading?: boolean;
  containerError?: string;
}>();

const emit = defineEmits<{
  (event: 'update:open', value: boolean): void;
  (event: 'saved'): void;
  (event: 'retry-containers'): void;
}>();

const saving = ref(false);
const form = reactive<{
  name: string;
  container: string;
  memory: number | null;
  cpuFactor: number | null;
  jvmHeapRatio: number | null;
}>({
  name: '',
  container: '',
  memory: 1024,
  cpuFactor: 1,
  jvmHeapRatio: 0.8,
});

const editing = computed(() => Boolean(props.group));
const containerKind = computed(() => amoroGroupContainerKind(form.container));
const containerOptions = computed(() =>
  [...new Set([...props.containers, form.container].map((item) => item.trim()).filter(Boolean))].sort(),
);

function resetForm() {
  form.name = props.group?.name ?? '';
  form.container = props.group?.container || props.containers[0] || '';
  const defaults = amoroGroupResourceDefaults(props.group?.properties);
  form.memory = defaults.memory;
  form.cpuFactor = defaults.cpuFactor;
  form.jvmHeapRatio = defaults.jvmHeapRatio;
}

watch(
  () => [props.open, props.group] as const,
  ([open]) => {
    if (open) resetForm();
  },
  { immediate: true },
);

watch(
  () => props.containers,
  (containers) => {
    if (!props.open || form.container) return;
    form.container = containers[0] || '';
  },
);

async function submitGroup() {
  if (saving.value) return;
  const name = form.name.trim();
  const container = form.container.trim();
  if (!name) {
    message.warning('请输入优化组名称');
    return;
  }
  if (!container) {
    message.warning('请选择容器');
    return;
  }
  const kind = amoroGroupContainerKind(container);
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
  const properties = buildAmoroGroupProperties(kind, values);
  const payload: AmoroGroupMutationPayload = {
    name: props.group ? props.group.name : name,
    container,
  };
  if (Object.keys(properties).length > 0) {
    payload.properties = properties;
  }
  saving.value = true;
  try {
    if (props.group) {
      await api.updateAmoroNativeOptimizerGroup(
        props.group.id || `amoro-group-${props.group.name}`,
        payload,
      );
      message.success('优化组已更新');
    } else {
      await api.createAmoroNativeOptimizerGroup(payload);
      message.success('优化组已创建');
    }
    emit('saved');
    emit('update:open', false);
  } catch {
    // 通用请求拦截器已提示错误，这里不再重复弹出 toast。
  } finally {
    saving.value = false;
  }
}

function closeModal() {
  if (saving.value) return;
  emit('update:open', false);
}
</script>

<template>
  <a-modal
    :confirm-loading="saving"
    :mask-closable="!saving"
    :open="open"
    :title="editing ? '编辑优化组' : '新建优化组'"
    :width="480"
    ok-text="保存"
    cancel-text="取消"
    @cancel="closeModal"
    @ok="submitGroup"
  >
    <a-form layout="vertical">
      <a-form-item label="优化组名称" required>
        <a-input
          v-model:value="form.name"
          :disabled="editing || saving"
          :maxlength="80"
          placeholder="请输入优化组名称"
        />
      </a-form-item>
      <a-form-item label="容器" required>
        <a-select
          v-model:value="form.container"
          :disabled="saving"
          :loading="containerLoading"
          placeholder="请选择容器"
          show-search
          style="width: 100%"
        >
          <a-select-option v-for="item in containerOptions" :key="item" :value="item">
            {{ item }}
          </a-select-option>
        </a-select>
        <div v-if="containerError" class="container-hint container-hint-error">
          {{ containerError }}
          <a-button size="small" type="link" @click="emit('retry-containers')">重试</a-button>
        </div>
        <div v-else-if="!containerLoading && !containerOptions.length" class="container-hint">
          暂无可用容器
        </div>
      </a-form-item>
      <AmoroGroupResourceFields
        :container-kind="containerKind"
        :cpu-factor="form.cpuFactor"
        :disabled="saving"
        :jvm-heap-ratio="form.jvmHeapRatio"
        :memory="form.memory"
        :reset-key="`${open}:${group?.name ?? ''}`"
        @update:cpu-factor="form.cpuFactor = $event"
        @update:jvm-heap-ratio="form.jvmHeapRatio = $event"
        @update:memory="form.memory = $event"
      />
    </a-form>
  </a-modal>
</template>

<style scoped>
.container-hint {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  margin-top: 6px;
}
.container-hint-error {
  color: hsl(var(--destructive));
}
</style>

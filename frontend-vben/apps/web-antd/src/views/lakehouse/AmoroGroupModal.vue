<script lang="ts" setup>
import { computed, reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import {
  api,
  type AmoroNativeOptimizerGroup,
} from '#/lakehouse-api';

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
const form = reactive({ name: '', container: '' });

const editing = computed(() => Boolean(props.group));
const containerOptions = computed(() =>
  [...new Set([...props.containers, form.container].map((item) => item.trim()).filter(Boolean))].sort(),
);

function errorText(cause: unknown, fallback: string) {
  const value = cause as {
    message?: string;
    response?: { data?: { error?: string; message?: string } };
  };
  return value?.response?.data?.message || value?.response?.data?.error || value?.message || fallback;
}

function resetForm() {
  form.name = props.group?.name ?? '';
  form.container = props.group?.container || props.containers[0] || '';
}

watch(
  [() => props.open, () => props.group, () => props.containers],
  ([open]) => {
    if (!open) return;
    if (!form.name && !props.group) resetForm();
    if (!form.container && props.containers.length) form.container = props.containers[0] || '';
  },
  { immediate: true },
);

watch(
  () => props.open,
  (open) => {
    if (open) resetForm();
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
  saving.value = true;
  try {
    if (props.group) {
      await api.updateAmoroNativeOptimizerGroup(
        props.group.id || `amoro-group-${props.group.name}`,
        {
          name: props.group.name,
          container,
          properties: { ...(props.group.properties ?? {}) },
        },
      );
      message.success('优化组已更新');
    } else {
      await api.createAmoroNativeOptimizerGroup({ name, container });
      message.success('优化组已创建');
    }
    emit('saved');
    emit('update:open', false);
  } catch (cause) {
    message.error(errorText(cause, '保存优化组失败'));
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
          :disabled="editing"
          :maxlength="80"
          placeholder="请输入优化组名称"
        />
      </a-form-item>
      <a-form-item label="容器" required>
        <a-select
          v-model:value="form.container"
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

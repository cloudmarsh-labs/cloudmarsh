<script lang="ts" setup>
import { reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import {
  api,
  type AmoroOptimizerCreatePayload,
} from '#/lakehouse-api';

const props = defineProps<{
  open: boolean;
  groups: string[];
  defaultGroup?: string;
}>();

const emit = defineEmits<{
  (event: 'update:open', value: boolean): void;
  (event: 'submitted', payload: AmoroOptimizerCreatePayload): void;
}>();

const submitting = ref(false);
const form = reactive<{ optimizerGroup: string; parallelism: number | null }>({
  optimizerGroup: '',
  parallelism: 1,
});

function errorText(cause: unknown, fallback: string) {
  const value = cause as {
    message?: string;
    response?: { data?: { error?: string; message?: string } };
  };
  return value?.response?.data?.message || value?.response?.data?.error || value?.message || fallback;
}

function resetForm() {
  const candidate = props.defaultGroup && props.groups.includes(props.defaultGroup)
    ? props.defaultGroup
    : props.groups[0] ?? '';
  form.optimizerGroup = candidate;
  form.parallelism = 1;
}

watch(
  () => props.open,
  (open) => {
    if (open) resetForm();
  },
  { immediate: true },
);

async function submitOptimizer() {
  if (submitting.value) return;
  const optimizerGroup = form.optimizerGroup.trim();
  const parallelism = form.parallelism;
  if (!optimizerGroup) {
    message.warning('请选择优化组');
    return;
  }
  if (parallelism === null || parallelism === undefined || !Number.isInteger(parallelism) || parallelism <= 0) {
    message.warning('并行度必须为正整数');
    return;
  }
  submitting.value = true;
  try {
    await api.createAmoroOptimizer({ optimizerGroup, parallelism });
    message.success('已提交创建，等待执行器上线');
    emit('submitted', { optimizerGroup, parallelism });
    emit('update:open', false);
  } catch (cause) {
    message.error(errorText(cause, '创建优化器失败'));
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
    :open="open"
    title="创建优化器"
    :width="460"
    ok-text="提交"
    cancel-text="取消"
    @cancel="closeModal"
    @ok="submitOptimizer"
  >
    <a-form layout="vertical">
      <a-form-item label="优化组" required>
        <a-select
          v-model:value="form.optimizerGroup"
          placeholder="请选择优化组"
          style="width: 100%"
        >
          <a-select-option v-for="name in groups" :key="name" :value="name">
            {{ name }}
          </a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item extra="并行度提交后由 Amoro 创建执行器实例，实际状态以优化器列表为准。" label="并行度" required>
        <a-input-number
          v-model:value="form.parallelism"
          :min="1"
          :precision="0"
          :step="1"
          placeholder="请输入正整数"
          style="width: 100%"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>

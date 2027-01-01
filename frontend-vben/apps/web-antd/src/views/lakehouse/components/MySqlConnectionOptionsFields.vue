<template>
  <div class="mysql-connection-options-fields grid grid-cols-1 gap-3 md:grid-cols-2 md:col-span-2">
    <a-form-item v-if="inheritMode" class="md:col-span-2" label="连接参数">
      <div class="flex flex-wrap items-center gap-3">
        <a-switch
          :checked="inherit"
          :disabled="disabled"
          @change="handleInheritChange"
        />
        <span>{{ inherit ? '继承数据源连接参数' : '覆盖数据源连接参数' }}</span>
        <span v-if="inherit && inheritedSummary" class="text-muted-foreground">{{ inheritedSummary }}</span>
      </div>
    </a-form-item>

    <template v-if="!inheritMode || !inherit">
      <a-form-item class="mysql-connection-options-select" label="SSL 模式">
        <a-select
          :disabled="disabled"
          :options="MYSQL_SSL_MODE_OPTIONS"
          :value="sslMode"
          @change="handleSslModeChange"
        />
      </a-form-item>
      <a-form-item label="允许公钥获取">
        <a-switch
          :checked="allowPublicKeyRetrieval"
          :disabled="disabled"
          @change="handleAllowPublicKeyRetrievalChange"
        />
      </a-form-item>
      <a-form-item class="md:col-span-2" label="额外连接参数">
        <a-textarea
          :auto-size="{ minRows: 2, maxRows: 5 }"
          :disabled="disabled"
          :placeholder="MYSQL_CONNECTION_OPTIONS_PLACEHOLDER"
          :value="extraOptions"
          @update:value="handleExtraOptionsChange"
        />
      </a-form-item>
    </template>
  </div>
</template>

<script setup lang="ts">
import {
  DEFAULT_MYSQL_SSL_MODE,
  MYSQL_CONNECTION_OPTIONS_PLACEHOLDER,
  MYSQL_SSL_MODE_OPTIONS,
} from '../mysqlConnectionOptions';

const props = withDefaults(defineProps<{
  allowPublicKeyRetrieval: boolean;
  disabled?: boolean;
  extraOptions: string;
  inherit?: boolean;
  inheritMode?: boolean;
  inheritedSummary?: string;
  sslMode: string;
}>(), {
  disabled: false,
  inherit: false,
  inheritMode: false,
  inheritedSummary: '',
});

const emit = defineEmits<{
  (event: 'update:allowPublicKeyRetrieval', value: boolean): void;
  (event: 'update:extraOptions', value: string): void;
  (event: 'update:inherit', value: boolean): void;
  (event: 'update:sslMode', value: string): void;
}>();

function handleInheritChange(checked: unknown) {
  emit('update:inherit', Boolean(checked));
}

function handleSslModeChange(value: unknown) {
  emit('update:sslMode', String(value ?? DEFAULT_MYSQL_SSL_MODE));
}

function handleAllowPublicKeyRetrievalChange(checked: unknown) {
  emit('update:allowPublicKeyRetrieval', Boolean(checked));
}

function handleExtraOptionsChange(value: unknown) {
  emit('update:extraOptions', String(value ?? ''));
}

void props;
</script>

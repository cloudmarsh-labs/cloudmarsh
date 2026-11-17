<script setup lang="ts">
import { ArrowLeftOutlined } from '@ant-design/icons-vue';
import { Button, Space } from 'ant-design-vue';

withDefaults(
  defineProps<{
    backLabel: string;
    description?: string;
    title: string;
  }>(),
  { description: '' },
);

defineEmits<{
  (event: 'back'): void;
}>();
</script>

<template>
  <header class="lakehouse-detail-toolbar">
    <div class="lakehouse-detail-toolbar-main">
      <Button class="lakehouse-detail-back" @click="$emit('back')">
        <template #icon><ArrowLeftOutlined /></template>
        {{ backLabel }}
      </Button>
      <div class="lakehouse-detail-heading">
        <h1>{{ title }}</h1>
        <p v-if="description">{{ description }}</p>
      </div>
    </div>
    <Space class="lakehouse-detail-actions" wrap>
      <slot />
    </Space>
  </header>
</template>

<style scoped>
.lakehouse-detail-toolbar {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 20px;
  margin: 0 0 18px;
  padding: 20px 22px;
  border: 1px solid hsl(var(--border));
  border-radius: 22px;
  background: hsl(var(--card));
  box-shadow: 0 16px 40px rgb(0 0 0 / 0.12);
}

.lakehouse-detail-toolbar-main {
  display: flex;
  min-width: 0;
  align-items: flex-start;
  gap: 14px;
}

.lakehouse-detail-back {
  flex: none;
  margin-top: 1px;
  color: hsl(var(--foreground));
}

.lakehouse-detail-back:hover {
  color: hsl(var(--primary));
}

.lakehouse-detail-heading {
  min-width: 0;
}

.lakehouse-detail-heading h1 {
  margin: 0;
  color: hsl(var(--foreground));
  font-size: 18px;
  font-weight: 600;
  line-height: 28px;
}

.lakehouse-detail-heading p {
  max-width: 760px;
  margin: 3px 0 0;
  color: hsl(var(--muted-foreground));
  font-size: 13px;
  line-height: 20px;
}

.lakehouse-detail-actions {
  flex: none;
  justify-content: flex-end;
}

@media (max-width: 900px) {
  .lakehouse-detail-toolbar {
    flex-direction: column;
    gap: 12px;
  }

  .lakehouse-detail-actions {
    justify-content: flex-start;
  }
}
</style>

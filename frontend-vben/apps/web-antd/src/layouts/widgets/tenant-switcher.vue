<script lang="ts" setup>
import { computed } from 'vue';

import { VbenSelect } from '@vben-core/shadcn-ui';

import { authState, setCurrentTenant } from '#/auth';

const options = computed(() =>
  authState.tenants.map((tenant) => ({
    label: tenant.name,
    value: tenant.id,
  })),
);

const currentTenantId = computed({
  get: () => authState.currentTenantId,
  set: (value: string) => {
    if (!value || value === authState.currentTenantId) return;
    setCurrentTenant(value);
    window.location.reload();
  },
});
</script>

<template>
  <div v-if="authState.tenants.length" class="mr-2 flex items-center gap-2">
    <span class="text-muted-foreground shrink-0 whitespace-nowrap text-xs">空间</span>
    <VbenSelect
      v-model="currentTenantId"
      :options="options"
      class="h-8 w-[150px]"
      placeholder="选择空间"
    />
  </div>
</template>

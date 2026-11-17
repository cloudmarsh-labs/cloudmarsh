<script lang="ts" setup>
import { ref } from 'vue';

import { Button, Card, CardContent, CardHeader, CardTitle, Textarea } from '@vben-core/shadcn-ui';

const sql = ref('SELECT *\nFROM lakehouse.catalog.schema.table\nLIMIT 100;');
const status = ref('准备就绪');

function runQuery() {
  status.value = '查询接口预留中，下一阶段接入 Trino API';
}
</script>

<template>
  <div class="p-5">
    <div class="mb-5 flex items-center justify-between gap-3">
      <div>
        <div class="text-2xl font-semibold">SQL 工作台</div>
      </div>
      <Button @click="runQuery">运行 SQL</Button>
    </div>
    <Card>
      <CardHeader><CardTitle>查询编辑器</CardTitle></CardHeader>
      <CardContent class="space-y-4">
        <Textarea v-model="sql" class="min-h-72 font-mono text-sm" />
        <div class="text-muted-foreground text-sm">{{ status }}</div>
      </CardContent>
    </Card>
  </div>
</template>

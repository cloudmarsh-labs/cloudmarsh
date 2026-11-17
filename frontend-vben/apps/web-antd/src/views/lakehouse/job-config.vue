<script lang="ts" setup>
import { useRoute, useRouter } from 'vue-router';

import { Page } from '@vben/common-ui';

import JobConfigPanel from './job-config-panel.vue';
import LakehouseDetailToolbar from '#/components/LakehouseDetailToolbar.vue';

const route = useRoute();
const router = useRouter();
const jobId = String(route.params.id ?? '');

function handleSaved() {
  void router.replace(`/lakehouse/jobs/${jobId}`);
}
</script>

<template>
  <Page>
    <LakehouseDetailToolbar
      back-label="返回列表"
      title="任务配置"
      @back="router.push('/lakehouse/jobs/' + jobId)"
    />
    <JobConfigPanel :job-id="jobId" @close="router.push('/lakehouse/jobs/' + jobId)" @saved="handleSaved" />
  </Page>
</template>

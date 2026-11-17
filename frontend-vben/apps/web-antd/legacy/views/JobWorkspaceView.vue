<template>
  <JobsView :workspace-job-id="jobId" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'

import JobsView from './JobsView.vue'

const route = useRoute()
const jobId = computed(() => String(route.params.jobId ?? ''))
</script>

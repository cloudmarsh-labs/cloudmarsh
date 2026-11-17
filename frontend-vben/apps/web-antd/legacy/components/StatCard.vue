<template>
  <article class="stat-card">
    <p class="stat-label">{{ label }}</p>
    <strong class="stat-value">{{ value }}</strong>
    <p class="stat-note">{{ note }}</p>
  </article>
</template>

<script setup lang="ts">
defineProps<{
  label: string
  value: string | number
  note: string
}>()
</script>

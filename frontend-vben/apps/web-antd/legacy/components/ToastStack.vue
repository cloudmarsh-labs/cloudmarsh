<template>
  <Teleport to="body">
    <div class="toast-stack">
      <TransitionGroup name="toast-slide">
        <article
          v-for="item in items"
          :key="item.id"
          class="toast-card"
          :class="item.type"
        >
          <div class="toast-card-head">
            <strong>{{ item.title }}</strong>
            <button class="toast-close" type="button" @click="$emit('dismiss', item.id)">×</button>
          </div>
          <p>{{ item.text }}</p>
        </article>
      </TransitionGroup>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
defineProps<{
  items: Array<{
    id: string
    type: 'success' | 'error' | 'info'
    title: string
    text: string
  }>
}>()

defineEmits<{
  (e: 'dismiss', id: string): void
}>()
</script>

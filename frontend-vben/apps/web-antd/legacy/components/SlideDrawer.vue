<template>
  <Teleport to="body">
    <Transition name="overlay-fade">
      <div v-if="open" class="overlay-backdrop overlay-backdrop-right" @click.self="$emit('close')">
        <Transition name="drawer-slide">
          <aside v-if="open" class="slide-drawer">
            <header class="overlay-header">
              <div>
                <p v-if="eyebrow" class="eyebrow">{{ eyebrow }}</p>
                <h3>{{ title }}</h3>
              </div>
              <button class="icon-button" type="button" @click="$emit('close')">×</button>
            </header>
            <div class="overlay-body">
              <slot />
            </div>
          </aside>
        </Transition>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
defineProps<{
  open: boolean
  title: string
  eyebrow?: string
}>()

defineEmits<{
  (e: 'close'): void
}>()
</script>

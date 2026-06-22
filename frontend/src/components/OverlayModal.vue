<template>
  <Teleport to="body">
    <Transition name="overlay-fade">
      <div v-if="open" class="overlay-backdrop" @click.self="$emit('close')">
        <Transition name="modal-pop">
          <section v-if="open" class="overlay-modal" :class="sizeClass">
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
          </section>
        </Transition>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, watch } from 'vue'

const props = defineProps<{
  open: boolean
  title: string
  eyebrow?: string
  size?: 'default' | 'wide'
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const sizeClass = computed(() => (props.size === 'wide' ? 'overlay-modal-wide' : ''))

function handleEscape(event: KeyboardEvent) {
  if (event.key === 'Escape' && props.open) {
    emit('close')
  }
}

watch(
  () => props.open,
  (open) => {
    if (typeof window === 'undefined') return
    if (open) {
      window.addEventListener('keydown', handleEscape)
      return
    }
    window.removeEventListener('keydown', handleEscape)
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', handleEscape)
  }
})
</script>

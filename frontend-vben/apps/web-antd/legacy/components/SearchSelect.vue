<template>
  <div
    ref="rootRef"
    class="search-select"
    :class="{ 'is-open': open, disabled }"
  >
    <button
      class="search-select-trigger"
      type="button"
      :disabled="disabled"
      @click="toggleOpen"
    >
      <span class="search-select-value" :class="{ placeholder: !selectedOption }">
        {{ selectedOption?.label || placeholder }}
      </span>
      <span class="search-select-arrow">▾</span>
    </button>

    <Transition name="menu-pop">
      <div v-if="open" class="search-select-panel">
        <div v-if="showSearch" class="search-select-search">
          <input
            ref="searchInputRef"
            v-model.trim="searchQuery"
            type="text"
            :placeholder="searchPlaceholder"
            @keydown.esc.prevent="closePanel"
          />
        </div>

        <div class="search-select-options">
          <button
            v-for="option in filteredOptions"
            :key="String(option.value)"
            class="search-select-option"
            :class="{ active: isSelected(option), disabled: option.disabled }"
            type="button"
            :disabled="option.disabled"
            @click="selectOption(option)"
          >
            <span class="search-select-option-label">{{ option.label }}</span>
            <span v-if="option.description" class="search-select-option-description">
              {{ option.description }}
            </span>
            <span v-if="isSelected(option)" class="search-select-option-check">✓</span>
          </button>

          <div v-if="!filteredOptions.length" class="search-select-empty">
            {{ emptyText }}
          </div>
        </div>
      </div>
    </Transition>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'

type SearchSelectOptionValue = string | number

type SearchSelectOption = {
  label: string
  value: SearchSelectOptionValue
  description?: string
  keywords?: readonly string[]
  disabled?: boolean
}

const props = withDefaults(
  defineProps<{
    modelValue?: SearchSelectOptionValue | null
    options: readonly SearchSelectOption[]
    placeholder?: string
    searchPlaceholder?: string
    emptyText?: string
    disabled?: boolean
    searchable?: boolean
  }>(),
  {
    modelValue: null,
    placeholder: '请选择',
    searchPlaceholder: '输入关键字筛选',
    emptyText: '没有匹配项',
    disabled: false,
    searchable: false
  }
)

const emit = defineEmits<{
  (event: 'update:modelValue', value: SearchSelectOptionValue | null): void
  (event: 'change', value: SearchSelectOptionValue | null): void
}>()

const rootRef = ref<HTMLElement | null>(null)
const searchInputRef = ref<HTMLInputElement | null>(null)
const open = ref(false)
const searchQuery = ref('')

const selectedOption = computed(
  () => props.options.find((option) => Object.is(option.value, props.modelValue)) ?? null
)

const showSearch = computed(() => props.searchable && props.options.length > 0)

const filteredOptions = computed(() => {
  if (!searchQuery.value) {
    return props.options
  }

  return props.options.filter((option) => matchesQuery(option, searchQuery.value))
})

function normalize(value: string) {
  return value.toLocaleLowerCase().replace(/\s+/g, '')
}

function fuzzyMatch(text: string, query: string) {
  const normalizedText = normalize(text)
  const normalizedQuery = normalize(query)

  if (!normalizedQuery) {
    return true
  }

  if (normalizedText.includes(normalizedQuery)) {
    return true
  }

  let index = 0
  for (const char of normalizedText) {
    if (char === normalizedQuery[index]) {
      index += 1
      if (index === normalizedQuery.length) {
        return true
      }
    }
  }

  return false
}

function matchesQuery(option: SearchSelectOption, query: string) {
  const candidates = [option.label, option.description ?? '', ...(option.keywords ?? [])]
  return candidates.some((candidate) => fuzzyMatch(candidate, query))
}

function isSelected(option: SearchSelectOption) {
  return Object.is(option.value, props.modelValue)
}

function openPanel() {
  if (props.disabled) return
  open.value = true
  void nextTick(() => {
    if (showSearch.value) {
      searchInputRef.value?.focus()
    }
  })
}

function closePanel() {
  open.value = false
  searchQuery.value = ''
}

function toggleOpen() {
  if (open.value) {
    closePanel()
    return
  }
  openPanel()
}

function selectOption(option: SearchSelectOption) {
  if (option.disabled) return
  emit('update:modelValue', option.value)
  emit('change', option.value)
  closePanel()
}

function handleDocumentPointerDown(event: Event) {
  if (!open.value) return
  if (rootRef.value?.contains(event.target as Node)) return
  closePanel()
}

onMounted(() => {
  document.addEventListener('pointerdown', handleDocumentPointerDown)
})

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', handleDocumentPointerDown)
})
</script>

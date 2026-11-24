import { ref } from 'vue';

// These values are initialized for local rendering and replaced by the
// authenticated backend capability response before accessible routes are
// generated. The access guard fails closed when that request is unavailable.
export const dshEnabled = ref(import.meta.env.VITE_DSH_ENABLED === 'true');
export const aiEnabled = ref(false);

export function setDshEnabled(enabled: boolean) {
  dshEnabled.value = enabled;
}

export function setAiEnabled(enabled: boolean) {
  aiEnabled.value = enabled;
}

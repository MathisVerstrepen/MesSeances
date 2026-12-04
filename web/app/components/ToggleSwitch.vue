<script setup lang="ts">
// On/off switch backed by a native checkbox, so it stays keyboard and
// screen-reader friendly.
defineProps<{
  modelValue: boolean
  /** Accessible name; the switch has no visible label of its own. */
  label: string
  disabled?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean] }>()
</script>

<template>
  <label
    class="inline-flex min-h-11 shrink-0 cursor-pointer items-center px-1 has-disabled:cursor-not-allowed has-disabled:opacity-50"
  >
    <input
      type="checkbox"
      role="switch"
      class="peer sr-only"
      :checked="modelValue"
      :disabled="disabled"
      :aria-label="label"
      @change="emit('update:modelValue', ($event.target as HTMLInputElement).checked)"
    >
    <span
      aria-hidden="true"
      class="relative block h-6 w-11 border-2 border-ink bg-surface transition-colors peer-checked:bg-highlight peer-focus-visible:outline-3 peer-focus-visible:outline-offset-3 peer-focus-visible:outline-ink after:absolute after:top-0.5 after:left-0.5 after:size-4 after:bg-ink after:transition-transform peer-checked:after:translate-x-5"
    />
  </label>
</template>

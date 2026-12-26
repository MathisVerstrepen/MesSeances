<script setup lang="ts">
import { useModalDialog } from '~/composables/useModalDialog'

// The open cinema on narrow screens, over the list.
defineProps<{ label: string }>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement | null>(null)
const { keepFocusWithin } = useModalDialog(dialog)
</script>

<template>
  <dialog
    ref="dialog"
    class="m-0 h-dvh max-h-none w-full max-w-none overflow-y-auto overscroll-contain bg-surface text-ink"
    :aria-label="label"
    @keydown="keepFocusWithin"
    @cancel.prevent="emit('close')"
  >
    <slot />
  </dialog>
</template>

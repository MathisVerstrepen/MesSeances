<script setup lang="ts">
import { useModalDialog } from '~/composables/useModalDialog'

// The panel on narrow screens, over the page.
defineProps<{ label: string }>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement | null>(null)
const { keepFocusWithin } = useModalDialog(dialog)
</script>

<template>
  <dialog
    ref="dialog"
    class="m-0 ml-auto h-dvh max-h-none w-full max-w-none overflow-y-auto overscroll-contain bg-surface text-ink backdrop:bg-ink/60 sm:w-[420px] sm:border-l-2 sm:border-ink"
    :aria-label="label"
    @keydown="keepFocusWithin"
    @cancel.prevent="emit('close')"
    @click.self="emit('close')"
  >
    <slot />
  </dialog>
</template>

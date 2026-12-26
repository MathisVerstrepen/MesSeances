<script setup lang="ts">
import { useModalDialog } from '~/composables/useModalDialog'

/** The cinema panel over the whole screen of a phone. */
defineProps<{ label: string }>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement | null>(null)
const { keepFocusWithin } = useModalDialog(dialog)
</script>

<template>
  <dialog
    ref="dialog"
    data-cinema-dialog
    class="m-0 h-dvh max-h-none w-screen max-w-none bg-surface text-ink"
    :aria-label="label"
    @keydown="keepFocusWithin"
    @cancel.prevent="emit('close')"
  >
    <slot />
  </dialog>
</template>

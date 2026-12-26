<script setup lang="ts">
import { useModalDialog } from '~/composables/useModalDialog'

defineProps<{
  title: string
  text?: string
  /** Cinemas concerned, when there are several. */
  names?: readonly string[]
  action: string
  /** Gives the focus to the action, to confirm with Enter. */
  ready?: boolean
}>()
const emit = defineEmits<{ cancel: []; confirm: [] }>()

const dialog = ref<HTMLDialogElement | null>(null)
const { keepFocusWithin } = useModalDialog(dialog)
const titleId = useId()

function onKeydown(event: KeyboardEvent) {
  // The key that opened the dialog may still be held down.
  if (event.key === 'Enter' && event.repeat) event.preventDefault()
  else keepFocusWithin(event)
}
</script>

<template>
  <dialog
    ref="dialog"
    class="m-auto max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] max-w-md overflow-y-auto border-2 border-ink bg-surface p-5 text-ink shadow-[6px_6px_0_#27272a] backdrop:bg-ink/60"
    :aria-labelledby="titleId"
    @keydown="onKeydown"
    @cancel.prevent="emit('cancel')"
  >
    <h2 :id="titleId" class="editorial-heading">{{ title }}</h2>
    <p v-if="text" class="mt-3 text-sm">{{ text }}</p>
    <ul
      v-if="names?.length"
      class="mt-4 grid max-h-60 gap-1 overflow-y-auto text-sm font-semibold"
    >
      <li v-for="(name, index) in names" :key="index">{{ name }}</li>
    </ul>
    <div class="mt-6 flex flex-wrap justify-end gap-3">
      <button
        type="button"
        class="editorial-button-outline"
        @click="emit('cancel')"
      >
        Annuler
      </button>
      <button
        type="button"
        class="editorial-button-danger"
        :autofocus="ready"
        @click="emit('confirm')"
      >
        {{ action }}
      </button>
    </div>
  </dialog>
</template>

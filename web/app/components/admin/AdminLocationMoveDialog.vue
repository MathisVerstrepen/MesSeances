<script setup lang="ts">
import { useModalDialog } from '~/composables/useModalDialog'

defineProps<{ name: string; distance: string }>()
const emit = defineEmits<{ cancel: []; confirm: [] }>()
const dialog = ref<HTMLDialogElement | null>(null)
const { keepFocusWithin } = useModalDialog(dialog)
</script>

<template>
  <dialog
    ref="dialog"
    class="m-auto w-[calc(100%-2rem)] max-w-md border-2 border-ink bg-surface p-5 text-ink shadow-[6px_6px_0_#27272a] backdrop:bg-ink/60"
    aria-labelledby="location-move-title"
    @keydown="keepFocusWithin"
    @cancel.prevent="emit('cancel')"
  >
    <h2 id="location-move-title" class="editorial-heading">
      Déplacer de {{ distance }} ?
    </h2>
    <p class="mt-3 text-sm font-semibold">{{ name }}</p>
    <div class="mt-6 flex flex-wrap justify-end gap-3">
      <button
        type="button"
        class="editorial-button-outline"
        @click="emit('cancel')"
      >
        Annuler
      </button>
      <button type="button" class="editorial-button" @click="emit('confirm')">
        Déplacer
      </button>
    </div>
  </dialog>
</template>

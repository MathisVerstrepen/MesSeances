<script setup lang="ts">
import { Trash2 } from '@lucide/vue'
import { useModalDialog } from '~/composables/useModalDialog'

defineProps<{ schedules: readonly { key: string; label: string }[] }>()
const emit = defineEmits<{ cancel: []; confirm: [] }>()
const dialog = ref<HTMLDialogElement | null>(null)
const { keepFocusWithin } = useModalDialog(dialog)
</script>

<template>
  <dialog
    ref="dialog"
    class="m-auto max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] max-w-md overflow-y-auto border-2 border-ink bg-surface p-5 text-ink shadow-[6px_6px_0_#27272a] backdrop:bg-ink/60"
    aria-labelledby="schedule-delete-title"
    @keydown="keepFocusWithin"
    @cancel.prevent="emit('cancel')"
  >
    <h2 id="schedule-delete-title" class="editorial-heading">
      Supprimer
      {{
        schedules.length > 1
          ? `${schedules.length} planifications`
          : 'cette planification'
      }}
      ?
    </h2>
    <ul class="mt-4 grid gap-1 text-sm font-semibold">
      <li v-for="schedule in schedules" :key="schedule.key">
        {{ schedule.label }}
      </li>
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
        @click="emit('confirm')"
      >
        <Trash2 :size="16" aria-hidden="true" />
        Supprimer et enregistrer
      </button>
    </div>
  </dialog>
</template>

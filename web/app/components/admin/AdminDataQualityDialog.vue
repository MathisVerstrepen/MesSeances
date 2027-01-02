<script setup lang="ts">
import { LoaderCircle } from '@lucide/vue'
import { useModalDialog } from '~/composables/useModalDialog'
import type { AdminDataQualityAlert } from '~/types/api'

const props = defineProps<{
  alert: AdminDataQualityAlert
  /** First day that can be chosen, as YYYY-MM-DD. */
  today: string
  busy: boolean
  error: string
}>()
const emit = defineEmits<{
  cancel: []
  confirm: [reason: string, until: string | null]
}>()

const dialog = ref<HTMLDialogElement | null>(null)
const { keepFocusWithin } = useModalDialog(dialog)
const id = useId()
const reason = ref('')
const until = ref('')

function cancel() {
  if (!props.busy) emit('cancel')
}
function submit() {
  const text = reason.value.trim()
  if (text && !props.busy) emit('confirm', text, until.value || null)
}
</script>

<template>
  <dialog
    ref="dialog"
    class="m-auto max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] max-w-md overflow-y-auto border-2 border-ink bg-surface p-5 text-ink shadow-[6px_6px_0_#27272a] backdrop:bg-ink/60"
    :aria-labelledby="`${id}-title`"
    :aria-describedby="`${id}-alert`"
    @keydown="keepFocusWithin"
    @cancel.prevent="cancel"
  >
    <h2 :id="`${id}-title`" class="editorial-heading">C’est normal</h2>
    <p :id="`${id}-alert`" class="mt-3 text-sm [overflow-wrap:anywhere]">
      <strong>{{ alert.name }}</strong><br>
      {{ alert.message }}
    </p>
    <form class="mt-5 grid gap-4" @submit.prevent="submit">
      <label class="grid gap-1.5 font-mono text-xs font-bold">
        Motif
        <input
          v-model="reason"
          class="editorial-field font-sans text-base font-normal sm:text-sm"
          type="text"
          maxlength="200"
          placeholder="Fermé pour travaux"
          autocomplete="off"
          required
          autofocus
        >
      </label>
      <label class="grid gap-1.5 font-mono text-xs font-bold">
        Jusqu’au (facultatif)
        <input
          v-model="until"
          class="editorial-field font-sans text-base font-normal sm:text-sm"
          type="date"
          :min="today"
        >
      </label>
      <p v-if="error" class="editorial-alert px-3 py-2" role="alert">
        {{ error }}
      </p>
      <div class="mt-1 flex flex-wrap justify-end gap-3">
        <button
          type="button"
          class="editorial-button-outline"
          :disabled="busy"
          @click="cancel"
        >
          Annuler
        </button>
        <button
          type="submit"
          class="editorial-button"
          :disabled="busy || !reason.trim()"
        >
          <LoaderCircle
            v-if="busy"
            :size="16"
            class="motion-safe:animate-spin"
            aria-hidden="true"
          />
          Écarter l’alerte
        </button>
      </div>
    </form>
  </dialog>
</template>

<script setup lang="ts">
import type { AdminCinemaChanges } from '~/composables/useAdminCinemaChanges'
import { cinemaCount } from '~/utils/adminCinemaFilters'

/** Actions on every photo of the batch, beside the page title. */
const props = defineProps<{ changes: AdminCinemaChanges }>()
const emit = defineEmits<{ send: []; clear: [] }>()

const { changes, sendable, inFlight } = props.changes
const busy = computed(() => inFlight.value.length > 0)
const label = computed(() => {
  const count = sendable.value.length
  return sendable.value.some(({ kind }) => kind !== 'photo' && kind !== 'link')
    ? `Enregistrer ${cinemaCount(count, 'modification')}`
    : `Envoyer ${cinemaCount(count, 'photo')}`
})
</script>

<template>
  <div class="ml-auto flex items-center gap-3">
    <button
      type="button"
      class="editorial-button-outline"
      :disabled="busy || !changes.length"
      @click="emit('clear')"
    >
      Tout retirer
    </button>
    <button
      type="button"
      class="editorial-button"
      :disabled="busy || !sendable.length"
      aria-keyshortcuts="Control+S"
      @click="emit('send')"
    >
      {{ busy ? 'Envoi en cours' : label }}
      <AdminTmdbKey v-if="!busy" label="Ctrl S" />
    </button>
  </div>
</template>

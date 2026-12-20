<script setup lang="ts">
import { Check, Plus } from '@lucide/vue'

// Adds the cinema to, or removes it from, "Mes cinémas": the selection that
// filters showtimes and, for accounts, whose activity is followed.
const props = defineProps<{ theaterId: string; theaterName: string }>()
const emit = defineEmits<{ feedback: [message: string] }>()
const preferences = useCinemaPreferences()
const selectionAnalytics = useCinemaSelectionAnalytics()
let active = true
onBeforeUnmount(() => {
  active = false
})

const available = computed(
  () =>
    preferences.isInitialized.value &&
    preferences.theaters.value.some(
      (theater) => theater.id === props.theaterId,
    ),
)
const selected = computed(
  () =>
    available.value &&
    preferences.favoriteTheaterIds.value.includes(props.theaterId),
)
const label = computed(() =>
  selected.value
    ? `Retirer ${props.theaterName} de mes cinémas`
    : `Ajouter ${props.theaterName} à mes cinémas`,
)

async function toggle(event: MouseEvent) {
  if (!available.value || preferences.writesBlocked.value) return
  const theaterId = props.theaterId
  const adding = !selected.value
  // SAFETY: This handler is attached only to the button's click event.
  const button = event.currentTarget as HTMLButtonElement
  const keyboard = event.detail === 0
  emit('feedback', '')
  const saved = await preferences.toggleFavoriteTheater(theaterId)
  if (!active || theaterId !== props.theaterId) return
  if (saved)
    selectionAnalytics({
      action: adding ? 'ajout' : 'retrait',
      moyen: 'page_cinema',
      contexte: 'cinema',
      changed: 1,
      total: preferences.favoriteTheaterIds.value.length,
    })
  emit('feedback', saved ? '' : 'La sélection n’a pas pu être enregistrée.')
  await nextTick()
  if (
    active &&
    keyboard &&
    button.isConnected &&
    !button.disabled &&
    button.getClientRects().length &&
    (document.activeElement === document.body ||
      document.activeElement === button)
  )
    button.focus()
}
</script>

<template>
  <button
    v-if="available"
    type="button"
    class="inline-flex size-11 shrink-0 items-center justify-center border-2 focus-visible:ring-3 focus-visible:ring-surface focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-3 focus-visible:outline-ink disabled:cursor-not-allowed disabled:opacity-60"
    :class="selected ? 'border-accent bg-accent text-white enabled:hover:bg-accent-hover' : 'border-ink bg-surface text-ink enabled:hover:bg-highlight'"
    :disabled="preferences.writesBlocked.value"
    :aria-label="label"
    :title="label"
    :aria-pressed="selected"
    :aria-busy="preferences.isSaving.value"
    @click="toggle"
  >
    <Check v-if="selected" :size="20" stroke-width="3" aria-hidden="true" />
    <Plus v-else :size="20" stroke-width="3" aria-hidden="true" />
  </button>
</template>

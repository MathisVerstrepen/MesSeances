<script setup lang="ts">
import type { WatchedPreferences, WatchedSection } from '~/types/watched'
const watched = useWatched()
const defaultChoices = [
  { value: 'hide', label: 'Masquer' },
  { value: 'show', label: 'Afficher' },
] as const
const sectionChoices = [
  { value: 'inherit', label: 'Par défaut' },
  { value: 'show', label: 'Afficher' },
  { value: 'hide', label: 'Masquer' },
] as const
const draft = ref<WatchedPreferences | null>(null)
const dirty = ref(false)
const saved = ref(false)
const sections: { key: WatchedSection; label: string }[] = [
  { key: 'search', label: 'Recherche' },
  { key: 'planning', label: 'Planning' },
  { key: 'films', label: 'Films à l’affiche' },
  { key: 'upcoming', label: 'Prochaines sorties et historique' },
  { key: 'home', label: 'Accueil' },
  { key: 'cinema_city', label: 'Cinémas et villes' },
]
watch(
  watched.preferences,
  (value) => {
    if (value && !dirty.value) draft.value = { ...value }
  },
  { immediate: true },
)
watch(watched.scopeKey, () => {
  draft.value = null
  dirty.value = false
  saved.value = false
})
function edit() {
  dirty.value = true
  saved.value = false
}
async function submit() {
  if (!draft.value) return
  saved.value = false
  if (await watched.savePreferences({ ...draft.value })) {
    dirty.value = false
    saved.value = true
  }
}
</script>

<template>
  <form
    v-if="draft"
    class="space-y-6"
    aria-label="Préférences des films vus"
    @submit.prevent="submit"
    @change="edit"
  >
    <fieldset :disabled="watched.writesBlocked.value" class="space-y-5">
      <legend class="account-heading mb-4">Visibilité des films vus</legend>
      <SegmentedChoice
        v-model="draft.default_visibility"
        name="watched-default"
        label="Par défaut dans l’application"
        :options="defaultChoices"
      />
      <SegmentedChoice
        v-for="section in sections"
        :key="section.key"
        v-model="draft[`${section.key}_visibility`]"
        :name="`watched-${section.key}`"
        :label="section.label"
        :options="sectionChoices"
        class="border-t border-ink/20 pt-3"
      />
      <label
        class="flex min-h-11 cursor-pointer items-center gap-3 border-t border-ink/20 pt-4 font-semibold"
      >
        <input
          v-model="draft.auto_remove_watchlist"
          type="checkbox"
          class="size-5 shrink-0 accent-ink"
        >
        <span>Retirer de la watchlist quand je marque un film comme vu</span>
      </label>
      <p class="text-sm text-muted">
        Uniquement pour les prochains films marqués comme vus. Marquer comme non
        vu ne restaure pas la watchlist ni ses tags.
      </p>
    </fieldset>
    <button
      type="submit"
      class="account-primary"
      :disabled="watched.writesBlocked.value"
    >
      Enregistrer les préférences
    </button>
    <p v-if="saved" role="status" class="text-sm">Préférences enregistrées.</p>
  </form>
</template>

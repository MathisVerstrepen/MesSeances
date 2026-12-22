<script setup lang="ts">
import type { SessionVisibilities, SessionVisibility } from '~/types/account'
import type { HideableSessionType } from '~/types/api'
import { hideableSessionTypes } from '~/utils/nonFilm'

// Where the account sees each type of session that is not an ordinary film.
const preferences = useDisplayPreferences()
const activityNotification = useActivityNotification()
const visibilities = [
  { value: 'show', label: 'Afficher' },
  { value: 'reduce', label: 'Réduire' },
  { value: 'hide', label: 'Masquer' },
] as const
// Choices not stored yet. The selectors stay usable meanwhile: moving through
// them with the arrow keys makes several choices in a row.
const draft = ref<SessionVisibilities | null>(null)
const choices = computed(() => draft.value ?? preferences.visibilities.value)
const feedback = ref('')
const saved = ref(false)
const saving = ref(false)
watch(preferences.owner, () => {
  draft.value = null
  feedback.value = ''
  saved.value = false
})

async function choose(
  type: HideableSessionType,
  visibility: SessionVisibility,
) {
  feedback.value = ''
  saved.value = false
  draft.value = { ...choices.value, [type]: visibility }
  // The running save sends this choice next.
  if (saving.value) return
  saving.value = true
  try {
    let sent: SessionVisibilities | null = null
    while (draft.value && draft.value !== sent && !feedback.value) {
      sent = draft.value
      feedback.value = await preferences.save(sent)
    }
    // A save cut short by an account change stores nothing and says nothing.
    saved.value =
      !!sent &&
      preferences.ready.value &&
      hideableSessionTypes.every(
        ({ value }) => preferences.visibilities.value[value] === sent?.[value],
      )
    // The new activity dot leaves out what the account hides or reduces.
    if (saved.value) void activityNotification.refresh()
  } finally {
    // Back to what the account stores, whether or not the choice was accepted.
    draft.value = null
    saving.value = false
  }
}
</script>

<template>
  <section aria-labelledby="account-display" class="space-y-4">
    <h2 id="account-display" class="account-heading">Affichage</h2>
    <div
      class="min-w-0 space-y-5"
      :aria-busy="preferences.loading.value || saving"
    >
      <div class="space-y-1 text-sm text-muted">
        <p>
          Les cinémas proposent aussi autre chose que des films ordinaires.
          Choisissez où ces séances apparaissent.
        </p>
        <p>
          <strong class="text-ink">Réduire</strong>
          les garde seulement sur la page de chaque cinéma.
          <strong class="text-ink">Masquer</strong>
          les retire aussi de cette page.
        </p>
      </div>
      <fieldset
        :disabled="!preferences.editable.value"
        class="min-w-0 space-y-3"
      >
        <legend class="sr-only">Visibilité des séances</legend>
        <SegmentedChoice
          v-for="type in hideableSessionTypes"
          :key="type.value"
          :model-value="choices[type.value]"
          :name="`display-${type.value}`"
          :label="type.label"
          :description="type.description"
          :options="visibilities"
          class="border-t border-ink/20 pt-3"
          @update:model-value="choose(type.value, $event)"
        />
      </fieldset>
      <p
        v-if="feedback || preferences.error.value"
        role="alert"
        class="account-alert"
      >
        {{ feedback || preferences.error.value }}
      </p>
      <p v-else aria-live="polite" class="min-h-5 text-sm text-muted">
        <template v-if="saving">Enregistrement…</template>
        <template v-else-if="saved">Préférences enregistrées.</template>
        <template
          v-else-if="preferences.loading.value && !preferences.ready.value"
          >Chargement…</template
        >
      </p>
    </div>
  </section>
</template>

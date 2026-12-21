<script setup lang="ts">
import type { HideableSessionType } from '~/types/api'
import { hideableSessionTypes } from '~/utils/nonFilm'

// Session types the account removes from cinema programmes.
const preferences = useDisplayPreferences()
const feedback = ref('')
const pendingCategory = ref<HideableSessionType | null>(null)

async function toggle(category: HideableSessionType, hidden: boolean) {
  feedback.value = ''
  pendingCategory.value = category
  const next = new Set(preferences.hiddenCategories.value)
  if (hidden) next.add(category)
  else next.delete(category)
  try {
    feedback.value = await preferences.save(
      hideableSessionTypes
        .map((item) => item.value)
        .filter((value) => next.has(value)),
    )
  } finally {
    pendingCategory.value = null
  }
}
</script>

<template>
  <section aria-labelledby="account-display" class="space-y-4">
    <h2 id="account-display" class="account-heading">Affichage</h2>
    <div
      class="min-w-0 space-y-3"
      :aria-busy="preferences.loading.value || preferences.saving.value"
    >
      <p class="text-sm text-muted">
        Les cinémas proposent aussi autre chose que des films ordinaires.
        Choisissez ce qui disparaît des programmes des cinémas.
      </p>
      <label
        v-for="category in hideableSessionTypes"
        :key="category.value"
        class="flex min-h-11 cursor-pointer items-start gap-3"
      >
        <input
          type="checkbox"
          class="mt-0.5 size-5 shrink-0 accent-ink"
          :checked="preferences.hiddenCategories.value.has(category.value)"
          :disabled="preferences.writesBlocked.value"
          @change="toggle(category.value, ($event.target as HTMLInputElement).checked)"
        >
        <span class="min-w-0">
          <span class="block font-semibold"
            >Masquer les {{ category.label.toLowerCase() }}</span
          >
          <span class="block text-sm text-muted">{{
            category.description
          }}</span>
        </span>
      </label>
      <p v-if="pendingCategory" role="status" class="text-sm">
        Enregistrement…
      </p>
      <p
        v-if="preferences.loading.value && !preferences.ready.value"
        role="status"
        class="text-sm"
      >
        Chargement…
      </p>
      <p
        v-if="feedback || preferences.error.value"
        role="alert"
        class="account-alert"
      >
        {{ feedback || preferences.error.value }}
      </p>
    </div>
  </section>
</template>

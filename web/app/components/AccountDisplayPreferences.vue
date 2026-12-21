<script setup lang="ts">
import type { NonFilmCategory } from '~/types/api'
import { hideableNonFilmCategories } from '~/utils/nonFilm'

// Categories of non-film sessions the account removes from cinema
// programmes. Only activities for now; talks and on-site shows may follow.
const preferences = useDisplayPreferences()
const feedback = ref('')
const pendingCategory = ref<NonFilmCategory | null>(null)

async function toggle(category: NonFilmCategory, hidden: boolean) {
  feedback.value = ''
  pendingCategory.value = category
  const next = new Set(preferences.hiddenCategories.value)
  if (hidden) next.add(category)
  else next.delete(category)
  try {
    feedback.value = await preferences.save(
      hideableNonFilmCategories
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
        Les cinémas proposent aussi des séances qui ne sont pas des films.
        Masquez-les des programmes des cinémas.
      </p>
      <label
        v-for="category in hideableNonFilmCategories"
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

<script setup lang="ts">
definePageMeta({ middleware: 'account-auth' })
useHead({ title: 'Films vus - MesSeances' })

type Tab = 'list' | 'preferences'

const route = useRoute()
const watched = useWatched()
const account = useAccountSession()

// Account pages strip URL fragments; the tab lives in the query instead.
const tab = computed<Tab>(() =>
  route.query.onglet === 'preferences' ? 'preferences' : 'list',
)
const tabs = computed(() => [
  {
    key: 'list' as const,
    label: 'Mes films',
    count: watched.snapshot.value ? watched.items.value.length : null,
  },
  { key: 'preferences' as const, label: 'Préférences' },
])

function selectTab(next: Tab) {
  void navigateTo(
    { query: next === 'preferences' ? { onglet: 'preferences' } : {} },
    { replace: true },
  )
}
</script>

<template>
  <AccountShell
    title="Films vus"
    account-area
    bare-title
    back-to-account
    hide-explore
    hide-logout
  >
    <AccountTabs
      id="watched"
      label="Films vus"
      :selected="tab"
      :tabs="tabs"
      @select="selectTab"
    />
    <div
      v-if="watched.error.value"
      role="alert"
      class="account-alert mb-6 space-y-3"
    >
      <p>{{ watched.error.value }}</p>
      <button
        class="account-secondary"
        type="button"
        :disabled="account.writesBlocked.value || watched.saving.value"
        @click="watched.retry"
      >
        Réessayer
      </button>
    </div>
    <div v-if="!watched.snapshot.value" :aria-busy="watched.loading.value">
      <p role="status">
        {{
          watched.error.value ? 'Les films vus ne sont pas disponibles.' : 'Chargement des films vus…'
        }}
      </p>
      <div
        v-if="!watched.error.value"
        class="mt-5 h-48 bg-subtle motion-safe:animate-pulse"
        aria-hidden="true"
      />
    </div>

    <section
      v-show="watched.snapshot.value && tab === 'list'"
      id="watched-panel-list"
      role="tabpanel"
      aria-labelledby="watched-tab-list"
    >
      <ul v-if="watched.items.value.length" aria-label="Films vus">
        <WatchlistMovieRow
          v-for="movie in watched.items.value"
          :key="movie.slug"
          :slug="movie.slug"
          :title="movie.title"
          :poster-url="movie.poster_url"
          :release-date="movie.release_date"
        >
          <button
            type="button"
            class="account-secondary shrink-0"
            :disabled="watched.writesBlocked.value"
            :aria-label="`Marquer ${movie.title} comme non vu`"
            @click="watched.save(movie.slug, false)"
          >
            Non vu
          </button>
        </WatchlistMovieRow>
      </ul>
      <div v-else class="space-y-4">
        <p>Aucun film marqué comme vu.</p>
        <NuxtLink to="/films" class="account-secondary"
          >Explorer les films</NuxtLink
        >
      </div>
    </section>

    <section
      v-show="watched.snapshot.value && tab === 'preferences'"
      id="watched-panel-preferences"
      role="tabpanel"
      aria-labelledby="watched-tab-preferences"
    >
      <WatchedPreferences />
    </section>
  </AccountShell>
</template>

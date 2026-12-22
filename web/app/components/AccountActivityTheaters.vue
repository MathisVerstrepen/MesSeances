<script setup lang="ts">
import { AlertTriangle, ArrowRight, Search } from '@lucide/vue'
import { activityTheaterGroups } from '~/utils/activityTheaters'

// Followed cinemas are the selected ones: this list hides or shows the
// activity of each selected cinema, without changing the selection itself.
const account = useAccountSession()
const follows = useCinemaFollows()
const preferences = useCinemaPreferences()
const query = ref('')
const error = ref('')
const status = ref('')
// Values being saved, shown before the server confirms them.
const pending = ref<Readonly<Record<string, boolean>>>({})
const lifetime = useAccountLifetime(() => {
  pending.value = {}
  error.value = ''
  status.value = ''
})

onMounted(() => {
  void preferences.initialize()
})

const ready = computed(
  () => follows.ready.value && preferences.catalogReady.value,
)
const selectedCount = computed(
  () => follows.ids.value.size + follows.hiddenIds.value.size,
)
const followedCount = computed(() => follows.ids.value.size)
const groups = computed(() =>
  activityTheaterGroups(
    preferences.theaters.value,
    follows.ids.value,
    follows.hiddenIds.value,
    query.value,
  ),
)
const rows = computed(() => groups.value.flatMap((group) => group.theaters))
const searching = computed(() => query.value.trim() !== '')
const disabled = computed(
  () => follows.writesBlocked.value || account.writesBlocked.value,
)

function followed(row: { id: string; followed: boolean }) {
  return pending.value[row.id] ?? row.followed
}
function plural(count: number, one: string, many: string) {
  return `${count} ${count > 1 ? many : one}`
}

async function save(ids: string[], value: boolean, done: string) {
  if (!ids.length || disabled.value) return
  const active = lifetime.capture()
  error.value = ''
  status.value = ''
  pending.value = {
    ...pending.value,
    ...Object.fromEntries(ids.map((id) => [id, value])),
  }
  const message = await follows.save(ids, value)
  if (!active()) return
  pending.value = Object.fromEntries(
    Object.entries(pending.value).filter(([id]) => !ids.includes(id)),
  )
  if (message) error.value = message
  else status.value = done
}
function toggle(row: { id: string; displayName: string }, value: boolean) {
  void save(
    [row.id],
    value,
    value
      ? `Activité de ${row.displayName} affichée.`
      : `Activité de ${row.displayName} masquée.`,
  )
}
function setAll(value: boolean) {
  const ids = rows.value.filter((row) => followed(row) !== value)
  void save(
    ids.map((row) => row.id),
    value,
    value
      ? `${plural(ids.length, 'cinéma affiché', 'cinémas affichés')}.`
      : `${plural(ids.length, 'cinéma masqué', 'cinémas masqués')}.`,
  )
}
const allShown = computed(() => rows.value.every((row) => followed(row)))
const allHidden = computed(() => rows.value.every((row) => !followed(row)))
</script>

<template>
  <div
    class="space-y-6"
    :aria-busy="follows.loading.value || follows.saving.value"
  >
    <div class="space-y-2">
      <h2 id="activity-theaters-heading" class="account-heading">
        Cinémas suivis
      </h2>
      <p class="max-w-prose text-sm leading-relaxed">
        Tous vos cinémas sélectionnés sont suivis. Masquez ceux dont vous ne
        voulez pas voir l’activité : ils restent dans votre sélection et vos
        alertes.
      </p>
    </div>

    <div
      v-if="!ready && (follows.error.value || preferences.error.value)"
      class="space-y-4"
    >
      <p role="alert" class="account-alert">
        <AlertTriangle :size="20" class="mr-2 inline" aria-hidden="true" />
        Impossible de charger vos cinémas.
        {{ follows.error.value || preferences.error.value }}
      </p>
      <button
        type="button"
        class="account-secondary"
        :disabled="account.revalidating.value"
        @click="follows.error.value ? follows.retry() : preferences.retrySynchronization()"
      >
        Réessayer
      </button>
    </div>
    <div v-else-if="!ready">
      <p role="status" class="sr-only">Chargement de vos cinémas…</p>
      <div
        class="h-40 bg-subtle motion-safe:animate-pulse"
        aria-hidden="true"
      />
    </div>
    <div v-else-if="selectedCount === 0" class="space-y-4">
      <p class="text-sm">
        Aucun cinéma sélectionné. Choisissez vos cinémas pour suivre leurs
        nouveautés.
      </p>
      <NuxtLink to="/cinemas" class="account-primary">
        Choisir mes cinémas
      </NuxtLink>
    </div>
    <template v-else>
      <div class="flex flex-wrap items-end justify-between gap-4">
        <p class="text-sm font-semibold">
          {{ plural(followedCount, 'cinéma suivi', 'cinémas suivis') }} sur
          {{ selectedCount }}
        </p>
        <NuxtLink to="/cinemas" class="account-link">
          Modifier ma sélection
          <ArrowRight :size="15" class="ml-1" aria-hidden="true" />
        </NuxtLink>
      </div>
      <div class="flex flex-col gap-3 sm:flex-row sm:items-end">
        <label class="min-w-0 flex-1">
          <span class="account-label">Rechercher un cinéma</span>
          <span class="relative block">
            <Search
              :size="18"
              class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted"
              aria-hidden="true"
            />
            <input
              v-model="query"
              type="search"
              class="account-input w-full pl-10!"
              autocomplete="off"
              placeholder="Nom ou ville"
            >
          </span>
        </label>
        <div class="flex gap-2">
          <button
            type="button"
            class="account-secondary flex-1 sm:flex-none"
            :disabled="disabled || !rows.length || allShown"
            @click="setAll(true)"
          >
            {{ searching ? 'Afficher les résultats' : 'Tout afficher' }}
          </button>
          <button
            type="button"
            class="account-secondary flex-1 sm:flex-none"
            :disabled="disabled || !rows.length || allHidden"
            @click="setAll(false)"
          >
            {{ searching ? 'Masquer les résultats' : 'Tout masquer' }}
          </button>
        </div>
      </div>
      <p v-if="error" role="alert" class="account-alert">{{ error }}</p>
      <p class="sr-only" role="status" aria-live="polite">{{ status }}</p>
      <p
        v-if="!rows.length"
        class="border-2 border-dashed border-ink/40 p-6 text-center text-sm text-muted"
      >
        Aucun cinéma sélectionné ne correspond à cette recherche.
      </p>
      <section
        v-for="group in groups"
        :key="group.city"
        :aria-label="group.city"
      >
        <h3 class="account-label text-muted">{{ group.city }}</h3>
        <ul class="divide-y divide-ink/15 border-y-2 border-ink bg-surface">
          <li
            v-for="row in group.theaters"
            :key="row.id"
            class="flex min-h-14 items-center gap-3 px-3 py-1"
          >
            <span
              class="min-w-0 flex-1"
              :class="followed(row) ? '' : 'opacity-60'"
            >
              <NuxtLink
                :to="`/cinema/${encodeURIComponent(row.slug)}`"
                class="font-bold [overflow-wrap:anywhere] hover:underline hover:underline-offset-4"
              >
                <TheaterName
                  :name="row.displayName"
                  :provider="row.provider"
                  :theater-id="row.id"
                />
              </NuxtLink>
              <span v-if="!followed(row)" class="block text-sm text-muted">
                Activité masquée
              </span>
            </span>
            <ToggleSwitch
              :model-value="followed(row)"
              :label="`Afficher l’activité de ${row.displayName}`"
              :disabled="disabled"
              @update:model-value="toggle(row, $event)"
            />
          </li>
        </ul>
      </section>
    </template>
  </div>
</template>

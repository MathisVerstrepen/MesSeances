<script setup lang="ts">
import { AlertTriangle, ArrowLeft, Users } from '@lucide/vue'
import AdminSyncScheduleDrawer from '~/components/admin/AdminSyncScheduleDrawer.vue'
import { useAdminAccountLookup } from '~/composables/useAdminAccountLookup'
import { useAdminAccounts } from '~/composables/useAdminAccounts'
import type { AdminAccountItem } from '~/types/api'
import { readAdminAccountShortcut } from '~/utils/adminAccountShortcuts'
import { adminMovieFocus } from '~/utils/adminMovieShortcuts'

definePageMeta({ middleware: 'admin-auth' })
useHead({
  title: 'Comptes - Administration - MesSeances',
  meta: [
    { name: 'robots', content: 'noindex, nofollow' },
    { name: 'referrer', content: 'no-referrer' },
  ],
})

const {
  items,
  total,
  loading,
  loaded,
  complete,
  error,
  readAt,
  load,
  resume,
  dispose,
} = useAdminAccounts(useMesSeancesApi())
// The account looked for is only kept here: never in the URL, the storage or
// the analytics.
const {
  input,
  query,
  view,
  method,
  sort,
  chosen,
  counts,
  unknown,
  rows,
  current,
  search,
  step,
  sortBy,
  resetFilters,
} = useAdminAccountLookup(items, readAt)

/** From 1280 px the account stays beside the list, else it covers the page. */
const beside = ref(true)
const panelOpen = ref(true)
const toolbar = useTemplateRef<{ focusSearch: () => void }>('toolbar')
const table = useTemplateRef<HTMLElement>('table')

const numberFormatter = new Intl.NumberFormat('fr-FR')
const count = (value: number) =>
  `${numberFormatter.format(value)} ${value === 1 ? 'compte' : 'comptes'}`
/** Nothing is certain about an unknown account while pages are missing. */
const searching = computed(() => unknown.value && loading.value)
const summary = computed(() => {
  if (!loaded.value || searching.value) return ''
  if (unknown.value) return 'Aucun compte trouvé'
  return count(rows.value.length)
})

function changeSearch(value: string) {
  search(value)
  if (beside.value && query.value) panelOpen.value = true
}

function openAccount(account: AdminAccountItem) {
  chosen.value = account.email
  panelOpen.value = true
}

/** Keeps the current row in sight, and the focus on it when it was there. */
async function showCurrentRow(focus = false) {
  const inTable = table.value?.contains(document.activeElement)
  await nextTick()
  const row = table.value?.querySelector<HTMLElement>(
    '[data-account-row="current"]',
  )
  row?.scrollIntoView({ block: 'nearest' })
  if (focus || inTable) row?.focus({ preventScroll: true })
}

/** Beside the list, a focus left in the panel goes back to the row. */
function closePanel() {
  const inList = table.value?.contains(document.activeElement)
  panelOpen.value = false
  if (beside.value && !inList) void showCurrentRow(true)
}

function moveTo(delta: -1 | 1) {
  step(delta)
  if (beside.value) panelOpen.value = true
  void showCurrentRow()
}

function runShortcut(event: KeyboardEvent) {
  if (event.defaultPrevented || document.querySelector('dialog[open]')) return
  const shortcut = readAdminAccountShortcut(
    event,
    adminMovieFocus(event.target),
  )
  if (!shortcut || !items.value.length) return
  event.preventDefault()
  if (shortcut === 'search') toolbar.value?.focusSearch()
  else if (shortcut === 'previous') moveTo(-1)
  else if (shortcut === 'next') moveTo(1)
  else if (input.value) changeSearch('')
  else closePanel()
}

// Clearing the search puts the open account back among all the others.
watch(query, (value) => {
  if (!value) void showCurrentRow()
})

let wide: MediaQueryList | undefined
function readWidth() {
  beside.value = wide?.matches ?? true
  panelOpen.value = beside.value
}

onMounted(() => {
  wide = window.matchMedia('(min-width: 1280px)')
  wide.addEventListener('change', readWidth)
  readWidth()
  window.addEventListener('keydown', runShortcut)
  void load()
})
onBeforeRouteLeave(() => {
  dispose()
})
onBeforeUnmount(() => {
  dispose()
  wide?.removeEventListener('change', readWidth)
  window.removeEventListener('keydown', runShortcut)
})
</script>

<template>
  <main
    class="flex flex-col px-4 pt-2.5 pb-3 lg:h-[calc(100dvh-74px)] lg:min-h-[480px] lg:px-6"
  >
    <header
      class="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-1 lg:min-h-11"
    >
      <NuxtLink
        to="/admin"
        class="inline-flex min-h-11 items-center gap-1 font-mono text-xs font-bold text-ink underline underline-offset-4 hover:text-primary"
      >
        <ArrowLeft :size="16" aria-hidden="true" />
        Administration
      </NuxtLink>
      <h1
        class="editorial-heading text-2xl leading-[1.05] tracking-[-0.05em] max-sm:w-full lg:text-[28px]"
      >
        Comptes
      </h1>
      <p
        v-if="loaded && loading"
        class="font-mono text-xs font-bold tabular-nums sm:ml-auto"
      >
        Chargement {{ numberFormatter.format(items.length) }} /
        {{ numberFormatter.format(total) }}
      </p>
    </header>

    <EditorialStatePanel
      v-if="!loaded && loading"
      class="mt-3"
      semantic="status"
      live="polite"
      size="compact"
      shadow="small"
    >
      <AdminSkeletonRows label="Chargement des comptes…" :rows="6" />
    </EditorialStatePanel>

    <template v-else>
      <AdminAccountToolbar
        v-if="items.length"
        ref="toolbar"
        v-model:view="view"
        v-model:method="method"
        class="mt-3 mb-3 shrink-0 lg:mt-1.5"
        :search="input"
        :counts="counts"
        :partial="!complete"
        @search="changeSearch"
        @submit="showCurrentRow(true)"
      />

      <div
        v-if="error"
        class="editorial-alert mb-3 flex shrink-0 flex-wrap items-center gap-3 p-3"
        :class="{ 'mt-3': !loaded }"
        role="alert"
      >
        <AlertTriangle :size="18" class="shrink-0" aria-hidden="true" />
        <p class="min-w-0 flex-1">
          <strong v-if="loaded"
            >{{ count(items.length) }}
            sur {{ numberFormatter.format(total) }}
            {{ items.length === 1 ? 'chargé' : 'chargés' }}.</strong
          >
          {{ error }}
        </p>
        <button
          type="button"
          class="editorial-button-outline"
          @click="resume()"
        >
          Réessayer
        </button>
      </div>

      <template v-if="loaded">
        <p class="sr-only" role="status">{{ summary }}</p>

        <EditorialStatePanel
          v-if="!items.length"
          class="mt-3"
          semantic="status"
          size="compact"
          shadow="small"
        >
          <template #icon><Users :size="28" aria-hidden="true" /></template>
          <p class="font-semibold text-ink">Aucun compte enregistré.</p>
        </EditorialStatePanel>

        <div v-else class="flex min-h-0 flex-1 gap-4">
          <div
            ref="table"
            class="@container/accounts relative min-w-0 flex-1 self-start border-ink bg-surface max-lg:-mx-4 max-lg:border-y-2 lg:max-h-full lg:overflow-y-auto lg:overscroll-contain lg:border-2"
            :aria-busy="loading"
          >
            <p v-if="searching" class="px-4 py-[18px] text-sm">
              Recherche en cours…
            </p>
            <template v-else>
              <div
                v-if="unknown"
                class="px-4 py-[18px]"
                :class="{ 'border-b-2 border-ink': rows.length }"
              >
                <h2 class="editorial-heading text-lg wrap-anywhere">
                  Aucun compte pour {{ query }}
                </h2>
                <p class="mt-1.5 text-sm">
                  {{
                    complete
                      ? 'Autre adresse, inscription incomplète effacée après 7 jours, ou compte supprimé.'
                      : 'Tous les comptes ne sont pas chargés.'
                  }}
                </p>
              </div>
              <AdminAccountTable
                v-if="rows.length"
                :accounts="rows"
                :current="current"
                :query="unknown ? '' : query"
                :sort="sort"
                :near="unknown"
                :now="readAt"
                @open="openAccount"
                @sort="sortBy"
              />
              <div
                v-else-if="!unknown"
                class="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-[18px]"
              >
                <p class="text-sm font-semibold">Aucun compte avec ce filtre</p>
                <button
                  type="button"
                  class="editorial-button-outline"
                  @click="resetFilters"
                >
                  Tout afficher
                </button>
              </div>
            </template>
          </div>

          <component
            :is="beside ? 'aside' : AdminSyncScheduleDrawer"
            v-if="current && panelOpen && !searching"
            v-bind="
              beside
                ? { 'aria-label': 'Fiche du compte' }
                : { label: current.email }
            "
            :class="{
              'mr-[5px] max-h-[calc(100%-5px)] w-[427px] shrink-0 self-start overflow-y-auto border-2 border-ink bg-surface shadow-[5px_5px_0_#27272a] min-[100rem]:w-[455px]':
                beside,
            }"
            @close="closePanel"
          >
            <AdminAccountPanel
              :account="current"
              :beside="beside"
              @close="closePanel"
            />
          </component>
        </div>
      </template>
    </template>
  </main>
</template>

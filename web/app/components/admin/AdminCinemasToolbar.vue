<script setup lang="ts">
import { Plus, RefreshCw, Search, SlidersHorizontal } from '@lucide/vue'
import {
  ADMIN_CINEMA_VIEWS,
  adminCinemaSortLabels,
  adminCinemaViewLabels,
  cinemaCount,
  cinemaProviderLabels,
  parseCinemaProvider,
  sortsDescendingFirst,
  type AdminCinemaRouteState,
  type AdminCinemaSort,
  type AdminCinemaView,
} from '~/utils/adminCinemaFilters'

const props = defineProps<{
  state: AdminCinemaRouteState
  counts: Record<AdminCinemaView, number> | null
  /** Changes to send; null while there is nothing to list. */
  queued: number | null
  queueOpen: boolean
  narrow: boolean
  loading: boolean
}>()
const emit = defineEmits<{
  change: [patch: Partial<AdminCinemaRouteState>]
  queue: []
  files: [files: File[]]
  refresh: []
}>()

const filtersId = useId()
const filtersOpen = ref(false)
const searchInput = useTemplateRef<HTMLInputElement>('searchInput')
const fileInput = useTemplateRef<HTMLInputElement>('fileInput')
const providers = Object.entries(cinemaProviderLabels).toSorted(
  ([, a], [, b]) => a.localeCompare(b, 'fr'),
)

function value(event: Event): string {
  const { target } = event
  return target instanceof HTMLInputElement ||
    target instanceof HTMLSelectElement
    ? target.value
    : ''
}

function changeSort(event: Event) {
  const selected = value(event)
  const sort = Object.keys(adminCinemaSortLabels).find(
    (key): key is AdminCinemaSort => key === selected,
  )
  if (sort) emit('change', { sort, descending: sortsDescendingFirst(sort) })
}

function addFiles() {
  const files = [...(fileInput.value?.files ?? [])]
  if (fileInput.value) fileInput.value.value = ''
  if (files.length) emit('files', files)
}

const viewClass = (active: boolean) =>
  active ? 'bg-ink text-white' : 'bg-surface text-ink hover:bg-highlight'

defineExpose({
  focusSearch() {
    if (props.queueOpen) return
    searchInput.value?.focus()
    searchInput.value?.select()
  },
})
</script>

<template>
  <div
    class="flex flex-wrap items-center gap-3 max-lg:gap-2.5"
    role="search"
    aria-label="Cinémas"
  >
    <div
      class="relative min-w-0 flex-1 basis-40 lg:max-xl:basis-full xl:basis-60"
    >
      <Search
        :size="16"
        class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-ink"
        aria-hidden="true"
      />
      <input
        ref="searchInput"
        type="search"
        class="editorial-field pl-10"
        placeholder="Cinéma ou ville"
        aria-label="Cinéma ou ville"
        aria-keyshortcuts="/"
        autocomplete="off"
        maxlength="1024"
        :value="state.q"
        :disabled="queueOpen"
        @input="emit('change', { q: value($event) })"
      >
    </div>

    <button
      v-if="narrow"
      type="button"
      class="editorial-button-outline"
      :aria-expanded="filtersOpen"
      :aria-controls="filtersId"
      @click="filtersOpen = !filtersOpen"
    >
      <SlidersHorizontal :size="16" aria-hidden="true" />
      Filtres
      <span v-if="state.provider">1</span>
    </button>

    <div
      class="flex border-2 border-ink max-lg:order-last max-lg:w-full max-lg:overflow-x-auto max-lg:[scrollbar-width:none]"
      role="group"
      aria-label="Vue"
    >
      <button
        v-for="view in ADMIN_CINEMA_VIEWS"
        :key="view"
        type="button"
        class="min-h-10 shrink-0 border-ink px-2 font-mono text-xs font-bold whitespace-nowrap not-first:border-l-2 focus-visible:ring-inset focus-visible:ring-offset-0 min-[100rem]:px-3"
        :class="viewClass(!queueOpen && state.view === view)"
        :aria-pressed="!queueOpen && state.view === view"
        @click="emit('change', { view })"
      >
        {{ adminCinemaViewLabels[view] }}
        <span v-if="counts" class="opacity-70">{{
          cinemaCount(counts[view])
        }}</span>
      </button>
      <button
        v-if="queued !== null"
        type="button"
        class="min-h-10 shrink-0 border-l-2 border-ink px-2 font-mono text-xs font-bold whitespace-nowrap focus-visible:ring-inset focus-visible:ring-offset-0 min-[100rem]:px-3"
        :class="viewClass(queueOpen)"
        :aria-pressed="queueOpen"
        @click="emit('queue')"
      >
        À envoyer
        <span class="opacity-70">{{ cinemaCount(queued) }}</span>
      </button>
    </div>

    <div
      v-show="!narrow || filtersOpen"
      :id="filtersId"
      :class="narrow ? 'grid w-full grid-cols-2 gap-x-3 gap-y-2.5' : 'contents'"
      role="group"
      aria-label="Filtres"
    >
      <select
        class="editorial-field w-full font-bold max-lg:col-span-2 lg:w-[172px] min-[100rem]:w-[190px]"
        aria-label="Enseigne"
        :value="state.provider"
        :disabled="queueOpen"
        @change="emit('change', { provider: parseCinemaProvider(value($event)) })"
      >
        <option value="">Enseigne : toutes</option>
        <option v-for="[ key, label ] in providers" :key="key" :value="key">
          {{ label }}
        </option>
      </select>
      <template v-if="narrow">
        <label class="text-xs font-bold">
          Trier par
          <select
            class="editorial-field mt-1"
            :value="state.sort"
            @change="changeSort"
          >
            <option
              v-for="(label, sort) in adminCinemaSortLabels"
              :key="sort"
              :value="sort"
            >
              {{ label }}
            </option>
          </select>
        </label>
        <label class="text-xs font-bold">
          Ordre
          <select
            class="editorial-field mt-1"
            :value="state.descending ? 'desc' : 'asc'"
            @change="emit('change', { descending: value($event) === 'desc' })"
          >
            <option value="asc">Croissant</option>
            <option value="desc">Décroissant</option>
          </select>
        </label>
      </template>
    </div>

    <template v-if="!narrow">
      <button
        type="button"
        class="editorial-button-outline whitespace-nowrap"
        @click="fileInput?.click()"
      >
        <Plus :size="16" aria-hidden="true" />
        Ajouter des photos
      </button>
      <input
        ref="fileInput"
        type="file"
        class="hidden"
        accept="image/jpeg,image/png,image/webp"
        multiple
        tabindex="-1"
        aria-label="Ajouter des photos"
        @change="addFiles"
      >
    </template>
    <button
      type="button"
      class="editorial-button-outline size-11 shrink-0 p-0 max-lg:hidden"
      aria-label="Actualiser"
      title="Actualiser"
      :disabled="loading"
      @click="emit('refresh')"
    >
      <RefreshCw
        :size="16"
        :class="{ 'motion-safe:animate-spin': loading }"
        aria-hidden="true"
      />
    </button>
  </div>
</template>

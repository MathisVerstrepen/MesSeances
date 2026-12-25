<script setup lang="ts">
import { PanelRight, Search, SlidersHorizontal } from '@lucide/vue'
import type { AdminMovieTotals } from '~/types/api'
import type { AdminMovieRoute } from '~/composables/useAdminMovieRoute'
import {
  adminMovieFieldLabels,
  adminMovieNonFilmFilterLabels,
  adminMovieRouteQuery,
  adminMovieSortLabels,
  adminMovieViews,
  parseAdminMovieRouteQuery,
} from '~/utils/adminMovies'

const props = defineProps<{
  route: AdminMovieRoute
  totals: AdminMovieTotals | null
  narrow: boolean
  panelOpen: boolean
}>()
const emit = defineEmits<{ togglePanel: [] }>()

const { state, search, updateSearch, updateFilters, selectView } = props.route

const numberFormatter = new Intl.NumberFormat('fr-FR')
const filtersId = useId()
const searchInput = ref<HTMLInputElement | null>(null)
const filtersOpen = ref(false)
// « Sans affiche » and « Incomplets » only list films unless a type is chosen.
const filmsOnly = computed(
  () => state.value.view === 'no-poster' || state.value.view === 'incomplete',
)
const nonFilm = computed(() =>
  filmsOnly.value && state.value.non_film === 'film'
    ? ''
    : (state.value.non_film ?? ''),
)
const typeOptions = computed(() =>
  Object.entries(adminMovieNonFilmFilterLabels)
    .filter(([value]) => !filmsOnly.value || value !== 'film')
    .map(([value, label]) => ({ value, label })),
)
const activeFilters = computed(
  () =>
    [
      state.value.override_status !== 'all',
      state.value.override_field,
      nonFilm.value,
      state.value.genre,
      state.value.runtime_min !== undefined ||
        state.value.runtime_max !== undefined,
      state.value.release_date_from || state.value.release_date_to,
    ].filter(Boolean).length,
)

/** Reads one control through the URL rules, which reject invalid values. */
function setFilter(
  key: keyof ReturnType<typeof adminMovieRouteQuery>,
  event: Event,
) {
  const { target } = event
  if (
    !(target instanceof HTMLSelectElement) &&
    !(target instanceof HTMLInputElement)
  )
    return
  updateFilters(
    parseAdminMovieRouteQuery({
      ...adminMovieRouteQuery(state.value),
      view: state.value.view,
      sort: state.value.sort,
      direction: state.value.direction,
      [key]: target.value,
    }),
  )
}

defineExpose({
  focusSearch() {
    searchInput.value?.focus()
    searchInput.value?.select()
  },
})
</script>

<template>
  <div
    class="flex flex-wrap items-center gap-3"
    role="search"
    aria-label="Films"
  >
    <div
      class="relative min-w-0 flex-1 basis-40 lg:max-xl:basis-full xl:basis-60"
    >
      <Search
        :size="18"
        class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-ink"
        aria-hidden="true"
      />
      <input
        ref="searchInput"
        v-model="search"
        type="search"
        class="editorial-field pl-10"
        placeholder="Rechercher un titre"
        aria-label="Rechercher un titre"
        aria-keyshortcuts="/"
        autocomplete="off"
        maxlength="1024"
        @input="updateSearch"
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
      <span v-if="activeFilters">{{ activeFilters }}</span>
    </button>

    <div
      class="flex border-2 border-ink max-lg:order-last max-lg:w-full max-lg:overflow-x-auto max-lg:[scrollbar-width:none]"
      role="group"
      aria-label="Vue"
    >
      <button
        v-for="view in adminMovieViews"
        :key="view.value"
        type="button"
        class="min-h-10 shrink-0 border-ink px-2 font-mono text-xs font-bold whitespace-nowrap not-first:border-l-2 focus-visible:ring-inset focus-visible:ring-offset-0 min-[100rem]:px-3"
        :class="state.view === view.value ? 'bg-ink text-white' : 'bg-surface text-ink hover:bg-highlight'"
        :aria-pressed="state.view === view.value"
        @click="selectView(view.value)"
      >
        {{ view.label }}
        <span v-if="totals" class="opacity-70">{{
          numberFormatter.format(totals[view.total])
        }}</span>
      </button>
    </div>

    <div
      v-show="!narrow || filtersOpen"
      :id="filtersId"
      class="contents"
      :class="narrow ? 'max-lg:order-last max-lg:grid max-lg:w-full max-lg:grid-cols-2 max-lg:gap-x-3 max-lg:gap-y-2.5' : ''"
      role="group"
      aria-label="Filtres"
    >
      <select
        class="editorial-field w-full font-bold max-lg:col-span-2 lg:w-[140px] min-[100rem]:w-[190px]"
        aria-label="État"
        :value="state.override_status"
        @change="setFilter('override_status', $event)"
      >
        <option value="all">État : tous</option>
        <option value="overridden">Avec valeur manuelle</option>
        <option value="automatic">Entièrement automatiques</option>
      </select>
      <select
        class="editorial-field w-full font-bold max-lg:col-span-2 lg:w-[140px] min-[100rem]:w-[190px]"
        aria-label="Champ modifié"
        :value="state.override_field ?? ''"
        :disabled="state.override_status === 'automatic'"
        @change="setFilter('override_field', $event)"
      >
        <option value="">Champ : tous</option>
        <option
          v-for="(label, field) in adminMovieFieldLabels"
          :key="field"
          :value="field"
        >
          {{ label }}
        </option>
      </select>
      <select
        class="editorial-field w-full font-bold max-lg:col-span-2 lg:w-[140px] min-[100rem]:w-[190px]"
        aria-label="Type de séance"
        :value="nonFilm"
        @change="setFilter('non_film', $event)"
      >
        <option value="">
          {{ filmsOnly ? 'Type : films' : 'Type : tous' }}
        </option>
        <option
          v-for="option in typeOptions"
          :key="option.value"
          :value="option.value"
        >
          {{ option.label }}
        </option>
      </select>

      <template v-if="narrow">
        <label class="text-xs font-bold">
          Trier par
          <select
            class="editorial-field mt-1"
            :value="state.sort"
            @change="setFilter('sort', $event)"
          >
            <option
              v-for="(label, value) in adminMovieSortLabels"
              :key="value"
              :value="value"
            >
              {{ label }}
            </option>
          </select>
        </label>
        <label class="text-xs font-bold">
          Ordre
          <select
            class="editorial-field mt-1"
            :value="state.direction"
            @change="setFilter('direction', $event)"
          >
            <option value="asc">Croissant</option>
            <option value="desc">Décroissant</option>
          </select>
        </label>
        <label class="text-xs font-bold">
          Durée minimale
          <input
            class="editorial-field mt-1"
            type="number"
            min="0"
            inputmode="numeric"
            :value="state.runtime_min"
            @change="setFilter('runtime_min', $event)"
          >
        </label>
        <label class="text-xs font-bold">
          Durée maximale
          <input
            class="editorial-field mt-1"
            type="number"
            min="0"
            inputmode="numeric"
            :value="state.runtime_max"
            @change="setFilter('runtime_max', $event)"
          >
        </label>
        <label class="min-w-0 text-xs font-bold">
          Sortie du
          <input
            class="editorial-field mt-1"
            type="date"
            :value="state.release_date_from"
            @change="setFilter('release_date_from', $event)"
          >
        </label>
        <label class="min-w-0 text-xs font-bold">
          Sortie au
          <input
            class="editorial-field mt-1"
            type="date"
            :value="state.release_date_to"
            @change="setFilter('release_date_to', $event)"
          >
        </label>
        <label class="col-span-2 text-xs font-bold">
          Genre
          <input
            class="editorial-field mt-1"
            type="text"
            autocomplete="off"
            maxlength="256"
            :value="state.genre"
            @change="setFilter('genre', $event)"
          >
        </label>
      </template>
    </div>

    <button
      v-if="!narrow"
      type="button"
      class="size-11 border-2 border-ink p-0"
      :class="panelOpen ? 'editorial-button-outline' : 'editorial-button-outline bg-highlight'"
      :aria-pressed="panelOpen"
      aria-label="Fiche du film"
      title="Fiche du film"
      @click="emit('togglePanel')"
    >
      <PanelRight :size="18" aria-hidden="true" />
    </button>
  </div>
</template>

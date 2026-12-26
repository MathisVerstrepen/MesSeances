<script setup lang="ts">
import { ArrowUpDown, SlidersHorizontal } from '@lucide/vue'
import type { CityProgrammeResponse, CityProgrammeSort } from '~/types/api'
import {
  cityHourOptions,
  citySortLabels,
  type CityView,
  theaterWithDistrict,
} from '~/utils/cityProgramme'
import { wellRatedLabel } from '~/utils/movieRatings'
import { queryLanguageOptions } from '~/utils/showtimeFilters'
import { theaterDisplayName } from '~/utils/theaterDisplayName'

const props = defineProps<{
  view: CityView
  theaters: CityProgrammeResponse['theaters']
}>()
const emit = defineEmits<{ change: [change: Partial<CityView>] }>()

const theaterOptions = computed(() =>
  props.theaters.map((theater) => ({
    value: theater.id,
    label: theaterWithDistrict({
      ...theater,
      name: theaterDisplayName(theater),
    }),
    count: theater.showtime_count,
    provider: theater.provider,
  })),
)
const sortOptions = (
  [
    'showtimes',
    'next',
    'title',
    'cycles',
    'rating',
  ] as const satisfies CityProgrammeSort[]
).map((value) => ({
  value,
  label:
    citySortLabels[value].charAt(0).toUpperCase() +
    citySortLabels[value].slice(1),
}))

const theaterLabel = computed(() =>
  props.view.theaters.length
    ? `Cinémas : ${props.view.theaters.length}`
    : 'Cinémas',
)
const languageName = computed(() =>
  props.view.language === 'ALL'
    ? 'Version'
    : `Version : ${props.view.language === 'ORIGINAL' ? 'originale' : props.view.language}`,
)
const hourLabel = computed(() => {
  const option = cityHourOptions.find(({ value }) => value === props.view.hours)
  return option?.value ? (option.label.split(',')[0] ?? 'Heure') : 'Heure'
})
const ratingOptions = [
  { value: '', label: 'Toutes' },
  { value: 'best', label: wellRatedLabel },
] as const
const activeCount = computed(
  () =>
    Number(props.view.theaters.length > 0) +
    Number(props.view.language !== 'ALL') +
    Number(props.view.hours !== '') +
    Number(props.view.wellRated),
)
const sortLabel = computed(() => `Trier : ${citySortLabels[props.view.sort]}`)

const opened = ref<'filters' | 'sort' | null>(null)
function sortBy(sort: CityProgrammeSort | undefined) {
  if (!sort) return
  opened.value = null
  emit('change', { sort })
}
</script>

<template>
  <div class="border-t-2 border-ink bg-surface">
    <div class="hidden flex-wrap gap-2 px-7 py-3 sm:flex">
      <CityFilterMenu
        v-if="theaters.length > 1"
        id="city-theaters"
        wide
        :label="theaterLabel"
        :active="view.theaters.length > 0"
      >
        <CityFilterOptions
          name="city-theaters"
          legend="Cinémas"
          multiple
          :options="theaterOptions"
          :selected="view.theaters"
          @select="emit('change', { theaters: $event })"
        />
      </CityFilterMenu>
      <CityFilterMenu
        id="city-language"
        v-slot="{ close }"
        :label="languageName"
        :active="view.language !== 'ALL'"
      >
        <CityFilterOptions
          name="city-language"
          legend="Version"
          :options="queryLanguageOptions"
          :selected="[view.language]"
          @select="([language]) => { close(); emit('change', { language }) }"
        />
      </CityFilterMenu>
      <CityFilterMenu
        id="city-hours"
        v-slot="{ close }"
        :label="hourLabel"
        :active="view.hours !== ''"
      >
        <CityFilterOptions
          name="city-hours"
          legend="Heure"
          :options="cityHourOptions"
          :selected="[view.hours]"
          @select="([hours]) => { close(); emit('change', { hours }) }"
        />
      </CityFilterMenu>
      <CityFilterMenu
        id="city-rating"
        v-slot="{ close }"
        :label="view.wellRated ? `Note : ${wellRatedLabel}` : 'Note'"
        :active="view.wellRated"
      >
        <CityFilterOptions
          name="city-rating"
          legend="Note"
          :options="ratingOptions"
          :selected="[view.wellRated ? 'best' : '']"
          @select="([rating]) => { close(); emit('change', { wellRated: rating === 'best' }) }"
        />
      </CityFilterMenu>
      <CityFilterMenu id="city-sort" v-slot="{ close }" :label="sortLabel">
        <CityFilterOptions
          name="city-sort"
          legend="Tri"
          :options="sortOptions"
          :selected="[view.sort]"
          @select="([sort]) => { close(); sortBy(sort) }"
        />
      </CityFilterMenu>
    </div>

    <div class="flex text-[13.5px] font-extrabold sm:hidden">
      <button
        type="button"
        class="flex min-h-11 shrink-0 grow items-center gap-2 px-3.5 text-left"
        :class="activeCount ? 'bg-[#fff3c4]' : undefined"
        aria-haspopup="dialog"
        aria-controls="city-filters-dialog"
        :aria-expanded="opened === 'filters'"
        @click="opened = 'filters'"
      >
        <SlidersHorizontal
          :size="17"
          :stroke-width="2.5"
          class="shrink-0"
          aria-hidden="true"
        />
        {{ activeCount ? `Filtres : ${activeCount}` : 'Filtres' }}
      </button>
      <button
        type="button"
        class="flex min-h-11 min-w-0 grow items-center gap-2 border-l-2 border-ink px-3.5 text-left"
        :class="opened === 'sort' ? 'bg-[#fff3c4]' : undefined"
        :aria-expanded="opened === 'sort'"
        aria-controls="city-sort-panel"
        @click="opened = opened === 'sort' ? null : 'sort'"
      >
        <ArrowUpDown
          :size="17"
          :stroke-width="2.5"
          class="shrink-0"
          aria-hidden="true"
        />
        <span class="truncate">{{ sortLabel }}</span>
      </button>
    </div>
    <div
      v-if="opened === 'sort'"
      id="city-sort-panel"
      class="border-t-2 border-ink sm:hidden"
    >
      <CityFilterOptions
        name="city-sort-small"
        legend="Tri"
        :options="sortOptions"
        :selected="[view.sort]"
        @select="([sort]) => sortBy(sort)"
      />
    </div>
    <CityFiltersDialog
      v-if="opened === 'filters'"
      :view="view"
      :theaters="theaters"
      @change="emit('change', $event)"
      @close="opened = null"
    />
  </div>
</template>

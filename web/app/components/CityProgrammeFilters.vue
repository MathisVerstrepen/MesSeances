<script setup lang="ts">
import type { CityProgrammeResponse, CityProgrammeSort } from '~/types/api'
import {
  cityHourOptions,
  citySortLabels,
  type CityView,
  theaterWithDistrict,
} from '~/utils/cityProgramme'
import { queryLanguageOptions } from '~/utils/showtimeFilters'

const props = defineProps<{
  view: CityView
  theaters: CityProgrammeResponse['theaters']
}>()
const emit = defineEmits<{ change: [change: Partial<CityView>] }>()

const theaterOptions = computed(() =>
  props.theaters.map((theater) => ({
    value: theater.id,
    label: theaterWithDistrict(theater),
    count: theater.showtime_count,
  })),
)
const sortOptions = (
  [
    'showtimes',
    'next',
    'title',
    'cycles',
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
const activeCount = computed(
  () =>
    Number(props.view.theaters.length > 0) +
    Number(props.view.language !== 'ALL') +
    Number(props.view.hours !== ''),
)
const sortLabel = computed(() => `Trier : ${citySortLabels[props.view.sort]}`)

const opened = ref<'filters' | 'sort' | null>(null)
function togglePanel(panel: 'filters' | 'sort') {
  opened.value = opened.value === panel ? null : panel
}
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
        id="city-theaters"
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

    <div class="grid grid-cols-2 text-[13.5px] font-extrabold sm:hidden">
      <button
        type="button"
        class="min-h-11 px-3.5 text-left"
        :class="opened === 'filters' || activeCount ? 'bg-[#fff3c4]' : undefined"
        :aria-expanded="opened === 'filters'"
        aria-controls="city-filters-panel"
        @click="togglePanel('filters')"
      >
        {{ activeCount ? `Filtres : ${activeCount}` : 'Filtres' }}
      </button>
      <button
        type="button"
        class="min-h-11 border-l-2 border-ink px-3.5 text-left"
        :class="opened === 'sort' ? 'bg-[#fff3c4]' : undefined"
        :aria-expanded="opened === 'sort'"
        aria-controls="city-filters-panel"
        @click="togglePanel('sort')"
      >
        {{ sortLabel }}
      </button>
    </div>
    <div
      v-if="opened"
      id="city-filters-panel"
      class="border-t-2 border-ink sm:hidden"
    >
      <CityFilterOptions
        v-if="opened === 'sort'"
        name="city-sort-small"
        legend="Tri"
        :options="sortOptions"
        :selected="[view.sort]"
        @select="([sort]) => sortBy(sort)"
      />
      <template v-else>
        <h2 class="px-3 pt-3 pb-1 text-sm font-black">Heure</h2>
        <CityFilterOptions
          name="city-hours-small"
          legend="Heure"
          :options="cityHourOptions"
          :selected="[view.hours]"
          @select="([hours]) => emit('change', { hours })"
        />
        <h2 class="border-t-2 border-ink px-3 pt-3 pb-1 text-sm font-black">
          Version
        </h2>
        <CityFilterOptions
          name="city-language-small"
          legend="Version"
          :options="queryLanguageOptions"
          :selected="[view.language]"
          @select="([language]) => emit('change', { language })"
        />
        <h2 class="border-t-2 border-ink px-3 pt-3 pb-1 text-sm font-black">
          Cinémas
        </h2>
        <div class="max-h-80 overflow-y-auto">
          <CityFilterOptions
            name="city-theaters-small"
            legend="Cinémas"
            multiple
            :options="theaterOptions"
            :selected="view.theaters"
            @select="emit('change', { theaters: $event })"
          />
        </div>
        <button
          type="button"
          class="min-h-11 w-full border-t-2 border-ink bg-ink px-3 text-sm font-extrabold text-white"
          @click="opened = null"
        >
          Voir les films
        </button>
      </template>
    </div>
  </div>
</template>

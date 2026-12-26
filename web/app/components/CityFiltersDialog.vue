<script setup lang="ts">
import { SlidersHorizontal, X } from '@lucide/vue'
import type { CityProgrammeResponse } from '~/types/api'
import {
  cityHourOptions,
  type CityView,
  theaterWithDistrict,
} from '~/utils/cityProgramme'
import { languageOptionTitle } from '~/utils/languageGlossary'
import { wellRatedLabel } from '~/utils/movieRatings'
import { queryLanguageOptions } from '~/utils/showtimeFilters'
import { theaterDisplayName } from '~/utils/theaterDisplayName'

// The filters of a city on phones: the same bottom sheet as « Filtres
// avancés » on the films page. Mount it with v-if and unmount it to close.
type CityFilters = Pick<
  CityView,
  'theaters' | 'language' | 'hours' | 'wellRated'
>
const props = defineProps<{
  view: CityFilters
  theaters: CityProgrammeResponse['theaters']
}>()
const emit = defineEmits<{ change: [filters: CityFilters]; close: [] }>()

const dialog = ref<HTMLDialogElement | null>(null)
const { keepFocusWithin } = useModalDialog(dialog)

const draft = ref<CityFilters>({
  theaters: [...props.view.theaters],
  language: props.view.language,
  hours: props.view.hours,
  wellRated: props.view.wellRated,
})
// Full height with the cinema search, so that typing does not resize it.
const isTall = computed(() => props.theaters.length > 12)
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

function submit() {
  const { theaters, language, hours, wellRated } = draft.value
  if (
    language !== props.view.language ||
    hours !== props.view.hours ||
    wellRated !== props.view.wellRated ||
    theaters.join() !== props.view.theaters.join()
  )
    emit('change', { theaters, language, hours, wellRated })
}
function apply() {
  submit()
  emit('close')
}
function clear() {
  draft.value = { theaters: [], language: 'ALL', hours: '', wellRated: false }
  submit()
}
</script>

<template>
  <dialog
    id="city-filters-dialog"
    ref="dialog"
    class="fixed inset-0 m-0 h-dvh max-h-none w-full max-w-none overflow-hidden border-0 bg-transparent p-0 text-ink backdrop:bg-black/60 open:flex open:items-end"
    aria-labelledby="city-filters-title"
    @cancel.prevent="emit('close')"
    @click.self="emit('close')"
    @keydown="keepFocusWithin"
  >
    <form
      class="flex max-h-[calc(100dvh-1rem)] min-h-0 w-full flex-col overflow-hidden border-2 border-b-0 border-ink bg-[#f8f7f2] shadow-[0_-8px_0_#27272a]"
      :class="isTall ? 'h-full' : undefined"
      @submit.prevent="apply"
    >
      <header
        class="flex shrink-0 items-center gap-3 border-b-2 border-ink bg-[#ffcf3f] px-4 py-4"
      >
        <SlidersHorizontal :size="20" aria-hidden="true" />
        <h2
          id="city-filters-title"
          class="text-xl font-black tracking-[-0.035em]"
        >
          Filtres
        </h2>
        <button
          type="button"
          class="ml-auto grid size-11 shrink-0 place-items-center border-2 border-ink bg-surface hover:bg-highlight focus-visible:outline-2 focus-visible:outline-offset-3 focus-visible:outline-ink"
          aria-label="Fermer les filtres"
          @click="emit('close')"
        >
          <X :size="20" aria-hidden="true" />
        </button>
      </header>

      <div
        class="min-h-0 flex-1 space-y-6 overflow-y-auto overscroll-contain px-4 py-6"
      >
        <fieldset class="min-w-0">
          <legend
            class="mb-3 font-mono text-[0.65rem] font-extrabold uppercase tracking-[0.16em]"
          >
            Heure
          </legend>
          <div class="flex flex-wrap gap-2">
            <label
              v-for="option in cityHourOptions"
              :key="option.value"
              class="relative cursor-pointer"
            >
              <input
                v-model="draft.hours"
                type="radio"
                name="city-hours-small"
                :value="option.value"
                class="peer sr-only"
              >
              <span
                class="inline-flex min-h-11 items-center border-2 border-ink bg-surface px-3 py-2 text-[0.82rem] font-bold hover:bg-[#e8e6de] peer-checked:bg-ink peer-checked:text-white peer-checked:shadow-[inset_0_-4px_0_var(--color-highlight)] peer-focus-visible:outline-2 peer-focus-visible:outline-offset-3 peer-focus-visible:outline-ink"
                >{{
                  option.label
                }}</span
              >
            </label>
          </div>
        </fieldset>
        <fieldset class="min-w-0">
          <legend
            class="mb-3 font-mono text-[0.65rem] font-extrabold uppercase tracking-[0.16em]"
          >
            Note
          </legend>
          <div class="flex flex-wrap gap-2">
            <label
              v-for="option in [{ value: false, label: 'Toutes' }, { value: true, label: wellRatedLabel }]"
              :key="String(option.value)"
              class="relative cursor-pointer"
            >
              <input
                v-model="draft.wellRated"
                type="radio"
                name="city-rating-small"
                :value="option.value"
                class="peer sr-only"
              >
              <span
                class="inline-flex min-h-11 items-center border-2 border-ink bg-surface px-3 py-2 text-[0.82rem] font-bold hover:bg-[#e8e6de] peer-checked:bg-ink peer-checked:text-white peer-checked:shadow-[inset_0_-4px_0_var(--color-highlight)] peer-focus-visible:outline-2 peer-focus-visible:outline-offset-3 peer-focus-visible:outline-ink"
                >{{
                  option.label
                }}</span
              >
            </label>
          </div>
        </fieldset>
        <label class="block">
          <span
            class="mb-3 block font-mono text-[0.65rem] font-extrabold uppercase tracking-[0.16em]"
            >Version</span
          >
          <!-- The same list as in the planning settings. -->
          <select
            v-model="draft.language"
            class="h-12 w-full min-w-0 rounded-none border-2 border-ink bg-surface pr-8 pl-[0.7rem] text-[0.8rem] font-extrabold text-ink focus-visible:z-[1] focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent"
          >
            <option
              v-for="option in queryLanguageOptions"
              :key="option.value"
              :value="option.value"
              :title="languageOptionTitle(option.label)"
            >
              {{ option.label }}
            </option>
          </select>
        </label>
        <div v-if="theaters.length > 1">
          <h3
            class="mb-3 font-mono text-[0.65rem] font-extrabold uppercase tracking-[0.16em]"
          >
            Cinémas
          </h3>
          <CityFilterOptions
            name="city-theaters-small"
            legend="Cinémas"
            multiple
            class="border-2 border-ink bg-surface"
            :options="theaterOptions"
            :selected="draft.theaters"
            @select="draft.theaters = $event"
          />
        </div>
      </div>

      <footer
        class="flex shrink-0 flex-col-reverse gap-3 border-t-2 border-ink px-4 pt-4 pb-[calc(1rem+env(safe-area-inset-bottom))]"
      >
        <button
          type="button"
          class="inline-flex min-h-11 items-center justify-center border-2 border-ink bg-surface px-4 py-[0.65rem] font-mono text-[0.68rem] font-black uppercase tracking-[0.08em] hover:bg-primary hover:text-white focus-visible:outline-2 focus-visible:outline-offset-3 focus-visible:outline-ink"
          @click="clear"
        >
          Effacer les filtres
        </button>
        <button
          type="submit"
          class="inline-flex min-h-11 items-center justify-center border-2 border-ink bg-ink px-4 py-[0.65rem] font-mono text-[0.68rem] font-black uppercase tracking-[0.08em] text-white hover:bg-primary focus-visible:outline-2 focus-visible:outline-offset-3 focus-visible:outline-ink"
        >
          Appliquer
        </button>
      </footer>
    </form>
  </dialog>
</template>

<script setup lang="ts">
import { ChevronDown, Search } from '@lucide/vue'
import type {
  AdminUpcomingMoviesSummary,
  UpcomingReviewGroup,
} from '~/types/api'
import { formatCount } from '~/utils/adminTmdbReview'
import {
  upcomingReviewGroups,
  upcomingReviewReasonLabels,
  upcomingReviewReasons,
  type UpcomingReviewRouteState,
} from '~/utils/adminUpcomingMovies'

type Criteria = Pick<UpcomingReviewRouteState, 'group' | 'short' | 'reason'>

const props = defineProps<{
  criteria: Criteria
  summary: AdminUpcomingMoviesSummary | null
}>()
const search = defineModel<string>('search', { required: true })
const emit = defineEmits<{ change: [criteria: Partial<Criteria>] }>()
const searchField = useTemplateRef<HTMLInputElement>('searchField')
/** Selecting the last search lets the next one replace it. */
defineExpose({
  focus: () => {
    searchField.value?.focus()
    searchField.value?.select()
  },
})

const groups = computed(() => {
  const counts = props.summary?.groups
  return [
    {
      value: null,
      label: 'Toutes',
      count: counts
        ? Object.values(counts).reduce((sum, count) => sum + count, 0)
        : null,
    },
    ...upcomingReviewGroups
      // Almost every film has a date.
      .filter(
        ({ value }) =>
          value !== 'undated' ||
          !!counts?.undated ||
          props.criteria.group === 'undated',
      )
      .map(({ value, label }) => ({
        value,
        label,
        count: counts?.[value] ?? null,
      })),
  ]
})

function choose(criteria: Partial<Criteria>, event: MouseEvent) {
  emit('change', criteria)
  // Chosen with the pointer: the next key is for the list, not this button.
  if (event.detail && event.currentTarget instanceof HTMLElement)
    event.currentTarget.blur()
}

function chooseGroup(group: UpcomingReviewGroup | null, event: MouseEvent) {
  choose({ group }, event)
}

function chooseReason(event: Event) {
  if (!(event.target instanceof HTMLSelectElement)) return
  const value = event.target.value
  emit('change', {
    reason: upcomingReviewReasons.find((reason) => reason === value) ?? null,
  })
}

const option =
  'min-h-11 shrink-0 cursor-pointer px-3 lg:px-2 min-[100rem]:px-3 whitespace-nowrap transition-colors hover:bg-highlight/40 focus-visible:ring-inset focus-visible:ring-offset-0 aria-pressed:bg-highlight lg:min-h-9'
</script>

<template>
  <div
    class="flex flex-wrap items-center gap-2 border-b-2 border-ink px-4 py-2.5 lg:gap-2 lg:px-6 min-[100rem]:gap-3"
  >
    <div class="relative w-full lg:w-[210px] min-[100rem]:w-[300px]">
      <label for="review-search" class="sr-only">Titre ou ID TMDB</label>
      <Search
        :size="16"
        class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted"
        aria-hidden="true"
      />
      <input
        id="review-search"
        ref="searchField"
        v-model="search"
        type="search"
        maxlength="1024"
        autocomplete="off"
        placeholder="Titre ou ID TMDB"
        class="editorial-field pl-9 lg:min-h-10"
      >
    </div>
    <div
      class="flex items-center gap-2 font-mono text-xs font-bold max-lg:-mx-4 max-lg:w-screen max-lg:overflow-x-auto max-lg:px-4 max-lg:[scrollbar-width:none] lg:flex-wrap min-[100rem]:gap-3"
    >
      <div
        role="group"
        aria-label="Groupe"
        class="flex shrink-0 divide-x-2 divide-ink border-2 border-ink bg-surface"
      >
        <button
          v-for="group in groups"
          :key="group.value ?? 'all'"
          type="button"
          :aria-pressed="criteria.group === group.value"
          :class="option"
          @click="chooseGroup(group.value, $event)"
        >
          {{ group.label }}
          <template v-if="group.count !== null">
            {{ formatCount(group.count) }}</template
          >
        </button>
      </div>
      <button
        type="button"
        :aria-pressed="criteria.short"
        class="border-2 border-ink bg-surface lg:h-10"
        :class="option"
        @click="choose({ short: !criteria.short }, $event)"
      >
        Moins d’1 h
        <template v-if="summary">{{ formatCount(summary.short) }}</template>
      </button>
      <div class="relative shrink-0">
        <label for="review-signal" class="sr-only">Signal</label>
        <select
          id="review-signal"
          :value="criteria.reason ?? ''"
          class="min-h-11 max-w-60 cursor-pointer appearance-none border-2 border-ink pr-8 pl-3 lg:min-h-10"
          :class="criteria.reason ? 'bg-highlight' : 'w-[92px] bg-surface'"
          @change="chooseReason"
        >
          <option value="">Signal</option>
          <option
            v-for="reason in upcomingReviewReasons"
            :key="reason"
            :value="reason"
          >
            {{ upcomingReviewReasonLabels[reason] }}
            {{ summary ? ` (${formatCount(summary.reasons[reason])})` : '' }}
          </option>
        </select>
        <ChevronDown
          :size="14"
          class="pointer-events-none absolute top-1/2 right-2.5 -translate-y-1/2"
          aria-hidden="true"
        />
      </div>
    </div>
  </div>
</template>

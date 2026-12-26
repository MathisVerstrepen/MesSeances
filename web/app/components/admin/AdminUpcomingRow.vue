<script setup lang="ts">
import { AlertTriangle } from '@lucide/vue'
import type { UpcomingReviewEntry } from '~/composables/useAdminUpcomingMovies'
import { isShortFilm } from '~/utils/adminUpcomingMovies'
import { reviewRuntime } from '~/utils/adminTmdbReview'
import {
  filmPeople,
  rowScreenings,
  shortDate,
  upcomingRowColumns,
} from '~/utils/adminUpcomingView'

const props = defineProps<{
  entry: UpcomingReviewEntry
  current: boolean
  checked: boolean
  disabled: boolean
  today: string
}>()
const emit = defineEmits<{
  open: []
  check: []
  choose: [choice: 'approved' | 'excluded']
}>()

const movie = computed(() => props.entry.movie)
const screenings = computed(() => rowScreenings(movie.value))
const alert = computed(() => {
  if (props.entry.state === 'conflict') return 'Modifié depuis l’affichage'
  return props.entry.state === 'failed' ? 'Non enregistré' : ''
})
const done = computed(
  () => !alert.value && props.entry.decision !== props.entry.counted,
)
</script>

<template>
  <div
    role="row"
    data-upcoming-row
    :aria-current="current ? 'true' : undefined"
    :aria-label="movie.title"
    class="h-12 cursor-pointer scroll-mt-14 border-b border-zinc-300 text-[13px]"
    :class="[
      upcomingRowColumns,
      alert
        ? 'bg-primary-soft'
        : current || checked
          ? 'bg-[#e3eae1]'
          : done
            ? 'bg-canvas'
            : 'bg-surface hover:bg-highlight/15',
      current ? 'shadow-[inset_6px_0_0_#27272a]' : '',
    ]"
    @click="emit('open')"
  >
    <span role="cell" class="flex" @click.stop>
      <label class="-m-3 flex cursor-pointer p-3">
        <span class="sr-only">Sélectionner {{ movie.title }}</span>
        <AdminTmdbCheck
          type="checkbox"
          :checked="checked"
          @change="emit('check')"
        />
      </label>
    </span>
    <span role="cell">
      <AdminTmdbPoster
        :src="movie.poster_url"
        sizes="28px"
        :icon-size="11"
        class="h-10 w-7 border"
        :class="done ? 'opacity-50' : ''"
      />
    </span>
    <span role="cell" class="min-w-0">
      <button
        type="button"
        data-upcoming-title
        class="block max-w-full cursor-pointer truncate text-left text-[13.5px] leading-[18px]"
        :class="done ? 'font-medium text-zinc-600' : 'font-bold text-ink'"
        :title="movie.title"
        @click.stop="emit('open')"
      >
        {{ movie.title }}
      </button>
      <span
        v-if="alert"
        class="flex items-center gap-1 truncate text-xs leading-4 font-bold text-primary xl:hidden"
      >
        <AlertTriangle :size="12" class="shrink-0" aria-hidden="true" />
        {{ alert }}
      </span>
      <span
        class="block truncate text-xs leading-4 text-zinc-600"
        :class="alert ? 'max-xl:hidden' : ''"
        >{{
          filmPeople(movie)
        }}</span
      >
    </span>
    <span role="cell" class="text-right whitespace-nowrap tabular-nums">
      <span
        :class="isShortFilm(movie) ? 'bg-[#ffcf3f] px-1 py-0.5 font-bold' : ''"
        >{{
          reviewRuntime(movie.runtime_minutes)
        }}</span
      >
    </span>
    <span role="cell" class="text-right font-bold whitespace-nowrap">
      <time
        v-if="movie.french_release_date"
        :datetime="movie.french_release_date"
        >{{
          shortDate(movie.french_release_date, today)
        }}</time
      >
      <template v-else>—</template>
    </span>
    <span role="cell" class="min-w-0 pl-2 max-xl:hidden">
      <span
        v-if="alert"
        class="flex items-center gap-1 text-xs leading-[18px] font-bold text-primary"
      >
        <AlertTriangle :size="13" aria-hidden="true" />
        {{ alert }}
      </span>
      <AdminUpcomingReleases
        :movie="movie"
        :today="today"
        :class="alert ? 'line-clamp-1!' : ''"
      />
    </span>
    <span role="cell" class="text-xs leading-4 whitespace-nowrap max-xl:pl-2">
      <template v-if="screenings">
        <span class="block"
          ><b>{{ screenings.count }}</b>
          · {{ screenings.theaters }}</span
        >
        <span class="block text-zinc-600">{{ screenings.rest }}</span>
      </template>
      <span v-else class="text-zinc-600">Aucune</span>
    </span>
    <span role="cell" @click.stop>
      <AdminUpcomingChoice
        :title="movie.title"
        :decision="entry.decision"
        :disabled="disabled"
        @choose="emit('choose', $event)"
      />
    </span>
  </div>
</template>

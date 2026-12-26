<script setup lang="ts">
import { AlertTriangle, Check, ChevronRight, X } from '@lucide/vue'
import type { UpcomingReviewEntry } from '~/composables/useAdminUpcomingMovies'
import { isShortFilm } from '~/utils/adminUpcomingMovies'
import { reviewRuntime } from '~/utils/adminTmdbReview'
import { cardFacts, filmPeople } from '~/utils/adminUpcomingView'

// Film of the list on a narrow screen: it opens in place of the list.
const props = defineProps<{ entry: UpcomingReviewEntry; today: string }>()
const emit = defineEmits<{ open: [] }>()

const movie = computed(() => props.entry.movie)
const conflict = computed(() => props.entry.state === 'conflict')
const failed = computed(() => props.entry.state === 'failed')
const done = computed(
  () =>
    props.entry.decision !== props.entry.counted &&
    !conflict.value &&
    !failed.value,
)
</script>

<template>
  <button
    type="button"
    class="grid h-[76px] w-full cursor-pointer grid-cols-[42px_minmax(0,1fr)_auto] items-center gap-3.5 border-b border-zinc-300 px-4 text-left focus-visible:ring-inset focus-visible:ring-offset-0"
    :class="
      conflict || failed ? 'bg-primary-soft' : done ? 'bg-canvas' : 'bg-surface'
    "
    @click="emit('open')"
  >
    <AdminTmdbPoster
      :src="movie.poster_url"
      sizes="42px"
      :icon-size="13"
      class="h-[62px] w-[42px] border"
      :class="done ? 'opacity-50' : ''"
    />
    <span class="min-w-0">
      <span
        class="block truncate text-sm leading-[19px]"
        :class="done ? 'font-medium text-zinc-600' : 'font-bold'"
        >{{
          movie.title
        }}</span
      >
      <span class="block truncate text-xs leading-4 text-zinc-600">{{
        filmPeople(movie)
      }}</span>
      <span
        v-if="conflict || failed"
        class="flex items-center gap-1 text-xs leading-5 font-bold text-primary"
      >
        <AlertTriangle :size="13" aria-hidden="true" />
        {{ conflict ? 'Modifié depuis l’affichage' : 'Non enregistré' }}
      </span>
      <span v-else class="block truncate text-xs leading-5">
        <span
          v-if="movie.runtime_minutes"
          :class="
            isShortFilm(movie) ? 'bg-[#ffcf3f] px-1 py-0.5 font-bold' : ''
          "
          >{{
            reviewRuntime(movie.runtime_minutes)
          }}</span
        >{{ movie.runtime_minutes ? ' · ' : '' }}{{ cardFacts(movie, today) }}
      </span>
    </span>
    <span class="flex items-center gap-1.5 font-mono text-[11.5px] font-bold">
      <span
        v-if="entry.decision === 'approved'"
        class="inline-flex items-center gap-1 bg-highlight px-1.5 py-0.5"
        ><Check :size="12" aria-hidden="true" />Gardé</span
      >
      <span
        v-else-if="entry.decision === 'excluded'"
        class="inline-flex items-center gap-1 bg-primary px-1.5 py-0.5 text-white"
        ><X :size="12" aria-hidden="true" />Exclu</span
      >
      <ChevronRight :size="18" aria-hidden="true" />
    </span>
  </button>
</template>

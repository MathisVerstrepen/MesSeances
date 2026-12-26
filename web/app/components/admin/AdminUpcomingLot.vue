<script setup lang="ts">
import { X } from '@lucide/vue'
import type { UpcomingReviewEntry } from '~/composables/useAdminUpcomingMovies'
import { countLabel, reviewRuntime } from '~/utils/adminTmdbReview'
import { lotSiteEffects, shortDate } from '~/utils/adminUpcomingView'

// Checked films, to look over before deciding them together.
const props = defineProps<{
  entries: readonly UpcomingReviewEntry[]
  today: string
}>()
const emit = defineEmits<{ remove: [id: number] }>()

const effects = computed(() =>
  lotSiteEffects(
    props.entries.map((entry) => entry.movie),
    props.today,
  ),
)
</script>

<template>
  <section
    class="px-4 py-3.5 min-[100rem]:px-5 min-[100rem]:py-[18px]"
    aria-labelledby="upcoming-lot-title"
  >
    <h2
      id="upcoming-lot-title"
      class="editorial-heading mb-3 text-[23px] tracking-[-0.05em]"
    >
      {{ countLabel(entries.length, 'film') }}
      {{ entries.length > 1 ? 'sélectionnés' : 'sélectionné' }}
    </h2>
    <ul class="mb-3.5 border-t border-zinc-300">
      <li
        v-for="{ movie } in entries"
        :key="movie.tmdb_id"
        class="grid h-[45px] grid-cols-[26px_minmax(0,1fr)_32px] items-center gap-3 border-b border-zinc-300 last:border-b-0"
      >
        <AdminTmdbPoster
          :src="movie.poster_url"
          sizes="26px"
          :icon-size="11"
          class="h-9 w-[26px] border"
        />
        <span class="min-w-0">
          <span class="block truncate text-[13px] leading-[17px] font-bold">{{
            movie.title
          }}</span>
          <span class="block truncate text-xs leading-4 text-zinc-600">{{
            [
              movie.runtime_minutes ? reviewRuntime(movie.runtime_minutes) : '',
              movie.french_release_date
                ? shortDate(movie.french_release_date, today)
                : 'sans date',
            ]
              .filter(Boolean)
              .join(' · ')
          }}</span>
        </span>
        <button
          type="button"
          class="flex size-8 cursor-pointer items-center justify-center hover:text-primary"
          :aria-label="`Retirer ${movie.title} de la sélection`"
          @click="emit('remove', movie.tmdb_id)"
        >
          <X :size="15" aria-hidden="true" />
        </button>
      </li>
    </ul>
    <AdminUpcomingEffects :effects="effects" kept="Gardés" excluded="Exclus" />
  </section>
</template>

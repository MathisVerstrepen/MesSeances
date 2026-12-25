<script setup lang="ts">
import { ExternalLink } from '@lucide/vue'
import {
  countLabel,
  formatScreening,
  screeningPlace,
  type CatalogTitle,
} from '~/utils/adminTmdbReview'

// Films of other cinemas already matched on TMDB under the same title.
defineProps<{ films: CatalogTitle[] }>()
const emit = defineEmits<{ compare: [film: CatalogTitle] }>()
</script>

<template>
  <section v-if="films.length" class="border-b-2 border-ink px-4 py-3.5">
    <h2 class="font-mono text-xs font-bold">Même titre dans le catalogue</h2>
    <ul class="mt-1 divide-y divide-zinc-300">
      <li
        v-for="film in films"
        :key="film.id"
        class="grid grid-cols-[36px_minmax(0,1fr)_auto] items-center gap-2.5 py-1.5 text-[13px]"
      >
        <AdminTmdbPoster :src="film.poster" sizes="36px" class="w-9 border" />
        <div class="min-w-0">
          <button
            type="button"
            class="block cursor-pointer text-left leading-tight font-bold [overflow-wrap:anywhere] hover:underline"
            @click="emit('compare', film)"
          >
            {{ film.title }}
          </button>
          <span class="block text-xs text-muted"
            >TMDB {{ film.id }} ·
            {{ countLabel(film.showtimeCount, 'séance') }}</span
          >
          <span v-if="film.nextShowtime" class="block text-xs text-muted"
            >{{ formatScreening(film.nextShowtime.start_time) }}
            ·
            {{ screeningPlace(film.nextShowtime) }}</span
          >
        </div>
        <a
          :href="film.detailUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="grid size-11 place-items-center text-accent lg:size-8"
          :aria-label="`Fiche TMDB de ${film.title} (nouvel onglet)`"
        >
          <ExternalLink :size="15" aria-hidden="true" />
        </a>
      </li>
    </ul>
  </section>
</template>

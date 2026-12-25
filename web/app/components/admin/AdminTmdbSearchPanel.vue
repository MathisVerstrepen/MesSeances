<script setup lang="ts">
import { ExternalLink, LoaderCircle, Search } from '@lucide/vue'
import type { AdminTmdbFilm } from '~/composables/useAdminTmdbFilm'
import type { AdminTMDBSearchItem } from '~/types/api'
import {
  activeSearchWords,
  searchWords,
  toggleSearchWord,
} from '~/utils/adminTmdbReview'

// Searches TMDB by title or ID, to compare other films with this one.
const props = defineProps<{
  film: AdminTmdbFilm
  title: string
  /** Offers the words of the title, for a film TMDB does not find by it. */
  byWords: boolean
}>()
const emit = defineEmits<{ compare: [item: AdminTMDBSearchItem] }>()

const input = useTemplateRef<HTMLInputElement>('input')
const inputId = useId()
const film = computed(() => props.film.film.value)
const shown = computed(
  () => new Set(props.film.columns.value.map((column) => column.id)),
)
const words = computed(() => (props.byWords ? searchWords(props.title) : []))
const activeWords = computed(() =>
  activeSearchWords(words.value, film.value?.query ?? ''),
)

function toggleWord(word: string) {
  if (!film.value) return
  const query = toggleSearchWord(words.value, film.value.query, word)
  film.value.query = query
  if (query) void props.film.search(query)
}

function submit() {
  void props.film.search()
}

defineExpose({
  focus: () => {
    input.value?.focus({ preventScroll: true })
    input.value?.select()
  },
})
</script>

<template>
  <section v-if="film" class="border-b-2 border-ink px-4 py-3.5">
    <h2 class="flex justify-between font-mono text-xs font-bold">
      <label :for="inputId">Recherche TMDB</label>
      <span v-if="film.state === 'ready'" class="text-muted">{{
        film.results.length
      }}</span>
    </h2>
    <form class="mt-2.5 flex gap-2" role="search" @submit.prevent="submit">
      <input
        :id="inputId"
        ref="input"
        v-model="film.query"
        type="search"
        maxlength="200"
        autocomplete="off"
        placeholder="Titre ou identifiant"
        class="editorial-field lg:min-h-10"
      >
      <button
        type="submit"
        class="editorial-button-outline w-11 shrink-0 px-0 lg:min-h-10 lg:w-10"
        aria-label="Rechercher sur TMDB"
        :disabled="!film.query.trim()"
      >
        <LoaderCircle
          v-if="film.state === 'loading'"
          :size="16"
          class="motion-safe:animate-spin"
          aria-hidden="true"
        />
        <Search v-else :size="16" aria-hidden="true" />
      </button>
    </form>
    <div
      v-if="words.length > 1"
      role="group"
      aria-label="Mots du titre"
      class="mt-2 flex flex-wrap gap-1.5"
    >
      <button
        v-for="word in words"
        :key="word"
        type="button"
        :aria-pressed="activeWords.has(word)"
        class="min-h-11 cursor-pointer border-2 border-ink bg-surface px-2.5 font-mono text-[11.5px] font-bold transition-colors hover:bg-highlight/40 aria-pressed:bg-highlight lg:min-h-8"
        @click="toggleWord(word)"
      >
        {{ word }}
      </button>
    </div>

    <p v-if="film.state === 'error'" class="mt-3 text-primary" role="alert">
      {{ film.error }}
    </p>
    <p
      v-else-if="film.state === 'ready' && !film.results.length"
      class="mt-3 text-sm text-muted"
      role="status"
    >
      Aucun film pour « {{ film.searched }} »
    </p>
    <div
      v-if="film.state === 'loading' && !film.results.length"
      class="mt-2"
      role="status"
    >
      <span class="sr-only">Recherche en cours…</span>
      <div
        v-for="index in 4"
        :key="index"
        class="flex h-[66px] items-center gap-2.5"
        aria-hidden="true"
      >
        <span class="skeleton h-[54px] w-9" />
        <span class="skeleton h-4 flex-1" />
      </div>
    </div>
    <ul
      v-else
      class="mt-2 divide-y divide-zinc-300"
      :class="film.state === 'loading' ? 'opacity-60' : ''"
    >
      <li
        v-for="item in film.results"
        :key="item.id"
        class="grid grid-cols-[36px_minmax(0,1fr)_auto] items-center gap-2.5 py-1.5 text-[13px]"
      >
        <AdminTmdbPoster
          :src="item.poster_url"
          sizes="36px"
          class="w-9 border"
        />
        <div class="min-w-0">
          <strong class="block leading-tight [overflow-wrap:anywhere]">{{
            item.title
          }}</strong>
          <span class="text-xs text-muted">
            {{ item.release_date?.slice(0, 4) || 'Date inconnue' }}
            ·
            <a
              :href="item.detail_url"
              target="_blank"
              rel="noopener noreferrer"
              class="hover:text-accent hover:underline"
              ><span class="sr-only">Fiche TMDB</span> {{ item.id
              }}<ExternalLink
                :size="11"
                class="ml-0.5 inline align-[-1px]"
                aria-hidden="true"
              /><span class="sr-only"> (nouvel onglet)</span></a
            >
          </span>
        </div>
        <span
          v-if="shown.has(item.id)"
          class="font-mono text-xs font-bold text-muted"
          >Affiché</span
        >
        <button
          v-else
          type="button"
          class="editorial-button-outline px-2.5 lg:min-h-[34px] lg:py-1"
          @click="emit('compare', item)"
        >
          Comparer
          <span class="sr-only">{{ item.title }}</span>
        </button>
      </li>
    </ul>
  </section>
</template>

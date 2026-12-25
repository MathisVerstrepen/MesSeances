<script setup lang="ts">
import { ChevronLeft, ChevronRight, Search, X } from '@lucide/vue'
import type { AdminPendingMatch } from '~/types/api'
import {
  reviewRuntime,
  formatCount,
  providerLabel,
  reviewSourceKey,
  type ReviewListRow,
  type ReviewShortcut,
} from '~/utils/adminTmdbReview'

// Films matched on TMDB: checked, corrected, or marked « Non-TMDB ».
const props = defineProps<{ search: string; page: number }>()
const emit = defineEmits<{ search: [value: string]; page: [page: number] }>()

const review = useAdminTmdbReview()
const { matched, matchedCount, queue, locked, detailOpen, sideOpen } = review
const wide = useMinWidth(1024)

function row(match: AdminPendingMatch): ReviewListRow {
  return {
    key: reviewSourceKey(match),
    title: match.source_title,
    meta: `${providerLabel(match.source_provider)} · ${reviewRuntime(match.source_runtime_minutes)}`,
    badge: match.current_match ? String(match.current_match.id) : '',
    poster: match.source_poster_url,
  }
}

const sections = computed(() => [
  { key: 'matched', label: '', rows: matched.items.value.map(row) },
])
const keys = computed(() => matched.items.value.map(reviewSourceKey))
const cursor = useAdminTmdbCursor('matched', keys)
const match = computed(
  () =>
    matched.items.value.find(
      (item) => reviewSourceKey(item) === cursor.current.value,
    ) ?? null,
)
const film = useAdminTmdbFilm(match)
const busy = computed(
  () =>
    locked.value ||
    (!!match.value && queue.jobByKey.value.has(reviewSourceKey(match.value))),
)

const pages = computed(() =>
  Math.max(1, Math.ceil((matchedCount.value ?? 0) / MATCHED_PAGE_SIZE)),
)
const range = computed(() => {
  const count = matched.items.value.length
  if (!count) return `0 / ${formatCount(matchedCount.value ?? 0)}`
  const first = (props.page - 1) * MATCHED_PAGE_SIZE + 1
  return `${formatCount(first)}–${formatCount(first + count - 1)} / ${formatCount(matchedCount.value ?? 0)}`
})

const unmatching = ref(false)
const question = computed(() => {
  if (!match.value) return ''
  if (unmatching.value)
    return `Marquer « ${match.value.source_title} » Non-TMDB ?`
  return film.selected.value && match.value.current_match && !busy.value
    ? `Remplacer ${match.value.current_match.id} par ${film.selected.value.id} ?`
    : ''
})

watch(cursor.current, () => {
  unmatching.value = false
})

function open(key: string) {
  cursor.current.value = key
  sideOpen.value = false
  detailOpen.value = true
}

function cancel() {
  if (unmatching.value) unmatching.value = false
  else if (film.film.value) film.film.value.selectedId = null
}

function askUnmatch() {
  if (match.value && !busy.value) unmatching.value = true
}

function confirm() {
  if (!match.value || busy.value) return
  if (unmatching.value) {
    unmatching.value = false
    if (review.unmatch(match.value)) cursor.advance()
    return
  }
  const replacement = film.selected.value
  if (replacement && review.correct(match.value, replacement.id)) cancel()
}

const panel = useTemplateRef<{ focus: () => void }>('panel')

async function openSide() {
  showSidePanel(sideOpen)
  await nextTick()
  panel.value?.focus()
}

useAdminTmdbShortcuts((shortcut: ReviewShortcut) => {
  switch (shortcut.type) {
    case 'previous':
      return cursor.move(-1)
    case 'next':
      return cursor.move(1)
    case 'candidate': {
      const column = film.columns.value[shortcut.index]
      return column ? film.select(column.id) : false
    }
    case 'confirm':
      return question.value ? confirm() : false
    case 'reject':
      return askUnmatch()
    case 'search':
      return void openSide()
    case 'escape':
      if (unmatching.value) unmatching.value = false
      else if (sideOpen.value) sideOpen.value = false
      else if (leaveSearchField()) return
      else if (question.value) cancel()
      else return false
      return
    default:
      return false
  }
})
</script>

<template>
  <AdminTmdbWorkspace side-label="Recherche TMDB">
    <template #list>
      <AdminTmdbList
        :search="search"
        :sections="sections"
        :current="cursor.current.value"
        search-label="Titre, source ou identifiant TMDB"
        :loading="matched.pending.value"
        :error="matched.error.value"
        :empty-text="search ? 'Aucun film trouvé' : 'Aucun film associé'"
        @update:search="emit('search', $event)"
        @open="open"
        @retry="matched.refresh()"
      >
        <template #position>
          <span class="tabular-nums">{{ range }}</span>
        </template>
        <template #pages>
          <span class="flex gap-1.5">
            <button
              type="button"
              class="editorial-button-outline size-11 p-0 lg:min-h-[34px] lg:h-[34px] lg:w-10"
              aria-label="Page précédente"
              :disabled="page <= 1"
              @click="emit('page', page - 1)"
            >
              <ChevronLeft :size="16" aria-hidden="true" />
            </button>
            <button
              type="button"
              class="editorial-button-outline size-11 p-0 lg:min-h-[34px] lg:h-[34px] lg:w-10"
              aria-label="Page suivante"
              :disabled="page >= pages"
              @click="emit('page', page + 1)"
            >
              <ChevronRight :size="16" aria-hidden="true" />
            </button>
          </span>
        </template>
      </AdminTmdbList>
    </template>

    <template v-if="match">
      <AdminTmdbDetailBar
        :position="cursor.position.value"
        :total="keys.length"
        @back="detailOpen = false"
        @move="cursor.move"
      />
      <AdminTmdbFilmHeader :match="match" />
      <AdminTmdbComparison
        :key="reviewSourceKey(match)"
        :match="match"
        :columns="film.columns.value"
        :selected-id="film.selected.value?.id ?? null"
        :wide="wide"
        :disabled="busy"
        replacing
        @select="film.select"
        @confirm="film.select"
        @reload="film.loadDetails([$event])"
      />
      <AdminTmdbActionBar
        :question="question"
        :danger="unmatching"
        @confirm="confirm"
        @cancel="cancel"
      >
        <template v-if="!unmatching" #aside>
          <button
            type="button"
            class="editorial-button-danger ml-auto whitespace-nowrap max-lg:hidden"
            @click="askUnmatch"
          >
            <X :size="14" aria-hidden="true" />
            Marquer Non-TMDB
            <AdminTmdbKey label="N" />
          </button>
        </template>
        <button
          type="button"
          class="editorial-button-outline whitespace-nowrap max-lg:px-2 min-[100rem]:hidden"
          @click="openSide"
        >
          <Search :size="16" aria-hidden="true" />
          Remplacer
          <AdminTmdbKey label="/" />
        </button>
        <button
          type="button"
          class="editorial-button-danger whitespace-nowrap max-lg:px-2 lg:ml-auto"
          :disabled="busy"
          @click="askUnmatch"
        >
          <X :size="14" aria-hidden="true" />
          Marquer Non-TMDB
          <AdminTmdbKey label="N" />
        </button>
      </AdminTmdbActionBar>
    </template>
    <AdminTmdbEmpty
      v-else-if="!matched.pending.value"
      text="Aucun film à comparer"
    />

    <template #side>
      <AdminTmdbSearchPanel
        v-if="match"
        ref="panel"
        :film="film"
        :title="match.source_title"
        :by-words="false"
        @compare="film.compare"
      />
    </template>
  </AdminTmdbWorkspace>
</template>

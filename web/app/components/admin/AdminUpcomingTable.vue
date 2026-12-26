<script setup lang="ts">
import type { UpcomingReviewEntry } from '~/composables/useAdminUpcomingMovies'
import type { AdminUpcomingMoviesSummary } from '~/types/api'
import { formatCount } from '~/utils/adminTmdbReview'
import { reviewSections, upcomingRowColumns } from '~/utils/adminUpcomingView'

// Films by group: a table to decide from, or a plain list on a narrow screen.
const props = defineProps<{
  rows: readonly UpcomingReviewEntry[]
  summary: AdminUpcomingMoviesSummary | null
  current: number | null
  checked: ReadonlySet<number>
  wide: boolean
  loading: boolean
  loaded: boolean
  disabled: boolean
  today: string
}>()
const emit = defineEmits<{
  open: [id: number]
  check: [ids: number[], checked: boolean]
  choose: [id: number, choice: 'approved' | 'excluded']
}>()

const list = useTemplateRef<HTMLElement>('list')
const sections = computed(() => reviewSections(props.rows))
const everyId = computed(() => props.rows.map((row) => row.movie.tmdb_id))

function idsOf(rows: readonly UpcomingReviewEntry[]) {
  return rows.map((row) => row.movie.tmdb_id)
}

function allChecked(ids: readonly number[]) {
  return ids.length > 0 && ids.every((id) => props.checked.has(id))
}

function toggle(ids: number[]) {
  emit('check', ids, !allChecked(ids))
}

/** Keeps the current film in sight without moving the page itself. */
function reveal() {
  const container = list.value
  const row = container?.querySelector<HTMLElement>(
    '[data-upcoming-row][aria-current="true"]',
  )
  if (!container || !row || container.scrollHeight <= container.clientHeight)
    return
  const box = container.getBoundingClientRect()
  const { top, bottom } = row.getBoundingClientRect()
  // The header of the table and the title of the group stay above the row.
  const header = 56
  if (top < box.top + header) container.scrollTop -= box.top + header - top
  else if (bottom > box.bottom) container.scrollTop += bottom - box.bottom
}

watch(() => props.current, reveal, { flush: 'post' })
</script>

<template>
  <div
    ref="list"
    class="relative lg:min-h-0 lg:flex-1 lg:overflow-x-hidden lg:overflow-y-auto lg:overscroll-contain"
    :aria-busy="loading"
  >
    <div v-if="!loaded && loading" role="status">
      <span class="sr-only">Chargement des sorties…</span>
      <div
        v-for="index in 14"
        :key="index"
        class="flex h-[76px] items-center gap-3 border-b border-line px-4 lg:h-12 lg:px-6"
        aria-hidden="true"
      >
        <span class="skeleton h-[62px] w-[42px] lg:h-10 lg:w-7" />
        <span class="skeleton h-4 flex-1" />
      </div>
    </div>
    <slot v-else-if="!rows.length" />
    <div
      v-else-if="wide"
      role="table"
      aria-label="Sorties"
      :class="loading ? 'opacity-60' : ''"
    >
      <div role="rowgroup" class="sticky top-0 z-10">
        <div
          role="row"
          class="h-7 border-b-2 border-ink bg-highlight font-mono text-[11px] font-bold"
          :class="upcomingRowColumns"
        >
          <span role="columnheader" class="flex">
            <AdminTmdbCheck
              type="checkbox"
              aria-label="Tout sélectionner"
              :checked="allChecked(everyId)"
              @change="toggle(everyId)"
            />
          </span>
          <span role="columnheader"><span class="sr-only">Affiche</span></span>
          <span role="columnheader">Film</span>
          <span role="columnheader" class="text-right">Durée</span>
          <span role="columnheader" class="text-right">Sortie</span>
          <span role="columnheader" class="pl-2 max-xl:hidden"
            >Dates françaises</span
          >
          <span role="columnheader" class="max-xl:pl-2">Séances</span>
          <span role="columnheader">Décision</span>
        </div>
      </div>
      <div
        v-for="section in sections"
        :key="section.group"
        role="rowgroup"
        :aria-label="section.label"
      >
        <div
          role="row"
          class="flex h-[27px] items-center border-b border-ink bg-subtle pr-4 pl-6 font-mono text-xs font-bold min-[100rem]:pr-6"
        >
          <span role="cell" class="flex flex-1 items-center gap-3">
            <AdminTmdbCheck
              type="checkbox"
              :aria-label="`Sélectionner « ${section.label} »`"
              :checked="allChecked(idsOf(section.rows))"
              @change="toggle(idsOf(section.rows))"
            />
            <span class="flex-1">{{ section.label }}</span>
            <span>{{
              formatCount(summary?.groups[section.group] ?? section.rows.length)
            }}</span>
          </span>
        </div>
        <AdminUpcomingRow
          v-for="row in section.rows"
          :key="row.movie.tmdb_id"
          :entry="row"
          :current="row.movie.tmdb_id === current"
          :checked="checked.has(row.movie.tmdb_id)"
          :disabled="disabled"
          :today="today"
          @open="emit('open', row.movie.tmdb_id)"
          @check="toggle([row.movie.tmdb_id])"
          @choose="emit('choose', row.movie.tmdb_id, $event)"
        />
      </div>
    </div>
    <div v-else :class="loading ? 'opacity-60' : ''">
      <section
        v-for="section in sections"
        :key="section.group"
        :aria-label="section.label"
      >
        <h2
          class="flex justify-between border-b border-ink bg-subtle px-4 py-1 font-mono text-xs font-bold"
        >
          <span>{{ section.label }}</span>
          <span>{{
            formatCount(summary?.groups[section.group] ?? section.rows.length)
          }}</span>
        </h2>
        <ul>
          <li v-for="row in section.rows" :key="row.movie.tmdb_id">
            <AdminUpcomingCard
              :entry="row"
              :today="today"
              @open="emit('open', row.movie.tmdb_id)"
            />
          </li>
        </ul>
      </section>
    </div>
  </div>
</template>

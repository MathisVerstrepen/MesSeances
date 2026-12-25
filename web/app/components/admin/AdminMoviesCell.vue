<script setup lang="ts">
import type { ICellRendererParams } from 'ag-grid-community'
import type { AdminMovieField, AdminMovieItem } from '~/types/api'
import type { AdminMovieDrafts } from '~/composables/useAdminMovieDrafts'
import {
  adminMovieFieldLabels,
  adminMovieFieldValue,
  adminMovieMark,
  adminMovieMissingFields,
  formatAdminMovieValue,
} from '~/utils/adminMovies'

export type AdminMoviesCellKind = 'poster' | 'state' | 'missing' | 'summary'

const props = defineProps<{
  params: ICellRendererParams<AdminMovieItem> & {
    kind?: AdminMoviesCellKind
    field?: AdminMovieField
    context: { drafts: AdminMovieDrafts; isCurrent: (id: string) => boolean }
  }
}>()

const numberFormatter = new Intl.NumberFormat('fr-FR')
const drafts = computed(() => props.params.context.drafts)
// Drafts are reactive: the cell follows them without a grid refresh.
const item = computed(() =>
  props.params.data
    ? (drafts.value.items.get(props.params.data.id) ?? props.params.data)
    : undefined,
)
const draft = computed(() =>
  item.value ? drafts.value.drafts.get(item.value.id) : undefined,
)
const mark = computed(() => {
  if (!item.value) return 'auto'
  const { id } = item.value
  return drafts.value.errors.has(id) || drafts.value.conflicts.has(id)
    ? 'error'
    : adminMovieMark(item.value, draft.value)
})
const posterUrl = computed(() => {
  if (!item.value) return null
  const value = adminMovieFieldValue(item.value, draft.value, 'poster_url')
  return value === null || Array.isArray(value) ? null : String(value)
})
const missing = computed(() =>
  item.value ? adminMovieMissingFields(item.value, draft.value) : [],
)
const text = computed(() =>
  item.value && props.params.field
    ? formatAdminMovieValue(
        props.params.field,
        adminMovieFieldValue(item.value, draft.value, props.params.field),
      )
    : '',
)
const current = computed(() =>
  Boolean(item.value && props.params.context.isCurrent(item.value.id)),
)
</script>

<template>
  <template v-if="item">
    <PosterImage
      v-if="params.kind === 'poster'"
      :src="posterUrl"
      alt=""
      sizes="32px"
      class="h-[37px] w-[25px] border border-ink bg-[#e8e6de] max-lg:h-12 max-lg:w-8"
      image-class="size-full object-cover"
      fallback-class="text-muted"
      fallback-variant="icon-only"
      :fallback-icon-size="14"
      :title="posterUrl ? undefined : 'Sans affiche'"
    />
    <AdminMovieMark v-else-if="params.kind === 'state'" :mark="mark" />
    <span
      v-else-if="params.kind === 'missing'"
      class="font-mono text-[11px] font-bold text-primary"
      :title="missing.map(({ field }) => adminMovieFieldLabels[field]).join(', ')"
      >{{
        missing.map(({ short }) => short).join(' ')
      }}</span
    >
    <span
      v-else-if="params.kind === 'summary'"
      class="flex w-full flex-col items-end gap-1.5 font-mono text-[11px] font-bold leading-none tabular-nums"
      ><span
        ><span class="sr-only">Séances à venir : </span>
        {{ numberFormatter.format(item.showtime_count) }}</span
      ><AdminMovieMark :mark="mark" /></span
    >
    <span
      v-else-if="params.field === 'title'"
      class="min-w-0 truncate max-lg:line-clamp-2 max-lg:whitespace-normal max-lg:text-sm max-lg:leading-snug"
      :class="current ? 'lg:font-bold' : ''"
      :title="text"
      >{{ text
      }}<span v-if="current" class="sr-only max-lg:hidden"
        >, fiche ouverte</span
      ></span
    >
    <span
      v-else-if="text"
      class="min-w-0 truncate"
      :title="params.field === 'genres' ? text : undefined"
      >{{
        text
      }}</span
    >
    <span v-else class="font-mono text-[11px] font-bold text-primary"
      >Vide</span
    >
  </template>
</template>

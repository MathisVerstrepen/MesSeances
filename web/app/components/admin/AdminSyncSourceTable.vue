<script setup lang="ts">
import type { AdminSyncSourceRow } from '~/utils/adminSyncSources'
import { adminSyncSourceSeparators } from '~/utils/adminSyncSources'

const props = defineProps<{
  rows: readonly AdminSyncSourceRow[]
  /** The « À activer » list has columns of its own. */
  adding: boolean
  cities: ReadonlyMap<string, AdminSyncSourceRow[]>
  showtimes: Readonly<Record<string, number[]>> | null
  today: string
  checked: ReadonlySet<string>
  currentId: string | null
  searching: boolean
}>()
const emit = defineEmits<{
  open: [row: AdminSyncSourceRow]
  check: [row: AdminSyncSourceRow]
  checkAll: [all: boolean]
  focused: [row: AdminSyncSourceRow]
}>()

const NO_NEIGHBOURS: readonly AdminSyncSourceRow[] = []
const NO_DAYS: readonly number[] = Array.from({ length: 28 }, () => 0)
const separators = computed(() =>
  props.searching || props.adding
    ? new Set<string>()
    : adminSyncSourceSeparators(props.rows),
)
const allChecked = computed(() => {
  const checkable = props.rows.filter((row) => row.state !== 'chain').length
  if (!props.checked.size) return false
  return props.checked.size === checkable || 'mixed'
})

function daysOf(row: AdminSyncSourceRow) {
  return props.showtimes ? (props.showtimes[row.id] ?? NO_DAYS) : undefined
}
</script>

<template>
  <div
    class="@container/sources min-w-0 flex-1 self-start border-2 border-ink bg-surface lg:max-h-full lg:overflow-y-auto"
  >
    <div
      role="grid"
      aria-label="Cinémas sources"
      aria-multiselectable="true"
      :class="
        adding
          ? '[--source-cols:32px_minmax(0,1fr)_minmax(0,146px)_124px_minmax(0,200px)_minmax(0,220px)] @min-[1340px]/sources:[--source-cols:34px_minmax(0,1fr)_210px_136px_290px_330px]'
          : '[--source-cols:32px_minmax(0,1fr)_146px_124px_196px_70px] @min-[920px]/sources:[--source-cols:32px_minmax(0,1fr)_146px_124px_196px_162px_70px] @min-[1340px]/sources:[--source-cols:34px_minmax(0,1fr)_220px_136px_212px_190px_82px_92px]'
      "
    >
      <div
        role="row"
        class="sticky top-0 z-2 hidden h-8 grid-cols-(--source-cols) items-center border-b-2 border-ink bg-highlight font-mono text-[11.5px] font-bold whitespace-nowrap @min-[680px]/sources:grid [&>*]:px-[9px]"
      >
        <span
          role="columnheader"
          class="grid h-full place-items-center px-0!"
          aria-label="Sélection"
        >
          <button
            type="button"
            role="checkbox"
            class="grid size-full place-items-center"
            :aria-checked="allChecked"
            aria-label="Tout sélectionner"
            @click="emit('checkAll', allChecked !== true)"
          >
            <AdminSyncSourceCheck :checked="allChecked" />
          </button>
        </span>
        <span role="columnheader">Cinéma</span>
        <span role="columnheader">Ville</span>
        <span role="columnheader">Connecteur</span>
        <template v-if="adding">
          <span role="columnheader">Site</span>
          <span role="columnheader" class="truncate"
            >Déjà publiés dans la ville</span
          >
        </template>
        <template v-else>
          <span
            role="columnheader"
            :aria-sort="searching ? undefined : 'ascending'"
            >État{{ searching ? '' : ' ↑' }}</span
          >
          <span
            role="columnheader"
            class="hidden @min-[920px]/sources:flex [&>*]:flex-1"
            aria-label="Séances par jour, 14 jours passés et 14 jours à venir"
          >
            <span aria-hidden="true">− 14 j</span>
            <span aria-hidden="true">+ 14 j</span>
          </span>
          <span role="columnheader" class="text-right">À venir</span>
          <span
            role="columnheader"
            class="hidden text-right @min-[1340px]/sources:block"
            >Jusqu’au</span
          >
        </template>
      </div>
      <AdminSyncSourceRow
        v-for="row in rows"
        :key="row.id"
        class="last:border-b-0"
        :row="row"
        :published="adding ? (cities.get(row.citySlug) ?? NO_NEIGHBOURS) : null"
        :days="daysOf(row)"
        :today="today"
        :checked="checked.has(row.id)"
        :current="row.id === currentId"
        :separated="separators.has(row.id)"
        @open="emit('open', row)"
        @check="emit('check', row)"
        @focused="emit('focused', row)"
      />
    </div>
    <p v-if="!rows.length" class="px-4 py-10 text-center text-sm text-muted">
      Aucun cinéma.
    </p>
  </div>
</template>

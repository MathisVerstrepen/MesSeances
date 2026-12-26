<script setup lang="ts">
import { Check, Minus } from '@lucide/vue'
import type { AdminTheaterPosition } from '~/types/api'
import {
  batchAction,
  locationTag,
  theaterAddress,
  theaterTown,
  type AdminLocationTag,
  type AdminLocationView,
} from '~/utils/adminTheaterLocations'

const props = defineProps<{
  rows: readonly AdminTheaterPosition[]
  view: AdminLocationView
  openId: string | null
  currentId: string | null
  checked: ReadonlySet<string>
  unsaved: ReadonlySet<string>
  saving: boolean
}>()
const emit = defineEmits<{
  open: [id: string]
  focused: [id: string]
  check: [id: string]
  checkAll: []
}>()

const batchable = computed(() => props.rows.filter(batchAction))
const checkedCount = computed(
  () =>
    batchable.value.filter((row) => props.checked.has(row.theater_id)).length,
)
const allChecked = computed(
  () => checkedCount.value > 0 && checkedCount.value === batchable.value.length,
)

const tones = {
  plain: 'text-ink',
  alert: 'text-primary',
  manual: 'text-accent',
} satisfies Record<AdminLocationTag['tone'], string>
const columns =
  'grid grid-cols-[minmax(0,1fr)_auto] lg:grid-cols-[34px_minmax(0,1fr)_74px_124px] xl:grid-cols-[34px_minmax(0,1.35fr)_minmax(0,1fr)_74px_124px] min-[100rem]:grid-cols-[38px_minmax(0,1fr)_minmax(0,1.3fr)_70px_128px]'
</script>

<template>
  <div
    role="grid"
    aria-label="Cinémas"
    :aria-rowcount="rows.length + 1"
    class="relative min-w-0 border-2 border-ink bg-surface text-[13px] shadow-[5px_5px_0_#27272a] lg:min-h-0 lg:overflow-y-auto lg:overscroll-contain"
  >
    <div
      role="row"
      class="sticky top-0 z-10 hidden h-[34px] items-center border-b-2 border-ink bg-highlight font-mono text-xs font-bold lg:grid"
      :class="columns"
    >
      <span role="columnheader" class="grid place-items-center">
        <button
          type="button"
          role="checkbox"
          class="grid size-[17px] place-items-center border-2 border-ink disabled:cursor-not-allowed disabled:opacity-40"
          :class="checkedCount ? 'bg-ink text-white' : 'bg-surface'"
          :aria-checked="allChecked ? true : checkedCount ? 'mixed' : false"
          aria-label="Tout sélectionner"
          :disabled="!batchable.length || saving"
          @click="emit('checkAll')"
        >
          <Check
            v-if="allChecked"
            :size="12"
            stroke-width="3"
            aria-hidden="true"
          />
          <Minus
            v-else-if="checkedCount"
            :size="12"
            stroke-width="3"
            aria-hidden="true"
          />
        </button>
      </span>
      <span role="columnheader" class="px-2">Cinéma</span>
      <span role="columnheader" class="hidden px-2 xl:block">Adresse</span>
      <span role="columnheader" class="px-2 text-right" aria-sort="descending"
        >Séances</span
      >
      <span role="columnheader" class="px-2">{{
        view === 'all' ? 'Position' : 'Motif'
      }}</span>
    </div>
    <div
      v-for="(row, index) in rows"
      :key="row.theater_id"
      v-memo="[row, view, row.theater_id === openId, row.theater_id === currentId, checked.has(row.theater_id), unsaved.has(row.theater_id), saving, index % 2]"
      role="row"
      :data-location-id="row.theater_id"
      :tabindex="row.theater_id === currentId ? 0 : -1"
      :aria-selected="row.theater_id === openId"
      class="min-h-14 scroll-mt-9 cursor-pointer items-center border-b border-line [contain-intrinsic-size:auto_31px] [content-visibility:auto] hover:bg-highlight/25 focus-visible:-outline-offset-2 focus-visible:outline-2 focus-visible:outline-accent focus-visible:ring-0 lg:h-[31px] lg:min-h-0"
      :class="[
        columns,
        row.theater_id === openId
          ? 'bg-highlight/55 font-bold outline-2 -outline-offset-2 outline-ink'
          : index % 2
            ? 'bg-canvas'
            : '',
      ]"
      @click="emit('open', row.theater_id)"
      @focus="emit('focused', row.theater_id)"
    >
      <span
        role="gridcell"
        class="hidden h-full place-items-center lg:grid"
        @click.stop
      >
        <AdminTmdbCheck
          type="checkbox"
          tabindex="-1"
          :aria-label="`Sélectionner ${row.name}`"
          :checked="checked.has(row.theater_id)"
          :disabled="!batchAction(row) || saving"
          @change="emit('check', row.theater_id)"
        />
      </span>
      <span role="gridcell" class="min-w-0 px-2.5 lg:px-2">
        <span class="block truncate max-lg:font-semibold" :title="row.name">
          {{ row.name }}
        </span>
        <span class="block truncate text-xs font-normal text-muted lg:hidden">{{
          theaterAddress(row)
        }}</span>
      </span>
      <span
        role="gridcell"
        class="hidden truncate px-2 font-normal text-muted xl:block"
        :title="theaterAddress(row)"
      >
        <span class="min-[100rem]:hidden">{{ theaterTown(row) }}</span>
        <span class="hidden min-[100rem]:inline">{{
          theaterAddress(row)
        }}</span>
      </span>
      <span
        role="gridcell"
        class="hidden px-2 text-right font-normal tabular-nums lg:block"
        >{{
          row.upcoming_showtimes
        }}</span
      >
      <span
        role="gridcell"
        class="max-w-36 truncate px-2 font-mono text-[11px] font-bold"
        :class="unsaved.has(row.theater_id) ? 'text-accent' : tones[locationTag(row, view).tone]"
        :title="unsaved.has(row.theater_id) ? 'Point choisi, non enregistré' : locationTag(row, view).text"
        >{{
          unsaved.has(row.theater_id) ? 'Non enregistré' : locationTag(row, view).text
        }}</span
      >
    </div>
    <p v-if="!rows.length" class="px-4 py-10 text-center text-sm text-muted">
      <slot name="empty">Aucun cinéma.</slot>
    </p>
  </div>
</template>

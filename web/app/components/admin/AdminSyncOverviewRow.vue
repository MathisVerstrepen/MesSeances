<script setup lang="ts">
import { LoaderCircle, RefreshCw } from '@lucide/vue'
import { describeFailures, describeLastRun } from '~/utils/adminSyncOverview'
import type { OverviewCell, OverviewRow } from '~/utils/adminSyncOverviewRows'
import {
  formatPastRun,
  formatScheduleDuration,
} from '~/utils/adminSyncScheduleTime'

const props = defineProps<{
  row: OverviewRow
  /** To the minute, enough for the dates and the curve. */
  now: number
  open: boolean
  current: boolean
  separated: boolean
  launching: boolean
}>()
const emit = defineEmits<{ open: []; launch: []; focused: [] }>()

const icon = computed(() => {
  const { kind } = props.row.activity
  return kind === 'running' || kind === 'pending' ? kind : props.row.tone
})
const lastRun = computed(() => props.row.source.last_run)
const number =
  'whitespace-nowrap text-right font-mono text-xs tabular-nums @min-[800px]/sources:px-2'
const flag = (cell: OverviewCell) =>
  cell.flagged ? 'bg-amber-200 px-1.5 py-px font-bold text-ink' : ''
</script>

<template>
  <div
    role="row"
    :data-source-key="row.key"
    :aria-label="row.name"
    :aria-current="open || undefined"
    :tabindex="current ? 0 : -1"
    class="grid h-[60px] scroll-mt-9 cursor-pointer grid-cols-[minmax(0,1fr)_auto_68px] grid-rows-[23px_20px] content-center gap-x-2.5 px-3 hover:bg-accent-soft focus-visible:-outline-offset-2 focus-visible:outline-2 focus-visible:outline-accent focus-visible:ring-0 @min-[800px]/sources:h-auto @min-[800px]/sources:max-h-[46px] @min-[800px]/sources:min-h-[27px] @min-[800px]/sources:flex-[1_0_27px] @min-[800px]/sources:grid-cols-(--source-cols) @min-[800px]/sources:grid-rows-none @min-[800px]/sources:content-stretch @min-[800px]/sources:items-center @min-[800px]/sources:gap-x-0 @min-[800px]/sources:px-0"
    :class="[
      separated ? 'border-b-2 border-ink' : 'border-line not-last:border-b',
      open
        ? 'bg-[#dde7db] shadow-[inset_4px_0_0_var(--color-ink)] hover:bg-[#dde7db]'
        : '',
    ]"
    @click="emit('open')"
    @focus="emit('focused')"
  >
    <span
      role="rowheader"
      class="flex min-w-0 items-center gap-2 text-[14.5px] font-bold @min-[800px]/sources:px-2 @min-[800px]/sources:text-[13.5px]"
    >
      <AdminSyncOverviewIcon :state="icon" />
      <span class="truncate">{{ row.name }}</span>
    </span>

    <span
      role="gridcell"
      class="col-start-1 row-start-2 min-w-0 truncate pl-[23px] font-mono text-xs @min-[800px]/sources:col-auto @min-[800px]/sources:row-auto @min-[800px]/sources:px-2"
    >
      <span
        v-if="row.activity.kind === 'running'"
        class="flex items-center gap-1.5"
      >
        <b class="font-sans text-[13px]">En cours</b>
        {{ formatScheduleDuration(row.activity.step.seconds ?? 0) }}
        <span
          v-if="row.activity.step.ratio !== null"
          class="block h-2.5 max-w-12 min-w-0 flex-1 border-[1.5px] border-ink"
          aria-hidden="true"
          ><span
            class="block h-full bg-ink"
            :style="{ width: `${row.activity.step.ratio * 100}%` }"
          /></span
        >
      </span>
      <span v-else-if="row.activity.kind === 'pending'" class="text-muted">
        {{
          row.activity.step.seconds
            ? `Vers ${formatPastRun(row.activity.step.startsAt ?? now, row.activity.step.startsAt ?? now)}`
            : 'En attente'
        }}
      </span>
      <template v-else>
        <!-- On a phone the place in the queue has no column of its own. -->
        <b
          v-if="row.activity.kind === 'queued'"
          class="@min-[800px]/sources:hidden"
          >File {{ row.activity.waiting.position }}</b
        >
        <span
          :class="{
            'hidden @min-[800px]/sources:inline':
              row.activity.kind === 'queued',
          }"
        >
          <template v-if="lastRun && row.tone === 'failed'">
            <b class="font-sans text-[13px] text-primary">{{
              describeFailures(row.source.failures)
            }}</b>
            {{ formatPastRun(Date.parse(lastRun.started_at), now) }}
          </template>
          <template v-else-if="lastRun">
            {{ describeLastRun(lastRun, now) }}
          </template>
          <span v-else class="text-muted">Jamais</span>
        </span>
      </template>
    </span>

    <span
      role="gridcell"
      class="col-start-2 row-start-1 self-center @max-[800px]/sources:text-[13px] @min-[800px]/sources:col-auto @min-[800px]/sources:row-auto"
      :class="[number, row.stale ? 'text-muted' : '']"
      >{{
        row.showtimes
      }}</span
    >
    <span
      role="gridcell"
      class="col-start-3 row-start-1 self-center @max-[800px]/sources:text-[13px] @min-[800px]/sources:col-auto @min-[800px]/sources:row-auto"
      :class="[number, row.stale || row.change.text === '—' ? 'text-muted' : '']"
      ><span :class="flag(row.change)">{{ row.change.text }}</span></span
    >
    <span
      role="gridcell"
      class="hidden h-full min-h-0 px-3 py-1 @min-[800px]/sources:block"
      aria-label="Courbe des 7 derniers jours"
    >
      <AdminSyncOverviewSparkline :points="row.source.points" :now="now" />
    </span>
    <span
      role="gridcell"
      class="col-span-2 col-start-2 row-start-2 self-center @min-[800px]/sources:col-auto @min-[800px]/sources:row-auto"
      :class="[number, row.stale ? 'text-muted' : '']"
      ><span :class="flag(row.cinemas)">{{ row.cinemas.text }}</span
      ><span class="@min-[800px]/sources:hidden">
        cinéma{{ row.cinemas.text === '1' ? '' : 's' }}</span
      ></span
    >
    <span
      role="gridcell"
      class="hidden @min-[900px]/sources:block"
      :class="[number, row.stale ? 'text-muted' : '']"
      >{{
        row.newShowtimes
      }}</span
    >
    <span
      role="gridcell"
      class="hidden @min-[1126px]/sources:block"
      :class="[number, row.stale ? 'text-muted' : '']"
      >{{
        row.newMovies
      }}</span
    >
    <span
      role="gridcell"
      class="hidden @min-[1126px]/sources:block"
      :class="[number, row.stale ? 'text-muted' : '']"
      ><span :class="flag(row.review)">{{ row.review.text }}</span></span
    >
    <span
      role="gridcell"
      class="hidden items-center justify-end px-2 @min-[800px]/sources:flex"
    >
      <span
        v-if="row.activity.kind === 'queued'"
        class="border-[1.5px] border-ink bg-surface px-1.5 font-mono text-[11px] font-bold whitespace-nowrap"
        >File {{ row.activity.waiting.position }}</span
      >
      <button
        v-else-if="row.activity.kind === 'idle'"
        type="button"
        tabindex="-1"
        class="inline-flex h-6 items-center gap-1 border-2 border-ink px-[7px] font-mono text-[11px] font-bold hover:bg-highlight hover:text-ink disabled:opacity-50"
        :class="row.tone === 'failed' ? 'bg-ink text-white' : 'bg-surface'"
        :disabled="launching"
        :aria-label="`Relancer ${row.name}`"
        @click.stop="emit('launch')"
      >
        <LoaderCircle
          v-if="launching"
          :size="12"
          stroke-width="2.25"
          class="motion-safe:animate-spin"
          aria-hidden="true"
        />
        <RefreshCw v-else :size="12" stroke-width="2.25" aria-hidden="true" />
        Relancer
      </button>
    </span>
  </div>
</template>

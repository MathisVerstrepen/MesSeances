<script setup lang="ts">
import { AlertTriangle } from '@lucide/vue'
import type { PlanningBlock, PlanningItem } from '~/types/planning'
import { formatLongDate, formatParisTime } from '~/utils/date'
import {
  blockLabel,
  blocksOn,
  formatClockLabel,
  planningItemKey,
  planningTheaterName,
  type PlanningSegment,
  WEEKDAY_LABELS,
} from '~/utils/personalPlanning'
import { safeBackdropUrl, safePosterUrl } from '~/utils/safeImageUrl'
import { showtimeTimingState } from '~/utils/showtimeTiming'

const props = defineProps<{
  dates: string[]
  /** YYYY-MM of the month shown; other dates fill its first and last weeks. */
  month: string
  segments: Map<string, PlanningSegment[]>
  blocks: readonly PlanningBlock[]
  today: string
  now: number
  selectedKey: string
}>()
const emit = defineEmits<{
  openItem: [item: PlanningItem, event: MouseEvent]
  selectDate: [date: string]
}>()

const VISIBLE_ITEMS = 3
const headerOffset = useAppHeaderOffset()

const cells = computed(() =>
  props.dates.map((date) => {
    // A showtime ending after midnight is listed on its start day only.
    const items = (props.segments.get(date) ?? [])
      .filter((segment) => !segment.continuesBefore)
      .map((segment) => segment.item)
    return {
      date,
      day: Number(date.slice(8)),
      inMonth: date.startsWith(props.month),
      items: items.slice(0, VISIBLE_ITEMS),
      hidden: Math.max(0, items.length - VISIBLE_ITEMS),
      count: items.length,
      blocks: blocksOn(props.blocks, date),
    }
  }),
)

function imageStyle(item: PlanningItem) {
  const url =
    safeBackdropUrl(item.backdrop_url) ?? safePosterUrl(item.poster_url)
  if (!url) return {}
  return {
    backgroundImage: `linear-gradient(to right, rgba(0, 0, 0, 0.86) 0%, rgba(0, 0, 0, 0.55) 60%, rgba(0, 0, 0, 0.25) 100%), url("${url}")`,
    backgroundPosition: 'center, center 35%',
    backgroundRepeat: 'no-repeat',
    backgroundSize: 'cover',
    color: '#fff',
    textShadow: '0 1px 2px rgba(0, 0, 0, 0.72)',
  }
}

function hasImage(item: PlanningItem) {
  return !!(
    safeBackdropUrl(item.backdrop_url) ?? safePosterUrl(item.poster_url)
  )
}

function isPast(item: PlanningItem) {
  return showtimeTimingState(item.start_time, props.now) === 'past'
}

function dayLabel(cell: (typeof cells.value)[number]) {
  const films = cell.count
    ? `, ${cell.count} séance${cell.count > 1 ? 's' : ''}`
    : ''
  return `Voir le ${formatLongDate(cell.date)}${films}`
}
</script>

<template>
  <div
    class="relative isolate z-0 border-2 border-ink bg-surface shadow-[6px_6px_0_#27272a]"
    role="region"
    aria-label="Mois du planning"
  >
    <div
      class="sticky z-20 grid grid-cols-7 border-b-2 border-ink bg-[#f1efe8]"
      :style="{ top: `${headerOffset}px` }"
      aria-hidden="true"
    >
      <span
        v-for="day in WEEKDAY_LABELS"
        :key="day.value"
        class="py-2 text-center font-mono text-[10px] font-black uppercase tracking-[0.08em]"
        >{{
          day.short
        }}</span
      >
    </div>
    <ol class="grid grid-cols-7">
      <li
        v-for="cell in cells"
        :key="cell.date"
        class="relative flex min-h-24 min-w-0 flex-col gap-1 border-r border-b border-ink/30 p-1 [&:nth-child(7n)]:border-r-0 sm:min-h-32 sm:p-1.5"
        :class="cell.inMonth ? '' : 'bg-[#f8f7f2] text-muted'"
      >
        <button
          type="button"
          class="inline-flex size-7 shrink-0 items-center justify-center self-start font-mono text-xs font-black hover:bg-highlight focus-visible:outline-[3px] focus-visible:outline-offset-1 focus-visible:outline-accent"
          :class="cell.date === today ? 'bg-ink text-white hover:text-ink' : ''"
          :aria-label="dayLabel(cell)"
          @click="emit('selectDate', cell.date)"
        >
          {{ cell.day }}
        </button>
        <button
          v-for="item in cell.items"
          :key="item.id"
          type="button"
          class="relative w-full min-w-0 overflow-hidden border px-1 py-0.5 text-left text-[10px] leading-tight focus-visible:z-10 focus-visible:outline-[3px] focus-visible:outline-offset-1 focus-visible:outline-accent sm:px-1.5 sm:text-[11px]"
          :class="[
            hasImage(item) ? 'text-white' : 'bg-[#e8e6de] text-ink',
            item.listed === false ? 'border-dashed border-primary' : 'border-ink',
            selectedKey === planningItemKey(item) ? 'shadow-[inset_0_-3px_0_var(--color-highlight)]' : '',
            isPast(item) ? 'opacity-[0.72] [filter:grayscale(0.8)_saturate(0.25)]' : '',
          ]"
          :style="imageStyle(item)"
          :aria-label="`${item.movie_title}, ${formatParisTime(item.start_time)}, ${planningTheaterName(item)}${item.listed === false ? ', séance déprogrammée' : ''}`"
          :aria-expanded="selectedKey === planningItemKey(item)"
          aria-controls="personal-planning-inspector"
          @click="emit('openItem', item, $event)"
        >
          <span class="flex items-center gap-1 font-black">
            <AlertTriangle
              v-if="item.listed === false"
              :size="10"
              class="shrink-0 text-[#fca5a5]"
              aria-hidden="true"
            />
            {{ formatParisTime(item.start_time) }}
          </span>
          <span class="hidden truncate font-semibold sm:block">
            <BrandedText
              :text="item.movie_title"
              :logo-class="hasImage(item) ? 'brightness-0 invert' : ''"
              decorative
            />
          </span>
        </button>
        <button
          v-if="cell.hidden"
          type="button"
          class="self-start font-mono text-[10px] font-black underline underline-offset-2 hover:text-primary focus-visible:outline-[3px] focus-visible:outline-offset-1 focus-visible:outline-accent"
          :aria-label="`${cell.hidden} autres séances le ${formatLongDate(cell.date)}`"
          @click="emit('selectDate', cell.date)"
        >
          +{{ cell.hidden }}
        </button>
        <div
          v-if="cell.blocks.length"
          class="mt-auto hidden space-y-0.5 sm:block"
        >
          <p
            v-for="occurrence in cell.blocks"
            :key="occurrence.block.id"
            class="truncate px-1 font-mono text-[9px] font-bold uppercase tracking-[0.04em] text-ink/70"
            :style="{ backgroundImage: 'repeating-linear-gradient(135deg, rgba(39, 39, 42, 0.12) 0 4px, rgba(39, 39, 42, 0.03) 4px 8px)' }"
          >
            {{ blockLabel(occurrence.block) }}
            {{ formatClockLabel(occurrence.block.start) }}–{{
              formatClockLabel(occurrence.block.end)
            }}
          </p>
        </div>
        <span
          v-if="cell.blocks.length"
          class="absolute right-1 top-1 size-2 sm:hidden"
          :style="{ backgroundImage: 'repeating-linear-gradient(135deg, rgba(39, 39, 42, 0.6) 0 2px, transparent 2px 4px)' }"
          aria-hidden="true"
        />
      </li>
    </ol>
  </div>
</template>

<script setup lang="ts">
import { AlertTriangle } from '@lucide/vue'
import type { PlanningBlock, PlanningItem } from '~/types/planning'
import { formatParisTime } from '~/utils/date'
import {
  blockLabel,
  blocksOn,
  formatClockLabel,
  isoWeekday,
  layoutColumns,
  MINUTES_PER_DAY,
  parisPosition,
  planningItemKey,
  planningTheaterName,
  type PlanningSegment,
  WEEKDAY_LABELS,
} from '~/utils/personalPlanning'
import { safeBackdropUrl, safePosterUrl } from '~/utils/safeImageUrl'
import { showtimeTimingState } from '~/utils/showtimeTiming'

// Every day of the period fits the width, like a phone calendar. With the
// neighbouring periods, the days can be swiped to them.
const props = defineProps<{
  dates: string[]
  /** Period before the visible one, shown while swiping to it. */
  previousDates?: string[]
  /** Period after the visible one, shown while swiping to it. */
  nextDates?: string[]
  segments: Map<string, PlanningSegment[]>
  blocks: readonly PlanningBlock[]
  today: string
  now: number
  selectedKey: string
}>()
const emit = defineEmits<{
  openItem: [item: PlanningItem, event: MouseEvent]
  editBlock: [block: PlanningBlock]
  /** Swiped to the previous (-1) or next (1) period. */
  page: [direction: -1 | 1]
}>()

const HOUR_HEIGHT = 48
const MIN_ITEM_HEIGHT = 26
// Earlier hours appear only when a showtime or a block needs them.
const DAY_START_MINUTES = 8 * 60
// Card text lines are 14px; padding and borders take 8px.
const ITEM_LINE_HEIGHT = 14
const ITEM_CHROME_HEIGHT = 8
const pixelsPerMinute = HOUR_HEIGHT / 60
const headerOffset = useAppHeaderOffset()
const viewport = ref<HTMLElement | null>(null)

const swipeable = computed(
  () => !!props.previousDates?.length && !!props.nextDates?.length,
)
const swipe = usePlanningSwipe({
  viewport,
  enabled: () => swipeable.value,
  pageKey: () => props.dates.join(','),
  onPage: (direction) => emit('page', direction),
})

function dayColumns(dates: readonly string[]) {
  return dates.map((date) => {
    const segments = props.segments.get(date) ?? []
    const placed = layoutColumns(
      segments,
      (segment) => segment.start,
      // Short showtimes still need room for their label.
      (segment) =>
        Math.max(
          segment.end,
          segment.start + MIN_ITEM_HEIGHT / pixelsPerMinute,
        ),
    )
    const weekday = WEEKDAY_LABELS[isoWeekday(date) - 1]!
    return {
      date,
      weekday: weekday.short,
      weekdayLong: weekday.long,
      day: Number(date.slice(8)),
      blocks: blocksOn(props.blocks, date),
      items: placed,
    }
  })
}

// The neighbouring periods sit on each side of the visible one, out of view
// and out of reach until swiped in.
const pages = computed(() => {
  const current = {
    key: 'current',
    current: true,
    columns: dayColumns(props.dates),
  }
  if (!swipeable.value) return [current]
  return [
    {
      key: 'previous',
      current: false,
      columns: dayColumns(props.previousDates!),
    },
    current,
    { key: 'next', current: false, columns: dayColumns(props.nextDates!) },
  ]
})
// Shared by the three periods, so the hours stay put while swiping.
const rangeStart = computed(() => {
  const starts = pages.value.flatMap((page) =>
    page.columns.flatMap((column) => [
      ...column.items.map((entry) => entry.value.start),
      ...column.blocks.map((occurrence) => occurrence.start),
    ]),
  )
  const earliest = Math.min(DAY_START_MINUTES, ...starts)
  return Math.max(0, Math.floor(earliest / 60) * 60)
})
const gridHeight = computed(
  () => (MINUTES_PER_DAY - rangeStart.value) * pixelsPerMinute,
)
const hours = computed(() =>
  Array.from(
    { length: (MINUTES_PER_DAY - rangeStart.value) / 60 },
    (_, index) => rangeStart.value / 60 + index,
  ),
)
const nowPosition = computed(() => {
  const position = parisPosition(new Date(props.now).toISOString())
  return position?.date === props.today && position.minutes >= rangeStart.value
    ? position.minutes
    : null
})
// Three periods wide, the middle one in view, following the swipe.
const trackClass = computed(() => [
  swipeable.value ? 'w-[300%]' : 'w-full',
  swipe.dragging.value || swipe.settling.value ? 'will-change-transform' : '',
  swipe.settling.value
    ? 'transition-transform duration-200 ease-out motion-reduce:transition-none'
    : '',
])
const trackStyle = computed(() =>
  swipeable.value
    ? {
        transform: `translate3d(calc(${-100 / 3}% + ${swipe.offset.value}px), 0, 0)`,
      }
    : {},
)

function pageColumns(count: number) {
  return { gridTemplateColumns: `repeat(${count}, minmax(0, 1fr))` }
}

// Separates the visible period from the one swiped in.
function pageEdge(key: string) {
  if (key === 'previous') return 'border-r border-ink/30'
  if (key === 'next') return 'border-l border-ink/30'
  return ''
}

function top(minutes: number) {
  return (minutes - rangeStart.value) * pixelsPerMinute
}

function itemHeight(start: number, end: number) {
  return Math.max(MIN_ITEM_HEIGHT, (end - start) * pixelsPerMinute)
}

// A showtime ending at midnight keeps its minimum height inside the grid.
function itemBox(start: number, end: number) {
  const height = itemHeight(start, end)
  return {
    top: `${Math.min(top(start), gridHeight.value - height)}px`,
    height: `${height}px`,
  }
}

// The title takes every line the card has above the time line.
function titleLines(start: number, end: number) {
  return Math.max(
    1,
    Math.floor(
      (itemHeight(start, end) - ITEM_CHROME_HEIGHT - ITEM_LINE_HEIGHT) /
        ITEM_LINE_HEIGHT,
    ),
  )
}

function backgroundStyle(item: PlanningItem) {
  const url =
    safeBackdropUrl(item.backdrop_url) ?? safePosterUrl(item.poster_url)
  if (!url) return {}
  return {
    backgroundImage: `linear-gradient(to right, rgba(0, 0, 0, 0.88) 0%, rgba(0, 0, 0, 0.66) 50%, rgba(0, 0, 0, 0.2) 100%), url("${url}")`,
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

function itemLabel(segment: PlanningSegment) {
  const item = segment.item
  const parts = [
    item.movie_title,
    `${formatParisTime(item.start_time)}`,
    planningTheaterName(item),
  ]
  if (item.listed === false) parts.push('séance déprogrammée')
  else if (isPast(item)) parts.push('passée')
  return parts.join(', ')
}
</script>

<template>
  <div
    class="relative isolate z-0 border-2 border-ink bg-surface shadow-[6px_6px_0_#27272a] [--gutter:2.75rem] sm:[--gutter:3.5rem]"
    :class="swipeable ? '[touch-action:pan-y_pinch-zoom]' : ''"
    role="region"
    aria-label="Grille horaire du planning"
    @pointerdown="swipe.onPointerDown"
    @pointermove="swipe.onPointerMove"
    @pointerup="swipe.onPointerUp"
    @pointercancel="swipe.onPointerCancel"
    @click.capture="swipe.onClickCapture"
    @wheel="swipe.onWheel"
  >
    <div
      class="sticky z-40 flex border-b-2 border-ink bg-[#f1efe8]"
      :style="{ top: `${headerOffset}px` }"
    >
      <div
        class="w-(--gutter) shrink-0 border-r-2 border-ink"
        aria-hidden="true"
      />
      <div class="min-w-0 flex-1 overflow-hidden">
        <div class="flex" :class="trackClass" :style="trackStyle">
          <div
            v-for="page in pages"
            :key="page.key"
            class="grid min-w-0 flex-1"
            :class="pageEdge(page.key)"
            :style="pageColumns(page.columns.length)"
            :inert="!page.current"
          >
            <div
              v-for="column in page.columns"
              :key="column.date"
              class="flex min-h-12 flex-col items-center justify-center gap-1 border-r border-ink/30 px-0.5 py-1 font-mono text-[10px] font-black uppercase leading-none last:border-r-0 sm:flex-row sm:gap-1.5 sm:px-1 sm:text-[11px]"
              :class="column.date === today ? 'bg-ink text-white' : 'text-ink'"
            >
              <span>{{ column.weekday }}</span>
              <span class="text-base tracking-[-0.04em]">{{ column.day }}</span>
              <span v-if="column.date === today" class="sr-only"
                >(aujourd’hui)</span
              >
            </div>
          </div>
        </div>
      </div>
    </div>

    <div class="flex" :style="{ height: `${gridHeight}px` }">
      <div
        class="relative w-(--gutter) shrink-0 border-r-2 border-ink bg-[#f8f7f2]"
        aria-hidden="true"
      >
        <span
          v-for="hour in hours"
          :key="hour"
          class="absolute right-1 -translate-y-1/2 font-mono text-[10px] font-bold text-muted first:translate-y-0.5 sm:right-1.5"
          :style="{ top: `${top(hour * 60)}px` }"
          >{{ String(hour).padStart(2, '0') }}:00</span
        >
      </div>

      <div
        ref="viewport"
        class="relative min-w-0 flex-1 overflow-hidden"
        role="group"
        aria-label="Jours du planning"
      >
        <div class="flex h-full" :class="trackClass" :style="trackStyle">
          <div
            v-for="page in pages"
            :key="page.key"
            class="grid h-full min-w-0 flex-1"
            :class="pageEdge(page.key)"
            :style="pageColumns(page.columns.length)"
            :inert="!page.current"
          >
            <div
              v-for="column in page.columns"
              :key="column.date"
              class="relative border-r border-ink/30 last:border-r-0"
              :class="column.date === today ? 'bg-highlight/10' : ''"
              :style="{ backgroundImage: `repeating-linear-gradient(to bottom, color-mix(in srgb, var(--color-line-hover) 55%, transparent) 0, color-mix(in srgb, var(--color-line-hover) 55%, transparent) 1px, transparent 1px, transparent ${HOUR_HEIGHT / 2}px, color-mix(in srgb, var(--color-line) 70%, transparent) ${HOUR_HEIGHT / 2}px, color-mix(in srgb, var(--color-line) 70%, transparent) ${HOUR_HEIGHT / 2 + 1}px, transparent ${HOUR_HEIGHT / 2 + 1}px, transparent ${HOUR_HEIGHT}px)` }"
              :aria-label="`${column.weekdayLong} ${column.day}`"
              role="group"
            >
              <button
                v-for="occurrence in column.blocks"
                :key="`block-${occurrence.block.id}`"
                type="button"
                class="absolute inset-x-0 z-0 flex flex-col items-stretch justify-start overflow-hidden border-y border-ink/25 px-1 py-1 text-left text-ink/80 hover:text-ink focus-visible:z-20 focus-visible:outline-[3px] focus-visible:-outline-offset-[3px] focus-visible:outline-accent sm:px-1.5"
                :style="{
                  top: `${top(occurrence.start)}px`,
                  height: `${(occurrence.end - occurrence.start) * pixelsPerMinute}px`,
                  backgroundImage: 'repeating-linear-gradient(135deg, rgba(39, 39, 42, 0.12) 0 6px, rgba(39, 39, 42, 0.03) 6px 12px)',
                }"
                :aria-label="`Modifier le créneau indisponible ${blockLabel(occurrence.block)}, ${formatClockLabel(occurrence.block.start)} à ${formatClockLabel(occurrence.block.end)}`"
                @click.stop="emit('editBlock', occurrence.block)"
              >
                <span
                  class="block truncate font-mono text-[10px] font-black uppercase tracking-[0.06em]"
                  >{{
                    blockLabel(occurrence.block)
                  }}</span
                >
                <span
                  v-if="(occurrence.end - occurrence.start) >= 45"
                  class="block truncate font-mono text-[10px] font-bold"
                  >{{ formatClockLabel(occurrence.block.start) }}–{{
                    formatClockLabel(occurrence.block.end)
                  }}</span
                >
              </button>

              <!-- A card is a size container: narrow ones keep the title and time. -->
              <button
                v-for="entry in column.items"
                :key="`item-${entry.value.item.id}`"
                type="button"
                class="@container absolute z-10 flex flex-col items-stretch justify-start overflow-hidden border-2 px-1 py-1 text-left shadow-[2px_2px_0_rgba(39,39,42,0.72)] hover:shadow-[2px_2px_0_var(--color-highlight)] focus-visible:z-20 focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent sm:px-1.5"
                :class="[
                  hasImage(entry.value.item) ? 'text-white' : entry.value.item.language === 'VOSTFR' ? 'bg-primary-soft text-primary' : 'bg-[#e8e6de] text-ink',
                  entry.value.item.listed === false ? 'border-dashed border-primary' : 'border-ink',
                  selectedKey === planningItemKey(entry.value.item) ? 'shadow-[3px_3px_0_var(--color-highlight),inset_0_-3px_0_var(--color-highlight)]' : '',
                  isPast(entry.value.item) ? 'opacity-[0.72] [filter:grayscale(0.8)_saturate(0.25)]' : '',
                ]"
                :style="[
                  itemBox(entry.value.start, entry.value.end),
                  {
                    left: `calc(${(entry.column / entry.columns) * 100}% + 2px)`,
                    width: `calc(${100 / entry.columns}% - 4px)`,
                  },
                  backgroundStyle(entry.value.item),
                ]"
                :aria-label="itemLabel(entry.value)"
                :aria-expanded="selectedKey === planningItemKey(entry.value.item)"
                aria-controls="personal-planning-inspector"
                @click.stop="emit('openItem', entry.value.item, $event)"
              >
                <span
                  class="flex items-start gap-1 text-xs font-black leading-[14px] @max-[5.5rem]:text-[11px]"
                >
                  <AlertTriangle
                    v-if="entry.value.item.listed === false"
                    :size="12"
                    class="mt-px shrink-0 text-[#fca5a5]"
                    aria-hidden="true"
                  />
                  <span
                    class="line-clamp-(--title-lines) min-w-0 [overflow-wrap:anywhere]"
                    :style="{ '--title-lines': titleLines(entry.value.start, entry.value.end) }"
                  >
                    <BrandedText
                      :text="entry.value.item.movie_title"
                      :logo-class="hasImage(entry.value.item) ? 'brightness-0 invert' : ''"
                      decorative
                    />
                  </span>
                </span>
                <span
                  class="mt-0.5 block truncate text-[11px] leading-[14px]"
                  :class="hasImage(entry.value.item) ? 'opacity-90' : 'opacity-75'"
                >
                  <template v-if="!entry.value.continuesBefore"
                    >{{ formatParisTime(entry.value.item.start_time)
                    }}<span class="@max-[5.5rem]:hidden"> · </span></template
                  ><span class="@max-[5.5rem]:hidden">{{
                    planningTheaterName(entry.value.item)
                  }}</span>
                </span>
                <ShowtimePastStrike v-if="isPast(entry.value.item)" />
              </button>

              <div
                v-if="column.date === today && nowPosition !== null"
                class="pointer-events-none absolute inset-x-0 z-20 h-0.5 bg-primary"
                :style="{ top: `${top(nowPosition)}px` }"
                aria-hidden="true"
              >
                <span
                  class="absolute -top-1 -left-1 size-2.5 rounded-full bg-primary"
                />
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

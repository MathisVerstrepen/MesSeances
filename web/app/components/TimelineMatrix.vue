<script setup lang="ts">
import { AlertTriangle, Film, MapPin } from '@lucide/vue'
import type {
  Provider,
  QueryFormat,
  TimelineResponse,
  TimelineShowtime,
  TimelineTheater,
} from '~/types/api'
import { formatParisTime, todayInParis } from '~/utils/date'
import { formatLabel } from '~/utils/formats'
import { isPremiumRoom, PREMIUM_LABEL } from '~/utils/premiumRooms'
import { sessionNotes, spokenNotes } from '~/utils/sessionLabels'
import { languageLabel } from '~/utils/showtimeFilters'
import { safeBackdropUrl, safePosterUrl } from '~/utils/safeImageUrl'
import { formatTheaterDistance } from '~/utils/theaterDistance'
import { resolveShowtimeEnd } from '~/utils/showtimeEnd'
import {
  showtimeInspectorKey,
  timelineInspectorItem,
} from '~/utils/showtimeInspector'
import {
  nextShowtimeTimingTransition,
  showtimeTimingState,
  showtimeTimingSuffix,
} from '~/utils/showtimeTiming'
import {
  emptySpecialMessage,
  matchesSpecial,
  type SpecialChoice,
} from '~/utils/specialSessions'
import { theaterDisplayName } from '~/utils/theaterDisplayName'

type TimelineMode = 'theater' | 'movie'
type TimelineZoom = 15 | 30 | 60
type PlacedShowtime = { showtime: TimelineShowtime; theater: TimelineTheater }
type PositionedShowtime = PlacedShowtime & { lane: number; width: number }
type TimelineRow = {
  id: string
  label: string
  provider?: Provider
  secondary: string
  height: number
  showtimes: PositionedShowtime[]
}

const props = defineProps<{
  timeline: TimelineResponse
  mode: TimelineMode
  formatFilter: QueryFormat
  /** Only the sessions held before the film's French release. */
  special?: SpecialChoice
  zoom: TimelineZoom
  // Nearby mode: each theater row adds its distance after the city.
  distances?: ReadonlyMap<string, number | null>
}>()

const showtimeInspector = provideShowtimeInspector(
  'timeline-showtime-inspector',
)
const scroller = ref<HTMLElement | null>(null)
const now = ref(new Date())
let clockTimer: number | undefined
let isClockMounted = false
let dragPointerId: number | null = null
let dragStartX = 0
let dragStartScroll = 0
let didDrag = false
let suppressClick = false
let initialScrollFrame: number | undefined

const pixelsPerMinute = computed(() => 60 / props.zoom)
const INITIAL_SCROLL_GUTTER = 12
const NOW_LEAD_MINUTES = 30
const windowMinutes = computed(() =>
  Math.max(
    1,
    Math.round(
      (new Date(props.timeline.window_end_time).getTime() -
        new Date(props.timeline.window_start_time).getTime()) /
        60_000,
    ),
  ),
)
const railWidth = computed(() => windowMinutes.value * pixelsPerMinute.value)
const hourLabels = computed(() => {
  const start = new Date(props.timeline.window_start_time)
  return Array.from(
    { length: Math.floor(windowMinutes.value / 60) + 1 },
    (_, index) => {
      const value = new Date(start.getTime() + index * 60 * 60_000)
      return { offset: index * 60, label: formatParisTime(value.toISOString()) }
    },
  )
})

function matchesFilters(showtime: TimelineShowtime) {
  if (!matchesSpecial(showtime, props.special ?? 'ALL')) return false
  if (props.formatFilter === 'ALL') return true
  return showtime.format.toUpperCase() === props.formatFilter
}

const emptyMessage = computed(() => {
  if (!props.special || props.special === 'ALL')
    return 'Aucune séance pour ce format.'
  return emptySpecialMessage(props.special, props.formatFilter !== 'ALL')
})

function createRow(
  id: string,
  label: string,
  secondary: string,
  items: PlacedShowtime[],
  provider?: Provider,
): TimelineRow {
  const laneEnds: number[] = []
  const showtimes = [...items]
    .sort(
      (a, b) =>
        a.showtime.start_offset_minutes - b.showtime.start_offset_minutes ||
        a.showtime.duration_minutes - b.showtime.duration_minutes,
    )
    .map((item) => {
      const start = item.showtime.start_offset_minutes
      const lane = laneEnds.findIndex((end) => end <= start)
      const targetLane = lane === -1 ? laneEnds.length : lane
      // Reserve the visible hit area for unknown ends so adjacent sessions remain reachable.
      laneEnds[targetLane] =
        start +
        (resolveShowtimeEnd(item.showtime)
          ? item.showtime.duration_minutes
          : showtimeWidth(0) / pixelsPerMinute.value)
      return {
        ...item,
        lane: targetLane,
        width: showtimeWidth(item.showtime.duration_minutes),
      }
    })
  return {
    id,
    label,
    provider,
    secondary,
    showtimes,
    height: 32 + Math.max(1, laneEnds.length) * 80,
  }
}

function theaterLocation(id: string, city: string) {
  const distance = formatTheaterDistance(props.distances?.get(id) ?? null)
  return distance ? `${city} · à ${distance}` : city
}

const rows = computed<TimelineRow[]>(() => {
  const placed = props.timeline.theaters.flatMap((theater) =>
    theater.showtimes
      .filter(matchesFilters)
      .map((showtime) => ({ showtime, theater })),
  )
  if (props.mode === 'theater') {
    return props.timeline.theaters
      .map((theater) =>
        createRow(
          theater.id,
          theaterDisplayName(theater),
          theaterLocation(theater.id, theater.city),
          placed.filter((item) => item.theater.id === theater.id),
          theater.provider,
        ),
      )
      .filter((row) => row.showtimes.length > 0)
  }

  const movies = new Map<string, PlacedShowtime[]>()
  for (const item of placed) {
    const key = item.showtime.movie.slug
    const showtimes = movies.get(key)
    if (showtimes) showtimes.push(item)
    else movies.set(key, [item])
  }
  return [...movies.entries()]
    .map(([id, showtimes]) => {
      const theaterCount = new Set(showtimes.map((item) => item.theater.id))
        .size
      return createRow(
        id,
        showtimes[0]!.showtime.movie.title,
        `${theaterCount} cinéma${theaterCount > 1 ? 's' : ''}`,
        showtimes,
      )
    })
    .sort((a, b) => a.label.localeCompare(b.label, 'fr'))
})

// Visible sessions only: the panel closes when its session is filtered out.
useShowtimeInspectorItems(showtimeInspector, () =>
  rows.value.flatMap((row) =>
    row.showtimes.map((item) =>
      timelineInspectorItem(item.showtime, item.theater, props.timeline.date),
    ),
  ),
)

const currentTimeOffset = computed(() => {
  if (props.timeline.date !== todayInParis()) return null
  const offset =
    (now.value.getTime() -
      new Date(props.timeline.window_start_time).getTime()) /
    60_000
  return offset >= 0 && offset <= windowMinutes.value ? offset : null
})

function selectShowtime(item: PlacedShowtime, event: MouseEvent) {
  showtimeInspector.open(
    timelineInspectorItem(item.showtime, item.theater, props.timeline.date),
    event,
  )
}

function isSelected(item: PlacedShowtime) {
  return showtimeInspector.isOpen(
    showtimeInspectorKey(item.theater.id, item.showtime.id),
  )
}

function showtimeWidth(durationMinutes: number) {
  return Math.max(durationMinutes * pixelsPerMinute.value, 56)
}

function timingState(startTime: string) {
  return showtimeTimingState(startTime, now.value.getTime())
}

function scheduleClock() {
  if (!isClockMounted) return
  if (clockTimer) window.clearTimeout(clockTimer)

  const timestamp = Date.now()
  now.value = new Date(timestamp)
  const nextTransition =
    nextShowtimeTimingTransition(
      props.timeline.theaters.flatMap((theater) =>
        theater.showtimes.map((showtime) => showtime.start_time),
      ),
      timestamp,
    ) ?? Number.POSITIVE_INFINITY

  const nextMinuteDelay = 60_000 - (timestamp % 60_000)
  const nextTransitionDelay = nextTransition - timestamp
  clockTimer = window.setTimeout(
    scheduleClock,
    Math.min(nextMinuteDelay, nextTransitionDelay),
  )
}

function handleClockVisibilityChange() {
  if (document.visibilityState === 'visible') scheduleClock()
}

function planningImageUrl(
  backdropUrl: string | null,
  posterUrl: string | null,
) {
  return safeBackdropUrl(backdropUrl) ?? safePosterUrl(posterUrl)
}

function planningImageStyle(
  backdropUrl: string | null,
  posterUrl: string | null,
) {
  const safeUrl = planningImageUrl(backdropUrl, posterUrl)
  if (!safeUrl) return {}

  return {
    backgroundImage: `linear-gradient(to right, rgba(0, 0, 0, 0.88) 0%, rgba(0, 0, 0, 0.68) 42%, rgba(0, 0, 0, 0.12) 100%), url("${safeUrl}")`,
    backgroundPosition: 'center, center 35%',
    backgroundRepeat: 'no-repeat',
    backgroundSize: 'cover',
    color: '#fff',
    textShadow: '0 1px 2px rgba(0, 0, 0, 0.72)',
  }
}

function pointerDown(event: PointerEvent) {
  if (
    event.pointerType === 'touch' ||
    event.button !== 0 ||
    !window.matchMedia('(pointer: fine)').matches ||
    !scroller.value
  )
    return
  dragPointerId = event.pointerId
  dragStartX = event.clientX
  dragStartScroll = scroller.value.scrollLeft
  didDrag = false
}

function pointerMove(event: PointerEvent) {
  if (dragPointerId !== event.pointerId || !scroller.value) return
  const distance = event.clientX - dragStartX
  if (Math.abs(distance) > 4 && !didDrag) {
    didDrag = true
    scroller.value.setPointerCapture(event.pointerId)
  }
  if (!didDrag) return
  event.preventDefault()
  scroller.value.scrollLeft = dragStartScroll - distance
}

function pointerEnd(event: PointerEvent) {
  if (dragPointerId !== event.pointerId) return
  suppressClick = didDrag
  if (scroller.value?.hasPointerCapture(event.pointerId))
    scroller.value.releasePointerCapture(event.pointerId)
  dragPointerId = null
  didDrag = false
  window.setTimeout(() => {
    suppressClick = false
  }, 0)
}

function captureClick(event: MouseEvent) {
  if (!suppressClick) return
  event.preventDefault()
  event.stopPropagation()
}

function scrollToOffset(offset: number, gutter: number) {
  if (!scroller.value) return
  const maximumScroll = Math.max(
    0,
    scroller.value.scrollWidth - scroller.value.clientWidth,
  )
  scroller.value.scrollLeft = Math.min(
    Math.max(offset * pixelsPerMinute.value - gutter, 0),
    maximumScroll,
  )
}

function scrollToNow() {
  // Read the clock again when returning from a suspended tab.
  now.value = new Date()
  if (currentTimeOffset.value === null) return
  scrollToOffset(
    currentTimeOffset.value,
    Math.max(NOW_LEAD_MINUTES * pixelsPerMinute.value, 48),
  )
}

defineExpose({
  scrollToNow,
  canScrollToNow: computed(
    () => rows.value.length > 0 && currentTimeOffset.value !== null,
  ),
})

function alignInitialScroll() {
  if (!scroller.value) return
  if (currentTimeOffset.value !== null) {
    scrollToNow()
    return
  }
  const earliestOffset = rows.value.reduce((earliest, row) => {
    const rowOffset = row.showtimes[0]?.showtime.start_offset_minutes
    return rowOffset === undefined ? earliest : Math.min(earliest, rowOffset)
  }, Number.POSITIVE_INFINITY)
  if (Number.isFinite(earliestOffset))
    scrollToOffset(earliestOffset, INITIAL_SCROLL_GUTTER)
}

function scheduleInitialScroll() {
  if (!isClockMounted) return
  if (initialScrollFrame !== undefined)
    window.cancelAnimationFrame(initialScrollFrame)
  initialScrollFrame = window.requestAnimationFrame(alignInitialScroll)
}

// A new date or a grid returning from an empty filter needs an initial position.
// Appending cinemas and ticking the clock must leave the user's position alone.
watch([scroller, () => props.timeline.date], scheduleInitialScroll, {
  flush: 'post',
})
watch(pixelsPerMinute, (_value, previous) => {
  if (!scroller.value) return
  const offset = scroller.value.scrollLeft / previous
  void nextTick(() => scrollToOffset(offset, 0))
})

watch(() => props.timeline, scheduleClock)

onMounted(() => {
  isClockMounted = true
  scheduleClock()
  document.addEventListener('visibilitychange', handleClockVisibilityChange)
  window.addEventListener('pointerup', pointerEnd)
  window.addEventListener('pointercancel', pointerEnd)
  scheduleInitialScroll()
})

onBeforeUnmount(() => {
  isClockMounted = false
  if (clockTimer) window.clearTimeout(clockTimer)
  if (initialScrollFrame !== undefined)
    window.cancelAnimationFrame(initialScrollFrame)
  window.removeEventListener('pointerup', pointerEnd)
  window.removeEventListener('pointercancel', pointerEnd)
  document.removeEventListener('visibilitychange', handleClockVisibilityChange)
})
</script>

<template>
  <section class="timeline-matrix" aria-label="Frise des séances">
    <EditorialStatePanel
      v-if="rows.length === 0"
      size="viewport-compact"
      shadow="small"
      class="timeline-state font-extrabold"
    >
      <template #icon><Film :size="30" aria-hidden="true" /></template>
      <p>{{ emptyMessage }}</p>
    </EditorialStatePanel>

    <div
      v-if="rows.length"
      ref="scroller"
      class="timeline-scroller relative z-0 isolate min-h-[max(24rem,calc(100vh-20rem))] cursor-grab select-none overflow-auto border-2 border-ink bg-surface shadow-[6px_6px_0_#27272a] active:cursor-grabbing [--timeline-label-width:0px] [--timeline-row-heading-height:64px] [container-type:inline-size] [scrollbar-color:#27272a_#e8e6de] max-sm:max-h-[calc(100dvh-10rem)] max-sm:min-h-64 sm:[--timeline-label-width:184px] sm:[--timeline-row-heading-height:0px]"
      tabindex="0"
      role="region"
      aria-label="Horaires des séances"
      @pointerdown="pointerDown"
      @pointermove="pointerMove"
      @pointerup="pointerEnd"
      @pointercancel="pointerEnd"
      @click.capture="captureClick"
      @dragstart.prevent
    >
      <div
        class="relative"
        :style="{ width: `calc(var(--timeline-label-width) + ${railWidth}px)` }"
      >
        <div
          class="timeline-ruler sticky top-0 z-40 h-11 border-b-2 border-ink bg-[#f1efe8]"
        >
          <div
            class="sticky left-0 z-30 hidden h-full items-center border-r-2 border-ink bg-[#f1efe8] px-4 font-mono text-[10px] font-black uppercase tracking-[0.12em] text-ink sm:flex"
            style="width: var(--timeline-label-width)"
          >
            {{ mode === 'theater' ? 'Cinémas' : 'Films' }}
          </div>
          <span
            v-for="hour in hourLabels"
            :key="hour.offset"
            class="absolute top-0 flex h-full -translate-x-1/2 snap-start items-center font-mono text-[10px] font-black text-ink"
            :style="{ left: `calc(var(--timeline-label-width) + ${hour.offset * pixelsPerMinute}px)` }"
          >
            {{ hour.label }}
          </span>
          <span
            v-if="currentTimeOffset !== null"
            class="absolute top-1 -translate-x-1/2 border border-ink bg-primary px-1.5 py-0.5 font-mono text-[9px] font-black uppercase text-white"
            :style="{ left: `calc(var(--timeline-label-width) + ${currentTimeOffset * pixelsPerMinute}px)` }"
            >Maintenant</span
          >
        </div>

        <div
          v-for="row in rows"
          :key="row.id"
          class="timeline-row relative border-b-2 border-ink last:border-b-0"
          :style="{
            height: `calc(${row.height}px + var(--timeline-row-heading-height))`,
            backgroundImage: `repeating-linear-gradient(to right, transparent 0, transparent ${15 * pixelsPerMinute - 1}px, color-mix(in srgb, var(--color-line) 45%, transparent) ${15 * pixelsPerMinute}px), repeating-linear-gradient(to right, transparent 0, transparent ${60 * pixelsPerMinute - 1}px, color-mix(in srgb, var(--color-line-hover) 65%, transparent) ${60 * pixelsPerMinute}px)`,
            backgroundPosition: 'var(--timeline-label-width) 0, var(--timeline-label-width) 0'
          }"
        >
          <div
            class="timeline-row-heading sticky left-0 top-11 z-20 flex h-16 w-[100cqw] flex-col justify-center border-b-2 border-ink bg-[#f1efe8] px-3 sm:top-auto sm:h-full sm:w-[var(--timeline-label-width)] sm:border-r-2 sm:border-b-0 sm:px-4"
          >
            <h3
              class="line-clamp-2 text-sm font-black leading-snug tracking-[-0.02em] text-ink"
            >
              <TheaterName
                v-if="row.provider"
                :name="row.label"
                :provider="row.provider"
                :theater-id="row.id"
              /><BrandedText v-else :text="row.label" />
            </h3>
            <span
              class="mt-1 flex items-center gap-1 font-mono text-[10px] font-bold uppercase tracking-[0.06em] text-ink"
            >
              <MapPin v-if="mode === 'theater'" :size="12" aria-hidden="true" />
              <Film v-else :size="12" aria-hidden="true" />
              {{ row.secondary }}
            </span>
          </div>

          <button
            v-for="item in row.showtimes"
            :key="`${item.theater.id}-${item.showtime.id}`"
            type="button"
            class="absolute h-[72px] overflow-hidden border-2 px-2.5 py-2 text-left shadow-[3px_3px_0_rgba(39,39,42,0.72)] hover:shadow-[3px_3px_0_var(--color-highlight)] focus:z-[1] focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent motion-reduce:transition-none"
            :class="[
              item.showtime.language === 'VOSTFR' ? 'bg-primary-soft text-primary' : 'bg-[#e8e6de] text-ink',
              isSelected(item) ? 'shadow-[4px_4px_0_var(--color-highlight),inset_0_-3px_0_var(--color-highlight)]' : '',
              timingState(item.showtime.start_time) === 'warning' ? 'border-[#f59e0b]' : 'border-ink',
              timingState(item.showtime.start_time) === 'past' ? 'opacity-[0.72] [filter:grayscale(0.8)_saturate(0.25)]' : ''
            ]"
            :style="[{ top: `calc(var(--timeline-row-heading-height) + ${16 + item.lane * 80}px)`, left: `calc(var(--timeline-label-width) + ${item.showtime.start_offset_minutes * pixelsPerMinute}px)`, width: `${item.width}px` }, planningImageStyle(item.showtime.backdrop_url, item.showtime.poster_url)]"
            :aria-label="`${item.showtime.movie.title}, ${theaterDisplayName(item.theater)}, ${formatParisTime(item.showtime.start_time)}${item.showtime.language ? `, ${languageLabel(item.showtime.language, item.showtime.movie.original_language)}` : ''}, ${formatLabel(item.showtime.format)}${spokenNotes(sessionNotes(item.showtime), item.showtime.labels)}${showtimeTimingSuffix(timingState(item.showtime.start_time))}${timingState(item.showtime.start_time) === 'past' ? ', réservation indisponible' : ''}`"
            :aria-expanded="isSelected(item)"
            aria-controls="timeline-showtime-inspector"
            @click="selectShowtime(item, $event)"
          >
            <span
              class="text-xs font-semibold leading-[15px]"
              :class="item.width >= 120 ? 'line-clamp-2' : 'block truncate'"
            >
              <BrandedText
                v-if="mode === 'theater'"
                :text="item.showtime.movie.title"
                :white-logo="!!planningImageUrl(item.showtime.backdrop_url, item.showtime.poster_url)"
                decorative
              />
              <TheaterName
                v-else
                :name="theaterDisplayName(item.theater)"
                :provider="item.theater.provider"
                :theater-id="item.theater.id"
                :white-logo="!!planningImageUrl(item.showtime.backdrop_url, item.showtime.poster_url)"
                decorative
              />
            </span>
            <span
              class="mt-1 block truncate text-[11px] leading-[15px] text-current"
              :class="planningImageUrl(item.showtime.backdrop_url, item.showtime.poster_url) ? 'opacity-90' : 'opacity-70'"
            >
              <AlertTriangle
                v-if="timingState(item.showtime.start_time) === 'warning'"
                :size="11"
                class="-mt-0.5 inline text-[#f59e0b]"
                aria-hidden="true"
              />
              {{ formatParisTime(item.showtime.start_time) }}
              ·
              <template v-if="item.showtime.language"
                ><LanguageText
                  :text="languageLabel(item.showtime.language, item.showtime.movie.original_language)"
                  :focusable="false"
                />
                ·
              </template>
              <ShowtimeFormat
                :format="item.showtime.format"
                :white-logo="!!planningImageUrl(item.showtime.backdrop_url, item.showtime.poster_url)"
                decorative
              />
              <template v-if="isPremiumRoom(item.showtime.labels)">
                · {{ PREMIUM_LABEL }}</template
              >
              <template v-for="note in sessionNotes(item.showtime)" :key="note">
                · {{ note }}</template
              >
            </span>
            <ShowtimePastStrike
              v-if="timingState(item.showtime.start_time) === 'past'"
            />
          </button>
        </div>

        <div
          v-if="currentTimeOffset !== null"
          class="pointer-events-none absolute bottom-0 top-11 z-10 w-0.5 bg-primary"
          :style="{ left: `calc(var(--timeline-label-width) + ${currentTimeOffset * pixelsPerMinute}px)` }"
        ></div>
      </div>
    </div>

    <ShowtimeInspector :controller="showtimeInspector" />
  </section>
</template>

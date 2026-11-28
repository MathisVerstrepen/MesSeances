<script setup lang="ts">
import { AlertTriangle, Clock3, Film, MapPin, X } from '@lucide/vue'
import type {
  Provider,
  QueryFormat,
  TimelineResponse,
  TimelineShowtime,
  TimelineTheater,
} from '~/types/api'
import { formatLongDate, formatParisTime, todayInParis } from '~/utils/date'
import { formatLabel } from '~/utils/formats'
import { createOverlayHistory } from '~/utils/overlayHistory'
import { languageLabel } from '~/utils/showtimeFilters'
import { safeBackdropUrl, safePosterUrl } from '~/utils/safeImageUrl'
import { resolveShowtimeEnd } from '~/utils/showtimeEnd'
import {
  nextShowtimeTimingTransition,
  showtimeTimingState,
  showtimeTimingSuffix,
} from '~/utils/showtimeTiming'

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
  zoom: TimelineZoom
}>()

const selected = ref<PlacedShowtime | null>(null)
const selectedEnd = computed(() =>
  selected.value ? resolveShowtimeEnd(selected.value.showtime) : null,
)
const scroller = ref<HTMLElement | null>(null)
const inspector = ref<HTMLElement | null>(null)
const inspectorCloseButton = ref<HTMLButtonElement | null>(null)
const now = ref(new Date())
let selectionTrigger: HTMLElement | null = null
let clockTimer: number | undefined
let isClockMounted = false
let dragPointerId: number | null = null
let dragStartX = 0
let dragStartScroll = 0
let didDrag = false
let suppressClick = false
let initialScrollFrame: number | undefined
// The back gesture closes the inspector rather than leaving the planning page.
const inspectorHistory = createOverlayHistory(
  import.meta.client ? window : undefined,
  'timelineInspector',
  () => closeInspector({ restoreFocus: false }),
)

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

function matchesFormat(format: string) {
  if (props.formatFilter === 'ALL') return true
  return format.toUpperCase() === props.formatFilter
}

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

const rows = computed<TimelineRow[]>(() => {
  const placed = props.timeline.theaters.flatMap((theater) =>
    theater.showtimes
      .filter((showtime) => matchesFormat(showtime.format))
      .map((showtime) => ({ showtime, theater })),
  )
  if (props.mode === 'theater') {
    return props.timeline.theaters
      .map((theater) =>
        createRow(
          theater.id,
          theater.name,
          theater.city,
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

watch(
  rows,
  (visibleRows) => {
    if (!selected.value) return
    const selectedId = selected.value.showtime.id
    const selectedTheaterId = selected.value.theater.id
    const isVisible = visibleRows.some((row) =>
      row.showtimes.some(
        (item) =>
          item.showtime.id === selectedId &&
          item.theater.id === selectedTheaterId,
      ),
    )
    if (!isVisible) closeInspector({ restoreFocus: false })
  },
  { flush: 'sync' },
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
  const wasOpen = Boolean(selected.value)
  selected.value = item
  inspectorHistory.show(inspectorHistoryValue(item))
  selectionTrigger =
    event.currentTarget instanceof HTMLElement ? event.currentTarget : null
  if (!wasOpen && event.detail === 0)
    nextTick(() => inspectorCloseButton.value?.focus())
}

function closeInspector({ restoreFocus = true } = {}) {
  if (!selected.value) return
  selected.value = null
  inspectorHistory.hide()
  if (restoreFocus && selectionTrigger?.isConnected)
    nextTick(() => selectionTrigger?.focus())
}

function inspectorHistoryValue(item: PlacedShowtime) {
  return `${item.theater.id}:${item.showtime.id}`
}

function restoreInspector() {
  const item = inspectorHistory.restore(
    rows.value.flatMap((row) => row.showtimes),
    inspectorHistoryValue,
  )
  if (item) selected.value = { showtime: item.showtime, theater: item.theater }
}

function handleEscape(event: KeyboardEvent) {
  if (event.key !== 'Escape' || !selected.value) return
  event.preventDefault()
  closeInspector()
}

function handleOutsidePointer(event: PointerEvent) {
  if (
    !selected.value ||
    (inspector.value && event.composedPath().includes(inspector.value))
  )
    return
  closeInspector({ restoreFocus: false })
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

function selectedBackdropStyle(url: string | null) {
  const safeUrl = safeBackdropUrl(url)
  if (!safeUrl) return {}

  return {
    backgroundImage: `url("${safeUrl}")`,
    backgroundPosition: 'center 35%',
    backgroundRepeat: 'no-repeat',
    backgroundSize: 'cover',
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
  window.addEventListener('keydown', handleEscape)
  window.addEventListener('pointerdown', handleOutsidePointer)
  window.addEventListener('pointerup', pointerEnd)
  window.addEventListener('pointercancel', pointerEnd)
  scheduleInitialScroll()
  restoreInspector()
})

onBeforeUnmount(() => {
  isClockMounted = false
  if (clockTimer) window.clearTimeout(clockTimer)
  if (initialScrollFrame !== undefined)
    window.cancelAnimationFrame(initialScrollFrame)
  window.removeEventListener('keydown', handleEscape)
  window.removeEventListener('pointerdown', handleOutsidePointer)
  window.removeEventListener('pointerup', pointerEnd)
  window.removeEventListener('pointercancel', pointerEnd)
  document.removeEventListener('visibilitychange', handleClockVisibilityChange)
  inspectorHistory.dispose()
})
</script>

<template>
  <section class="timeline-matrix" aria-label="Frise des séances">
    <p class="sr-only" aria-live="polite">
      {{
        selected ? `Détails de la séance ${selected.showtime.movie.title}` : ''
      }}
    </p>
    <EditorialStatePanel
      v-if="rows.length === 0"
      size="viewport-compact"
      shadow="small"
      class="timeline-state font-extrabold"
    >
      <template #icon><Film :size="30" aria-hidden="true" /></template>
      <p>Aucune séance pour ce format.</p>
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
              selected?.showtime.id === item.showtime.id ? 'shadow-[4px_4px_0_var(--color-highlight),inset_0_-3px_0_var(--color-highlight)]' : '',
              timingState(item.showtime.start_time) === 'warning' ? 'border-[#f59e0b]' : 'border-ink',
              timingState(item.showtime.start_time) === 'past' ? 'opacity-[0.72] [filter:grayscale(0.8)_saturate(0.25)]' : ''
            ]"
            :style="[{ top: `calc(var(--timeline-row-heading-height) + ${16 + item.lane * 80}px)`, left: `calc(var(--timeline-label-width) + ${item.showtime.start_offset_minutes * pixelsPerMinute}px)`, width: `${item.width}px` }, planningImageStyle(item.showtime.backdrop_url, item.showtime.poster_url)]"
            :aria-label="`${item.showtime.movie.title}, ${item.theater.name}, ${formatParisTime(item.showtime.start_time)}${item.showtime.language ? `, ${languageLabel(item.showtime.language, item.showtime.movie.original_language)}` : ''}, ${formatLabel(item.showtime.format)}${showtimeTimingSuffix(timingState(item.showtime.start_time))}${timingState(item.showtime.start_time) === 'past' ? ', réservation indisponible' : ''}`"
            :aria-expanded="selected?.showtime.id === item.showtime.id && selected?.theater.id === item.theater.id"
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
                :logo-class="planningImageUrl(item.showtime.backdrop_url, item.showtime.poster_url) ? 'brightness-0 invert' : ''"
                decorative
              />
              <TheaterName
                v-else
                :name="item.theater.name"
                :provider="item.theater.provider"
                :logo-class="planningImageUrl(item.showtime.backdrop_url, item.showtime.poster_url) ? 'brightness-0 invert' : ''"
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
                :logo-class="planningImageUrl(item.showtime.backdrop_url, item.showtime.poster_url) ? 'brightness-0 invert' : ''"
                decorative
              />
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

    <Transition
      enter-active-class="transition duration-300 ease-out motion-reduce:transition-none"
      enter-from-class="translate-x-full"
      enter-to-class="translate-x-0"
      leave-active-class="transition duration-200 ease-in motion-reduce:transition-none"
      leave-from-class="translate-x-0"
      leave-to-class="translate-x-full"
    >
      <aside
        v-if="selected"
        ref="inspector"
        id="timeline-showtime-inspector"
        class="fixed inset-y-0 right-0 z-50 flex w-full max-w-[29rem] flex-col overflow-y-auto border-l-2 border-ink bg-[#f8f7f2] shadow-[-8px_0_0_#27272a] [background-image:linear-gradient(rgba(39,39,42,0.055)_1px,transparent_1px),linear-gradient(90deg,rgba(39,39,42,0.055)_1px,transparent_1px)] [background-size:28px_28px]"
        aria-labelledby="timeline-showtime-inspector-title"
      >
        <div class="relative h-48 shrink-0 overflow-hidden bg-ink sm:h-56">
          <div
            v-if="safeBackdropUrl(selected.showtime.backdrop_url)"
            class="absolute inset-0"
            :style="selectedBackdropStyle(selected.showtime.backdrop_url)"
            aria-hidden="true"
          />
          <div
            v-else
            class="absolute inset-0 flex items-center justify-center bg-gradient-to-br from-ink to-black"
            aria-hidden="true"
          >
            <Film :size="42" class="text-white/40" />
          </div>
          <div
            class="absolute inset-0 bg-gradient-to-t from-black/80 via-black/20 to-black/40"
            aria-hidden="true"
          />
          <button
            ref="inspectorCloseButton"
            type="button"
            class="absolute top-4 right-4 inline-flex size-10 items-center justify-center border-2 border-white bg-ink text-white hover:bg-primary focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent"
            aria-label="Fermer les détails de la séance"
            @click="closeInspector()"
          >
            <X :size="20" aria-hidden="true" />
          </button>
        </div>

        <div class="relative flex-1 px-5 pb-6 sm:px-6">
          <div
            class="relative -mt-16 mb-5 h-40 w-[108px] overflow-hidden border-2 border-ink bg-[#e8e6de] shadow-[5px_5px_0_#27272a]"
          >
            <PosterImage
              :src="selected.showtime.poster_url"
              :alt="`Affiche de ${selected.showtime.movie.title}`"
              sizes="108px"
              :reset-key="`${selected.theater.id}:${selected.showtime.id}`"
              class="h-full w-full"
              image-class="h-full w-full object-cover"
              fallback-class="gap-2 px-2 text-center text-xs font-medium text-muted"
              :fallback-icon-size="28"
            />
            <WatchedBadge :slug="selected.showtime.movie.slug" />
          </div>

          <p
            class="font-mono text-[10px] font-black uppercase tracking-[0.14em] text-primary"
          >
            Séance sélectionnée
          </p>
          <h2
            id="timeline-showtime-inspector-title"
            class="mt-2 text-3xl font-black leading-[0.95] tracking-[-0.045em] text-ink"
          >
            {{ selected.showtime.movie.title }}
          </h2>
          <p
            v-if="selected.showtime.movie.runtime_minutes > 0"
            class="mt-3 font-mono text-[10px] font-black uppercase tracking-[0.1em] text-ink"
          >
            {{ selected.showtime.movie.runtime_minutes }} min
          </p>

          <dl
            class="mt-6 grid grid-cols-[auto_minmax(0,1fr)] gap-x-5 gap-y-4 border-y-2 border-ink py-5 text-sm"
          >
            <dt class="font-medium text-ink">Date</dt>
            <dd class="text-right font-medium capitalize text-ink">
              {{ formatLongDate(timeline.date) }}
            </dd>
            <dt class="font-medium text-ink">Horaire</dt>
            <dd
              class="flex items-center justify-end gap-2 font-semibold text-ink"
            >
              <Clock3 :size="16" class="text-primary" aria-hidden="true" />
              {{ formatParisTime(selected.showtime.start_time) }}
              <template v-if="selectedEnd"
                >→
                <ShowtimeEndTime
                  :end="selectedEnd"
                  :advertised-start="selected.showtime.start_time"
                  :runtime-minutes="selected.showtime.movie.runtime_minutes"
                /></template
              >
            </dd>
            <dt class="font-medium text-ink">Cinéma</dt>
            <dd class="text-right font-medium text-ink">
              <TheaterName
                :name="selected.theater.name"
                :provider="selected.theater.provider"
              />
            </dd>
            <dt class="font-medium text-ink">Ville</dt>
            <dd class="text-right font-medium text-ink">
              {{ selected.theater.city }}
            </dd>
            <dt class="font-medium text-ink">Salle</dt>
            <dd class="text-right font-medium text-ink">
              {{ selected.showtime.room }}
            </dd>
            <dt class="font-medium text-ink">Version</dt>
            <dd class="text-right font-medium text-ink">
              <template v-if="selected.showtime.language"
                ><LanguageText
                  :text="languageLabel(selected.showtime.language, selected.showtime.movie.original_language)"
                />
                ·
              </template><ShowtimeFormat :format="selected.showtime.format" />
            </dd>
          </dl>

          <p
            v-if="timingState(selected.showtime.start_time) === 'warning'"
            class="mt-4 inline-flex items-center gap-1.5 text-sm font-black text-amber-800"
          >
            <AlertTriangle :size="16" aria-hidden="true" />
            Séance commencée
          </p>
          <p
            v-else-if="timingState(selected.showtime.start_time) === 'past'"
            class="mt-4 text-sm font-black text-muted"
          >
            Séance passée, réservation indisponible
          </p>

          <div class="mt-6 flex flex-col gap-3 sm:flex-row">
            <BookingLink
              :url="timingState(selected.showtime.start_time) === 'past' ? null : selected.showtime.booking_url"
              :provider="selected.showtime.provider"
              :showtime-id="selected.showtime.id"
              :theater-id="selected.theater.id"
            />
            <NuxtLink
              :to="`/film/${selected.showtime.movie.slug}`"
              class="inline-flex h-10 items-center justify-center border-2 border-ink bg-surface px-5 text-sm font-black text-ink hover:bg-[#e8e6de] focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent"
            >
              Voir le film
            </NuxtLink>
          </div>
        </div>
      </aside>
    </Transition>
  </section>
</template>

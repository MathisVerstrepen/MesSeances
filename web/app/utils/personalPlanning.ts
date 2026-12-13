import type {
  PlanningBlock,
  PlanningItem,
  PlanningView,
} from '../types/planning.ts'
import type { ShowtimeInspectorItem } from '../types/showtimeInspector.ts'
import { addCalendarDays, isCalendarDate, parisCalendarDate } from './date.ts'
import { resolveShowtimeEnd } from './showtimeEnd.ts'
import { showtimeInspectorKey } from './showtimeInspector.ts'
import { showtimeTimingState } from './showtimeTiming.ts'
import { theaterDisplayName } from './theaterDisplayName.ts'

export const MINUTES_PER_DAY = 24 * 60
/** Length shown for a showtime whose end and runtime are both unknown. */
export const UNKNOWN_PLANNING_DURATION_MINUTES = 120
export const PLANNING_VIEWS: readonly PlanningView[] = [
  'jour',
  '3-jours',
  'semaine',
  'mois',
]
export const PLANNING_VIEW_LABELS = {
  jour: 'Jour',
  '3-jours': '3 jours',
  semaine: 'Semaine',
  mois: 'Mois',
} as const satisfies Record<PlanningView, string>
/** Days shown by the 3-day view, starting with its date. */
export const THREE_DAY_COUNT = 3
export const WEEKDAY_LABELS = [
  { value: 1, short: 'Lun', long: 'lundi' },
  { value: 2, short: 'Mar', long: 'mardi' },
  { value: 3, short: 'Mer', long: 'mercredi' },
  { value: 4, short: 'Jeu', long: 'jeudi' },
  { value: 5, short: 'Ven', long: 'vendredi' },
  { value: 6, short: 'Sam', long: 'samedi' },
  { value: 7, short: 'Dim', long: 'dimanche' },
] as const

const parisClock = new Intl.DateTimeFormat('en-CA', {
  timeZone: 'Europe/Paris',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
})
const monthYear = new Intl.DateTimeFormat('fr-FR', {
  timeZone: 'UTC',
  month: 'long',
  year: 'numeric',
})
const dayMonth = new Intl.DateTimeFormat('fr-FR', {
  timeZone: 'UTC',
  day: 'numeric',
  month: 'short',
})
const dayMonthYear = new Intl.DateTimeFormat('fr-FR', {
  timeZone: 'UTC',
  day: 'numeric',
  month: 'short',
  year: 'numeric',
})
const longDay = new Intl.DateTimeFormat('fr-FR', {
  timeZone: 'UTC',
  weekday: 'long',
  day: 'numeric',
  month: 'long',
  year: 'numeric',
})

function utcNoon(date: string) {
  const [year = 0, month = 1, day = 1] = date.split('-').map(Number)
  return new Date(Date.UTC(year, month - 1, day, 12))
}

/** ISO weekday of a calendar date: 1 = Monday ... 7 = Sunday. */
export function isoWeekday(date: string): number {
  return ((utcNoon(date).getUTCDay() + 6) % 7) + 1
}

export function startOfWeek(date: string): string {
  return addCalendarDays(date, 1 - isoWeekday(date))
}

export function weekDates(date: string): string[] {
  const monday = startOfWeek(date)
  return Array.from({ length: 7 }, (_, index) => addCalendarDays(monday, index))
}

/** Whole weeks, Monday first, covering the month of the date. */
export function monthGridDates(date: string): string[] {
  const first = `${date.slice(0, 7)}-01`
  const start = startOfWeek(first)
  const last = addCalendarDays(shiftMonth(first, 1), -1)
  const end = addCalendarDays(startOfWeek(last), 6)
  const dates: string[] = []
  for (let day = start; day <= end; day = addCalendarDays(day, 1))
    dates.push(day)
  return dates
}

function shiftMonth(date: string, months: number): string {
  const [year = 0, month = 1, day = 1] = date.split('-').map(Number)
  const target = new Date(Date.UTC(year, month - 1 + months, 1, 12))
  const lastDay = new Date(
    Date.UTC(target.getUTCFullYear(), target.getUTCMonth() + 1, 0, 12),
  ).getUTCDate()
  return [
    target.getUTCFullYear(),
    String(target.getUTCMonth() + 1).padStart(2, '0'),
    String(Math.min(day, lastDay)).padStart(2, '0'),
  ].join('-')
}

export function viewDates(view: PlanningView, date: string): string[] {
  if (view === 'jour') return [date]
  if (view === '3-jours')
    return Array.from({ length: THREE_DAY_COUNT }, (_, index) =>
      addCalendarDays(date, index),
    )
  if (view === 'semaine') return weekDates(date)
  return monthGridDates(date)
}

/** The date one period before (-1) or after (1) in this view. */
export function shiftPlanningDate(
  view: PlanningView,
  date: string,
  direction: -1 | 1,
): string {
  if (view === 'jour') return addCalendarDays(date, direction)
  if (view === '3-jours')
    return addCalendarDays(date, THREE_DAY_COUNT * direction)
  if (view === 'semaine') return addCalendarDays(date, 7 * direction)
  return shiftMonth(date, direction)
}

export function planningPeriodLabel(view: PlanningView, date: string): string {
  if (!isCalendarDate(date)) return ''
  if (view === 'jour') return longDay.format(utcNoon(date))
  if (view === 'mois') return monthYear.format(utcNoon(date))
  const days = viewDates(view, date)
  const first = days[0]!
  const last = days.at(-1)!
  return first.slice(0, 4) === last.slice(0, 4)
    ? `${dayMonth.format(utcNoon(first))} – ${dayMonthYear.format(utcNoon(last))}`
    : `${dayMonthYear.format(utcNoon(first))} – ${dayMonthYear.format(utcNoon(last))}`
}

/**
 * Period a released horizontal swipe of the time grid moves to: 1 for the
 * next one (swiped left), -1 for the previous one, 0 to stay. A swipe turns
 * the page past a quarter of the width, or past 24 px when flung that way
 * (velocity in px/ms, positive to the right).
 */
export function swipeDirection(
  distance: number,
  velocity: number,
  width: number,
): -1 | 0 | 1 {
  const flung =
    Math.abs(velocity) >= 0.35 &&
    Math.sign(velocity) === Math.sign(distance) &&
    Math.abs(distance) >= 24
  if (width <= 0 || (!flung && Math.abs(distance) < width / 4)) return 0
  return distance < 0 ? 1 : -1
}

/** "HH:MM" (end of day "24:00") to minutes since midnight, or NaN. */
export function clockMinutes(value: string): number {
  if (value === '24:00') return MINUTES_PER_DAY
  const match = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(value)
  return match ? Number(match[1]) * 60 + Number(match[2]) : Number.NaN
}

export function minutesClock(minutes: number): string {
  const bounded = Math.max(0, Math.min(MINUTES_PER_DAY, Math.round(minutes)))
  return `${String(Math.floor(bounded / 60)).padStart(2, '0')}:${String(bounded % 60).padStart(2, '0')}`
}

/** "09:00" → "9h", "09:30" → "9h30". */
export function formatClockLabel(value: string): string {
  const minutes = clockMinutes(value)
  if (!Number.isFinite(minutes)) return value
  const hours = Math.floor(minutes / 60)
  const rest = minutes % 60
  return rest ? `${hours}h${String(rest).padStart(2, '0')}` : `${hours}h`
}

/** Paris calendar date and minute of day of an instant. */
export function parisPosition(
  iso: string,
): { date: string; minutes: number } | null {
  const instant = new Date(iso)
  if (Number.isNaN(instant.getTime())) return null
  const parts = parisClock.formatToParts(instant)
  const part = (type: Intl.DateTimeFormatPartTypes) =>
    Number(parts.find((item) => item.type === type)?.value)
  return {
    date: `${String(part('year')).padStart(4, '0')}-${String(part('month')).padStart(2, '0')}-${String(part('day')).padStart(2, '0')}`,
    minutes: part('hour') * 60 + part('minute'),
  }
}

export interface PlanningInterval {
  start: string
  end: string
  /** False when the end is a guess from the runtime or a default length. */
  endKnown: boolean
}

export function planningItemInterval(item: PlanningItem): PlanningInterval {
  const resolved = resolveShowtimeEnd(item)
  if (resolved)
    return { start: item.start_time, end: resolved.time, endKnown: true }
  const minutes =
    item.movie_runtime_minutes > 0
      ? item.movie_runtime_minutes
      : UNKNOWN_PLANNING_DURATION_MINUTES
  const start = Date.parse(item.start_time)
  return {
    start: item.start_time,
    end: new Date(start + minutes * 60_000).toISOString(),
    endKnown: false,
  }
}

export interface DaySpan {
  date: string
  start: number
  end: number
  continuesBefore: boolean
  continuesAfter: boolean
}

/** Splits an interval into one span per Paris day it covers. */
export function daySpans(start: string, end: string): DaySpan[] {
  const from = parisPosition(start)
  const to = parisPosition(end)
  if (!from || !to || Date.parse(end) <= Date.parse(start)) return []
  const spans: DaySpan[] = []
  for (
    let date = from.date, guard = 0;
    date <= to.date && guard < 32;
    date = addCalendarDays(date, 1), guard++
  ) {
    const spanStart = date === from.date ? from.minutes : 0
    const spanEnd = date === to.date ? to.minutes : MINUTES_PER_DAY
    if (spanEnd <= spanStart) continue
    spans.push({
      date,
      start: spanStart,
      end: spanEnd,
      continuesBefore: date !== from.date,
      continuesAfter: date !== to.date,
    })
  }
  return spans
}

export interface PlanningSegment extends DaySpan {
  item: PlanningItem
  endKnown: boolean
}

/** Planned showtimes per Paris day, in start order. */
export function segmentsByDate(
  items: readonly PlanningItem[],
): Map<string, PlanningSegment[]> {
  const result = new Map<string, PlanningSegment[]>()
  for (const item of items) {
    const interval = planningItemInterval(item)
    for (const span of daySpans(interval.start, interval.end)) {
      const segment = { ...span, item, endKnown: interval.endKnown }
      const list = result.get(span.date)
      if (list) list.push(segment)
      else result.set(span.date, [segment])
    }
  }
  for (const list of result.values())
    list.sort(
      (a, b) =>
        a.start - b.start ||
        b.end - a.end ||
        a.item.movie_title.localeCompare(b.item.movie_title, 'fr'),
    )
  return result
}

export interface BlockOccurrence {
  block: PlanningBlock
  date: string
  start: number
  end: number
}

export function blockAppliesOn(block: PlanningBlock, date: string): boolean {
  return block.date
    ? block.date === date
    : block.weekdays.includes(isoWeekday(date))
}

export function blocksOn(
  blocks: readonly PlanningBlock[],
  date: string,
): BlockOccurrence[] {
  return blocks
    .filter((block) => blockAppliesOn(block, date))
    .map((block) => ({
      block,
      date,
      start: clockMinutes(block.start),
      end: clockMinutes(block.end),
    }))
    .filter(
      (occurrence) =>
        Number.isFinite(occurrence.start) &&
        Number.isFinite(occurrence.end) &&
        occurrence.end > occurrence.start,
    )
    .sort((a, b) => a.start - b.start || b.end - a.end)
}

export interface Placed<T> {
  value: T
  column: number
  columns: number
}

/**
 * Side-by-side columns for overlapping entries, like a desktop calendar:
 * each group of transitively overlapping entries shares its column count.
 */
export function layoutColumns<T>(
  entries: readonly T[],
  start: (entry: T) => number,
  end: (entry: T) => number,
): Placed<T>[] {
  const sorted = [...entries].sort(
    (a, b) => start(a) - start(b) || end(b) - end(a),
  )
  const placed: Placed<T>[] = []
  let group: Placed<T>[] = []
  let columnEnds: number[] = []
  let groupEnd = Number.NEGATIVE_INFINITY
  const closeGroup = () => {
    for (const entry of group) entry.columns = columnEnds.length
    group = []
    columnEnds = []
  }
  for (const entry of sorted) {
    if (group.length && start(entry) >= groupEnd) {
      closeGroup()
      groupEnd = Number.NEGATIVE_INFINITY
    }
    let column = columnEnds.findIndex((columnEnd) => columnEnd <= start(entry))
    if (column === -1) column = columnEnds.length
    columnEnds[column] = end(entry)
    groupEnd = Math.max(groupEnd, end(entry))
    const value = { value: entry, column, columns: 1 }
    group.push(value)
    placed.push(value)
  }
  closeGroup()
  return placed
}

export interface PlanningConflicts {
  blocks: PlanningBlock[]
  items: PlanningItem[]
}

/** Unavailable hours and other planned showtimes overlapping an interval. */
export function planningConflicts(
  interval: { start: string; end: string },
  items: readonly PlanningItem[],
  blocks: readonly PlanningBlock[],
  ignoreKey = '',
): PlanningConflicts {
  const start = Date.parse(interval.start)
  const end = Date.parse(interval.end)
  const conflictingBlocks = new Set<PlanningBlock>()
  for (const span of daySpans(interval.start, interval.end))
    for (const occurrence of blocksOn(blocks, span.date))
      if (span.start < occurrence.end && span.end > occurrence.start)
        conflictingBlocks.add(occurrence.block)
  const conflictingItems = items.filter((item) => {
    if (planningItemKey(item) === ignoreKey) return false
    const other = planningItemInterval(item)
    return Date.parse(other.start) < end && Date.parse(other.end) > start
  })
  return { blocks: [...conflictingBlocks], items: conflictingItems }
}

export function planningItemKey(item: PlanningItem): string {
  return showtimeInspectorKey(item.theater_id, item.showtime_id)
}

/** The planned showtime's cinema as the site names it: "Megarama Annecy". */
export function planningTheaterName(
  item: Pick<PlanningItem, 'theater_name' | 'city'>,
): string {
  return theaterDisplayName({ name: item.theater_name, city: item.city })
}

export function planningInspectorItem(
  item: PlanningItem,
): ShowtimeInspectorItem {
  return {
    key: planningItemKey(item),
    showtimeId: item.showtime_id,
    provider: item.provider,
    theaterId: item.theater_id,
    theaterProvider: item.theater_provider,
    theaterSlug: item.theater_slug,
    theaterName: planningTheaterName(item),
    city: item.city,
    citySlug: item.city_slug,
    movieSlug: item.movie_slug,
    movieTitle: item.movie_title,
    movieOriginalLanguage: item.movie_original_language,
    movieRuntimeMinutes: item.movie_runtime_minutes,
    serviceDate: item.service_date,
    advertisedStartTime: item.start_time,
    end: resolveShowtimeEnd(item),
    language: item.language,
    format: item.format,
    room: item.room,
    bookingUrl: item.booking_url,
    movieUrl: item.movie_url ?? null,
    posterUrl: item.poster_url,
    backdropUrl: item.backdrop_url,
  }
}

export function blockLabel(block: Pick<PlanningBlock, 'label'>): string {
  return block.label || 'Indisponible'
}

/** "Lun–Ven", "Sam, Dim", "Tous les jours" or the one-off date. */
export function blockRecurrenceLabel(block: PlanningBlock): string {
  if (block.date) return dayMonthYear.format(utcNoon(block.date))
  const days = [...block.weekdays].sort((a, b) => a - b)
  if (days.length === 7) return 'Tous les jours'
  const contiguous =
    days.length > 2 && days.every((day, index) => day === days[0]! + index)
  const short = (day: number) =>
    WEEKDAY_LABELS.find((label) => label.value === day)?.short ?? ''
  return contiguous
    ? `${short(days[0]!)}–${short(days.at(-1)!)}`
    : days.map(short).join(', ')
}

/**
 * Planned showtimes not yet over their start grace period whose Paris day
 * falls within `days` days from today (today included), in start order.
 */
export function upcomingPlanningItems(
  items: readonly PlanningItem[],
  now: number,
  days = 7,
): PlanningItem[] {
  const today = parisCalendarDate(new Date(now).toISOString())
  const lastDay = addCalendarDays(today, days - 1)
  return items
    .filter((item) => {
      const day = parisCalendarDate(item.start_time)
      return (
        !!day &&
        day <= lastDay &&
        showtimeTimingState(item.start_time, now) !== 'past'
      )
    })
    .sort(
      (a, b) =>
        Date.parse(a.start_time) - Date.parse(b.start_time) ||
        a.movie_title.localeCompare(b.movie_title, 'fr'),
    )
}

import type {
  AdminSyncProviderState,
  AdminSyncScheduleItem,
  AdminSyncScheduleRun,
  AdminSyncScheduleTarget,
} from '../types/api.ts'
import {
  adminSyncScheduleDraftFromItem,
  type AdminSyncScheduleDraft,
} from './adminSyncSchedules.ts'
import {
  ADMIN_SYNC_WEEKDAYS,
  clockMinutes,
  DAY_MINUTES,
  formatClock,
  nextDraftRuns,
  readCronPlan,
  shiftScheduleDraft,
  WEEK_MINUTES,
} from './adminSyncScheduleTime.ts'
import {
  ADMIN_SYNC_SCHEDULE_TARGET_LABELS,
  ADMIN_SYNC_SCHEDULE_TARGETS,
} from './adminSyncScheduleTargets.ts'

/** One schedule of the page, with its unsaved changes. */
export interface AdminSyncScheduleEntry {
  key: string
  target: AdminSyncScheduleTarget
  /** Null until the first save. */
  persisted: AdminSyncScheduleItem | null
  draft: AdminSyncScheduleDraft
  dirty: boolean
  /** Deleted on the next save. */
  removed: boolean
  error: string
}

export interface AdminSyncScheduleRow {
  key: string
  target: AdminSyncScheduleTarget
  name: string
  entry: AdminSyncScheduleEntry
  available: boolean
  /** Really started by the scheduler once the changes are saved. */
  active: boolean
  /** Departures in a day, in minutes. Empty when they cannot be known. */
  departures: number[]
  /** 0 is Monday; null for a cron expression that filters dates. */
  weekdays: number[] | null
  median: number | null
  longest: number | null
  /** Minutes until the next departure, when it comes within the hour. */
  gap: number | null
  /** Seconds left before the next departure after the longest run. */
  margin: number | null
  /** Other sources that leave at the same time. */
  simultaneous: string[]
  lastRun: AdminSyncScheduleRun | null
  lastState: AdminSyncProviderState | null
}

export type AdminSyncScheduleFilter =
  | 'all'
  | 'failed'
  | 'overlap'
  | 'disabled'
  | 'unscheduled'

const GAP_LIMIT = 60
/** Assumed length of a run whose duration was never recorded. */
const UNKNOWN_RUN_MINUTES = 5
const EVERY_DAY = ADMIN_SYNC_WEEKDAYS.map((_, index) => index)

export function runState(
  run: AdminSyncScheduleRun | null | undefined,
): AdminSyncProviderState | null {
  return run?.attempts.at(-1)?.state ?? null
}

function plannedDays(
  draft: AdminSyncScheduleDraft,
  /** Runs announced by the API; null when it has not read this draft yet. */
  nextRuns: readonly string[] | null,
): Pick<AdminSyncScheduleRow, 'departures' | 'weekdays'> {
  if (draft.kind === 'cron') {
    const plan = nextRuns && readCronPlan(draft.expression, nextRuns)
    return { departures: plan?.minutes ?? [], weekdays: plan?.weekdays ?? null }
  }
  const start = clockMinutes(draft.time)
  return {
    departures: start === null ? [] : [start],
    weekdays:
      draft.kind === 'daily'
        ? EVERY_DAY
        : ADMIN_SYNC_WEEKDAYS.flatMap((day, index) =>
            draft.weekdays.includes(day.value) ? [index] : [],
          ),
  }
}

/** A row whose new time is not valid yet stays where it was. */
function sortMinute({ departures, entry }: AdminSyncScheduleRow): number {
  const { persisted } = entry
  const saved = persisted
    ? plannedDays(
        adminSyncScheduleDraftFromItem(persisted),
        persisted.next_runs,
      )
    : null
  return departures[0] ?? saved?.departures[0] ?? Number.POSITIVE_INFINITY
}

interface Departure {
  row: AdminSyncScheduleRow
  /** Minute of the week, 0 being Monday at midnight. */
  at: number
}

/** Every departure of a week in running order; ties keep the row order. */
function weekDepartures(rows: readonly AdminSyncScheduleRow[]): Departure[] {
  return rows
    .filter((row) => row.active)
    .flatMap((row) =>
      (row.weekdays ?? EVERY_DAY).flatMap((day) =>
        row.departures.map((minute) => ({
          row,
          at: day * DAY_MINUTES + minute,
        })),
      ),
    )
    .sort((left, right) => left.at - right.at)
}

function compareRows(
  left: AdminSyncScheduleRow,
  right: AdminSyncScheduleRow,
): number {
  const id = (row: AdminSyncScheduleRow) =>
    row.entry.persisted
      ? Number(row.entry.persisted.id)
      : Number.POSITIVE_INFINITY
  const starts = [sortMinute(left), sortMinute(right)] as const
  if (starts[0] !== starts[1]) return starts[0] - starts[1]
  return id(left) === id(right) ? 0 : id(left) - id(right)
}

/** Rows sorted by time, that is in running order. */
export function buildAdminSyncScheduleRows(
  entries: readonly AdminSyncScheduleEntry[],
  availableTargets: readonly AdminSyncScheduleTarget[],
): AdminSyncScheduleRow[] {
  const rows = entries
    .map((entry): AdminSyncScheduleRow => {
      const history = entry.persisted?.history
      const lastRun = history?.recent_runs[0] ?? null
      const available = availableTargets.includes(entry.target)
      return {
        key: entry.key,
        target: entry.target,
        name: ADMIN_SYNC_SCHEDULE_TARGET_LABELS[entry.target],
        entry,
        available,
        active: entry.draft.enabled && available && !entry.removed,
        ...plannedDays(
          entry.draft,
          entry.dirty ? null : (entry.persisted?.next_runs ?? null),
        ),
        median: history?.median_duration_seconds ?? null,
        longest: history?.max_duration_seconds ?? null,
        gap: null,
        margin: null,
        simultaneous: [],
        lastRun,
        lastState: runState(lastRun),
      }
    })
    .sort(compareRows)

  const departures = weekDepartures(rows)
  departures.forEach(({ row, at }, index) => {
    if (departures.length < 2) return
    const next = departures[index + 1]
    // After the last departure of the week comes the first one again.
    const gap = next
      ? next.at - at
      : (departures[0]?.at ?? at) + WEEK_MINUTES - at
    if (gap < GAP_LIMIT) row.gap = Math.min(gap, row.gap ?? gap)
  })
  const simultaneous = Map.groupBy(departures, (departure) => departure.at)
  for (const group of simultaneous.values()) {
    for (const { row } of group) {
      for (const other of group) {
        if (other.row !== row && !row.simultaneous.includes(other.row.name))
          row.simultaneous.push(other.row.name)
      }
    }
  }
  for (const row of rows) {
    if (row.gap !== null && row.longest !== null)
      row.margin = row.gap * 60 - row.longest
  }
  return rows
}

/** Sources that no schedule starts. */
export function unscheduledTargets(
  entries: readonly AdminSyncScheduleEntry[],
): AdminSyncScheduleTarget[] {
  return ADMIN_SYNC_SCHEDULE_TARGETS.filter(
    (target) => !entries.some((entry) => entry.target === target),
  )
}

export function matchesScheduleFilter(
  row: AdminSyncScheduleRow,
  filter: AdminSyncScheduleFilter,
): boolean {
  if (filter === 'all') return true
  if (filter === 'failed') return row.lastState === 'failed'
  if (filter === 'overlap') return row.margin !== null && row.margin < 0
  if (filter === 'disabled') return !row.entry.draft.enabled
  return false
}

export function runsOnWeekday(
  row: AdminSyncScheduleRow,
  weekday: number,
): boolean {
  return row.weekdays?.includes(weekday) ?? true
}

const searchable = (value: string) =>
  value
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()

export function matchesScheduleSearch(name: string, search: string): boolean {
  return searchable(name).includes(searchable(search.trim()))
}

export function nextRowRuns(
  row: AdminSyncScheduleRow,
  now: number,
  count: number,
): number[] {
  const { draft, dirty, persisted } = row.entry
  if (draft.kind !== 'cron') return nextDraftRuns(draft, now, count)
  // Only the API reads a cron expression: nothing is announced before the save.
  if (dirty || !persisted) return []
  return persisted.next_runs
    .map((run) => Date.parse(run))
    .filter((run) => run > now)
    .slice(0, count)
}

interface Occupation extends Departure {
  /** Minutes spent waiting for the previous runs to finish. */
  wait: number
  end: number
}

/** Only one sync runs at a time: each departure waits for the previous one. */
function weekOccupations(
  rows: readonly AdminSyncScheduleRow[],
  minutes: (row: AdminSyncScheduleRow) => number,
): Occupation[] {
  const departures = weekDepartures(rows)
  let free = Number.NEGATIVE_INFINITY
  let occupations: Occupation[] = []
  // The second pass knows what Sunday night leaves to Monday morning.
  for (let pass = 0; pass < 2; pass += 1) {
    occupations = departures.map((departure) => {
      const start = Math.max(departure.at, free)
      free = start + minutes(departure.row)
      return { ...departure, wait: start - departure.at, end: free }
    })
    free -= WEEK_MINUTES
  }
  return occupations
}

export interface StripBlock {
  id: string
  key: string
  label: string
  /** Minute of the day, after the wait. */
  start: number
  minutes: number
  /** Part of the longest run that reaches the next departure. */
  overflow: number
  waiting: boolean
  unknown: boolean
  failed: boolean
}

export interface StripWindow {
  from: number
  through: number
}

export interface ScheduleStrip {
  windows: StripWindow[]
  blocks: StripBlock[]
}

/**
 * All runs of a day on one line. Without a weekday, the seven days are merged.
 * Stretches of more than an hour without any run are cut out.
 */
export function buildScheduleStrip(
  rows: readonly AdminSyncScheduleRow[],
  weekday: number | null,
): ScheduleStrip {
  const blocks = new Map<string, StripBlock>()
  for (const { row, at, wait } of weekOccupations(
    rows,
    (item) => (item.median ?? 0) / 60,
  )) {
    if (weekday !== null && Math.floor(at / DAY_MINUTES) !== weekday) continue
    const minute = at % DAY_MINUTES
    const id = `${row.key}-${minute}`
    const start = minute + wait
    const known = blocks.get(id)
    if (known && known.start >= start) continue
    blocks.set(id, {
      id,
      key: row.key,
      label: `${formatClock(minute)} ${row.name}`,
      start,
      minutes: (row.median ?? 0) / 60,
      overflow:
        wait === 0 && row.margin !== null && row.margin < 0
          ? ((row.longest ?? 0) - (row.median ?? 0)) / 60
          : 0,
      waiting: wait > 0,
      unknown: row.median === null,
      failed: row.lastState === 'failed',
    })
  }
  const sorted = [...blocks.values()].sort(
    (left, right) => left.start - right.start,
  )
  const windows: StripWindow[] = []
  let busyUntil = Number.NEGATIVE_INFINITY
  for (const block of sorted) {
    const from = Math.floor(block.start / 15) * 15
    const end = block.start + block.minutes + block.overflow
    const through = Math.min(DAY_MINUTES, Math.ceil((end + 10) / 15) * 15)
    const last = windows.at(-1)
    if (last && block.start - busyUntil <= GAP_LIMIT)
      last.through = Math.max(last.through, through)
    else windows.push({ from, through })
    busyUntil = Math.max(busyUntil, end)
  }
  // Nothing worth cutting: show the whole day.
  if (
    windows.length < 2 &&
    (windows[0] === undefined || isWholeDay(windows[0]))
  )
    return { windows: [{ from: 0, through: DAY_MINUTES }], blocks: sorted }
  return { windows, blocks: sorted }
}

function isWholeDay(window: StripWindow): boolean {
  return window.from <= 60 && window.through >= DAY_MINUTES - 60
}

/** Width in pixels of a cut, and of the margin on both sides of the strip. */
export const STRIP_CUT = 26
export const STRIP_EDGE = 12

function stripMinutes(windows: readonly StripWindow[]): number {
  return windows.reduce(
    (total, window) => total + window.through - window.from,
    0,
  )
}

function stripFixedWidth(windows: readonly StripWindow[]): number {
  return STRIP_CUT * (windows.length - 1) + 2 * STRIP_EDGE
}

/** CSS length of a duration on the strip. */
export function stripLength(
  windows: readonly StripWindow[],
  minutes: number,
): string {
  const share = minutes / stripMinutes(windows)
  return `calc((100% - ${stripFixedWidth(windows)}px) * ${share.toFixed(6)})`
}

/** CSS position of a minute of the day on the strip. */
export function stripPosition(
  windows: readonly StripWindow[],
  minute: number,
): string {
  let before = 0
  let index = 0
  for (const window of windows) {
    if (minute <= window.through || index === windows.length - 1) {
      before += Math.max(0, minute - window.from)
      break
    }
    before += window.through - window.from
    index += 1
  }
  const share = before / stripMinutes(windows)
  return `calc((100% - ${stripFixedWidth(windows)}px) * ${share.toFixed(6)} + ${STRIP_CUT * index + STRIP_EDGE}px)`
}

/** Time under the pointer, to five minutes. A cut covers the hours it hides. */
export function stripMinuteAt(
  windows: readonly StripWindow[],
  x: number,
  width: number,
): number {
  const scale = (width - stripFixedWidth(windows)) / stripMinutes(windows)
  let left = STRIP_EDGE
  let minute = windows[0]?.from ?? 0
  for (const [index, window] of windows.entries()) {
    const right = left + (window.through - window.from) * scale
    if (x <= right || index === windows.length - 1) {
      minute = window.from + Math.max(0, x - left) / scale
      break
    }
    const next = windows[index + 1]
    if (next && x < right + STRIP_CUT) {
      minute =
        window.through +
        ((x - right) / STRIP_CUT) * (next.from - window.through)
      break
    }
    left = right + STRIP_CUT
  }
  return Math.min(DAY_MINUTES - 5, Math.round(minute / 5) * 5)
}

export interface StripTick {
  minute: number
  hour: boolean
  label: string
  /** Hidden when the strip is narrow. */
  minor: boolean
}

export function stripTicks(windows: readonly StripWindow[]): StripTick[] {
  const total = stripMinutes(windows)
  return windows.flatMap((window) => {
    const length = window.through - window.from
    const step = total > 600 ? 60 : length <= 120 ? 15 : 30
    const ticks: StripTick[] = []
    for (
      let minute = Math.ceil(window.from / step) * step;
      minute <= window.through;
      minute += step
    )
      ticks.push({
        minute,
        hour: minute % 60 === 0,
        // A label at the very end would run over the cut.
        label: minute + step / 2 > window.through ? '' : formatClock(minute),
        minor: ticks.length > 0 && step === 15,
      })
    return ticks
  })
}

/**
 * Next departures, five minutes apart, where the longest known run of this
 * schedule fits without delaying anyone or waiting.
 */
export function freeScheduleSlots(
  rows: readonly AdminSyncScheduleRow[],
  row: AdminSyncScheduleRow,
  count = 3,
): string[] {
  const sameSource = rows.flatMap((other) =>
    other.target === row.target && other.longest !== null
      ? [other.longest]
      : [],
  )
  const seconds =
    row.longest ?? (sameSource.length ? Math.max(...sameSource) : null)
  const length = seconds === null ? UNKNOWN_RUN_MINUTES : seconds / 60
  const others = rows.filter((other) => other !== row)
  const busy = weekOccupations(others, (other) =>
    other.longest === null ? UNKNOWN_RUN_MINUTES : other.longest / 60,
  )
  const days = row.weekdays?.length ? row.weekdays : EVERY_DAY
  const isFree = (minute: number) =>
    days.every((day) => {
      const start = day * DAY_MINUTES + minute
      return busy.every((run) =>
        [-WEEK_MINUTES, 0, WEEK_MINUTES].every(
          (shift) =>
            start + length <= run.at + shift || start >= run.end + shift,
        ),
      )
    })
  const from = row.departures[0] ?? lastNightDeparture(others)
  const slots: string[] = []
  for (
    let minute = Math.floor(from / 5) * 5 + 5;
    minute <= from + DAY_MINUTES && slots.length < count;
    minute += 5
  ) {
    if (isFree(minute % DAY_MINUTES)) slots.push(formatClock(minute))
  }
  return slots
}

/** Last departure of the busiest stretch of the day: new sources go after it. */
function lastNightDeparture(rows: readonly AdminSyncScheduleRow[]): number {
  const departures = [
    ...new Set(rows.flatMap((row) => (row.active ? row.departures : []))),
  ].sort((left, right) => left - right)
  let best: number[] = []
  let current: number[] = []
  for (const minute of departures) {
    if (minute - (current.at(-1) ?? minute) > GAP_LIMIT) current = []
    current.push(minute)
    if (current.length > best.length) best = current
  }
  return best.at(-1) ?? 0
}

/** Keeps the first time and moves the next ones at least five minutes apart. */
export function spaceScheduleTimes(
  rows: readonly AdminSyncScheduleRow[],
): Map<string, AdminSyncScheduleDraft> {
  const drafts = new Map<string, AdminSyncScheduleDraft>()
  let previous: number | null = null
  for (const row of rows) {
    const start = clockMinutes(row.entry.draft.time)
    if (row.entry.draft.kind === 'cron' || start === null) continue
    const wanted: number =
      previous === null ? start : Math.max(start, previous + 5)
    if (wanted !== start)
      drafts.set(row.key, shiftScheduleDraft(row.entry.draft, wanted - start))
    previous = wanted
  }
  return drafts
}

export interface SlotScale {
  minutes: number
  ticks: number[]
}

/** Common scale of the slot column. Runs over half an hour are cut. */
export function slotScale(rows: readonly AdminSyncScheduleRow[]): SlotScale {
  const longest = Math.max(0, ...rows.map((row) => row.longest ?? 0)) / 60
  const minutes = Math.min(32, Math.max(16, Math.ceil(longest)))
  const step = minutes > 20 ? 10 : 5
  return { minutes, ticks: [1, 2, 3].map((tick) => tick * step) }
}

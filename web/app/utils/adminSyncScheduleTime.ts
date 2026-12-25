import type { AdminSyncWeekday } from '../types/api.ts'
import type { AdminSyncScheduleDraft } from './adminSyncSchedules.ts'

export const DAY_MINUTES = 1440
export const WEEK_MINUTES = 7 * DAY_MINUTES

export const ADMIN_SYNC_WEEKDAYS: ReadonlyArray<{
  value: AdminSyncWeekday
  letter: string
  short: string
  label: string
}> = [
  { value: 'mon', letter: 'L', short: 'Lun', label: 'Lundi' },
  { value: 'tue', letter: 'M', short: 'Mar', label: 'Mardi' },
  { value: 'wed', letter: 'M', short: 'Mer', label: 'Mercredi' },
  { value: 'thu', letter: 'J', short: 'Jeu', label: 'Jeudi' },
  { value: 'fri', letter: 'V', short: 'Ven', label: 'Vendredi' },
  { value: 'sat', letter: 'S', short: 'Sam', label: 'Samedi' },
  { value: 'sun', letter: 'D', short: 'Dim', label: 'Dimanche' },
]

const pad = (value: number) => String(value).padStart(2, '0')

/** `HH:MM` of a minute of the day, wrapping around midnight. */
export function formatClock(minute: number): string {
  const inDay = ((Math.floor(minute) % DAY_MINUTES) + DAY_MINUTES) % DAY_MINUTES
  return `${pad(Math.floor(inDay / 60))}:${pad(inDay % 60)}`
}

export function clockMinutes(time: string): number | null {
  const match = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(time)
  return match ? Number(match[1]) * 60 + Number(match[2]) : null
}

/** Accepts `4:20`, `0420`, `4h20` or `4` and returns `HH:MM`. */
export function parseClockInput(value: string): string | null {
  const match = /^(\d{1,2})(?:\s*[:h.]\s*(\d{2})?|(\d{2}))?$/i.exec(
    value.trim(),
  )
  if (!match) return null
  const time = `${(match[1] ?? '').padStart(2, '0')}:${match[2] ?? match[3] ?? '00'}`
  return clockMinutes(time) === null ? null : time
}

/**
 * Moves a daily or weekly draft. Crossing midnight moves the weekdays too, so
 * that the runs really are earlier or later by that much.
 */
export function shiftScheduleDraft(
  draft: AdminSyncScheduleDraft,
  minutes: number,
): AdminSyncScheduleDraft {
  const start = clockMinutes(draft.time)
  if (draft.kind === 'cron' || start === null) return draft
  const moved = start + minutes
  const days = Math.floor(moved / DAY_MINUTES)
  const order = ADMIN_SYNC_WEEKDAYS.map((day) => day.value)
  return {
    ...draft,
    time: formatClock(moved),
    weekdays:
      days === 0
        ? draft.weekdays
        : draft.weekdays.flatMap(
            (day) => order[(order.indexOf(day) + days + 7) % 7] ?? [],
          ),
  }
}

const parisFormatter = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'Europe/Paris',
  hourCycle: 'h23',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
})

export interface ParisTime {
  year: number
  month: number
  day: number
  /** 0 is Monday. */
  weekday: number
  minute: number
}

export function parisTime(instant: number): ParisTime {
  const parts = new Map(
    parisFormatter
      .formatToParts(instant)
      .map((part) => [part.type, Number(part.value)]),
  )
  const year = parts.get('year') ?? 0
  const month = parts.get('month') ?? 1
  const day = parts.get('day') ?? 1
  return {
    year,
    month,
    day,
    weekday: (new Date(Date.UTC(year, month - 1, day)).getUTCDay() + 6) % 7,
    minute: (parts.get('hour') ?? 0) * 60 + (parts.get('minute') ?? 0),
  }
}

/**
 * Next runs of a daily or weekly draft, as the scheduler computes them: an hour
 * skipped in spring does not run that day, an hour repeated in autumn runs
 * twice. A cron draft returns nothing: only the API reads its expression.
 */
export function nextDraftRuns(
  draft: AdminSyncScheduleDraft,
  now: number,
  count: number,
): number[] {
  const start = clockMinutes(draft.time)
  if (draft.kind === 'cron' || start === null) return []
  const weekdays = new Set(
    draft.kind === 'daily'
      ? ADMIN_SYNC_WEEKDAYS.map((day) => day.value)
      : draft.weekdays,
  )
  const today = parisTime(now)
  const runs: number[] = []
  for (let offset = 0; offset < 7 * (count + 2); offset += 1) {
    const midnight = Date.UTC(today.year, today.month - 1, today.day + offset)
    const weekday = ADMIN_SYNC_WEEKDAYS[(today.weekday + offset) % 7]
    if (!weekday || !weekdays.has(weekday.value)) continue
    // Paris is UTC+2 in summer and UTC+1 in winter.
    for (const zone of [120, 60]) {
      const instant = midnight + (start - zone) * 60_000
      if (instant <= now || parisTime(instant).minute !== start) continue
      runs.push(instant)
      if (runs.length === count) return runs
    }
  }
  return runs
}

const CRON_WEEKDAYS = ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat']

function cronField(
  field: string,
  min: number,
  max: number,
  names: readonly string[] = [],
): number[] | null {
  const values = new Set<number>()
  const value = (text: string) => {
    const named = names.indexOf(text.toLowerCase())
    if (named !== -1) return named
    return /^\d+$/.test(text) ? Number(text) : Number.NaN
  }
  for (const part of field.split(',')) {
    const [range = '', step, ...rest] = part.split('/')
    const [first = '', last, ...extra] = range.split('-')
    const any = range === '*' || range === '?'
    const from = any ? min : value(first)
    const through =
      last === undefined
        ? any || step !== undefined
          ? max
          : from
        : value(last)
    const every = step === undefined ? 1 : value(step)
    if (
      rest.length ||
      extra.length ||
      !(from >= min && through <= max && from <= through && every >= 1)
    )
      return null
    for (let item = from; item <= through; item += every) values.add(item)
  }
  return [...values].sort((left, right) => left - right)
}

export interface CronPlan {
  /** Minutes of the day, sorted. */
  minutes: number[]
  /** 0 is Monday; null when the expression also filters dates or months. */
  weekdays: number[] | null
}

/**
 * Times of a saved cron expression, for display. The runs announced by the API
 * must all be found, otherwise the expression counts as unreadable.
 */
export function readCronPlan(
  expression: string,
  nextRuns: readonly string[],
): CronPlan | null {
  const [minuteField, hourField, dayField, monthField, weekdayField, ...rest] =
    expression.trim().split(/\s+/)
  if (!weekdayField || rest.length) return null
  const minutes = cronField(minuteField ?? '', 0, 59)
  const hours = cronField(hourField ?? '', 0, 23)
  const weekdays = cronField(weekdayField, 0, 6, CRON_WEEKDAYS)
  if (!minutes || !hours || !weekdays) return null
  const anyDate = [dayField, monthField].every(
    (field) => field === '*' || field === '?',
  )
  const plan: CronPlan = {
    minutes: hours.flatMap((hour) =>
      minutes.map((minute) => hour * 60 + minute),
    ),
    weekdays: anyDate
      ? weekdays.map((day) => (day + 6) % 7).sort((left, right) => left - right)
      : null,
  }
  const matches = nextRuns.every((run) => {
    const instant = Date.parse(run)
    if (!Number.isFinite(instant)) return false
    const time = parisTime(instant)
    return (
      plan.minutes.includes(time.minute) &&
      (plan.weekdays?.includes(time.weekday) ?? true)
    )
  })
  return matches ? plan : null
}

/** `3 min 41`, `54 s`, `1 h 05`. */
export function formatScheduleDuration(seconds: number): string {
  const total = Math.max(0, Math.round(seconds))
  if (total < 60) return `${total} s`
  if (total < 3600) return `${Math.floor(total / 60)} min ${pad(total % 60)}`
  return `${Math.floor(total / 3600)} h ${pad(Math.floor((total % 3600) / 60))}`
}

export function formatScheduleMargin(seconds: number): string {
  return seconds < 0
    ? `−${formatScheduleDuration(-seconds)}`
    : formatScheduleDuration(seconds)
}

function shortDate(time: ParisTime): string {
  return `${pad(time.day)}/${pad(time.month)}`
}

/** `21/12 18:00`. */
export function formatRunDate(instant: number): string {
  const time = parisTime(instant)
  return `${shortDate(time)} ${formatClock(time.minute)}`
}

/** `01:00` today, `21/12 18:00` otherwise. */
export function formatPastRun(instant: number, now: number): string {
  return shortDate(parisTime(instant)) === shortDate(parisTime(now))
    ? formatClock(parisTime(instant).minute)
    : formatRunDate(instant)
}

/** `ven. 00:00` within a week, `01/02 00:00` later. */
export function formatNextRun(instant: number, now: number): string {
  const time = parisTime(instant)
  if (instant - now >= WEEK_MINUTES * 60_000) return formatRunDate(instant)
  const day = ADMIN_SYNC_WEEKDAYS[time.weekday]?.short.toLowerCase()
  return `${day}. ${formatClock(time.minute)}`
}

const longDateFormatter = new Intl.DateTimeFormat('fr-FR', {
  timeZone: 'Europe/Paris',
  weekday: 'long',
  day: 'numeric',
  month: 'long',
})

/** `vendredi 25 décembre`. */
export function formatRunDay(instant: number): string {
  return longDateFormatter.format(instant)
}

import type { AdminSyncPoint, AdminSyncSourceRun } from '../types/api.ts'
import { formatRunDate, parisTime } from './adminSyncScheduleTime.ts'

const DAY = 86_400_000

export interface Curve {
  /** SVG path of the line, '' without any point. */
  line: string
  area: string
  /** Abscissas of the failed runs. */
  failures: number[]
}

interface Frame {
  from: number
  through: number
  width: number
  height: number
  max: number
}

interface Spot {
  at: number
  showtimes: number | null
}

const round = (value: number) => Math.round(value * 10) / 10

export function readSpots(points: readonly AdminSyncPoint[]): Spot[] {
  return points.map((point) => ({
    at: Date.parse(point.at),
    showtimes: point.showtimes,
  }))
}

/** Points of the runs list, oldest first. */
export function runSpots(runs: readonly AdminSyncSourceRun[]): Spot[] {
  return runs
    .filter((run) => run.state === 'failed' || run.outcome)
    .map((run) => ({
      at: Date.parse(run.started_at),
      showtimes: run.outcome?.sync.showtimes ?? null,
    }))
    .reverse()
}

export function curveMax(spots: readonly Spot[]): number {
  return Math.max(1, ...spots.map((spot) => spot.showtimes ?? 0))
}

/** The curve starts from zero: a drop keeps its real size. */
export function drawCurve(spots: readonly Spot[], frame: Frame): Curve {
  const { from, through, width, height, max } = frame
  const x = (at: number) => round(((at - from) / (through - from)) * width)
  const y = (value: number) => round(height - (value / max) * (height - 3))
  const drawn = spots.filter((spot) => spot.at <= through)
  const values = drawn.flatMap(({ at, showtimes }) =>
    showtimes === null ? [] : [{ at, showtimes }],
  )
  // The last point before the frame gives the line its slope on the left edge.
  const first = values.findIndex((spot) => spot.at >= from)
  const visible = first === -1 ? [] : values.slice(Math.max(0, first - 1))
  const start = visible[0]
  const end = visible.at(-1)
  const steps = visible.map((spot) => `${x(spot.at)},${y(spot.showtimes)}`)
  const failures = drawn
    .filter((spot) => spot.showtimes === null && spot.at >= from)
    // Whole even when it just happened.
    .map((spot) => Math.min(x(spot.at), width - 1))
  if (!start || !end) return { line: '', area: '', failures }
  return {
    // A single run still shows, as a short dash.
    line:
      steps.length === 1
        ? `M${round(x(start.at) - width / 50)},${y(start.showtimes)}H${x(start.at)}`
        : `M${steps.join('L')}`,
    area:
      steps.length === 1
        ? ''
        : `M${x(start.at)},${height}L${steps.join('L')}L${x(end.at)},${height}Z`,
    failures,
  }
}

export interface WeekCurves {
  current: Curve
  previous: Curve
}

/** The last 7 days over the 7 days before. */
export function drawWeeks(
  points: readonly AdminSyncPoint[],
  now: number,
  width: number,
  height: number,
): WeekCurves {
  const spots = readSpots(points)
  const max = curveMax(spots)
  const frame = { width, height, max }
  return {
    current: drawCurve(spots, { ...frame, from: now - 7 * DAY, through: now }),
    previous: drawCurve(spots, {
      ...frame,
      from: now - 14 * DAY,
      through: now - 7 * DAY,
    }),
  }
}

export interface MonthMark {
  /** Share of the width, from 0 to 1. */
  position: number
  label: string
}

export function monthFrame(now: number): Pick<Frame, 'from' | 'through'> {
  return { from: now - 28 * DAY, through: now }
}

/** Every Monday of the 4 weeks, at midnight in Paris. */
export function monthMarks(now: number): MonthMark[] {
  const { weekday, minute } = parisTime(now)
  const { from, through } = monthFrame(now)
  const monday = now - weekday * DAY - minute * 60_000
  return [3, 2, 1, 0]
    .map((weeks) => monday - weeks * 7 * DAY)
    .filter((at) => at > from)
    .map((at) => ({
      position: (at - from) / (through - from),
      label: formatRunDate(at + DAY / 2).slice(0, 5),
    }))
}

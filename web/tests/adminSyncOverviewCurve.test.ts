import assert from 'node:assert/strict'
import test from 'node:test'
import {
  drawCurve,
  drawWeeks,
  monthMarks,
  runSpots,
} from '../app/utils/adminSyncOverviewCurve.ts'
import { sourceRun } from './helpers/syncOverview.ts'

const now = Date.parse('2026-12-24T13:32:00Z')
const DAY = 86_400_000
const point = (days: number, showtimes: number | null) => ({
  at: new Date(now - days * DAY).toISOString(),
  showtimes,
})

test('both weeks share one scale that starts from zero', () => {
  const { current, previous } = drawWeeks(
    [point(14, 100), point(7, 50), point(0, 100)],
    now,
    300,
    33,
  )
  // The point before the week gives the line its slope on the left edge.
  assert.equal(current.line, 'M-300,3L0,18L300,3')
  assert.equal(previous.area, 'M0,33L0,3L300,18L300,33Z')
})

test('a failed run is a mark, not a hole in the curve', () => {
  const { current } = drawWeeks(
    [point(7, 100), point(3.5, null), point(0, 100)],
    now,
    300,
    33,
  )
  assert.equal(current.line, 'M0,3L300,3')
  assert.deepEqual(current.failures, [150])
  // A failure of this minute stays whole inside the frame.
  assert.deepEqual(drawWeeks([point(0, null)], now, 300, 33).current, {
    line: '',
    area: '',
    failures: [299],
  })
})

test('a single run shows as a dash and no run as nothing', () => {
  const frame = { from: 0, through: 10, width: 100, height: 13, max: 10 }
  assert.equal(drawCurve([{ at: 5, showtimes: 10 }], frame).line, 'M48,3H50')
  assert.deepEqual(drawCurve([], frame), { line: '', area: '', failures: [] })
})

test('runs are drawn oldest first, without those that were skipped', () => {
  const skipped = {
    ...sourceRun('ugc', { failed: true }),
    state: 'skipped' as const,
  }
  assert.deepEqual(
    runSpots([
      sourceRun('ugc', { failed: true }),
      skipped,
      sourceRun('ugc', { startedAt: '2026-12-23T11:00:00Z', showtimes: 5 }),
    ]).map((spot) => spot.showtimes),
    [5, null],
  )
})

test('marks the Mondays of the four weeks', () => {
  const marks = monthMarks(now)
  assert.deepEqual(
    marks.map((mark) => mark.label),
    ['30/11', '07/12', '14/12', '21/12'],
  )
  assert.ok(marks.every((mark) => mark.position > 0 && mark.position < 1))
})

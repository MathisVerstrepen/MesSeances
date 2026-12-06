import assert from 'node:assert/strict'
import test from 'node:test'
import type { PlanningBlock, PlanningItem } from '../app/types/planning.ts'
import {
  blockRecurrenceLabel,
  blocksOn,
  clockMinutes,
  daySpans,
  formatClockLabel,
  isoWeekday,
  layoutColumns,
  minutesClock,
  monthGridDates,
  parisPosition,
  planningConflicts,
  planningInspectorItem,
  planningItemInterval,
  planningPeriodLabel,
  segmentsByDate,
  shiftPlanningDate,
  swipeDirection,
  upcomingPlanningItems,
  viewDates,
  weekDates,
} from '../app/utils/personalPlanning.ts'

function item(overrides: Partial<PlanningItem> = {}): PlanningItem {
  return {
    id: '1',
    showtime_id: 'ugc-showing-1',
    provider: 'ugc',
    theater_id: 'ugc-1',
    theater_provider: 'ugc',
    theater_slug: 'ugc-1',
    theater_name: 'UGC Lille',
    city: 'Lille',
    city_slug: 'lille',
    movie_slug: 'film-a',
    movie_title: 'Film A',
    movie_original_language: 'en',
    movie_runtime_minutes: 100,
    service_date: '2026-12-04',
    start_time: '2026-12-04T19:00:00Z',
    end_time: '2026-12-04T21:00:00Z',
    estimated_end_time: null,
    estimated_end_ads_minutes: null,
    language: 'VOSTFR',
    format: '2D',
    room: 'Salle 1',
    booking_url: null,
    poster_url: null,
    backdrop_url: 'https://image.tmdb.org/t/p/w780/a.jpg',
    listed: true,
    created_at: '2026-12-01T10:00:00Z',
    ...overrides,
  }
}

function block(overrides: Partial<PlanningBlock> = {}): PlanningBlock {
  return {
    id: '1',
    label: 'Travail',
    start: '09:00',
    end: '18:00',
    date: null,
    weekdays: [1, 2, 3, 4, 5],
    created_at: '2026-12-01T10:00:00Z',
    ...overrides,
  }
}

test('calendar periods start on Monday and cover whole weeks', () => {
  assert.equal(isoWeekday('2026-12-04'), 5)
  assert.equal(isoWeekday('2026-12-06'), 7)
  assert.deepEqual(weekDates('2026-12-06'), [
    '2026-11-30',
    '2026-12-01',
    '2026-12-02',
    '2026-12-03',
    '2026-12-04',
    '2026-12-05',
    '2026-12-06',
  ])
  const month = monthGridDates('2026-12-17')
  assert.equal(month[0], '2026-11-30')
  assert.equal(month.at(-1), '2027-01-03')
  assert.equal(month.length % 7, 0)
  assert.equal(monthGridDates('2027-02-10').length, 28)
  assert.deepEqual(viewDates('jour', '2026-12-04'), ['2026-12-04'])
  assert.deepEqual(viewDates('3-jours', '2026-12-31'), [
    '2026-12-31',
    '2027-01-01',
    '2027-01-02',
  ])
})

test('period navigation shifts by day, week or month and clamps month ends', () => {
  assert.equal(shiftPlanningDate('jour', '2026-12-31', 1), '2027-01-01')
  assert.equal(shiftPlanningDate('semaine', '2026-12-04', -1), '2026-11-27')
  assert.equal(shiftPlanningDate('mois', '2027-01-31', 1), '2027-02-28')
  assert.equal(shiftPlanningDate('mois', '2027-01-15', -1), '2026-12-15')
  assert.equal(planningPeriodLabel('mois', '2026-12-04'), 'décembre 2026')
  assert.match(
    planningPeriodLabel('semaine', '2026-12-04'),
    /^30 nov\. – 6 déc\. 2026$/,
  )
  assert.match(planningPeriodLabel('semaine', '2026-12-31'), /2026 – .*2027$/)
})

test('the 3-day view starts on its date and pages by three days', () => {
  assert.equal(shiftPlanningDate('3-jours', '2026-12-06', 1), '2026-12-09')
  assert.equal(shiftPlanningDate('3-jours', '2026-12-06', -1), '2026-12-03')
  assert.deepEqual(
    viewDates('3-jours', shiftPlanningDate('3-jours', '2026-12-06', 1)),
    ['2026-12-09', '2026-12-10', '2026-12-11'],
  )
  assert.match(
    planningPeriodLabel('3-jours', '2026-12-06'),
    /^6 déc\. – 8 déc\. 2026$/,
  )
  assert.match(planningPeriodLabel('3-jours', '2026-12-30'), /2026 – .*2027$/)
})

test('a released swipe turns the page past a quarter or when flung', () => {
  // Slow drags: a quarter of the width decides.
  assert.equal(swipeDirection(-99, 0, 400), 0)
  assert.equal(swipeDirection(-100, 0, 400), 1)
  assert.equal(swipeDirection(120, 0, 400), -1)
  // Flings turn the page early, only the way they were thrown.
  assert.equal(swipeDirection(-30, -0.5, 400), 1)
  assert.equal(swipeDirection(30, 0.5, 400), -1)
  assert.equal(swipeDirection(-30, 0.5, 400), 0)
  assert.equal(swipeDirection(-10, -2, 400), 0)
  assert.equal(swipeDirection(-30, -0.2, 400), 0)
  assert.equal(swipeDirection(-300, 0, 0), 0)
})

test('clock helpers round-trip and accept the end of day', () => {
  assert.equal(clockMinutes('09:30'), 570)
  assert.equal(clockMinutes('24:00'), 1440)
  assert.ok(Number.isNaN(clockMinutes('9:30')))
  assert.equal(minutesClock(1440), '24:00')
  assert.equal(minutesClock(65), '01:05')
  assert.equal(formatClockLabel('09:00'), '9h')
  assert.equal(formatClockLabel('21:05'), '21h05')
})

test('instants are placed in Paris wall-clock time, across daylight saving', () => {
  assert.deepEqual(parisPosition('2026-12-04T19:00:00Z'), {
    date: '2026-12-04',
    minutes: 20 * 60,
  })
  assert.deepEqual(parisPosition('2026-07-04T22:30:00Z'), {
    date: '2026-07-05',
    minutes: 30,
  })
  assert.equal(parisPosition('invalid'), null)
})

test('a late showtime is split at midnight', () => {
  assert.deepEqual(daySpans('2026-12-04T22:00:00Z', '2026-12-05T00:30:00Z'), [
    {
      date: '2026-12-04',
      start: 23 * 60,
      end: 1440,
      continuesBefore: false,
      continuesAfter: true,
    },
    {
      date: '2026-12-05',
      start: 0,
      end: 90,
      continuesBefore: true,
      continuesAfter: false,
    },
  ])
  // Ending exactly at midnight stays on one day.
  assert.equal(
    daySpans('2026-12-04T21:00:00Z', '2026-12-04T23:00:00Z').length,
    1,
  )
  assert.deepEqual(daySpans('2026-12-04T21:00:00Z', '2026-12-04T21:00:00Z'), [])
})

test('unknown ends use the runtime, then a default length', () => {
  const estimated = item({
    end_time: '2026-12-04T19:00:00Z',
    estimated_end_time: '2026-12-04T21:00:00Z',
    estimated_end_ads_minutes: 20,
  })
  assert.deepEqual(planningItemInterval(estimated), {
    start: '2026-12-04T19:00:00Z',
    end: '2026-12-04T21:00:00Z',
    endKnown: true,
  })
  const runtime = planningItemInterval(
    item({ end_time: '2026-12-04T19:00:00Z' }),
  )
  assert.equal(runtime.end, '2026-12-04T20:40:00.000Z')
  assert.equal(runtime.endKnown, false)
  const unknown = planningItemInterval(
    item({ end_time: '2026-12-04T19:00:00Z', movie_runtime_minutes: 0 }),
  )
  assert.equal(unknown.end, '2026-12-04T21:00:00.000Z')
})

test('segments group planned showtimes per day in start order', () => {
  const late = item({
    id: '2',
    showtime_id: 'b',
    start_time: '2026-12-04T22:30:00Z',
    end_time: '2026-12-05T00:30:00Z',
  })
  const early = item({
    id: '3',
    showtime_id: 'c',
    start_time: '2026-12-04T10:00:00Z',
    end_time: '2026-12-04T12:00:00Z',
  })
  const segments = segmentsByDate([late, item(), early])
  assert.deepEqual(
    segments.get('2026-12-04')?.map((segment) => segment.item.id),
    ['3', '1', '2'],
  )
  assert.deepEqual(
    segments.get('2026-12-05')?.map((segment) => segment.item.id),
    ['2'],
  )
})

test('blocks apply on their date or weekdays', () => {
  const weekly = block()
  const once = block({
    id: '2',
    label: '',
    date: '2026-12-05',
    weekdays: [],
    start: '20:00',
    end: '24:00',
  })
  assert.deepEqual(
    blocksOn([weekly, once], '2026-12-04').map((entry) => entry.block.id),
    ['1'],
  )
  assert.deepEqual(blocksOn([weekly, once], '2026-12-05'), [
    { block: once, date: '2026-12-05', start: 1200, end: 1440 },
  ])
  assert.equal(blockRecurrenceLabel(weekly), 'Lun–Ven')
  assert.equal(blockRecurrenceLabel(block({ weekdays: [6, 7] })), 'Sam, Dim')
  assert.equal(
    blockRecurrenceLabel(block({ weekdays: [1, 2, 3, 4, 5, 6, 7] })),
    'Tous les jours',
  )
  assert.match(blockRecurrenceLabel(once), /5 déc\. 2026/)
})

test('overlapping entries share columns only within their group', () => {
  const entries = [
    { id: 'a', start: 0, end: 60 },
    { id: 'b', start: 30, end: 90 },
    { id: 'c', start: 60, end: 120 },
    { id: 'd', start: 200, end: 260 },
  ]
  const placed = layoutColumns(
    entries,
    (entry) => entry.start,
    (entry) => entry.end,
  )
  const byId = Object.fromEntries(
    placed.map((entry) => [entry.value.id, entry]),
  )
  assert.equal(byId.a?.column, 0)
  assert.equal(byId.b?.column, 1)
  assert.equal(byId.c?.column, 0)
  assert.equal(byId.a?.columns, 2)
  assert.equal(byId.c?.columns, 2)
  assert.equal(byId.d?.column, 0)
  assert.equal(byId.d?.columns, 1)
})

test('conflicts report overlapping blocks and showtimes but not the showtime itself', () => {
  const planned = item()
  const other = item({
    id: '2',
    showtime_id: 'ugc-showing-2',
    start_time: '2026-12-04T20:30:00Z',
    end_time: '2026-12-04T22:00:00Z',
  })
  const evening = block({
    id: '3',
    start: '21:00',
    end: '22:00',
    weekdays: [5],
  })
  const conflicts = planningConflicts(
    { start: '2026-12-04T19:00:00Z', end: '2026-12-04T21:00:00Z' },
    [planned, other],
    [block(), evening],
    'ugc-1:ugc-showing-1',
  )
  assert.deepEqual(
    conflicts.blocks.map((entry) => entry.id),
    ['3'],
  )
  assert.deepEqual(
    conflicts.items.map((entry) => entry.id),
    ['2'],
  )
})

test('planned showtimes open the showtime details panel', () => {
  const inspector = planningInspectorItem(item())
  assert.equal(inspector.key, 'ugc-1:ugc-showing-1')
  assert.equal(inspector.serviceDate, '2026-12-04')
  assert.equal(inspector.end?.time, '2026-12-04T21:00:00Z')
  assert.equal(inspector.backdropUrl, 'https://image.tmdb.org/t/p/w780/a.jpg')
})

test('upcoming planned showtimes cover today and the next six days only', () => {
  const now = Date.parse('2026-12-04T19:10:00Z')
  const ids = (list: PlanningItem[]) => list.map((entry) => entry.id)
  const items = [
    item({ id: 'past', start_time: '2026-12-04T18:00:00Z' }),
    item({ id: 'started', start_time: '2026-12-04T19:00:00Z' }),
    item({ id: 'last-day', start_time: '2026-12-10T22:30:00Z' }),
    item({ id: 'too-far', start_time: '2026-12-10T23:30:00Z' }),
    item({ id: 'tomorrow', start_time: '2026-12-05T13:00:00Z' }),
  ]
  // 23:30 UTC on the 10th is already the 11th in Paris.
  assert.deepEqual(ids(upcomingPlanningItems(items, now)), [
    'started',
    'tomorrow',
    'last-day',
  ])
  assert.deepEqual(ids(upcomingPlanningItems(items, now, 1)), ['started'])
})

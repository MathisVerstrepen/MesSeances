import assert from 'node:assert/strict'
import test from 'node:test'
import type {
  AdminSyncProviderState,
  AdminSyncScheduleItem,
  AdminSyncScheduleTarget,
  AdminSyncWeekday,
} from '../app/types/api.ts'
import {
  buildAdminSyncScheduleRows,
  buildScheduleStrip,
  freeScheduleSlots,
  matchesScheduleFilter,
  matchesScheduleSearch,
  nextRowRuns,
  runsOnWeekday,
  slotScale,
  spaceScheduleTimes,
  stripLength,
  stripMinuteAt,
  stripPosition,
  stripTicks,
  unscheduledTargets,
  type AdminSyncScheduleEntry,
  type AdminSyncScheduleRow,
} from '../app/utils/adminSyncSchedulePlan.ts'
import { ADMIN_SYNC_SCHEDULE_TARGETS } from '../app/utils/adminSyncScheduleTargets.ts'
import {
  adminSyncScheduleDraftFromItem,
  type AdminSyncScheduleDraft,
} from '../app/utils/adminSyncSchedules.ts'

interface Options {
  enabled?: boolean
  weekdays?: AdminSyncWeekday[]
  median?: number
  longest?: number
  state?: AdminSyncProviderState
  cron?: string
  nextRuns?: string[]
}

function schedule(
  id: number,
  target: AdminSyncScheduleTarget,
  time: string,
  options: Options = {},
): AdminSyncScheduleEntry {
  const { median = null, longest = null } = options
  const persisted: AdminSyncScheduleItem = {
    id: String(id),
    target,
    enabled: options.enabled ?? true,
    schedule: options.cron
      ? { kind: 'cron', expression: options.cron }
      : options.weekdays
        ? { kind: 'weekly', time, weekdays: options.weekdays }
        : { kind: 'daily', time },
    next_runs: options.nextRuns ?? [],
    history: {
      median_duration_seconds: median,
      max_duration_seconds: longest,
      recent_runs: options.state
        ? [
            {
              scheduled_for: '2026-12-24T00:00:00Z',
              wait_seconds: 0,
              attempts: [
                {
                  attempt: 0,
                  state: 'failed',
                  started_at: '2026-12-24T00:00:00Z',
                  finished_at: '2026-12-24T00:00:07Z',
                },
                {
                  attempt: 1,
                  state: options.state,
                  started_at: '2026-12-24T00:15:00Z',
                  finished_at: '2026-12-24T00:15:07Z',
                },
              ],
            },
          ]
        : [],
    },
  }
  return {
    key: `schedule-${id}`,
    target,
    persisted,
    draft: adminSyncScheduleDraftFromItem(persisted),
    dirty: false,
    removed: false,
    error: '',
  }
}

function change(
  entry: AdminSyncScheduleEntry,
  draft: Partial<AdminSyncScheduleDraft>,
): AdminSyncScheduleEntry {
  return { ...entry, draft: { ...entry.draft, ...draft }, dirty: true }
}

const build = (
  entries: AdminSyncScheduleEntry[],
  available: readonly AdminSyncScheduleTarget[] = ADMIN_SYNC_SCHEDULE_TARGETS,
) => buildAdminSyncScheduleRows(entries, available)

function find(
  rows: readonly AdminSyncScheduleRow[],
  key: number | string,
): AdminSyncScheduleRow {
  const row = rows.find(
    (item) => item.key === `schedule-${key}` || item.key === key,
  )
  assert.ok(row)
  return row
}

test('rows follow the running order: time, then numeric id, then new ones', () => {
  const added: AdminSyncScheduleEntry = {
    ...change(schedule(1, 'veo', '01:00'), {}),
    key: 'new-1',
    persisted: null,
  }
  const rows = build([
    added,
    { ...added, key: 'new-2', draft: { ...added.draft, time: '' } },
    schedule(10, 'pathe', '01:00'),
    schedule(9, 'ugc', '01:00'),
    schedule(11, 'cgr', '00:30'),
  ])
  assert.deepEqual(
    rows.map((row) => row.key),
    ['schedule-11', 'schedule-9', 'schedule-10', 'new-1', 'new-2'],
  )
})

test('a row moves with its new time but stays in place while it is invalid', () => {
  const first = schedule(1, 'ugc', '01:00')
  const second = schedule(2, 'pathe', '02:00')
  const keys = (time: string) =>
    build([change(first, { time }), second]).map((row) => row.key)
  assert.deepEqual(keys('03:00'), ['schedule-2', 'schedule-1'])
  assert.deepEqual(keys('25:00'), ['schedule-1', 'schedule-2'])
})

test('margin is the time left before the next departure after the longest run', () => {
  const rows = build([
    schedule(1, 'ugc', '01:00', { median: 221, longest: 257 }),
    schedule(2, 'pathe', '01:15', { median: 600, longest: 948 }),
    schedule(3, 'cgr', '01:30', { longest: 60 }),
    schedule(4, 'veo', '02:30', { longest: 60 }),
  ])
  assert.equal(find(rows, 1).margin, 15 * 60 - 257)
  assert.equal(find(rows, 2).margin, -48)
  // An hour or more away, the next departure no longer matters.
  assert.equal(find(rows, 3).gap, null)
  assert.equal(find(rows, 3).margin, null)
})

test('margin ignores disabled, deleted, unavailable and other-day schedules', () => {
  const later = (entry: AdminSyncScheduleEntry) =>
    build(
      [schedule(1, 'ugc', '01:00', { longest: 60 }), entry],
      ['ugc', 'cgr'],
    )[0]?.gap
  assert.equal(later(schedule(2, 'cgr', '01:05')), 5)
  assert.equal(later(schedule(2, 'cgr', '01:05', { enabled: false })), null)
  assert.equal(later({ ...schedule(2, 'cgr', '01:05'), removed: true }), null)
  assert.equal(later(schedule(2, 'pathe', '01:05')), null)

  const weekly = build([
    schedule(1, 'ugc', '18:00', { weekdays: ['mon'], longest: 60 }),
    schedule(2, 'cgr', '18:05', { weekdays: ['tue'], longest: 60 }),
  ])
  assert.deepEqual(
    weekly.map((row) => row.gap),
    [null, null],
  )
})

test('margin crosses midnight, Sunday night included', () => {
  const rows = build([
    schedule(1, 'ugc', '23:55', { weekdays: ['sun'], longest: 120 }),
    schedule(2, 'cgr', '00:05', { weekdays: ['mon'], longest: 120 }),
  ])
  assert.equal(find(rows, 1).gap, 10)
  assert.equal(find(rows, 2).gap, null)
})

test('schedules at the same time have no margin and name each other', () => {
  const rows = build([
    schedule(9, 'ugc', '18:00', { weekdays: ['mon'], longest: 200 }),
    schedule(26, 'pathe', '18:00', { weekdays: ['mon'], longest: 100 }),
    schedule(27, 'cgr', '18:00', { weekdays: ['mon'], longest: 60 }),
  ])
  assert.equal(find(rows, 9).margin, -200)
  assert.equal(find(rows, 26).margin, -100)
  assert.equal(find(rows, 27).margin, null)
  assert.deepEqual(find(rows, 27).simultaneous, ['UGC', 'Pathé'])
})

test('filters use the drafts and the last run of each schedule', () => {
  const rows = build([
    schedule(1, 'ugc', '01:00', { longest: 400, state: 'succeeded' }),
    schedule(2, 'cgr', '01:05', { state: 'failed' }),
    change(schedule(3, 'veo', '09:00'), { enabled: false }),
  ])
  const keys = (filter: Parameters<typeof matchesScheduleFilter>[1]) =>
    rows
      .filter((row) => matchesScheduleFilter(row, filter))
      .map((row) => row.key)
  assert.equal(keys('all').length, 3)
  assert.deepEqual(keys('failed'), ['schedule-2'])
  assert.deepEqual(keys('overlap'), ['schedule-1'])
  assert.deepEqual(keys('disabled'), ['schedule-3'])
  assert.deepEqual(keys('unscheduled'), [])
})

test('search ignores case and accents, and days follow the draft', () => {
  assert.ok(matchesScheduleSearch('Cinéville', ' cineV'))
  assert.ok(!matchesScheduleSearch('Cinéville', 'ugc'))
  const [row] = build([
    change(schedule(1, 'ugc', '01:00'), { kind: 'weekly', weekdays: ['sun'] }),
  ])
  assert.ok(row)
  assert.ok(runsOnWeekday(row, 6))
  assert.ok(!runsOnWeekday(row, 0))
})

test('sources without any schedule are listed', () => {
  const missing = unscheduledTargets(
    ADMIN_SYNC_SCHEDULE_TARGETS.filter(
      (target) => target !== 'arinasoft' && target !== 'cinemasites',
    ).map((target, index) => schedule(index + 1, target, '01:00')),
  )
  assert.deepEqual(missing, ['cinemasites', 'arinasoft'])
})

test('a saved cron repeats its departures, an edited one announces nothing', () => {
  const now = Date.parse('2026-12-24T12:00:00Z')
  const saved = schedule(1, 'ugc', '', {
    cron: '*/30 13 * * 1-5',
    nextRuns: ['2026-12-25T12:00:00Z', '2026-12-25T12:30:00Z'],
  })
  const [row] = build([saved])
  assert.ok(row)
  assert.deepEqual(row.departures, [780, 810])
  assert.deepEqual(row.weekdays, [0, 1, 2, 3, 4])
  assert.equal(nextRowRuns(row, now, 1)[0], Date.parse('2026-12-25T12:00:00Z'))

  const [edited] = build([change(saved, { expression: '0 5 * * *' })])
  assert.ok(edited)
  assert.deepEqual(edited.departures, [])
  assert.deepEqual(nextRowRuns(edited, now, 5), [])
})

test('the strip queues runs that leave while another one is running', () => {
  const strip = buildScheduleStrip(
    build([
      schedule(9, 'ugc', '18:00', { median: 180, longest: 240 }),
      schedule(26, 'pathe', '18:00', { median: 120, longest: 120 }),
      schedule(27, 'cgr', '18:00', { state: 'failed' }),
    ]),
    null,
  )
  assert.deepEqual(
    strip.blocks.map((block) => [
      block.key,
      block.start,
      block.waiting,
      block.failed,
      block.unknown,
    ]),
    [
      ['schedule-9', 1080, false, false, false],
      ['schedule-26', 1083, true, false, false],
      ['schedule-27', 1085, true, true, true],
    ],
  )
  assert.equal(strip.blocks[0]?.overflow, 1)
})

test('the strip cuts empty hours and keeps a whole day when nothing is empty', () => {
  const nights = buildScheduleStrip(
    build([
      schedule(1, 'ugc', '00:00', { median: 60 }),
      schedule(2, 'cgr', '04:25', { median: 60 }),
      schedule(3, 'veo', '02:20', { median: 7000 }),
      schedule(4, 'mk2', '00:50', { median: 5000 }),
      schedule(5, 'ugc', '12:00', { median: 60 }),
    ]),
    null,
  )
  assert.deepEqual(nights.windows, [
    { from: 0, through: 285 },
    { from: 720, through: 735 },
  ])

  const hourly = buildScheduleStrip(
    build([
      schedule(1, 'ugc', '', {
        cron: '0 * * * *',
        nextRuns: ['2026-12-24T15:00:00Z'],
      }),
    ]),
    null,
  )
  assert.deepEqual(hourly.windows, [{ from: 0, through: 1440 }])
  assert.equal(hourly.blocks.length, 24)
  assert.deepEqual(buildScheduleStrip([], null).windows, [
    { from: 0, through: 1440 },
  ])
})

test('the strip shows one day when a weekday is chosen', () => {
  const rows = build([
    schedule(1, 'ugc', '01:00'),
    schedule(2, 'cgr', '18:00', { weekdays: ['mon'] }),
  ])
  assert.equal(buildScheduleStrip(rows, null).blocks.length, 2)
  assert.equal(buildScheduleStrip(rows, 0).blocks.length, 2)
  assert.equal(buildScheduleStrip(rows, 1).blocks.length, 1)
})

test('strip positions, clicks and marks agree across the cuts', () => {
  const windows = [
    { from: 0, through: 285 },
    { from: 720, through: 735 },
  ]
  assert.equal(
    stripPosition(windows, 0),
    'calc((100% - 50px) * 0.000000 + 12px)',
  )
  assert.equal(
    stripPosition(windows, 720),
    'calc((100% - 50px) * 0.950000 + 38px)',
  )
  assert.equal(stripLength(windows, 30), 'calc((100% - 50px) * 0.100000)')
  const width = 1050
  const pixel = (minute: number, cuts: number) =>
    1000 * (minute / 300) + 26 * cuts + 12
  assert.equal(stripMinuteAt(windows, pixel(121, 0), width), 120)
  assert.equal(stripMinuteAt(windows, pixel(290, 1), width), 725)
  assert.equal(stripMinuteAt(windows, pixel(285, 0) + 13, width), 505)
  assert.equal(stripMinuteAt(windows, 0, width), 0)
  assert.equal(stripMinuteAt([{ from: 0, through: 1440 }], 2000, 2000), 1435)
  assert.deepEqual(
    stripTicks(windows)
      .filter((tick) => tick.label)
      .map((tick) => tick.label)
      .slice(-3),
    ['04:00', '04:30', '12:00'],
  )
})

test('free slots fit the longest run between the others', () => {
  const rows = build([
    schedule(1, 'ugc', '04:15', { longest: 300 }),
    schedule(2, 'cinedigital', '04:20', { longest: 200 }),
    schedule(3, 'cotecine', '04:25', { longest: 280 }),
  ])
  assert.deepEqual(freeScheduleSlots(rows, find(rows, 2)), [
    '04:30',
    '04:35',
    '04:40',
  ])
})

test('free slots wait for the queue at a shared departure', () => {
  const rows = build([
    schedule(9, 'ugc', '18:00', { weekdays: ['mon'], longest: 240 }),
    schedule(26, 'pathe', '18:00', { weekdays: ['mon'], longest: 200 }),
    schedule(27, 'cgr', '18:00', { weekdays: ['mon'], longest: 60 }),
  ])
  assert.deepEqual(freeScheduleSlots(rows, find(rows, 27)), [
    '18:10',
    '18:15',
    '18:20',
  ])
})

test('a new schedule without a time gets slots after the night runs', () => {
  const rows = build([
    schedule(1, 'ugc', '04:00', { longest: 100 }),
    schedule(2, 'cgr', '04:20', { longest: 100 }),
    schedule(3, 'ugc', '12:00', { longest: 100 }),
    {
      ...change(schedule(4, 'arinasoft', ''), { enabled: false }),
      key: 'new-1',
      persisted: null,
    },
  ])
  assert.deepEqual(freeScheduleSlots(rows, find(rows, 'new-1')), [
    '04:25',
    '04:30',
    '04:35',
  ])
})

test('spacing keeps the first time and never brings schedules closer', () => {
  const rows = build([
    schedule(1, 'ugc', '18:00'),
    schedule(2, 'pathe', '18:00'),
    schedule(3, 'cgr', '18:07'),
    schedule(4, 'veo', '19:00'),
  ])
  assert.deepEqual(
    [...spaceScheduleTimes(rows)].map(([key, draft]) => [key, draft.time]),
    [
      ['schedule-2', '18:05'],
      ['schedule-3', '18:10'],
    ],
  )
})

test('the slot scale follows the longest run within limits', () => {
  const scale = (longest: number) =>
    slotScale(build([schedule(1, 'ugc', '01:00', { longest })]))
  assert.deepEqual(scale(60), { minutes: 16, ticks: [5, 10, 15] })
  assert.deepEqual(scale(18 * 60), { minutes: 18, ticks: [5, 10, 15] })
  assert.deepEqual(scale(7200), { minutes: 32, ticks: [10, 20, 30] })
})

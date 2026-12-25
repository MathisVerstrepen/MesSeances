import assert from 'node:assert/strict'
import test from 'node:test'
import type { AdminSyncWeekday } from '../app/types/api.ts'
import { blankAdminSyncScheduleDraft } from '../app/utils/adminSyncSchedules.ts'
import {
  formatNextRun,
  formatPastRun,
  formatRunDay,
  formatScheduleDuration,
  formatScheduleMargin,
  nextDraftRuns,
  parseClockInput,
  readCronPlan,
  shiftScheduleDraft,
} from '../app/utils/adminSyncScheduleTime.ts'

const daily = (time: string) => ({
  ...blankAdminSyncScheduleDraft(),
  kind: 'daily' as const,
  time,
})
const weekly = (time: string, weekdays: AdminSyncWeekday[]) => ({
  ...blankAdminSyncScheduleDraft(),
  kind: 'weekly' as const,
  time,
  weekdays,
})
const runs = (
  draft: Parameters<typeof nextDraftRuns>[0],
  from: string,
  count: number,
) =>
  nextDraftRuns(draft, Date.parse(from), count).map((run) =>
    new Date(run).toISOString().replace(':00.000Z', 'Z'),
  )

test('typed times are read the usual ways', () => {
  for (const value of ['4:20', '0420', '4h20', '04.20', ' 04:20 '])
    assert.equal(parseClockInput(value), '04:20')
  assert.equal(parseClockInput('4'), '04:00')
  assert.equal(parseClockInput('4h'), '04:00')
  for (const value of ['', '24:00', '12:60', '4:2', 'abc', '12345'])
    assert.equal(parseClockInput(value), null)
})

test('shifting a time past midnight moves its weekdays', () => {
  assert.equal(shiftScheduleDraft(daily('23:58'), 5).time, '00:03')
  assert.deepEqual(shiftScheduleDraft(weekly('00:00', ['mon', 'fri']), -5), {
    ...weekly('23:55', ['sun', 'thu']),
  })
  assert.deepEqual(
    shiftScheduleDraft(weekly('23:55', ['sun']), 5),
    weekly('00:00', ['mon']),
  )
  const cron = {
    ...blankAdminSyncScheduleDraft(),
    kind: 'cron' as const,
    expression: '0 1 * * *',
  }
  assert.equal(shiftScheduleDraft(cron, 5), cron)
})

// The same dates come out of the Go scheduler.
test('next runs skip the hour lost in spring', () => {
  assert.deepEqual(runs(daily('02:30'), '2027-03-27T12:00:00Z', 1), [
    '2027-03-29T00:30Z',
  ])
  assert.deepEqual(runs(weekly('02:30', ['sun']), '2027-03-27T12:00:00Z', 1), [
    '2027-04-04T00:30Z',
  ])
  assert.deepEqual(runs(daily('03:00'), '2027-03-27T12:00:00Z', 1), [
    '2027-03-28T01:00Z',
  ])
  assert.deepEqual(runs(daily('18:00'), '2027-03-27T12:00:00Z', 2), [
    '2027-03-27T17:00Z',
    '2027-03-28T16:00Z',
  ])
})

test('next runs repeat the hour lived twice in autumn', () => {
  assert.deepEqual(runs(daily('02:30'), '2026-10-24T12:00:00Z', 3), [
    '2026-10-25T00:30Z',
    '2026-10-25T01:30Z',
    '2026-10-26T01:30Z',
  ])
})

test('next runs start after now, on the chosen days', () => {
  assert.deepEqual(runs(daily('13:00'), '2026-12-24T12:00:00Z', 1), [
    '2026-12-25T12:00Z',
  ])
  assert.deepEqual(
    runs(weekly('18:00', ['mon']), '2026-12-24T12:00:00Z', 5).at(-1),
    '2027-01-25T17:00Z',
  )
  assert.deepEqual(runs(weekly('18:00', []), '2026-12-24T12:00:00Z', 5), [])
  assert.deepEqual(runs(daily('99:00'), '2026-12-24T12:00:00Z', 5), [])
})

test('cron expressions are read only when the API agrees', () => {
  const at = '2026-12-25T12:00:00Z' // Friday 13:00 in Paris.
  assert.deepEqual(readCronPlan('0 1,13 * * *', [at]), {
    minutes: [60, 780],
    weekdays: [0, 1, 2, 3, 4, 5, 6],
  })
  assert.deepEqual(
    readCronPlan('*/20 13 * * mon-fri', [at])?.minutes,
    [780, 800, 820],
  )
  assert.deepEqual(readCronPlan('0 13 25 * *', [at])?.weekdays, null)
  assert.equal(readCronPlan('0 14 * * *', [at]), null)
  assert.equal(readCronPlan('0 13 * * 1', [at]), null)
  assert.equal(readCronPlan('@daily', [at]), null)
  assert.equal(readCronPlan('0 13 * * 5-1', [at]), null)
  assert.equal(readCronPlan('61 13 * * *', [at]), null)
})

test('durations, margins and dates are short', () => {
  assert.equal(formatScheduleDuration(54), '54 s')
  assert.equal(formatScheduleDuration(221), '3 min 41')
  assert.equal(formatScheduleDuration(3900), '1 h 05')
  assert.equal(formatScheduleMargin(-48), '−48 s')
  assert.equal(formatScheduleMargin(643), '10 min 43')
  const now = Date.parse('2026-12-24T13:32:00Z')
  assert.equal(formatPastRun(Date.parse('2026-12-24T00:00:00Z'), now), '01:00')
  assert.equal(
    formatPastRun(Date.parse('2026-12-21T17:00:00Z'), now),
    '21/12 18:00',
  )
  assert.equal(
    formatNextRun(Date.parse('2026-12-24T23:00:00Z'), now),
    'ven. 00:00',
  )
  assert.equal(
    formatNextRun(Date.parse('2027-01-31T23:00:00Z'), now),
    '01/02 00:00',
  )
  assert.equal(
    formatRunDay(Date.parse('2026-12-24T23:00:00Z')),
    'vendredi 25 décembre',
  )
})

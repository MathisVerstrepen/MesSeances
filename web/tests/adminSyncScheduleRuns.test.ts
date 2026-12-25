import assert from 'node:assert/strict'
import test from 'node:test'
import type {
  AdminSyncJob,
  AdminSyncProviderState,
  AdminSyncScheduleAttempt,
  AdminSyncScheduleRun,
} from '../app/types/api.ts'
import {
  describeHistory,
  historyCells,
  listAttempts,
  summarizeScheduleRun,
  summarizeSourceRun,
} from '../app/utils/adminSyncScheduleRuns.ts'

const now = Date.parse('2026-12-24T13:32:00Z')

function run(
  scheduledFor: string,
  states: AdminSyncProviderState[],
  wait: number | null = 0,
): AdminSyncScheduleRun {
  const start = Date.parse(scheduledFor)
  return {
    scheduled_for: scheduledFor,
    wait_seconds: wait,
    attempts: states.map((state, attempt): AdminSyncScheduleAttempt => {
      const startedAt = start + attempt * 15 * 60_000
      const item: AdminSyncScheduleAttempt = {
        attempt,
        state,
        started_at: new Date(startedAt).toISOString(),
        finished_at:
          state === 'running'
            ? null
            : new Date(startedAt + (7 + attempt) * 1000).toISOString(),
      }
      if (state === 'failed') {
        item.error_code = 'provider_sync_failed'
        item.error_detail = `detail ${attempt}`
      }
      return item
    }),
  }
}

test('the last attempt gives the result of a schedule', () => {
  assert.deepEqual(
    summarizeScheduleRun(
      run('2026-12-21T17:00:00Z', ['failed', 'failed', 'failed']),
      now,
    ),
    { tone: 'failure', result: 'Échec ×3', detail: '21/12 18:00 · 9 s' },
  )
  assert.deepEqual(
    summarizeScheduleRun(
      run('2026-12-24T00:00:00Z', ['failed', 'succeeded']),
      now,
    ),
    { tone: 'success', result: 'Réussie', detail: '01:00 · 8 s' },
  )
  assert.deepEqual(
    summarizeScheduleRun(run('2026-12-24T13:30:00Z', ['running']), now),
    { tone: 'neutral', result: 'En cours', detail: '14:30' },
  )
  assert.equal(summarizeScheduleRun(null, now), null)
})

test('a source without schedule shows how its last run started', () => {
  const job: AdminSyncJob = {
    id: '1',
    target: 'ugc',
    state: 'succeeded',
    trigger: 'manual',
    started_at: '2026-12-23T18:24:00Z',
    finished_at: '2026-12-23T18:24:38Z',
    from: '2026-12-23',
    through: '2026-12-30',
    providers: Object.fromEntries([['ugc', { state: 'succeeded' }]]),
  }
  assert.deepEqual(summarizeSourceRun('ugc', job, now), {
    tone: 'success',
    result: 'Manuelle',
    detail: '23/12 19:24 · 38 s',
  })
  // The duration of a run of every source would mislead.
  assert.equal(
    summarizeSourceRun('ugc', { ...job, target: 'all' }, now)?.detail,
    '23/12 19:24',
  )
  assert.equal(
    summarizeSourceRun(
      'ugc',
      { ...job, providers: { ...job.providers, ugc: { state: 'failed' } } },
      now,
    )?.result,
    'Échec',
  )
  assert.equal(summarizeSourceRun('ugc', null, now), null)
})

test('the history has fourteen cells, the newest on the right', () => {
  const runs = [
    run('2026-12-24T00:00:00Z', ['failed']),
    run('2026-12-23T00:00:00Z', ['succeeded'], 48),
    run('2026-12-22T00:00:00Z', ['succeeded'], 3),
  ]
  const cells = historyCells(runs, now)
  assert.equal(cells.length, 14)
  assert.deepEqual(
    cells.slice(-4).map((cell) => [cell.tone, cell.waited]),
    [
      ['empty', false],
      ['success', false],
      ['success', true],
      ['failure', false],
    ],
  )
  assert.equal(
    cells.at(-2)?.title,
    '23/12 01:00 · 7 s · Réussie · attente 48 s',
  )
  assert.equal(describeHistory(runs), '3 exécutions, 1 échec')
  assert.equal(describeHistory([]), 'Aucune exécution')
})

test('attempts are listed one by one, newest first', () => {
  const lines = listAttempts(
    [
      run('2026-12-21T17:00:00Z', ['failed', 'failed', 'failed'], 66),
      run('2026-12-14T17:00:00Z', ['succeeded']),
    ],
    3,
  )
  assert.deepEqual(
    lines.map((line) => [line.at, line.label, line.duration]),
    [
      ['21/12 18:30', 'Échec · essai 3/3', '9 s'],
      ['21/12 18:15', 'Échec · essai 2/3', '8 s'],
      ['21/12 18:00', 'Échec · essai 1/3 · attente 1 min 06', '7 s'],
    ],
  )
  assert.deepEqual(lines[0]?.error, {
    label: 'Récupération des données impossible',
    detail: 'detail 2',
  })
  assert.equal(
    listAttempts([run('2026-12-14T17:00:00Z', ['succeeded'])], 6)[0]?.label,
    'Réussie',
  )
})

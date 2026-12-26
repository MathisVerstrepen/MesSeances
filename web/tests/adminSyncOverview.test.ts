import assert from 'node:assert/strict'
import test from 'node:test'
import {
  changePercent,
  compareRuns,
  describeFailures,
  describeLastRun,
  describeTrigger,
  formatPercent,
  formatRunHeading,
  formatSigned,
  matchesOverviewFilter,
  matchesOverviewSearch,
  problemsFirst,
  readSource,
  sourceName,
} from '../app/utils/adminSyncOverview.ts'
import { planSyncs } from '../app/utils/adminSyncOverviewPlan.ts'
import {
  announceResult,
  buildOverviewRow,
  describeAttention,
} from '../app/utils/adminSyncOverviewRows.ts'
import { readOverviewShortcut } from '../app/utils/adminSyncOverviewShortcuts.ts'
import { ADMIN_SYNC_SCHEDULE_PROVIDERS } from '../app/utils/adminSyncScheduleTargets.ts'
import { sourceOverview, sourceRun, syncJob } from './helpers/syncOverview.ts'

const now = Date.parse('2026-12-24T13:32:00Z')
const idle = planSyncs(null, new Map(), now)

test('reads a source from the address and ignores anything else', () => {
  assert.equal(readSource('pathe'), 'pathe')
  for (const value of ['all', 'tmdb_metadata_refresh', '', null, undefined])
    assert.equal(readSource(value), null)
  assert.equal(readSource(['pathe', 'ugc']), null)
  assert.equal(ADMIN_SYNC_SCHEDULE_PROVIDERS.length, 23)
  assert.equal(sourceName('cinemovida'), 'Ciné-Movida')
})

test('formats gaps with a real minus sign and nothing invented', () => {
  assert.equal(formatSigned(3720), '+3\u00a0720')
  assert.equal(formatSigned(-97), '−97')
  assert.equal(formatSigned(0, '='), '=')
  assert.equal(formatPercent(changePercent(929, 1255)), '−26 %')
  assert.equal(formatPercent(changePercent(1000, 1001)), '±0 %')
  assert.equal(formatPercent(changePercent(5, 0)), '—')
})

test('failures come first, then what deserves a look, then the usual order', () => {
  const failed = sourceRun('ocine', { failed: true })
  const sources = [
    sourceOverview('ugc'),
    sourceOverview('pathe', { attention: ['cinemas'] }),
    sourceOverview('cgr'),
    sourceOverview('ocine', { last_run: failed, failures: 3 }),
    sourceOverview('arinasoft', { last_run: null, last_success: null }),
  ]
  assert.deepEqual(
    problemsFirst(sources).map((source) => source.target),
    ['ocine', 'pathe', 'ugc', 'cgr', 'arinasoft'],
  )
  const count = (filter: 'all' | 'failed' | 'attention') =>
    sources.filter((source) => matchesOverviewFilter(source, filter)).length
  assert.deepEqual(
    [count('all'), count('failed'), count('attention')],
    [5, 1, 1],
  )
  assert.equal(matchesOverviewSearch(sources[1]!, 'PATHE'), true)
  assert.equal(matchesOverviewSearch(sources[1]!, 'ugc'), false)
})

test('describes a run: date, duration, trigger and attempt', () => {
  const run = sourceRun('pathe')
  assert.equal(describeLastRun(run, now), '12:05 · 1 min 31')
  assert.equal(
    describeLastRun({ ...run, finished_at: null }, now + 86_400_000),
    '24/12 12:05',
  )
  assert.equal(formatRunHeading(run, now), 'Auj. 12:05')
  assert.equal(formatRunHeading(run, now + 86_400_000), '24/12 12:05')
  assert.equal(describeTrigger(run), 'Planifiée')
  assert.equal(
    describeTrigger({ ...run, trigger: 'manual', occurrence: undefined }),
    'Manuelle',
  )
  assert.equal(describeTrigger({ ...run, target: 'all' }), 'Tout')
  assert.equal(
    describeTrigger(sourceRun('pathe', { failed: true })),
    'Essai 1/3',
  )
  assert.equal(describeFailures(1), 'Échec')
  assert.equal(describeFailures(3), 'Échec ×3')
})

test('compares every counter with the run of a week earlier', () => {
  const run = sourceRun('pathe', { tmdbFailures: 1 })
  const reference = sourceRun('pathe', { showtimes: 28399, cinemas: 78 })
  const lines = compareRuns(run, reference, ['cinemas', 'enrichment'])
  const line = (label: string) => lines.find((item) => item.label === label)
  assert.deepEqual(line('Séances'), {
    label: 'Séances',
    current: '27\u00a0382',
    before: '28\u00a0399',
    gap: '−4 %',
    flagged: false,
    separated: false,
  })
  assert.equal(line('Cinémas')?.gap, '−1')
  assert.equal(line('Cinémas')?.flagged, true)
  assert.equal(line('Films')?.gap, '=')
  assert.equal(line('Durée')?.current, '1 min 31')
  assert.equal(line('TMDB réutilisés')?.separated, true)
  assert.equal(line('TMDB échecs')?.flagged, true)
  // This source counts no dates and skips nothing.
  assert.equal(line('Dates'), undefined)
  assert.equal(line('Éléments ignorés'), undefined)
  assert.equal(compareRuns(run, reference, ['showtimes'])[0]?.flagged, true)
})

test('a run without a reference keeps its own counters', () => {
  const lines = compareRuns(sourceRun('pathe'), null)
  assert.ok(lines.every((line) => line.before === '' && line.gap === ''))
})

test('a row shows the last success, against the week before it', () => {
  const row = buildOverviewRow(
    sourceOverview('pathe', {
      attention: ['cinemas'],
      last_success: sourceRun('pathe', { cinemas: 76 }),
    }),
    idle,
  )
  assert.equal(row.tone, 'attention')
  assert.deepEqual(row.cinemas, { text: '76 (−1)', flagged: true })
  assert.deepEqual(row.change, { text: '−4 %', flagged: false })
  assert.deepEqual(row.review, { text: '2', flagged: false })
  assert.equal(row.newShowtimes, '+18')
  assert.equal(row.newMovies, '0')
  assert.equal(row.stale, false)
})

test('a failed source keeps its older counters; an unknown one has none', () => {
  const failed = buildOverviewRow(
    sourceOverview('pathe', {
      last_run: sourceRun('pathe', { failed: true }),
      failures: 2,
    }),
    idle,
  )
  assert.equal(failed.tone, 'failed')
  assert.equal(failed.stale, true)
  assert.equal(failed.showtimes, '27\u00a0382')
  const empty = buildOverviewRow(
    sourceOverview('pathe', {
      last_run: null,
      last_success: null,
      reference: null,
    }),
    idle,
  )
  assert.equal(empty.tone, 'empty')
  assert.deepEqual(
    [empty.showtimes, empty.change.text, empty.cinemas.text, empty.review.text],
    ['—', '—', '—', '—'],
  )
})

test('a TMDB failure replaces the count of films to review', () => {
  const success = sourceRun('pathe', { tmdbFailures: 2 })
  const row = buildOverviewRow(
    sourceOverview('pathe', {
      last_run: success,
      last_success: success,
      attention: ['enrichment'],
    }),
    idle,
  )
  assert.deepEqual(row.review, { text: '2 échecs', flagged: true })
})

test('a row knows whether its source runs or waits', () => {
  const job = syncJob('all', {
    ugc: { state: 'running', started_at: '2026-12-24T13:31:00Z' },
    kinepolis: { state: 'pending' },
  })
  const plan = planSyncs(
    {
      job,
      queue: [
        {
          target: 'cgr',
          trigger: 'manual',
          enqueued_at: '2026-12-24T13:31:00Z',
        },
      ],
      retries: [],
      latest_run_id: null,
    },
    new Map([['ugc', 120]]),
    now,
  )
  const kind = (target: 'ugc' | 'kinepolis' | 'cgr' | 'pathe') =>
    buildOverviewRow(sourceOverview(target), plan).activity.kind
  assert.deepEqual(
    [kind('ugc'), kind('kinepolis'), kind('cgr'), kind('pathe')],
    ['running', 'pending', 'queued', 'idle'],
  )
})

test('names the missing cinemas and explains every other reason', () => {
  const source = sourceOverview('pathe', {
    attention: ['cinemas', 'showtimes', 'enrichment'],
    last_success: sourceRun('pathe', { showtimes: 20000, tmdbFailures: 1 }),
    missing_cinemas: [
      {
        name: 'Le Cézanne',
        city: 'Aix-en-Provence',
        last_seen_at: '2026-12-23T11:05:56Z',
      },
    ],
  })
  assert.deepEqual(
    describeAttention(source, (instant) => instant.slice(0, 10)),
    [
      {
        title: '1 cinéma absent',
        details: ['Le Cézanne, Aix-en-Provence · vu le 2026-12-23'],
      },
      {
        title: '−30 % de séances',
        details: ['20\u00a0000 au lieu de 28\u00a0399 le 2026-12-17'],
      },
      { title: '1 échec TMDB', details: [] },
    ],
  )
  // The names may be unknown: the count remains.
  const unnamed = describeAttention(
    sourceOverview('pathe', {
      attention: ['cinemas'],
      last_success: sourceRun('pathe', { cinemas: 75 }),
    }),
    String,
  )
  assert.deepEqual(unnamed, [{ title: '2 cinémas absents', details: [] }])
})

test('announces how a sync ended', () => {
  assert.equal(announceResult(sourceOverview('ugc')), 'UGC : terminée.')
  assert.equal(
    announceResult(sourceOverview('ugc', { attention: ['showtimes'] })),
    'UGC : terminée, à regarder.',
  )
  assert.equal(
    announceResult(
      sourceOverview('ugc', { last_run: sourceRun('ugc', { failed: true }) }),
    ),
    'UGC : échec.',
  )
})

test('shortcuts leave fields, controls and browser combinations alone', () => {
  const press = (key: string, modifiers = {}) => ({
    key,
    ctrlKey: false,
    metaKey: false,
    altKey: false,
    ...modifiers,
  })
  assert.equal(readOverviewShortcut(press('ArrowDown'), 'other'), 'next')
  assert.equal(readOverviewShortcut(press('ArrowUp'), 'control'), 'previous')
  assert.equal(readOverviewShortcut(press('R'), 'other'), 'launch')
  assert.equal(readOverviewShortcut(press('/'), 'other'), 'search')
  assert.equal(readOverviewShortcut(press('Escape'), 'other'), 'table')
  assert.equal(readOverviewShortcut(press('Enter'), 'other'), 'panel')
  assert.equal(readOverviewShortcut(press('Enter'), 'control'), null)
  assert.equal(readOverviewShortcut(press('r'), 'field'), null)
  // Reloading the page is never a launch.
  assert.equal(
    readOverviewShortcut(press('r', { ctrlKey: true }), 'other'),
    null,
  )
  assert.equal(
    readOverviewShortcut(press('r', { metaKey: true }), 'other'),
    null,
  )
})

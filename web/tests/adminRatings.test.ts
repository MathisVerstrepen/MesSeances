import assert from 'node:assert/strict'
import test from 'node:test'
import type { AdminRatingSite } from '../app/types/api.ts'
import {
  adminRatingDuration,
  adminRatingProblemCount,
  adminRatingRead,
  adminRatingState,
  adminRatingUnread,
  sortAdminRatingSites,
} from '../app/utils/adminRatings.ts'
import {
  ratingRun,
  ratingSite,
  ratingsOverview,
} from './helpers/adminRatings.ts'

const NOW = Date.parse('2026-12-24T13:32:00Z')
const state = (changes: Partial<AdminRatingSite>) => {
  const { tone, label, cause } = adminRatingState(
    ratingSite('ugc', changes),
    NOW,
  )
  return [tone, label, cause]
}

test('the state of a site comes from its last run and the next one', () => {
  assert.deepEqual(state({}), ['succeeded', 'À jour', ''])
  assert.deepEqual(state({ runs: [ratingRun({ outcome: 'blocked' })] }), [
    'failed',
    'Échec',
    'Accès refusé par le site',
  ])
  const open = ratingRun({ finished_at: null, outcome: null })
  assert.deepEqual(state({ running: true, runs: [open] }), [
    'running',
    'En cours',
    '',
  ])
  assert.deepEqual(state({ runs: [open] }), ['attention', 'Interrompu', ''])
  assert.deepEqual(state({ runs: [], last_success_at: null }), [
    'pending',
    'En attente',
    '',
  ])
  // Read before the runs were kept.
  assert.deepEqual(state({ runs: [] }), ['succeeded', 'À jour', ''])
  assert.deepEqual(
    state({ enabled: false, runs: [ratingRun({ outcome: 'failed' })] }),
    ['empty', 'Désactivé', ''],
  )
})

test('a site is late once the worker should have seen it', () => {
  assert.equal(state({ next_run_at: '2026-12-24T13:20:00Z' })[1], 'À jour')
  assert.equal(state({ next_run_at: '2026-12-24T13:10:00Z' })[1], 'En retard')
})

test('the sites follow the order of a film page', () => {
  assert.deepEqual(
    sortAdminRatingSites(ratingsOverview().sources).map(({ source }) => source),
    ['allocine', 'ugc', 'senscritique', 'imdb', 'letterboxd'],
  )
})

test('films are counted once, whatever became of them', () => {
  assert.equal(adminRatingRead(ratingRun()), 1483)
  const site = ratingSite('ugc', {
    films: { rated: 10, unrated: 5, not_found: 1, mismatch: 2, failed: 3 },
  })
  assert.equal(adminRatingProblemCount(site), 6)
  assert.equal(adminRatingUnread(site, 100), 79)
  assert.equal(adminRatingUnread(site, 20), 0)
})

test('only a finished run has a duration', () => {
  assert.match(adminRatingDuration(ratingRun()), /^41 min/)
  assert.equal(adminRatingDuration(ratingRun({ finished_at: null })), '')
})

import assert from 'node:assert/strict'
import test from 'node:test'
import type { SpecialScreening } from '../app/types/api.ts'
import {
  emptySpecialMessage,
  matchesSpecial,
  specialFilterName,
  specialOptions,
  specialValues,
} from '../app/utils/specialSessions.ts'

const film = { special_screening: null }
const lecture = {
  special_screening: 'film_lecture' satisfies SpecialScreening,
} as const

test('offers every badge a session can carry', () => {
  assert.deepEqual(specialValues, [
    'ALL',
    'any',
    'advance_screening',
    'film_team',
    'debate',
    'cine_club',
    'relaxed',
    'cine_concert',
    'film_lecture',
    'surprise',
    'classics',
    'young_audience',
  ])
  assert.deepEqual(
    specialOptions.slice(0, 4).map((option) => option.label),
    [
      'Toutes les séances',
      'Séances spéciales seulement',
      'Avant-première',
      'Équipe du film',
    ],
  )
})

test('keeps the sessions the filter names', () => {
  const ordinary = { movie: film }
  const team = {
    movie: film,
    advance_screening: true,
    labels: ['film_team', 'cine_club'] as const,
  }
  assert.equal(matchesSpecial(ordinary, 'ALL'), true)
  assert.equal(matchesSpecial(ordinary, 'any'), false)
  for (const choice of [
    'any',
    'advance_screening',
    'film_team',
    'cine_club',
  ] as const)
    assert.equal(matchesSpecial(team, choice), true, choice)
  assert.equal(matchesSpecial(team, 'debate'), false)
  const selection = { movie: film, labels: ['ugc_family'] as const }
  assert.equal(matchesSpecial(selection, 'any'), false)
  assert.equal(matchesSpecial(selection, 'young_audience'), true)
  assert.equal(matchesSpecial(selection, 'classics'), false)
  const classic = { movie: film, classic: true, labels: ['ugc_culte'] as const }
  assert.equal(matchesSpecial(classic, 'classics'), true)
  assert.equal(matchesSpecial(classic, 'any'), false)
  assert.equal(matchesSpecial(classic, 'young_audience'), false)
  assert.equal(matchesSpecial({ movie: lecture }, 'any'), true)
  assert.equal(matchesSpecial({ movie: lecture }, 'film_lecture'), true)
  assert.equal(matchesSpecial({ movie: lecture }, 'surprise'), false)
})

test('names the filter and an empty programme', () => {
  assert.equal(specialFilterName('any'), 'Séances spéciales')
  assert.equal(specialFilterName('relaxed'), 'Ciné-relax')
  assert.equal(specialFilterName('classics'), 'Classiques et cultes')
  assert.equal(
    emptySpecialMessage('any', false),
    'Aucune séance spéciale à cette date.',
  )
  assert.equal(
    emptySpecialMessage('debate', true),
    'Aucune séance « Ciné-débat » pour ce format à cette date.',
  )
})

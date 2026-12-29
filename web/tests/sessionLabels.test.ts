import assert from 'node:assert/strict'
import test from 'node:test'
import type { SessionLabel } from '../app/types/api.ts'
import {
  isSpecialLabel,
  sessionLabelNames,
  sessionNotes,
  spokenNotes,
} from '../app/utils/sessionLabels.ts'

test('names every session label', () => {
  assert.deepEqual(
    sessionLabelNames([
      'film_team',
      'debate',
      'cine_club',
      'relaxed',
      'cine_concert',
    ]),
    ['Équipe du film', 'Ciné-débat', 'Ciné-club', 'Ciné-relax', 'Ciné-concert'],
  )
  assert.deepEqual(sessionLabelNames(undefined), [])
  // SAFETY: stands for a label a newer API could send before the site knows it.
  const later = 'later' as SessionLabel
  assert.deepEqual(sessionLabelNames([later, 'debate']), ['Ciné-débat'])
})

test('a house selection reads as the chain writes it', () => {
  assert.deepEqual(sessionLabelNames(['cine_club', 'ugc_culte', 'telerama']), [
    'Ciné-club',
    'UGC Culte',
    'Festival Télérama',
  ])
  assert.equal(isSpecialLabel('cine_club'), true)
  assert.equal(isSpecialLabel('ugc_culte'), false)
})

test('an advance screening comes before the session labels', () => {
  assert.deepEqual(sessionNotes({}), [])
  assert.deepEqual(sessionNotes({ advance_screening: true }), [
    'Avant-première',
  ])
  const notes = sessionNotes({ advance_screening: true, labels: ['film_team'] })
  assert.deepEqual(notes, ['Avant-première', 'Équipe du film'])
  assert.equal(spokenNotes(notes), ', Avant-première, Équipe du film')
  assert.equal(spokenNotes([]), '')
  // The room is written beside its name, not among what the cinema adds.
  assert.deepEqual(sessionNotes({ labels: ['debate', 'premium_room'] }), [
    'Ciné-débat',
  ])
  assert.equal(
    spokenNotes(['Ciné-débat'], ['debate', 'premium_room']),
    ', salle Premium, Ciné-débat',
  )
  assert.equal(isSpecialLabel('premium_room'), false)
})

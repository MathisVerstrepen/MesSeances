import assert from 'node:assert/strict'
import test from 'node:test'
import { isArtEtEssai } from '../app/utils/artEtEssai.ts'

test('only cinemas classified by the CNC are Art et Essai', () => {
  for (const id of [
    'scare-1000035',
    'webedia-P3757',
    'webedia-C0025',
    // Café des Images, Le Star, Le Star Saint-Exupéry, CinéSar, Le Luxor.
    'cotecine-1904',
    'webedia-P0027',
    'webedia-P0025',
    'webedia-W5740',
    'webedia-P1009',
  ])
    assert.equal(isArtEtEssai(id), true, id)
  // Le Grand Rex, Cineum Cannes, Opéraims (no longer classified in 2026).
  for (const id of [
    'cotecine-577',
    'webedia-S4383',
    'ticketingcine-EMS1120',
    'ugc-1000035',
    '',
  ])
    assert.equal(isArtEtEssai(id), false, id)
})

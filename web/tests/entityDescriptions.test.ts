import assert from 'node:assert/strict'
import test from 'node:test'
import {
  cityDescription,
  cityShowtimesDescription,
} from '../app/utils/entityDescriptions.ts'

test('builds French city descriptions with stored counts and correct plurals', () => {
  assert.equal(
    cityDescription('Lille', 1, 1),
    'À Lille, 1 cinéma programme actuellement 1 film.',
  )
  assert.equal(
    cityDescription('Roubaix', 2, 0),
    'À Roubaix, 2 cinémas programment actuellement 0 films.',
  )
})

test('city descriptions lead with the films on screen', () => {
  assert.equal(
    cityShowtimesDescription('Lille', 3, [
      'Hunger Games',
      'Billie',
      'Jupiter',
      'Camembert',
      'Moulin',
    ]),
    'Séances de cinéma à Lille : horaires du jour dans 3 cinémas. À l’affiche : Hunger Games, Billie, Jupiter et 2 autres films. Versions VF et VOSTFR, réservation.',
  )
  assert.equal(
    cityShowtimesDescription('Agen', 1, []),
    'Séances de cinéma à Agen : horaires du jour dans 1 cinéma.',
  )
})

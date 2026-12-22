import assert from 'node:assert/strict'
import test from 'node:test'
import { cityShowtimesDescription } from '../app/utils/entityDescriptions.ts'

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
    cityShowtimesDescription('Paris', 46, ['Dune'], 171, true),
    'Séances de cinéma à Paris : horaires de la semaine dans 46 cinémas. À l’affiche : Dune et 170 autres films. Versions VF et VOSTFR, réservation.',
  )
  // A page listing only its first films still counts them all.
  assert.equal(
    cityShowtimesDescription('Dole', 1, ['Billie', 'Jupiter'], 13),
    'Séances de cinéma à Dole : horaires du jour dans 1 cinéma. À l’affiche : Billie, Jupiter et 11 autres films. Versions VF et VOSTFR, réservation.',
  )
  assert.equal(
    cityShowtimesDescription('Agen', 1, []),
    'Séances de cinéma à Agen : horaires du jour dans 1 cinéma.',
  )
})

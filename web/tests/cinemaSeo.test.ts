import assert from 'node:assert/strict'
import test from 'node:test'
import {
  cinemaDisplayName,
  cinemaSeoDescription,
  cinemaSeoTitle,
} from '../app/utils/cinemaSeo.ts'

test('cinema display names drop a leading town already shown beside them', () => {
  assert.equal(
    cinemaDisplayName('Châteaurenard - Le Rex', 'Châteaurenard'),
    'Le Rex',
  )
  assert.equal(
    cinemaDisplayName('Decazeville – La Strada', 'decazeville'),
    'La Strada',
  )
  assert.equal(
    cinemaDisplayName('Pathé - Les Halles', 'Paris'),
    'Pathé - Les Halles',
  )
  assert.equal(cinemaDisplayName('Le Renoir', 'Aix-en-Provence'), 'Le Renoir')
  // Brand-only names keep their town, like everywhere else on the site.
  assert.equal(cinemaDisplayName('UGC', 'Lyon'), 'UGC Lyon')
})

test('cinema titles name the cinema and its town once, then the programme', () => {
  assert.equal(
    cinemaSeoTitle('Le Renoir', 'Aix-en-Provence'),
    'Cinéma Le Renoir, Aix-en-Provence : programme et séances',
  )
  assert.equal(
    cinemaSeoTitle('Châteaurenard - Le Rex', 'Châteaurenard'),
    'Cinéma Le Rex, Châteaurenard : programme et séances',
  )
  // The town is already in the name, accents and hyphens aside.
  assert.equal(
    cinemaSeoTitle('Le Richelieu Réville', 'Reville'),
    'Cinéma Le Richelieu Réville : programme et séances',
  )
  assert.equal(
    cinemaSeoTitle('Pathé Le Mans', 'Le Mans'),
    'Cinéma Pathé Le Mans : programme et séances',
  )
  // A town matches whole words only.
  assert.equal(
    cinemaSeoTitle('Le Varennes', 'Vannes'),
    'Cinéma Le Varennes, Vannes : programme et séances',
  )
  // Names that already say "ciné" get no prefix; long titles shorten.
  assert.equal(
    cinemaSeoTitle('UGC Ciné Cité Atlantis', 'Saint-Herblain'),
    'UGC Ciné Cité Atlantis, Saint-Herblain : programme',
  )
  assert.equal(
    cinemaSeoTitle("Cinéma L'Aigle", "L'Aigle"),
    "Cinéma L'Aigle : programme et séances",
  )
  assert.equal(
    cinemaSeoTitle('Cinéma', 'Agen'),
    'Cinéma Agen : programme et séances',
  )
})

test('cinema descriptions lead with options and films, without counts that age', () => {
  assert.equal(
    cinemaSeoDescription({
      name: 'Le Renoir',
      city: 'Aix-en-Provence',
      movieTitles: [
        'Paper Tiger',
        'Demain, je tombe amoureux',
        'Il faut brûler maman',
        'Camembert',
        'Jupiter',
        'Gabin',
        'Moulin',
      ],
      languages: ['VF', 'VOSTFR', 'VF_SME'],
      premiumFormats: [],
    }),
    'Programme du cinéma Le Renoir à Aix-en-Provence, séances VF et VOSTFR. À l’affiche : Paper Tiger, Demain, je tombe amoureux et 5 autres films.',
  )
  assert.equal(
    cinemaSeoDescription({
      name: 'Kinepolis Nîmes',
      city: 'Nîmes',
      movieTitles: ['Hunger Games : Lever de soleil sur la moisson', 'Billie'],
      languages: ['VF'],
      premiumFormats: ['4DX', 'IMAX'],
    }),
    'Programme du cinéma Kinepolis Nîmes, séances 4DX et IMAX. À l’affiche : Hunger Games : Lever de soleil sur la moisson et Billie.',
  )
  assert.equal(
    cinemaSeoDescription({
      name: 'Le Richelieu Réville',
      city: 'Reville',
      movieTitles: ['Camembert', ' Camembert ', 'Gabin'],
      languages: ['VF'],
      premiumFormats: [],
    }),
    'Programme du cinéma Le Richelieu Réville. À l’affiche : Camembert et Gabin.',
  )
  assert.equal(
    cinemaSeoDescription({
      name: 'Cinéma Le Palace',
      city: 'Épernay',
      movieTitles: [],
      languages: [],
      premiumFormats: [],
    }),
    'Programme du cinéma Le Palace à Épernay.',
  )
  assert.equal(
    cinemaSeoDescription({
      name: 'Cinéma',
      city: 'Agen',
      movieTitles: ['Gabin'],
      languages: [],
      premiumFormats: [],
    }),
    'Programme du cinéma à Agen. À l’affiche : Gabin.',
  )
})

test('cinema descriptions show fewer films to stay within snippet length', () => {
  const description = cinemaSeoDescription({
    name: 'UGC Ciné Cité Atlantis',
    city: 'Saint-Herblain',
    movieTitles: [
      'Hunger Games : Lever de soleil sur la moisson',
      'Billie, à la croisée des mondes',
      'Mon beau-père, ma belle-fille et moi',
      'Camembert',
    ],
    languages: ['VF', 'VOSTFR'],
    premiumFormats: ['Infinity Vision'],
  })
  assert.equal(
    description,
    'Programme du cinéma UGC Ciné Cité Atlantis à Saint-Herblain, séances VF et VOSTFR, Infinity Vision. À l’affiche : Hunger Games : Lever de soleil sur la moisson et 3 autres films.',
  )
})

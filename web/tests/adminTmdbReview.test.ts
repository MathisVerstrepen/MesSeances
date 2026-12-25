import assert from 'node:assert/strict'
import test from 'node:test'
import type {
  AdminLocalMovieGroup,
  AdminPendingMatch,
  AdminTMDBCandidate,
  AdminTMDBMovie,
  AdminTMDBSearchItem,
} from '../app/types/api.ts'
import { nonFilmTokenOptions } from '../app/utils/nonFilm.ts'
import * as review from '../app/utils/adminTmdbReview.ts'

function pending(
  id: string,
  title: string,
  more: Partial<AdminPendingMatch> = {},
): AdminPendingMatch {
  return {
    source_provider: 'ugc',
    source_movie_id: id,
    source_title: title,
    source_runtime_minutes: 100,
    source_detail_url: '',
    status: 'unmatched',
    candidates: [],
    evaluated_at: '2026-01-01T00:00:00Z',
    showtime_count: 0,
    next_showtime: null,
    ...more,
  }
}

function candidate(id: number, title: string, score = 0.9): AdminTMDBCandidate {
  return {
    id,
    title,
    original_title: title,
    runtime_minutes: 0,
    detail_url: `https://www.themoviedb.org/movie/${id}`,
    score,
    title_score: score,
  }
}

function found(id: number, release_date?: string): AdminTMDBSearchItem {
  return { id, title: `Film ${id}`, detail_url: '', release_date }
}

function localGroup(
  id: string,
  members: Array<{ title: string; runtime?: number; available?: boolean }>,
): AdminLocalMovieGroup {
  return {
    local_movie_id: id,
    primary: { source_provider: 'ugc', source_movie_id: `${id}-0` },
    metadata_source: null,
    members: members.map(({ title, runtime, available = true }, index) => ({
      source_provider: 'ugc',
      source_movie_id: `${id}-${index}`,
      source_title: title,
      available,
      source_runtime_minutes: runtime ?? null,
      source_poster_url: null,
    })),
  }
}

test('shows runtimes, counts and scores as they are read in French', () => {
  assert.deepEqual(
    [113, 120, 29, 65, 0, null, undefined].map(review.reviewRuntime),
    ['1 h 53', '2 h', '29 min', '1 h 05', '—', '—', '—'],
  )
  assert.equal(review.formatCount(9207), '9\u00a0207')
  assert.equal(review.formatCount(366), '366')
  assert.equal(review.countLabel(1, 'séance'), '1 séance')
  assert.equal(review.countLabel(2, 'séance'), '2 séances')
  assert.equal(review.percent(0.956), '96 %')
})

test('measures the runtime gap from the cinema, and only between known runtimes', () => {
  assert.deepEqual(review.runtimeGap(113, 105), {
    minutes: -8,
    label: '−8 min',
    level: 'close',
  })
  assert.equal(review.runtimeGap(113, 124)?.level, 'near')
  assert.equal(review.runtimeGap(113, 124)?.label, '+11 min')
  assert.equal(review.runtimeGap(113, 72)?.level, 'far')
  assert.equal(review.runtimeGap(100, 110)?.level, 'close')
  assert.equal(review.runtimeGap(100, 120)?.level, 'near')
  assert.equal(review.runtimeGap(100, 121)?.level, 'far')
  assert.equal(review.runtimeGap(100, 100)?.label, '0 min')
  assert.equal(review.runtimeGap(0, 100), null)
  assert.equal(review.runtimeGap(100, null), null)
})

test('describes the next screening in Paris time without repeating the city', () => {
  const showtime = {
    start_time: '2027-01-25T18:30:00Z',
    language: 'VO',
    theater_name: 'Studio',
    city: 'Tours',
  }
  assert.match(
    review.formatScreening(showtime.start_time),
    /^lun\. 25 janv\. 19:30$/,
  )
  assert.equal(review.formatScreening('invalid'), '')
  assert.equal(review.screeningPlace(showtime), 'Studio, Tours')
  assert.equal(
    review.screeningPlace({ ...showtime, theater_name: 'CGR Tours Centre' }),
    'CGR Tours Centre',
  )
  assert.equal(review.screeningPlace({ ...showtime, city: '' }), 'Studio')
  assert.equal(review.screeningLanguage('unknown'), '')
  assert.equal(review.screeningLanguage(undefined), '')
  assert.equal(review.screeningLanguage('VO'), 'VO')
})

test('filters films by title, cinema chain or source identifier', () => {
  const items = [
    pending('A1', 'L’Été dernier'),
    pending('B2', 'Alien', { source_provider: 'pathe' }),
  ]
  const ids = (text: string) =>
    review
      .filterReviewItems(items, text)
      .map(({ source_movie_id }) => source_movie_id)
  assert.deepEqual(ids(''), ['A1', 'B2'])
  assert.deepEqual(ids('ete'), ['A1'])
  assert.deepEqual(ids('pathé'), ['B2'])
  assert.deepEqual(ids('b2'), ['B2'])
  assert.deepEqual(ids('!'), [])
})

test('opens the next film to decide, then the previous ones, skipping those being sent', () => {
  const keys = ['a', 'b', 'c', 'd']
  assert.equal(review.nextReviewKey(keys, 'b', new Set(['b'])), 'c')
  assert.equal(review.nextReviewKey(keys, 'b', new Set(['b', 'c'])), 'd')
  assert.equal(review.nextReviewKey(keys, 'd', new Set(['d', 'c'])), 'b')
  assert.equal(review.nextReviewKey(keys, 'a', new Set(keys)), null)
  assert.equal(review.nextReviewKey([], 'a', new Set()), null)
})

test('moves inside the list and never past its ends', () => {
  const keys = ['a', 'b', 'c']
  assert.equal(review.adjacentReviewKey(keys, 'a', 1), 'b')
  assert.equal(review.adjacentReviewKey(keys, 'c', 1), 'c')
  assert.equal(review.adjacentReviewKey(keys, 'a', -1), 'a')
  assert.equal(review.adjacentReviewKey(keys, 'gone', 1), 'a')
  assert.equal(review.adjacentReviewKey([], 'a', 1), null)
})

test('keeps the position in a list that changed under the film shown', () => {
  const before = ['a', 'b', 'c', 'd']
  assert.equal(review.restoredReviewKey(before, ['b', 'd'], 'b'), 'b')
  assert.equal(review.restoredReviewKey(before, ['a', 'd'], 'b'), 'd')
  assert.equal(review.restoredReviewKey(before, ['a', 'b'], 'd'), 'b')
  assert.equal(review.restoredReviewKey(before, ['x', 'y'], 'b'), 'y')
  assert.equal(review.restoredReviewKey([], ['a'], null), 'a')
  assert.equal(review.restoredReviewKey(before, [], 'a'), null)
})

test('compares the matcher films with those searched, once each, completed by TMDB', () => {
  const movie: AdminTMDBMovie = {
    ...found(2, '2012-05-30'),
    original_title: 'The Attack',
    original_language: 'ar',
    runtime_minutes: 105,
    overview: 'Synopsis',
    genres: ['Drame'],
    directors: ['Ziad Doueiri'],
  }
  const columns = review.comparisonColumns(
    { candidates: [candidate(1, 'A'), { ...candidate(2, 'B'), score: 0.5 }] },
    [found(2), found(3, '1972-10-01')],
    new Map([
      [2, { state: 'ready' as const, movie }],
      [3, { state: 'error' as const, movie: null }],
    ]),
  )
  assert.deepEqual(
    columns.map(({ id, origin, score, runtime, year, details }) => ({
      id,
      origin,
      score,
      runtime,
      year,
      details,
    })),
    [
      {
        id: 1,
        origin: 'matcher',
        score: 0.9,
        runtime: null,
        year: '',
        details: 'loading',
      },
      {
        id: 2,
        origin: 'matcher',
        score: 0.5,
        runtime: 105,
        year: '2012',
        details: 'ready',
      },
      {
        id: 3,
        origin: 'search',
        score: null,
        runtime: null,
        year: '1972',
        details: 'error',
      },
    ],
  )
  assert.equal(columns[1]!.language, 'AR')
  assert.deepEqual(columns[1]!.directors, ['Ziad Doueiri'])
})

test('puts the current match first and leaves old candidates out', () => {
  const columns = review.comparisonColumns(
    { current_match: candidate(9, 'Actuel'), candidates: [candidate(1, 'A')] },
    [found(9), found(4)],
    new Map(),
  )
  assert.deepEqual(
    columns.map(({ id, origin }) => [id, origin]),
    [
      [9, 'current'],
      [4, 'search'],
    ],
  )
})

test('finds the same title already matched elsewhere, with its screenings', () => {
  const next = (start_time: string) => ({
    start_time,
    language: 'VF',
    theater_name: 'Rex',
    city: 'Paris',
  })
  const films = review.sameTitleInCatalog('L’Attentat', [
    pending('1', "L'ATTENTAT", {
      current_match: candidate(5, 'L’attentat'),
      showtime_count: 2,
      next_showtime: next('2027-01-03T10:00:00Z'),
    }),
    pending('2', 'Attentat (VO)', {
      current_match: candidate(5, "L'attentat"),
      showtime_count: 3,
      next_showtime: next('2027-01-02T10:00:00Z'),
    }),
    pending('3', 'L’attentat de trop', {
      current_match: candidate(6, 'L’attentat de trop'),
    }),
    pending('4', "L'attentat"),
  ])
  assert.equal(films.length, 1)
  assert.equal(films[0]!.id, 5)
  assert.equal(films[0]!.showtimeCount, 5)
  assert.equal(films[0]!.nextShowtime?.start_time, '2027-01-02T10:00:00Z')
})

test('offers the useful words of a title to search', () => {
  const words = review.searchWords(
    'Les Maîtres du temps avec Maitres 2027 (VOST)',
  )
  assert.deepEqual(words, ['Maîtres', 'temps', '2027'])
  assert.equal(review.longestSearchWord(words), 'Maîtres')
  assert.equal(review.longestSearchWord([]), '')
  assert.equal(
    review.toggleSearchWord(words, 'Maîtres', '2027'),
    'Maîtres 2027',
  )
  assert.equal(
    review.toggleSearchWord(words, '2027 maitres', 'Maîtres'),
    '2027',
  )
  assert.deepEqual([...review.activeSearchWords(words, 'le temps')], ['temps'])
})

test('starts from the title TMDB knows, else from the longest word', () => {
  const title = 'Le Grand Voyage (VF)'
  assert.equal(
    review.initialSearchQuery(
      pending('1', title, { candidates: [candidate(1, 'x')] }),
    ),
    'Le Grand Voyage',
  )
  assert.equal(review.initialSearchQuery(pending('1', title)), 'Voyage')
  assert.equal(review.initialSearchQuery(pending('1', 'Où')), 'Où')
  assert.equal(
    review.initialSearchQuery(
      pending('1', title, { current_match: candidate(1, 'The Big Trip') }),
    ),
    'The Big Trip',
  )
})

test('reads a positive safe number as a TMDB identifier too', () => {
  assert.equal(review.searchedTMDBId(' 348 '), 348)
  for (const text of ['0', '-1', '1.5', '9007199254740992', '12 hommes', ''])
    assert.equal(review.searchedTMDBId(text), null, text)
})

test('compares dated search results first', () => {
  assert.deepEqual(
    review
      .autoComparedResults([found(1), found(2, '2001-01-01'), found(3)], 2)
      .map(({ id }) => id),
    [2, 1],
  )
})

test('offers every class of session once in the « Pas un film » menu', () => {
  const values = review.nonFilmMenu.flatMap(({ options }) =>
    options.map(({ value }) => value),
  )
  assert.deepEqual(
    [...values].sort(),
    nonFilmTokenOptions.map(({ value }) => value).sort(),
  )
  assert.equal(new Set(values).size, values.length)
})

test('maps keys to actions, digits by their place on the keyboard', () => {
  const press = (
    key: string,
    code = '',
    event = {},
    context: Partial<review.ReviewShortcutContext> = {},
  ) =>
    review.reviewShortcut(
      {
        key,
        code,
        ctrlKey: false,
        metaKey: false,
        altKey: false,
        repeat: false,
        ...event,
      },
      {
        typing: false,
        onControl: false,
        onArrows: false,
        blocked: false,
        ...context,
      },
    )
  assert.deepEqual(press('ArrowDown'), { type: 'next' })
  assert.deepEqual(press('ArrowUp'), { type: 'previous' })
  assert.deepEqual(press('é', 'Digit2'), { type: 'candidate', index: 1 })
  assert.deepEqual(press('3', 'Numpad3'), { type: 'candidate', index: 2 })
  assert.deepEqual(press('Enter'), { type: 'confirm' })
  assert.deepEqual(press('P'), { type: 'non-film' })
  assert.deepEqual(press('n'), { type: 'reject' })
  assert.deepEqual(press('g'), { type: 'group' })
  assert.deepEqual(press('/'), { type: 'search' })
  assert.equal(press('x'), null)

  // Held down, only the arrows go on.
  assert.deepEqual(press('ArrowDown', '', { repeat: true }), { type: 'next' })
  assert.equal(press('Enter', '', { repeat: true }), null)
  // A browser shortcut, a dialog, a field and a control keep their keys.
  assert.equal(press('p', '', { ctrlKey: true }), null)
  assert.equal(press('Escape', '', {}, { blocked: true }), null)
  assert.equal(press('n', '', {}, { typing: true }), null)
  assert.deepEqual(press('Escape', '', {}, { typing: true }), {
    type: 'escape',
  })
  assert.equal(press('Enter', '', {}, { onControl: true }), null)
  assert.equal(press('ArrowDown', '', {}, { onArrows: true }), null)
})

test('proposes the source with the best page as the main one', () => {
  const plain = pending('1', 'A')
  const poster = pending('2', 'A', { source_poster_url: 'x' })
  const full = pending('3', 'A', {
    source_poster_url: 'x',
    source_overview: 'y',
  })
  assert.equal(review.defaultPrimaryKey([plain, poster, full]), 'ugc:3')
  assert.equal(review.defaultPrimaryKey([plain, poster]), 'ugc:2')
  assert.equal(review.defaultPrimaryKey([plain]), 'ugc:1')
  assert.equal(review.defaultPrimaryKey([]), '')
})

test('measures runtimes against the most frequent one', () => {
  assert.equal(review.referenceRuntime([90, 120, 120, null, 0]), 120)
  assert.equal(review.referenceRuntime([120, 90]), 90)
  assert.equal(review.referenceRuntime([null, 0]), null)
  assert.equal(review.runtimeSpread([90, null, 122]), 32)
  assert.equal(review.runtimeSpread([90, 0]), null)
})

test('lists groups still shown first, and finds one by film or identifier', () => {
  const groups = [
    localGroup('local-film-2', [{ title: 'Zorro' }]),
    localGroup('local-film-3', [{ title: 'Alien', available: false }]),
    localGroup('local-film-1', [{ title: 'Été' }, { title: 'Summer' }]),
  ]
  assert.deepEqual(
    review.sortGroups(groups).map(({ local_movie_id }) => local_movie_id),
    ['local-film-1', 'local-film-2', 'local-film-3'],
  )
  const ids = (text: string) =>
    review
      .filterGroups(groups, text)
      .map(({ local_movie_id }) => local_movie_id)
  assert.deepEqual(ids('summer'), ['local-film-1'])
  assert.deepEqual(ids('film-3'), ['local-film-3'])
  assert.equal(ids(' ').length, 3)
})

test('sums up a merge: films, runtimes and similarity', () => {
  const same = review.groupMergeSummary([
    localGroup('a', [{ title: 'Alien', runtime: 120 }]),
    localGroup('b', [{ title: 'ALIEN', runtime: 120 }, { title: 'x' }]),
  ])
  assert.deepEqual(same, {
    films: 3,
    runtime: 120,
    spread: null,
    similarity: 1,
  })
  const apart = review.groupMergeSummary([
    localGroup('a', [{ title: 'Alien', runtime: 120 }]),
    localGroup('b', [{ title: 'Alien', runtime: 100 }]),
  ])
  assert.equal(apart.runtime, null)
  assert.equal(apart.spread, 20)
  assert.equal(
    review.groupMergeSummary([localGroup('a', [{ title: 'Alien' }])])
      .similarity,
    null,
  )
})

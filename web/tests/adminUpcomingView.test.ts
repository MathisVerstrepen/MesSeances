import assert from 'node:assert/strict'
import test from 'node:test'
import { useAdminUpcomingSync } from '../app/composables/useAdminUpcomingSync.ts'
import type {
  AdminUpcomingMovie,
  AdminUpcomingSyncResponse,
} from '../app/types/api.ts'
import {
  listPredatesSync,
  upcomingSyncView,
  type UpcomingSyncState,
} from '../app/utils/adminUpcomingSyncView.ts'
import {
  cardFacts,
  decisionSummary,
  filmPeople,
  filmReleases,
  filmSignals,
  filmSiteEffects,
  lotSiteEffects,
  momentPhrase,
  noteParts,
  parisDate,
  reviewSections,
  rowReleases,
  rowScreenings,
  screeningPeriod,
  shortDate,
  shortMoment,
  upcomingShortcut,
} from '../app/utils/adminUpcomingView.ts'

const today = '2026-12-26'
const now = new Date('2026-12-26T13:32:00Z')

function movie(
  overrides: Partial<AdminUpcomingMovie> = {},
): AdminUpcomingMovie {
  return {
    tmdb_id: 1,
    public_movie_id: '7',
    slug: 'film-7',
    title: 'Film',
    poster_url: null,
    french_release_date: '2026-12-02',
    active: true,
    in_window: false,
    publicly_visible: false,
    assessment_status: 'assessed',
    assessed_at: '2026-12-23T23:32:00Z',
    french_releases: [],
    reason_codes: [],
    decision: 'unreviewed',
    revision: 1,
    group: 'unscreened',
    runtime_minutes: 85,
    genres: ['Drame', 'Téléfilm', 'Romance'],
    directors: ['Léonor Serraille'],
    original_language: 'fr',
    overview: null,
    screenings: {
      total: 0,
      theaters: 0,
      upcoming: 0,
      upcoming_advance: 0,
      first_date: null,
      last_date: null,
    },
    ...overrides,
  }
}

test('dates show their year only when it is not this one, moments their day only when it is not today', () => {
  assert.equal(shortDate('2026-12-25', today), '25 déc.')
  assert.equal(shortDate('2027-01-08', today), '8 janv. 2027')
  assert.equal(shortDate('unknown', today), 'unknown')
  assert.equal(parisDate(new Date('2026-12-26T23:30:00Z')), '2026-12-27')
  assert.equal(shortMoment('2026-12-26T13:33:00Z', now), '14:33')
  assert.equal(shortMoment('2026-12-23T23:32:00Z', now), '24 déc. 00:32')
  assert.equal(momentPhrase('2026-12-26T13:33:00Z', now), 'à 14:33')
  assert.equal(
    momentPhrase('2025-12-23T23:32:00Z', now),
    'le 24 déc. 2025 à 00:32',
  )
})

test('row dates put cinemas first, leave festivals to the panel and flag what came out before', () => {
  const film = movie({
    reason_codes: ['non_theatrical_before_or_same_day'],
    french_releases: [
      { type: 1, date: '2025-06-20', note: 'Champs-Élysées Film Festival' },
      { type: 4, date: '2025-10-03', note: 'Arte•tv' },
      { type: 6, date: '2026-12-20', note: '' },
      { type: 3, date: '2026-12-02', note: '' },
      { type: 2, date: '2026-11-20', note: 'Paris' },
    ],
  })
  assert.deepEqual(
    rowReleases(film).map(({ label, early, dated }) => [label, early, dated]),
    [
      ['Nationale', false, false],
      ['Limitée', false, true],
      ['Numérique', true, true],
      ['TV', false, true],
    ],
  )
  assert.deepEqual(
    filmReleases(film).map((release) => release.label),
    ['Première', 'Numérique', 'Limitée', 'Nationale', 'TV'],
  )
  // A same-day television release is early too.
  const sameDay = movie({
    french_releases: [{ type: 6, date: '2026-12-02', note: '' }],
  })
  assert.equal(rowReleases(sameDay)[0]?.early, true)
  const undated = movie({
    french_release_date: null,
    french_releases: [{ type: 4, date: '2026-12-02', note: '' }],
  })
  assert.equal(rowReleases(undated)[0]?.early, false)
})

test('a note keeps its text and marks only the words behind the signal', () => {
  const single = 'Séance unique et gratuite au Cosmos'
  assert.deepEqual(noteParts(single, ['single_screening_note']), [
    { text: 'Séance unique', signal: true },
    { text: ' et gratuite au Cosmos', signal: false },
  ])
  assert.deepEqual(noteParts(single, ['limited_only']), [
    { text: single, signal: false },
  ])
  assert.deepEqual(
    noteParts('Diffusé sur France 5 ensuite', ['broadcaster_theatrical_note']),
    [
      { text: 'Diffusé sur ', signal: false },
      { text: 'France 5', signal: true },
      { text: ' ensuite', signal: false },
    ],
  )
  // As on the server, never inside another word.
  assert.equal(
    noteParts('Marteau, L’Artémis', ['broadcaster_theatrical_note']).some(
      (part) => part.signal,
    ),
    false,
  )
  assert.deepEqual(noteParts('', ['limited_only']), [])
  assert.deepEqual(
    filmSignals(
      movie({
        reason_codes: ['limited_only', 'non_theatrical_before_or_same_day'],
      }),
    ),
    ['Sortie limitée uniquement'],
  )
})

test('screenings and film facts stay short', () => {
  const screened = movie({
    group: 'screened',
    screenings: {
      total: 1313,
      theaters: 32,
      upcoming: 45,
      upcoming_advance: 0,
      first_date: '2026-11-26',
      last_date: '2027-01-17',
    },
  })
  assert.deepEqual(rowScreenings(screened), {
    count: '1\u00a0313',
    theaters: '32 cinémas',
    rest: '45 à venir',
  })
  assert.equal(screeningPeriod(screened, today), 'du 26 nov. au 17 janv. 2027')
  assert.equal(rowScreenings(movie()), null)
  assert.equal(screeningPeriod(movie(), today), '')
  const once = movie({
    screenings: {
      total: 1,
      theaters: 1,
      upcoming: 0,
      upcoming_advance: 0,
      first_date: '2026-11-24',
      last_date: '2026-11-24',
    },
  })
  assert.equal(rowScreenings(once)?.rest, 'Terminées')
  assert.equal(screeningPeriod(once, today), 'le 24 nov.')
  assert.equal(cardFacts(once, today), '2 déc. · 1 séance')
  assert.equal(
    cardFacts(movie({ french_release_date: null }), today),
    'sans date · aucune séance',
  )
  assert.equal(filmPeople(movie()), 'Léonor Serraille · Drame, Téléfilm')
  assert.equal(filmPeople(movie({ directors: [], genres: [] })), '')
})

test('the public effect names the list the film is on, and only what exclusion removes', () => {
  const lists = (film: AdminUpcomingMovie) =>
    filmSiteEffects(film, today).map((effect) => [effect.label, effect.kept])
  const page = ['Page du film et séances', 'Visible']
  assert.deepEqual(lists(movie()), [['Déjà sortis', 'Visible'], page])
  const upcoming = movie({ group: 'upcoming', in_window: true })
  assert.deepEqual(lists({ ...upcoming, french_release_date: '2027-03-24' }), [
    ['Prochainement', 'Visible'],
    page,
  ])
  // Released before the next cinema week: listed from its release day.
  assert.deepEqual(
    lists({
      ...upcoming,
      in_window: false,
      french_release_date: '2026-12-28',
    }),
    [['Déjà sortis', 'Dès le 28 déc.'], page],
  )
  // Too far away, or no longer kept by TMDB: on no list.
  assert.deepEqual(
    lists({
      ...upcoming,
      in_window: false,
      french_release_date: '2028-01-05',
    }),
    [page],
  )
  assert.deepEqual(lists({ ...upcoming, active: false }), [page])
  const advance = movie({
    screenings: {
      total: 3,
      theaters: 1,
      upcoming: 2,
      upcoming_advance: 2,
      first_date: '2026-12-01',
      last_date: '2027-01-01',
    },
  })
  assert.deepEqual(filmSiteEffects(advance, today)[1], {
    label: 'Badge avant-première',
    detail: '2 séances',
    kept: 'Visible',
    excluded: 'Retiré',
    removed: true,
  })
  assert.equal(filmSiteEffects(advance, today).at(-1)?.removed, false)
  assert.deepEqual(
    lotSiteEffects(
      [movie(), movie(), { ...upcoming, french_release_date: '2027-03-24' }],
      today,
    ).map((effect) => [effect.label, effect.kept, effect.excluded]),
    [
      ['Prochainement', '1 visible', '1 retiré'],
      ['Déjà sortis', '2 visibles', '2 retirés'],
      ['Pages des films', 'Visibles', 'Visibles'],
    ],
  )
})

test('rows are cut by group in the order of the review', () => {
  const rows = (['unscreened', 'upcoming', 'unscreened'] as const).map(
    (group) => ({ movie: movie({ group }) }),
  )
  assert.deepEqual(
    reviewSections(rows).map((section) => [section.label, section.rows.length]),
    [
      ['À venir', 1],
      ['Déjà sortis, sans séance', 2],
    ],
  )
})

test('the last decision is told in a few words', () => {
  assert.equal(decisionSummary('approved', ['King']), '« King » gardé')
  assert.equal(
    decisionSummary('unreviewed', ['King']),
    '« King » remis à examiner',
  )
  assert.equal(decisionSummary('excluded', ['King', 'Queen']), '2 films exclus')
})

test('shortcuts leave the keys of fields, controls and menus alone', () => {
  const free = {
    typing: false,
    onControl: false,
    onArrows: false,
    blocked: false,
  }
  const press = (key: string, extra = {}, context = {}) =>
    upcomingShortcut(
      {
        key,
        ctrlKey: false,
        metaKey: false,
        altKey: false,
        repeat: false,
        ...extra,
      },
      { ...free, ...context },
    )
  assert.deepEqual(
    ['ArrowUp', 'ArrowDown', 'g', 'E', 'z', ' ', '/', 'Enter', 'Escape'].map(
      (key) => press(key),
    ),
    [
      'previous',
      'next',
      'keep',
      'exclude',
      'undo',
      'check',
      'search',
      'confirm',
      'escape',
    ],
  )
  assert.equal(press('a'), null)
  assert.equal(press('g', { ctrlKey: true }), null)
  assert.equal(press('z', { metaKey: true }), null)
  assert.equal(press('e', { repeat: true }), null)
  assert.equal(press('ArrowDown', { repeat: true }), 'next')
  assert.equal(press('g', {}, { typing: true }), null)
  assert.equal(press('Escape', {}, { typing: true }), 'escape')
  assert.equal(press('Escape', {}, { blocked: true }), null)
  assert.equal(press('Enter', {}, { onControl: true }), null)
  assert.equal(press(' ', {}, { onControl: true }), null)
  assert.equal(press('g', {}, { onControl: true }), 'keep')
  assert.equal(press('ArrowDown', {}, { onArrows: true }), null)
})

test('the synchronization menu has one clear state and action at a time', () => {
  const job = (
    state: 'running' | 'succeeded' | 'failed',
    finished: string | null = null,
  ): AdminUpcomingSyncResponse['job'] => ({
    state,
    started_at: '2026-12-26T13:30:00Z',
    finished_at: finished,
  })
  const view = (state: Partial<UpcomingSyncState>) => {
    const { label, title, lines, actionLabel, tone } = upcomingSyncView({
      job: null,
      issue: null,
      pending: null,
      paused: false,
      lastSuccess: '2026-12-23T23:32:00Z',
      now,
      ...state,
    })
    return [label, title, lines, actionLabel, tone]
  }
  const last = 'Dernière réussite : 24 déc. 00:32'
  assert.deepEqual(view({}), [
    'TMDB · 24 déc. 00:32',
    'Terminée',
    [last],
    'Synchroniser',
    'neutral',
  ])
  assert.deepEqual(view({ lastSuccess: null }), [
    'TMDB',
    'Jamais synchronisée',
    [],
    'Synchroniser',
    'neutral',
  ])
  assert.deepEqual(view({ pending: 'start' })[1], 'Démarrage…')
  assert.deepEqual(view({ job: job('running') }), [
    'TMDB en cours · 2 min',
    'En cours',
    ['Depuis 14:30', last],
    'Synchroniser',
    'running',
  ])
  assert.deepEqual(view({ job: job('running'), paused: true }), [
    'TMDB · suivi en pause',
    'Suivi en pause',
    ['Lancée à 14:30', last],
    'Reprendre le suivi',
    'warning',
  ])
  assert.deepEqual(view({ job: job('succeeded', '2026-12-26T13:31:00Z') }), [
    'TMDB · 14:31',
    'Terminée à 14:31',
    [],
    'Synchroniser',
    'neutral',
  ])
  assert.deepEqual(
    view({ job: job('failed', '2026-12-26T13:31:00Z'), issue: 'failed' }),
    ['TMDB en échec', 'Échec à 14:31', [last], 'Synchroniser', 'error'],
  )
  assert.deepEqual(view({ issue: 'busy' }), [
    'TMDB occupé',
    'Une tâche TMDB est déjà en cours',
    [last],
    'Synchroniser',
    'warning',
  ])
  assert.deepEqual(view({ issue: 'unconfirmed' }), [
    'TMDB · à vérifier',
    'Démarrage non confirmé',
    [last],
    'Vérifier le statut',
    'error',
  ])
  assert.deepEqual(view({ issue: 'unavailable' }), [
    'TMDB indisponible',
    'Service indisponible',
    [last],
    'Vérifier le statut',
    'error',
  ])
  assert.equal(view({ issue: 'not_started' })[1], 'Démarrage impossible')
  assert.equal(view({ issue: 'unknown' })[3], 'Vérifier le statut')
  assert.equal(view({ issue: 'expired' })[3], '')
})

test('the list is out of date only after a success it was not read from', () => {
  const job = {
    state: 'succeeded',
    started_at: '2026-12-26T13:30:00Z',
    finished_at: '2026-12-26T13:33:00Z',
  } as const
  assert.equal(listPredatesSync('2026-12-23T23:32:00Z', job), true)
  assert.equal(listPredatesSync(null, job), true)
  assert.equal(listPredatesSync('2026-12-26T13:32:59Z', job), false)
  assert.equal(
    listPredatesSync(null, { ...job, state: 'running', finished_at: null }),
    false,
  )
  assert.equal(listPredatesSync(null, null), false)
})

test('the synchronization tells its issue, kept while the status is read again', async () => {
  const failure = (status: number, code: string) => ({
    status,
    data: { error: { code, message: 'private' } },
  })
  let start: Error | ReturnType<typeof failure> | null = null
  let status: Error | ReturnType<typeof failure> | null = null
  const sync = useAdminUpcomingSync({
    adminUpcomingSyncStatus: async () => {
      if (status) throw status
      return { job: null }
    },
    adminStartUpcomingSync: async () => {
      throw start
    },
  })
  await sync.checkStatus()
  assert.equal(sync.issue.value, null)
  start = failure(409, 'tmdb_upcoming_sync_in_progress')
  await sync.start()
  assert.equal(sync.issue.value, 'busy')
  start = failure(502, 'tmdb_upcoming_sync_failed')
  await sync.start()
  assert.equal(sync.issue.value, 'not_started')
  const checking = sync.checkStatus()
  assert.equal(sync.issue.value, 'not_started')
  await checking
  assert.equal(sync.issue.value, null)
  start = new Error('timeout')
  await sync.start()
  assert.equal(sync.issue.value, 'unconfirmed')
  status = failure(503, 'tmdb_upcoming_sync_unavailable')
  await sync.checkStatus()
  assert.equal(sync.issue.value, 'unavailable')
  status = new Error('offline')
  await sync.checkStatus()
  assert.equal(sync.issue.value, 'unknown')
  status = failure(401, 'unauthorized')
  await sync.checkStatus()
  assert.equal(sync.issue.value, 'expired')
  sync.dispose()
})

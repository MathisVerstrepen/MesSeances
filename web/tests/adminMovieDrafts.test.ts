import assert from 'node:assert/strict'
import test from 'node:test'
import {
  findAdminMovie,
  useAdminMovieDrafts,
  type AdminMovieDraftsApi,
} from '../app/composables/useAdminMovieDrafts.ts'
import { UNREADABLE_ADMIN_MOVIE_INPUT } from '../app/utils/adminMovies.ts'
import type {
  AdminMovieItem,
  AdminMoviePatchRequest,
  AdminMoviesQuery,
} from '../app/types/api.ts'

const FIRST = '2026-12-24T10:00:00Z'
const LATER = '2026-12-24T10:00:00.5Z'

function movie(
  id: string,
  values: Partial<AdminMovieItem['values']> = {},
  updatedAt = FIRST,
): AdminMovieItem {
  const metadata = {
    title: `Film ${id}`,
    runtime_minutes: 100,
    release_date: null,
    genres: ['Drame'],
    overview: 'Synopsis',
    poster_url: null,
    backdrop_url: null,
    trailer_vf_youtube_key: null,
    trailer_vo_youtube_key: null,
    non_film: null,
  }
  return {
    id,
    updated_at: updatedAt,
    showtime_count: 1,
    automatic: metadata,
    values: { ...metadata, ...values },
    overridden_fields: [],
  }
}

class ConflictError extends Error {}

function editor(api: Partial<AdminMovieDraftsApi> = {}) {
  const patches: Array<{ id: string; patch: AdminMoviePatchRequest }> = []
  const drafts = useAdminMovieDrafts({
    update: (id, patch) => {
      patches.push({ id, patch })
      return Promise.resolve(movie(id, patch.overrides, LATER))
    },
    find: () => Promise.resolve(null),
    isConflict: (error) => error instanceof ConflictError,
    errorMessage: (error) => `Erreur : ${error.message}`,
    ...api,
  })
  return { drafts, patches }
}

test('counts pending films and saves them one by one', async () => {
  const { drafts, patches } = editor()
  for (const id of ['1', '2', '3']) drafts.remember(movie(id))
  drafts.stage('1', 'title', 'Un')
  drafts.stage('3', 'non_film', 'activity:game')
  assert.deepEqual(drafts.dirtyIds.value, ['1', '3'])

  const saving = drafts.saveAll()
  assert.deepEqual(drafts.progress.value, { done: 0, total: 2 })
  assert.deepEqual(await saving, { saved: 2, failed: [] })
  assert.deepEqual(patches, [
    {
      id: '1',
      patch: { expected_updated_at: FIRST, overrides: { title: 'Un' } },
    },
    {
      id: '3',
      patch: {
        expected_updated_at: FIRST,
        overrides: { non_film: 'activity:game' },
      },
    },
  ])
  assert.deepEqual(drafts.dirtyIds.value, [])
  assert.equal(drafts.progress.value, null)
  assert.equal(drafts.items.get('1')?.values.title, 'Un')
})

test('a film that fails stays pending with its message, the others are saved', async () => {
  const { drafts } = editor({
    update: (id, patch) =>
      id === '1'
        ? Promise.reject(new Error('panne'))
        : Promise.resolve(movie(id, patch.overrides, LATER)),
  })
  for (const id of ['1', '2']) {
    drafts.remember(movie(id))
    drafts.stage(id, 'title', 'Autre')
  }
  assert.deepEqual(await drafts.saveAll(), { saved: 1, failed: ['1'] })
  assert.deepEqual(drafts.dirtyIds.value, ['1'])
  assert.equal(drafts.errors.get('1'), 'Erreur : panne')
  drafts.stage('1', 'title', 'Encore autre')
  assert.equal(drafts.errors.has('1'), false, 'typing clears the message')
})

test('a conflict keeps what was typed and the next save applies to the new version', async () => {
  const fresh = movie(
    '1',
    { overview: 'Écrit par quelqu’un d’autre', genres: ['Comédie'] },
    LATER,
  )
  const patches: AdminMoviePatchRequest[] = []
  const { drafts } = editor({
    update: (id, patch) => {
      patches.push(patch)
      return patches.length === 1
        ? Promise.reject(new ConflictError())
        : Promise.resolve(movie(id, patch.overrides, LATER))
    },
    find: () => Promise.resolve(fresh),
  })
  drafts.remember(movie('1'))
  drafts.stage('1', 'overview', 'Mon texte')
  assert.equal(await drafts.save('1'), false)
  assert.deepEqual(drafts.drafts.get('1')?.operations.overview, {
    kind: 'override',
    value: 'Mon texte',
  })
  assert.deepEqual(drafts.conflicts.get('1'), {
    found: true,
    changedFields: ['genres', 'overview'],
  })
  assert.equal(drafts.items.get('1'), fresh)

  assert.equal(await drafts.save('1'), true)
  assert.deepEqual(patches[1], {
    expected_updated_at: LATER,
    overrides: { overview: 'Mon texte' },
  })
  assert.equal(drafts.conflicts.size, 0)
})

test('a merged film, or one that cannot be read again, keeps what was typed', async () => {
  const conflict = () => Promise.reject(new ConflictError())
  const merged = editor({ update: conflict }).drafts
  merged.remember(movie('1'))
  merged.stage('1', 'title', 'Autre')
  assert.equal(await merged.save('1'), false)
  assert.deepEqual(merged.conflicts.get('1'), {
    found: false,
    changedFields: [],
  })
  assert.deepEqual(merged.dirtyIds.value, ['1'])

  const offline = editor({
    update: conflict,
    find: () => Promise.reject(new Error('réseau')),
  }).drafts
  offline.remember(movie('1'))
  offline.stage('1', 'title', 'Autre')
  assert.equal(await offline.save('1'), false)
  assert.match(offline.errors.get('1') ?? '', /n’a pas pu être relu/)
  assert.deepEqual(offline.dirtyIds.value, ['1'])
})

test('invalid values are explained and never sent', async () => {
  const { drafts, patches } = editor()
  drafts.remember(movie('1'))
  drafts.stage('1', 'title', ' ')
  assert.equal(drafts.validation.get('1')?.title, 'Indiquez un titre.')
  assert.equal(await drafts.save('1'), false)
  assert.equal(drafts.errors.get('1'), 'Indiquez un titre.')
  assert.deepEqual(patches, [])
  drafts.cancel('1')
  assert.deepEqual(
    [drafts.dirtyIds.value, drafts.errors.size, drafts.validation.size],
    [[], 0, 0],
  )
})

test('a half-typed date is an error, never an empty date', async () => {
  const { drafts, patches } = editor()
  drafts.remember(movie('1', { release_date: '2026-12-16' }))
  drafts.stage('1', 'release_date', UNREADABLE_ADMIN_MOVIE_INPUT)
  drafts.stage('1', 'runtime_minutes', UNREADABLE_ADMIN_MOVIE_INPUT)
  assert.deepEqual(Object.keys(drafts.validation.get('1') ?? {}), [
    'runtime_minutes',
    'release_date',
  ])
  assert.deepEqual(await drafts.saveAll(), { saved: 0, failed: ['1'] })
  assert.deepEqual(patches, [])
})

test('going back to the saved value leaves nothing pending', () => {
  const { drafts } = editor()
  drafts.remember({
    ...movie('1', { title: 'Manuel' }),
    overridden_fields: ['title'],
  })
  drafts.stage('1', 'title', 'Autre')
  drafts.stage('1', 'title', 'Manuel')
  assert.deepEqual(drafts.dirtyIds.value, [])
  drafts.restore('1', 'title')
  assert.deepEqual(drafts.dirtyIds.value, ['1'])
  drafts.cancelAll()
  assert.deepEqual(drafts.dirtyIds.value, [])
})

test('a list read before a save does not bring the old version back', () => {
  const { drafts } = editor()
  const saved = movie('1', { title: 'Enregistré' }, LATER)
  drafts.remember(saved)
  assert.equal(drafts.remember(movie('1')), saved)
  assert.equal(drafts.items.get('1'), saved)
})

test('finds a film again by title, else among the last changes', async () => {
  const queries: AdminMoviesQuery[] = []
  const renamed = movie('1', { title: 'Nouveau titre' }, LATER)
  const found = await findAdminMovie((query) => {
    queries.push(query)
    const items = query.search ? [movie('2')] : [movie('3'), renamed]
    return Promise.resolve({
      items,
      total: items.length,
      limit: 100,
      offset: 0,
    })
  }, movie('1'))
  assert.equal(found, renamed)
  assert.deepEqual(
    queries.map(({ search, sort }) => [search, sort]),
    [
      ['Film 1', 'id'],
      [undefined, 'updated_at'],
    ],
  )
})

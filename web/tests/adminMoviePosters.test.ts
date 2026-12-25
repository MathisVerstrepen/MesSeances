import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { useAdminMoviePosters } from '../app/composables/useAdminMoviePosters.ts'
import { useMesSeancesApi } from '../app/composables/useMesSeancesApi.ts'
import {
  adminMoviePosterChoices,
  adminMoviePosterGroups,
} from '../app/utils/adminMoviePosters.ts'
import { stageAdminMovieOverride } from '../app/utils/adminMovies.ts'
import type {
  AdminMovieItem,
  AdminMoviePoster,
  AdminMoviePostersResponse,
} from '../app/types/api.ts'

function poster(
  name: string,
  language: string | null = 'fr',
): AdminMoviePoster {
  return {
    url: `https://image.tmdb.org/t/p/w500/${name}.jpg`,
    width: 1000,
    height: 1500,
    language,
  }
}

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (error: Error) => void
  const promise = new Promise<T>((onResolve, onReject) => {
    resolve = onResolve
    reject = onReject
  })
  return { promise, resolve, reject }
}

test('loads every language and every result without a display limit, rejecting unsafe image URLs and duplicates', async () => {
  const all = Array.from({ length: 120 }, (_, index) =>
    poster(String(index), index % 3 === 0 ? null : index % 2 ? 'ja' : 'fr'),
  )
  const response = deferred<AdminMoviePostersResponse>()
  const picker = useAdminMoviePosters(() => response.promise)
  const loading = picker.load('1')
  assert.equal(picker.status.value, 'loading')
  response.resolve({
    posters: [
      ...all,
      all[0]!,
      { ...poster('bad'), url: 'https://evil.example/poster.jpg' },
      { ...poster('bad'), url: 'https://image.tmdb.org/t/p/w500/../bad.jpg' },
      { ...poster('bad'), url: 'https://ugc.fr/poster.jpg' },
    ],
  })
  await loading
  assert.equal(picker.status.value, 'ready')
  assert.deepEqual(picker.posters.value, all)
})

test('aborts movie changes and ignores a late successful response even when fetch ignores its signal', async () => {
  const first = deferred<AdminMoviePostersResponse>()
  const second = deferred<AdminMoviePostersResponse>()
  const signals: AbortSignal[] = []
  const picker = useAdminMoviePosters((id, signal) => {
    signals.push(signal)
    return id === '1' ? first.promise : second.promise
  })
  const oldLoad = picker.load('1')
  const newLoad = picker.load('2')
  assert.equal(signals[0]?.aborted, true)
  assert.equal(signals[1]?.aborted, false)
  second.resolve({ posters: [poster('second')] })
  await newLoad
  first.resolve({ posters: [poster('first')] })
  await oldLoad
  assert.deepEqual(picker.posters.value, [poster('second')])
  assert.equal(picker.status.value, 'ready')
})

test('close/unmount reset aborts requests, clears images, and ignores late errors across reopening', async () => {
  const first = deferred<AdminMoviePostersResponse>()
  let signal: AbortSignal | undefined
  let calls = 0
  const picker = useAdminMoviePosters((_id, requestSignal) => {
    signal = requestSignal
    return ++calls === 1
      ? first.promise
      : Promise.resolve({ posters: [poster('reopened')] })
  })
  const loading = picker.load('1')
  picker.reset()
  assert.equal(signal?.aborted, true)
  assert.equal(picker.status.value, 'idle')
  assert.deepEqual(picker.posters.value, [])
  await picker.load('1')
  first.reject(new Error('late failure'))
  await loading
  assert.equal(picker.status.value, 'ready')
  assert.deepEqual(picker.posters.value, [poster('reopened')])
  picker.reset()
  assert.deepEqual(picker.posters.value, [])
})

test('shows errors without exposing upstream messages and retries to an empty or populated result', async () => {
  let calls = 0
  const picker = useAdminMoviePosters(() => {
    calls += 1
    if (calls === 1) return Promise.reject(new Error('private upstream detail'))
    return Promise.resolve({ posters: calls === 2 ? [] : [poster('retry')] })
  })
  await picker.load('1')
  assert.equal(picker.status.value, 'error')
  assert.deepEqual(picker.posters.value, [])
  await picker.load('1')
  assert.equal(picker.status.value, 'ready')
  assert.deepEqual(picker.posters.value, [])
  await picker.load('1')
  assert.deepEqual(picker.posters.value, [poster('retry')])
})

test('poster API GET encodes movie IDs, includes credentials and signal, and leaves retry to the UI', async () => {
  interface PosterFetchOptions {
    credentials: 'include'
    signal?: AbortSignal
    retry: false
  }
  const controller = new AbortController()
  const response = { posters: [poster('api')] }
  const calls: Array<{ url: string; options: PosterFetchOptions }> = []
  Object.assign(globalThis, {
    useRuntimeConfig: () => ({ public: { apiBase: 'http://localhost:8080/' } }),
    $fetch: (url: string, options: PosterFetchOptions) => {
      calls.push({ url, options })
      return Promise.resolve(response)
    },
  })
  assert.deepEqual(
    await useMesSeancesApi().adminMoviePosters(
      '9007199254740993/a',
      controller.signal,
    ),
    response,
  )
  assert.deepEqual(calls, [
    {
      url: 'http://localhost:8080/api/v1/admin/movies/9007199254740993%2Fa/posters',
      options: {
        credentials: 'include',
        signal: controller.signal,
        retry: false,
      },
    },
  ])
})

test('waits for the selection to settle, then keeps each film for the session', async () => {
  const requested: string[] = []
  const picker = useAdminMoviePosters((id) => {
    requested.push(id)
    return Promise.resolve({ posters: [poster(id)] })
  }, 20)
  const settled = () => new Promise((resolve) => setTimeout(resolve, 60))
  picker.show('1')
  picker.show('2')
  assert.equal(picker.status.value, 'loading')
  picker.show('3')
  assert.deepEqual(requested, [])
  await settled()
  assert.deepEqual(requested, ['3'])
  assert.deepEqual(picker.posters.value, [poster('3')])

  picker.show('1')
  await settled()
  picker.show('3')
  assert.equal(picker.status.value, 'ready')
  assert.deepEqual(picker.posters.value, [poster('3')])
  await settled()
  assert.deepEqual(requested, ['3', '1'])

  picker.show('4')
  picker.reset()
  await settled()
  assert.deepEqual(requested, ['3', '1'], 'closing cancels the wait')
})

test('a failed film is asked again instead of being cached', async () => {
  let calls = 0
  const picker = useAdminMoviePosters(() => {
    calls += 1
    return calls === 1
      ? Promise.reject(new Error('down'))
      : Promise.resolve({ posters: [poster('1')] })
  }, 0)
  await picker.load('1')
  assert.equal(picker.status.value, 'error')
  picker.show('1')
  await new Promise((resolve) => setTimeout(resolve, 20))
  assert.equal(picker.status.value, 'ready')
})

function movieWithPosters(
  automatic: string | null,
  manual?: string,
): AdminMovieItem {
  const metadata = {
    title: 'Le Film',
    runtime_minutes: 100,
    release_date: null,
    genres: [],
    overview: null,
    poster_url: automatic,
    backdrop_url: null,
    trailer_vf_youtube_key: null,
    trailer_vo_youtube_key: null,
    non_film: null,
  }
  return {
    id: '1',
    updated_at: '2026-08-30T09:15:00Z',
    showtime_count: 0,
    automatic: metadata,
    values: { ...metadata, poster_url: manual ?? automatic },
    overridden_fields: manual ? ['poster_url'] : [],
  }
}

test('numbers the automatic poster 0 and the next nine in TMDB order', () => {
  const posters = Array.from({ length: 12 }, (_, index) =>
    poster(String(index), index % 2 ? 'en' : 'fr'),
  )
  const item = movieWithPosters(posters[2]!.url)
  const choices = adminMoviePosterChoices(item, undefined, posters, 'all')
  assert.equal(choices.length, 12, 'the automatic poster is not repeated')
  assert.deepEqual(
    choices.map(({ digit }) => digit),
    [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, null, null],
  )
  assert.equal(choices[0]?.url, null)
  assert.equal(choices[0]?.selected, true)
  assert.equal(choices[1]?.url, posters[0]!.url)

  const draft = stageAdminMovieOverride(
    item,
    undefined,
    'poster_url',
    posters[1]!.url,
  )
  const english = adminMoviePosterChoices(item, draft, posters, 'en')
  assert.equal(english[0]?.selected, false)
  assert.deepEqual(
    [english[1]?.digit, english[1]?.url, english[1]?.selected],
    [1, posters[1]!.url, true],
  )
})

test('offers no automatic choice when there is nothing to go back to', () => {
  const url = poster('manuel').url
  assert.deepEqual(
    adminMoviePosterChoices(movieWithPosters(null), undefined, [], 'all'),
    [],
  )
  const [restore] = adminMoviePosterChoices(
    movieWithPosters(null, url),
    undefined,
    [],
    'all',
  )
  assert.deepEqual(
    [restore?.url, restore?.image, restore?.selected],
    [null, null, false],
  )
})

test('groups posters by language and hides empty groups', () => {
  assert.deepEqual(
    adminMoviePosterGroups([
      poster('1', 'fr'),
      poster('2', null),
      poster('3', 'ja'),
      poster('4', 'fr'),
    ]).map(({ label, count }) => [label, count]),
    [
      ['Toutes', 4],
      ['FR', 2],
      ['Sans texte', 1],
      ['Autres', 1],
    ],
  )
})

test('panel picks posters as pending changes only, through safe lazy previews', async () => {
  const [picker, phone, modal, api, image] = await Promise.all(
    [
      'components/admin/AdminMoviePosters.vue',
      'components/admin/AdminMovieDialog.vue',
      'composables/useModalDialog.ts',
      'composables/useMesSeancesApi.ts',
      'components/PosterImage.vue',
    ].map((path) =>
      readFile(new URL(`../app/${path}`, import.meta.url), 'utf8'),
    ),
  )
  // The phone dialog keeps the native focus and dismissal of the old picker.
  assert.match(phone!, /<dialog/)
  assert.match(phone!, /useModalDialog\(dialog\)/)
  assert.match(phone!, /@cancel.prevent="emit\('close'\)"/)
  assert.match(modal!, /dialog.value\?.showModal\(\)/)
  assert.match(modal!, /trigger\?.isConnected/)
  assert.match(picker!, /:aria-pressed=/)
  assert.match(picker!, /watch\(\s*\(\) => props.item.id,/)
  assert.match(picker!, /onBeforeUnmount\(reset\)/)
  assert.match(
    picker!,
    /props.drafts.stage\(props.item.id, 'poster_url', choice.url\)/,
  )
  assert.match(picker!, /props.drafts.restore\(props.item.id, 'poster_url'\)/)
  assert.doesNotMatch(picker!, /adminUpdateMovie|\bPATCH\b|<img|v-html/)
  assert.match(picker!, /<PosterImage\s+:src="choice.image"/)
  assert.match(image!, /loading="lazy"/)
  assert.match(
    api!,
    /adminMoviePosters\(id: string, signal\?: AbortSignal\) \{\s+return withAdminRedirect/,
  )
})

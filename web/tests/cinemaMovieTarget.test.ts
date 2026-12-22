import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { ref } from 'vue'
import {
  cinemaMovieTarget,
  filmTarget,
} from '../app/utils/cinemaMovieTarget.ts'
import { executeModule } from './helpers/renderVue.ts'

test('builds a film route forced to exactly the current theater', () => {
  assert.equal(
    cinemaMovieTarget('film-42', 'ugc-25'),
    '/film/film-42?shared_theaters=ugc-25',
  )
})

test('encodes the movie slug and rejects invalid theater identifiers', () => {
  assert.equal(
    cinemaMovieTarget('film spécial', 'kinepolis_42'),
    '/film/film%20sp%C3%A9cial?shared_theaters=kinepolis_42',
  )
  assert.throws(() => cinemaMovieTarget('film-42', 'invalid theater'))
})

test('a film opens on the clicked cinemas and keeps the day unless it is today', () => {
  assert.equal(
    filmTarget('film-42', ['ugc-25'], '2026-12-14', '2026-12-12'),
    '/film/film-42?shared_theaters=ugc-25&date=2026-12-14',
  )
  assert.equal(
    filmTarget('film-42', ['ugc-25'], '2026-12-12', '2026-12-12'),
    '/film/film-42?shared_theaters=ugc-25',
  )
  // A multi-cinema page passes its cinemas; none keeps the saved selection.
  assert.equal(
    filmTarget('film-42', ['ugc-25', 'cgr-3'], null, '2026-12-12'),
    '/film/film-42?shared_theaters=ugc-25%2Ccgr-3',
  )
  assert.equal(
    filmTarget('film-42', [], '2026-12-14', '2026-12-12'),
    '/film/film-42?date=2026-12-14',
  )
  assert.throws(() => filmTarget('film-42', ['ugc-25', 'ugc-25'], null, ''))
})

test('the server renders the film URL and the browser completes it', async () => {
  const read = (name: string) =>
    readFile(new URL(`../app/composables/${name}.ts`, import.meta.url), 'utf8')
  const source = `${await read('useLinksReady')}\n${await read('useFilmLink')}`
  const target =
    '/film/film-42?shared_theaters=ugc-25&date=2026-12-14#schedule-heading'
  const clean = '/film/film-42#schedule-heading'
  for (const [client, isHydrating, first] of [
    [false, false, clean],
    [true, true, clean],
    [true, false, target],
  ] as const) {
    let mounted = () => {}
    const { useFilmLink } = executeModule<{
      useFilmLink: () => (target: string) => string
    }>(source.replaceAll('import.meta.client', String(client)), {
      ref,
      useNuxtApp: () => ({ isHydrating }),
      onMounted: (callback: () => void) => {
        mounted = callback
      },
    })
    const filmLink = useFilmLink()
    assert.equal(filmLink(target), first)
    assert.equal(filmLink('/film/film-42'), '/film/film-42')
    mounted()
    assert.equal(filmLink(target), target)
  }
})

test('server-rendered film links go through the clean URL', async () => {
  for (const path of [
    'components/ShowtimeMovieGroup.vue',
    'components/ShowtimeResultLine.vue',
    'components/ShowtimeResultBox.vue',
    'components/ActivityTimeline.vue',
    'pages/cinema/[slug].vue',
    'pages/ville/[slug]/index.vue',
  ]) {
    const value = await readFile(
      new URL(`../app/${path}`, import.meta.url),
      'utf8',
    )
    const targets = value.match(
      /\b(?:filmTarget|cinemaMovieTarget|activityShowtimesTarget)\((?!item, eventTheaterId\(item\), today\)")/g,
    )
    const cleaned = value.match(
      /\bfilmLink\(\s*(?:filmTarget|cinemaMovieTarget|activityShowtimesTarget)\(/g,
    )
    assert.ok(cleaned?.length, path)
    assert.equal(targets?.length, cleaned?.length, path)
  }
})

test('film links from a cinema context never drop that cinema', async () => {
  const read = (path: string) =>
    readFile(new URL(`../app/${path}`, import.meta.url), 'utf8')
  for (const path of [
    'components/ShowtimeMovieGroup.vue',
    'components/ShowtimeResultLine.vue',
    'components/ShowtimeResultBox.vue',
    'components/HomeCinemaActivity.vue',
    'components/HomeWatchlist.vue',
    'pages/ville/[slug]/index.vue',
  ]) {
    const value = await read(path)
    assert.doesNotMatch(value, /`\/film\/\$\{/, path)
    assert.match(value, /\b(?:filmTarget|cinemaMovieTarget)\(/, path)
  }
  // The city keeps the cinemas showing the film; search groups keep theirs.
  assert.match(
    await read('pages/ville/[slug]/index.vue'),
    /filmTarget\(\s*film\.movie\.slug,\s*filmLinkTheaters\(film\)/,
  )
  assert.match(
    await read('pages/recherche.vue'),
    /:page-theater-ids="resultFilmTheaterIds"/,
  )
  assert.match(
    await read('components/ShowtimeResults.vue'),
    /:page-theater-ids="pageTheaterIds"/,
  )
})

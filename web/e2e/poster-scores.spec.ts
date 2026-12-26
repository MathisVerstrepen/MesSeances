import type { Page } from '@playwright/test'
import type { MovieScore } from '../app/types/ratings'
import {
  discoveryMovies,
  movie,
  theater,
  syntheticWatchlist,
  watchlistMovies,
} from './data.mjs'
import { expect, openPage, test } from './fixtures'

// The rank does not follow the average, and « Écho bis » has no score.
const scores = new Map<string, MovieScore>([
  [movie.slug, { average: 6.4, rank: 6.5 }],
  ['film-0', { average: 7.5, rank: 7.6 }],
  ['film-1', { average: 8.2, rank: 7.1 }],
  ['film-3', { average: 5, rank: 5.2 }],
  ['film-imported', { average: 8, rank: 7.9 }],
])
const bestFirst = ['film-0', 'film-1', movie.slug, 'film-3']

/** The lists hold films, or films with their cinemas. */
type ListedFilm = { slug?: string; movie?: { slug: string } }

/** Serves the scores, and the lists by rating from the public ones. */
async function mockScores(page: Page) {
  const reads: URL[] = []
  await page.route(/\/api\/v1\/ratings\/averages\?/, (route) => {
    const url = new URL(route.request().url())
    reads.push(url)
    const slugs = url.searchParams.get('movies')?.split(',') ?? []
    return route.fulfill({
      json: {
        movies: Object.fromEntries(
          [...scores].filter(([slug]) => slugs.includes(slug)),
        ),
      },
    })
  })
  await page.route(/\/api\/v1\/ratings\/(?:movies|cities)/, async (route) => {
    const url = new URL(route.request().url())
    reads.push(url)
    const answer = await route.fetch({
      url: url.href.replace('/api/v1/ratings/', '/api/v1/'),
    })
    const body: { items: ListedFilm[]; total: number } = await answer.json()
    const score = (item: ListedFilm) =>
      scores.get(item.slug ?? item.movie?.slug ?? '')
    const minimum = Number(url.searchParams.get('minimum_rating') ?? 0)
    if (minimum)
      body.items = body.items.filter(
        (item) => (score(item)?.average ?? 0) >= minimum,
      )
    if (url.searchParams.get('sort') === 'rating')
      body.items.sort(
        (left, right) => (score(right)?.rank ?? 0) - (score(left)?.rank ?? 0),
      )
    body.total = body.items.length
    return route.fulfill({ json: body })
  })
  return reads
}

async function noOverflow(page: Page) {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true)
}

const cards = (page: Page) =>
  page
    .locator('[data-catalog-movie]')
    .evaluateAll((links) =>
      links.map((link) => link.getAttribute('data-catalog-movie')),
    )

test('the films show their note, sort by it and keep the best', async ({
  page,
  request,
}) => {
  await request.post('/__playwright/scenario', { data: { discovery: true } })
  const reads = await mockScores(page)
  await openPage(page, '/films?all_theaters=1')
  const alpha = page.locator('[data-catalog-movie="film-0"]')
  await expect(
    alpha.getByRole('img', { name: 'Note 7,5 sur 10' }),
  ).toBeVisible()
  await expect(page.locator('[data-poster-score]')).toHaveCount(4)
  // One call for the whole page.
  expect(reads).toHaveLength(1)
  await noOverflow(page)

  await page.getByRole('button', { name: /Afficher les filtres/ }).click()
  await page.getByLabel('Trier par').selectOption('rating')
  await page.getByText('7,5 et plus', { exact: true }).click()
  await page.getByRole('button', { name: 'Appliquer' }).click()
  await expect(page).toHaveURL(/sort=rating/)
  await expect(page).toHaveURL(/rating=7\.5/)
  await expect.poll(() => cards(page)).toEqual(['film-0', 'film-1'])
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute(
    'content',
    'noindex,follow',
  )
  const list = reads.find((url) => url.pathname.endsWith('/ratings/movies'))
  expect(list?.searchParams.get('minimum_rating')).toBe('7.5')
})

test('the notes stay out of the pages sent by the server', async ({
  request,
}) => {
  await request.post('/__playwright/scenario', { data: { discovery: true } })
  for (const path of [
    '/films',
    '/films?sort=rating&rating=7.5',
    `/cinema/${theater.slug}?view=films&sort=rating`,
    '/ville/lille?sort=rating&rating=7.5',
  ]) {
    const response = await request.get(path)
    expect(response.status(), path).toBe(200)
    expect(await response.text(), path).not.toMatch(/data-poster-score|sur 10/)
  }
})

test('a cinema sorts and filters its films by note', async ({
  page,
  request,
}) => {
  await request.post('/__playwright/scenario', { data: { discovery: true } })
  await mockScores(page)
  await openPage(page, `/cinema/${theater.slug}?view=films`)
  await expect(page.locator('[data-poster-score]')).toHaveCount(4)
  await page.getByLabel('Trier par').selectOption('rating')
  await expect
    .poll(async () => (await cards(page)).slice(0, bestFirst.length))
    .toEqual(bestFirst)
  expect(await cards(page)).toHaveLength(discoveryMovies.length)
  await page
    .getByRole('combobox', { name: 'Note', exact: true })
    .selectOption('best')
  await expect.poll(() => cards(page)).toEqual(['film-0', 'film-1'])
  await noOverflow(page)
  // The view reads back from its address.
  await page.reload()
  await expect.poll(() => cards(page)).toEqual(['film-0', 'film-1'])
})

test('a cinema says when the notes cannot be read', async ({
  page,
  request,
}) => {
  await request.post('/__playwright/scenario', { data: { discovery: true } })
  let failing = true
  await page.route(/\/api\/v1\/ratings\/averages\?/, (route) =>
    failing
      ? route.fulfill({ status: 503, json: { error: { code: 'x' } } })
      : route.fulfill({ json: { movies: Object.fromEntries(scores) } }),
  )
  await openPage(page, `/cinema/${theater.slug}?view=films&sort=rating`)
  await expect(page.getByText('Notes indisponibles')).toBeVisible()
  failing = false
  await page.getByRole('button', { name: 'Réessayer' }).click()
  await expect
    .poll(async () => (await cards(page)).slice(0, bestFirst.length))
    .toEqual(bestFirst)
})

test('a city sorts and filters its films by note', async ({ page }) => {
  const reads = await mockScores(page)
  await openPage(page, '/ville/lille?sort=rating&rating=7.5')
  const films = page.locator('#city-programme h3 a, #city-programme h2 a')
  await expect(films).toHaveText(['Alpha', 'Écho'])
  await expect(
    page.getByRole('img', { name: 'Note 7,5 sur 10' }).first(),
  ).toBeVisible()
  const list = reads.find((url) => url.pathname.includes('/ratings/cities/'))
  expect(list?.searchParams.get('sort')).toBe('rating')
  await noOverflow(page)
})

test('the watchlist sorts by note, saved, and filters by it', async ({
  page,
  request,
}, info) => {
  await request.post('/__playwright/scenario', {
    data: { enabled: true, state: 'complete', watchlist: true },
  })
  await mockScores(page)
  const saves: { sort_order: string }[] = []
  await page.route(/\/account\/watchlist\/sort$/, async (route) => {
    const input = route.request().postDataJSON()
    saves.push(input)
    return route.fulfill({
      json: {
        ...syntheticWatchlist(input.expected_username, true),
        sort_order: input.sort_order,
        revision: '2',
      },
    })
  })
  await openPage(page, '/compte/watchlist')
  await expect(page.locator('[data-poster-score]').first()).toBeVisible()
  const mobile = (page.viewportSize()?.width ?? 1440) < 1024
  const configuration = async (change: () => Promise<string[]>) => {
    if (mobile)
      await page
        .getByRole('button', { name: 'Configuration', exact: true })
        .click()
    const scope = mobile
      ? page.locator('#watchlist-configuration')
      : page.locator('main')
    await noOverflow(page)
    if (info.project.name) await expect(scope).toBeVisible()
    await change()
    if (mobile)
      await page
        .getByRole('button', { name: 'Fermer la configuration' })
        .click()
  }
  await configuration(() =>
    page
      .locator(mobile ? '#watchlist-mobile-sort' : '#watchlist-sort')
      .selectOption('rating_desc'),
  )
  const titles = page.locator('ul a[href^="/film/"]:not([aria-hidden])')
  await expect(titles.first()).toHaveText('Film importé sans séances')
  expect(saves.map((save) => save.sort_order)).toEqual(['rating_desc'])
  await expect(titles).toHaveCount(watchlistMovies.length)
  await configuration(() =>
    page
      .locator(mobile ? '#watchlist-mobile-rating' : '#watchlist-rating')
      .selectOption('best'),
  )
  await expect(titles).toHaveCount(1)
  await noOverflow(page)
})

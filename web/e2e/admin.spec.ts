import { test, expect, openPage } from './fixtures'
import { leaveByMenu } from './adminMenu'
import type { Page } from '@playwright/test'
import type { AdminPendingMatch, AdminTMDBRerunJob } from '../app/types/api'

async function mockRerun(page: Page, loseStartResponse = false) {
  let job: AdminTMDBRerunJob | null = null
  let statusGets = 0
  let matchGets = 0
  let starts = 0
  await page.route('**/api/v1/admin/**', async (route) => {
    const path = new URL(route.request().url()).pathname
    if (path.endsWith('/session'))
      return route.fulfill({ json: { authenticated: true } })
    if (path.endsWith('/tmdb-matches/rerun')) {
      const starting = route.request().method() === 'POST'
      if (starting) {
        starts++
        job = {
          state: 'running',
          started_at: '2026-11-06T12:00:00Z',
          finished_at: null,
          summary: null,
        }
        if (loseStartResponse) return route.abort('failed')
      } else statusGets++
      return route.fulfill({ status: starting ? 202 : 200, json: { job } })
    }
    if (path.endsWith('/tmdb-matches/refresh-metadata'))
      return route.fulfill({ json: { job: null } })
    if (
      path.endsWith('/tmdb-matches') ||
      path.endsWith('/local-movie-groups')
    ) {
      if (path.endsWith('/tmdb-matches')) matchGets++
      return route.fulfill({
        json: { items: [], total: 0, limit: 20, offset: 0 },
      })
    }
    throw new Error(`Unexpected admin endpoint: ${path}`)
  })
  return {
    setJob: (next: AdminTMDBRerunJob) => {
      job = next
    },
    statusGets: () => statusGets,
    matchGets: () => matchGets,
    starts: () => starts,
  }
}

async function openTasks(page: Page) {
  await page.getByRole('button', { name: 'Tâches TMDB' }).click()
}

test('unresolved rerun recovers a lost start response, resumes polling after reload and shows completion', async ({
  page,
}) => {
  const mock = await mockRerun(page, true)
  await openPage(page, '/admin/tmdb-matches')
  await openTasks(page)
  await page
    .getByRole('button', {
      name: 'Relancer les films non résolus',
      exact: true,
    })
    .click()
  const running = page.getByRole('button', {
    name: 'Relance en cours…',
    exact: true,
  })
  await expect(running).toBeDisabled()
  await expect.poll(mock.statusGets).toBeGreaterThan(1)
  await openPage(page, '/admin/tmdb-matches')
  await openTasks(page)
  await expect(running).toBeDisabled()
  await expect(
    page.getByRole('button', {
      name: 'Actualiser toutes les métadonnées TMDB',
      exact: true,
    }),
  ).toBeDisabled()
  const before = mock.matchGets()
  mock.setJob({
    state: 'succeeded',
    started_at: '2026-11-06T12:00:00Z',
    finished_at: '2026-11-06T12:05:00Z',
    summary: {
      processed: 5,
      matched: 2,
      review_required: 1,
      unmatched: 1,
      reused: 0,
      failed: 1,
    },
  })
  await expect(
    page.getByText(
      /^\s*Relance terminée avec des erreurs : 5 traité\(s\), 2 associé\(s\)/,
    ),
  ).toBeVisible()
  await expect.poll(mock.matchGets).toBe(before + 4)
  await expect(
    page.getByRole('button', {
      name: 'Relancer les films non résolus',
      exact: true,
    }),
  ).toBeEnabled()
  expect(mock.starts()).toBe(1)
})

test('unresolved rerun shows a safe failure and reloads partial matches', async ({
  page,
}) => {
  const mock = await mockRerun(page)
  await openPage(page, '/admin/tmdb-matches')
  await openTasks(page)
  await page
    .getByRole('button', {
      name: 'Relancer les films non résolus',
      exact: true,
    })
    .click()
  await expect(
    page.getByRole('button', { name: 'Relance en cours…', exact: true }),
  ).toBeDisabled()
  const before = mock.matchGets()
  mock.setJob({
    state: 'failed',
    started_at: '2026-11-06T12:00:00Z',
    finished_at: '2026-11-06T12:05:00Z',
    summary: null,
    error_code: 'rerun_failed',
  })
  await expect(
    page.getByText('La relance TMDB a échoué. Réessayez plus tard.', {
      exact: true,
    }),
  ).toBeVisible()
  await expect.poll(mock.matchGets).toBe(before + 4)
  await expect(
    page.getByRole('button', {
      name: 'Relancer les films non résolus',
      exact: true,
    }),
  ).toBeEnabled()
  await expect(
    page.getByText('Relance terminée', { exact: false }),
  ).toHaveCount(0)
})

function pendingFilm(
  id: number,
  title: string,
  candidates: number[],
): AdminPendingMatch {
  return {
    source_provider: 'ugc',
    source_movie_id: String(id),
    source_title: title,
    source_runtime_minutes: 113,
    source_detail_url: 'https://www.ugc.fr/film.html',
    status: candidates.length ? 'review_required' : 'unmatched',
    candidates: candidates.map((tmdbId) => ({
      id: tmdbId,
      title: `${title} ${tmdbId}`,
      original_title: title,
      runtime_minutes: 105,
      detail_url: `https://www.themoviedb.org/movie/${tmdbId}`,
      score: 0.9,
      title_score: 1,
    })),
    evaluated_at: '2026-12-01T00:00:00Z',
    movie_id: String(id),
    movie_updated_at: '2026-12-01T00:00:00Z',
    showtime_count: 1,
    next_showtime: {
      start_time: '2027-01-25T18:30:00Z',
      language: 'VO',
      theater_name: 'Studio',
      city: 'Tours',
    },
  }
}

/** Two films to identify over a server that remembers what was decided. */
async function mockReview(page: Page) {
  let films = [
    pendingFilm(1, 'Attentat', [11, 12]),
    pendingFilm(2, 'Atelier pâtisserie', [21]),
    pendingFilm(3, 'Inconnu', []),
  ]
  const writes: string[] = []
  let refuse = false
  await page.route('**/api/v1/admin/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname.split('/api/v1/admin')[1]!
    if (request.method() !== 'GET') {
      writes.push(`${path} ${request.postData() ?? ''}`.trim())
      if (refuse)
        return route.fulfill({
          status: 500,
          json: { error: { code: 'internal_error', message: 'x' } },
        })
      const id = /^\/(?:tmdb-matches\/ugc|movies)\/(\d+)/.exec(path)?.[1]
      films = films.filter((film) => film.source_movie_id !== id)
      return route.fulfill({
        json: { status: 'matched', updated_at: '2026-12-02T00:00:00Z' },
      })
    }
    if (path === '/session')
      return route.fulfill({ json: { authenticated: true } })
    if (/^\/tmdb-matches\/(rerun|refresh-metadata)$/.test(path))
      return route.fulfill({ json: { job: null } })
    if (path === '/tmdb-search') return route.fulfill({ json: { items: [] } })
    if (path.startsWith('/tmdb-search/')) {
      const id = Number(path.split('/').at(-1))
      return route.fulfill({
        json: {
          id,
          title: `Film ${id}`,
          detail_url: `https://www.themoviedb.org/movie/${id}`,
          release_date: '2012-05-30',
          runtime_minutes: 105,
          overview: 'Synopsis.',
          genres: ['Drame'],
          directors: ['Ziad Doueiri'],
        },
      })
    }
    const unresolved = url.searchParams.get('status') === 'unresolved'
    const items = unresolved ? films : []
    return route.fulfill({
      json: { items, total: items.length, limit: 100, offset: 0 },
    })
  })
  return {
    writes,
    refuse: (value: boolean) => {
      refuse = value
    },
  }
}

function filmTitle(page: Page) {
  return page
    .getByRole('region', { name: 'Comparaison' })
    .getByRole('heading', { level: 2 })
}

test('films are identified from the keyboard, one decision each, in the background', async ({
  page,
}, testInfo) => {
  test.skip(testInfo.project.name !== 'desktop', 'Keyboard of the wide layout')
  const mock = await mockReview(page)
  await openPage(page, '/admin/tmdb-matches')
  const title = filmTitle(page)
  await expect(title).toHaveText('Attentat')
  await expect(page.getByText('Ziad Doueiri').first()).toBeVisible()
  await expect(page.getByText('−8 min').first()).toBeVisible()

  await page.keyboard.press('Digit2')
  await page.keyboard.press('Enter')
  await page.keyboard.press('Enter')
  await expect(title).toHaveText('Atelier pâtisserie')
  await expect
    .poll(() => mock.writes)
    .toEqual(['/tmdb-matches/ugc/1/approve {"tmdb_id":12}'])

  await page.waitForTimeout(450)
  await page.keyboard.press('p')
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Enter')
  await expect(title).toHaveText('Inconnu')
  await expect.poll(() => mock.writes.length).toBe(2)
  expect(mock.writes[1]).toMatch(/^\/movies\/2 .*"non_film":"activity:/)

  await page.waitForTimeout(450)
  await page.keyboard.press('n')
  await expect(
    page.getByText('Marquer « Inconnu » Non-TMDB ?', { exact: true }),
  ).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('group', { name: 'Confirmation' })).toHaveCount(0)
  expect(mock.writes).toHaveLength(2)
  await page.keyboard.press('n')
  await page.keyboard.press('Enter')
  await expect(page.getByText('Aucun film à identifier')).toBeVisible()
  expect(mock.writes[2]).toBe('/tmdb-matches/ugc/3/reject')
})

test('a refused decision stays on its film, holds the page back and can be sent again', async ({
  page,
}, testInfo) => {
  test.skip(testInfo.project.name !== 'desktop', 'Same queue on every layout')
  const mock = await mockReview(page)
  await openPage(page, '/admin/tmdb-matches')
  await expect(filmTitle(page)).toHaveText('Attentat')
  mock.refuse(true)
  await page.getByRole('button', { name: 'Associer' }).first().click()
  const list = page.getByRole('region', { name: 'Liste' })
  await expect(list.getByText('Échec', { exact: true })).toBeVisible()

  let warning = ''
  page.once('dialog', (dialog) => {
    warning = dialog.message()
    void dialog.dismiss()
  })
  await leaveByMenu(page)
  await expect
    .poll(() => warning)
    .toBe('Une décision n’est pas enregistrée. Quitter la page ?')
  await expect(page).toHaveURL(/\/admin\/tmdb-matches$/)

  mock.refuse(false)
  await list.getByRole('button', { name: /1 échec/ }).click()
  await expect(list.getByText('Échec', { exact: true })).toHaveCount(0)
  await expect(list.getByText('Attentat')).toHaveCount(0)
  expect(mock.writes).toHaveLength(2)
})

test('a link opens one film to identify, or tells that it is done', async ({
  page,
}) => {
  await mockReview(page)
  await openPage(page, '/admin/tmdb-matches?film=ugc:2')
  await expect(filmTitle(page)).toHaveText('Atelier pâtisserie')
  await expect(page.getByText('Ziad Doueiri').first()).toBeVisible()
  await openPage(page, '/admin/tmdb-matches?film=ugc:99')
  await expect(page.getByText('Ce film n’est plus à identifier.')).toBeVisible()
})

test('on a phone the film replaces the list, and Back returns to it', async ({
  page,
}, testInfo) => {
  test.skip(testInfo.project.name !== 'mobile', 'Narrow layout')
  const mock = await mockReview(page)
  await openPage(page, '/admin/tmdb-matches')
  const list = page.getByRole('region', { name: 'Liste' })
  await list.getByRole('button', { name: /Attentat/ }).click()
  await expect(list).toBeHidden()
  await page.goBack()
  await expect(list).toBeVisible()
  await expect(page).toHaveURL(/\/admin\/tmdb-matches$/)

  await list.getByRole('button', { name: /Attentat/ }).click()
  await page.getByRole('radio').nth(1).check({ force: true })
  await page.getByRole('button', { name: /^Associer · Attentat 12/ }).click()
  await expect(filmTitle(page)).toHaveText('Atelier pâtisserie')
  await expect
    .poll(() => mock.writes)
    .toEqual(['/tmdb-matches/ugc/1/approve {"tmdb_id":12}'])
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth),
  ).toBeLessThanOrEqual(390)
})

test('admin login rejects synthetic credentials and stays anonymous', async ({
  page,
}) => {
  await openPage(page, '/admin/login')
  await expect(page.getByRole('heading', { level: 1 })).toContainText(
    'administrateur',
  )
  const submit = page.getByRole('button', { name: 'Se connecter', exact: true })
  await expect(submit).toBeDisabled()
  await page
    .getByLabel('Mot de passe', { exact: true })
    .fill('synthetic-invalid-password')
  await submit.click()
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(submit).toBeEnabled()
  await expect(page).toHaveURL(/\/admin\/login$/)
})

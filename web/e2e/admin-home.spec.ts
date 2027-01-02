import { test, expect, openPage } from './fixtures'
import type { Page, Route } from '@playwright/test'
import type {
  AdminAccountItem,
  AdminMovieItem,
  AdminSummaryResponse,
} from '../app/types/api'
import {
  adminSummary,
  failingAdminSummary,
  SUMMARY_NOW,
} from '../tests/helpers/adminSummary'
import { adminMenu, mockAdminSummary } from './adminMenu'

const metadata = {
  title: 'Le Noël d’Ernest et Célestine',
  runtime_minutes: 52,
  release_date: '2026-11-25',
  genres: [],
  overview: null,
  poster_url: null,
  backdrop_url: null,
  trailer_vf_youtube_key: null,
  trailer_vo_youtube_key: null,
  non_film: null,
}
const FILM: AdminMovieItem = {
  id: '1232',
  updated_at: '2026-12-24T10:00:00Z',
  showtime_count: 146,
  automatic: metadata,
  values: metadata,
  overridden_fields: [],
}

const ACCOUNT: AdminAccountItem = {
  email: 'cleo@exemple.fr',
  username: 'cleo',
  state: 'complete',
  created_at: '2026-12-01T10:00:00Z',
  email_verified_at: '2026-12-01T10:00:00Z',
  has_password: true,
  google_linked: false,
}

interface AdminMock {
  /** Null when the API cannot answer. */
  summary: AdminSummaryResponse | null
  authenticated: boolean
  logoutFails: boolean
  cinemasFail: boolean
  searches: string[]
  calls: string[]
  reads: string[]
}

/** The admin API around the home page; most other routes fail. */
async function mockAdmin(page: Page) {
  const state: AdminMock = {
    summary: adminSummary(),
    authenticated: true,
    logoutFails: false,
    cinemasFail: false,
    searches: [],
    calls: [],
    reads: [],
  }
  const fail = (route: Route, status = 503) =>
    route.fulfill({
      status,
      json: { error: { code: 'internal_error', message: '' } },
    })
  await page.clock.setFixedTime(SUMMARY_NOW)
  await page.route('**/api/v1/admin/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname.split('/admin/')[1] ?? ''
    state.calls.push(`${request.method()} ${path}`)
    if (path === 'session')
      return route.fulfill({ json: { authenticated: state.authenticated } })
    if (path === 'login') {
      state.authenticated = true
      return route.fulfill({ json: { authenticated: true } })
    }
    if (path === 'logout') {
      if (state.logoutFails) return fail(route)
      state.authenticated = false
      return route.fulfill({ status: 204 })
    }
    if (path === 'accounts')
      return state.authenticated
        ? route.fulfill({
            json: { items: [ACCOUNT], total: 1, limit: 200, offset: 0 },
          })
        : fail(route, 401)
    if (path === 'movies') {
      state.searches.push(url.searchParams.get('search') ?? '')
      const found = FILM.values.title
        .toLowerCase()
        .includes((url.searchParams.get('search') ?? '').toLowerCase())
      return route.fulfill({
        json: {
          items: found ? [FILM] : [],
          total: found ? 1 : 0,
          limit: 8,
          offset: 0,
        },
      })
    }
    if (path === 'theaters' && !state.cinemasFail)
      return route.fulfill({
        json: {
          items: [
            {
              theater_id: 'ticketingcine-EMS0573',
              provider: 'ticketingcine',
              name: 'Ciné Noël',
              city: 'Rive-de-Gier',
              image: null,
              result: null,
            },
          ],
          total: 12,
          limit: 8,
          offset: 0,
        },
      })
    return fail(route)
  })
  state.reads = await mockAdminSummary(page, () => state.summary)
  return state
}

const row = (page: Page, name: string) =>
  page.getByRole('main').getByRole('link', { name })
const search = (page: Page) =>
  adminMenu(page).getByRole('combobox', { name: 'Film, cinéma ou page' })

async function expectNoSideScroll(page: Page) {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true)
}

test('each number opens its list and each item its record', async ({
  page,
}, info) => {
  const state = await mockAdmin(page)
  await openPage(page, '/admin')
  const links = {
    '1 À regarder': '/admin/sync?filter=attention',
    '2 Sans séance': '/admin/sync-sources?etat=sans-seance',
    '2 Sans planification': '/admin/sync-schedules?filter=unscheduled',
    '1 Marge négative': '/admin/sync-schedules?filter=overlap',
    '102 Alertes': '/admin/data-quality',
    '12 Importantes': '/admin/data-quality?etat=importantes',
    '65 Non résolus': '/admin/tmdb-matches',
    '36 Hors films': '/admin/tmdb-matches?non_film=1',
    '31 À examiner': '/admin/upcoming-movies',
    '412 Incomplets': '/admin/movies?view=incomplete',
    '237 Trop petites': '/admin/cinemas?view=small',
    '24 Sans position': '/admin/theater-locations?view=todo',
  }
  // The first group and the ratings have the same labels.
  for (const [name, href] of Object.entries(links))
    await expect(row(page, name).first()).toHaveAttribute('href', href)
  await expect(
    page
      .getByRole('region', { name: 'Films' })
      .getByRole('link', { name: '1 Échec' }),
  ).toHaveAttribute('href', '/admin/ratings?site=letterboxd')
  await expect(page.getByText('12:15 MK2 · puis ven. 01:00')).toBeVisible()
  await expectNoSideScroll(page)

  const items = page.getByRole('list', { name: /^À traiter/ })
  if (info.project.name === 'mobile') {
    await expect(items).toHaveCount(0)
    return
  }
  await expect(row(page, 'Dada (Version Télougou)')).toHaveAttribute(
    'href',
    '/admin/tmdb-matches?film=pathe:dada-57398',
  )
  await expect(row(page, 'King 25 déc. · 78 séances')).toHaveAttribute(
    'href',
    '/admin/upcoming-movies?q=1',
  )
  expect(state.reads).toEqual([''])
  await page.getByRole('button', { name: 'Actualiser' }).click()
  await expect.poll(() => state.reads).toEqual(['', '?refresh=true'])
})

test('a failed source comes first, a missing part keeps the rest', async ({
  page,
}, info) => {
  const state = await mockAdmin(page)
  state.summary = { ...failingAdminSummary(), theater_images: null }
  await openPage(page, '/admin')
  await expect(row(page, '1 Échec').first()).toHaveAttribute(
    'href',
    '/admin/sync?filter=failed',
  )
  if (info.project.name === 'desktop')
    await expect(
      page
        .getByRole('list', { name: /Synchronisation/ })
        .getByRole('link')
        .first(),
    ).toContainText('Ciné-Movida')
  await expect(row(page, '412 Incomplets')).toBeVisible()
  await expect(row(page, 'Sans photo')).toHaveCount(0)
  state.summary = adminSummary()
  await page
    .getByRole('button', {
      name: 'Indisponible, réessayer : Images des cinémas',
    })
    .click()
  await expect(row(page, '1 107 Sans photo')).toBeVisible()
})

test('without any number the tools still open, and the numbers come back', async ({
  page,
}) => {
  const state = await mockAdmin(page)
  state.summary = null
  await openPage(page, '/admin')
  const retry = page.getByRole('button', { name: /^Indisponible, réessayer/ })
  await expect(retry).toHaveCount(11)
  await expect(row(page, 'Planification')).toHaveAttribute(
    'href',
    '/admin/sync-schedules',
  )
  state.summary = adminSummary()
  await retry.first().click()
  await expect(row(page, '65 Non résolus')).toBeVisible()
  // Numbers already read stay, with their time.
  state.summary = null
  if (await page.getByRole('button', { name: 'Actualiser' }).isVisible()) {
    await page.getByRole('button', { name: 'Actualiser' }).click()
    await expect(page.getByRole('alert')).toContainText('Nombres de 14:32')
    await expect(row(page, '65 Non résolus')).toBeVisible()
  }
})

test('digits open the pages, except while the menu is open', async ({
  page,
}, info) => {
  test.skip(info.project.name !== 'desktop', 'Keyboard of the wide layout')
  await mockAdmin(page)
  await openPage(page, '/admin')
  await page.keyboard.press('/')
  await expect(search(page)).toBeFocused()
  await page.keyboard.press('9')
  await expect(search(page)).toHaveValue('9')
  await expect(page).toHaveURL(/\/admin$/)
  await page.keyboard.press('Escape')
  await expect(adminMenu(page)).toHaveCount(0)
  await page.keyboard.press('0')
  await expect(page).toHaveURL(/\/admin\/theater-locations$/)
})

test('the menu opens from any page and gives the focus back', async ({
  page,
}, info) => {
  const state = await mockAdmin(page)
  await openPage(page, '/admin/accounts')
  const button = page.getByRole('button', {
    name: 'Administration',
    exact: true,
  })
  await expect(button).toBeVisible()
  expect(state.reads).toEqual([])
  await button.click()
  const menu = adminMenu(page)
  await expect(menu.getByRole('link', { name: 'Comptes' })).toHaveAttribute(
    'aria-current',
    'page',
  )
  await expect(
    menu.getByRole('link', { name: 'Identités des films 101 à identifier' }),
  ).toBeVisible()
  await expect(
    menu.getByRole('link', { name: 'Qualité des données 102 alertes' }),
  ).toBeVisible()
  await expectNoSideScroll(page)
  if (info.project.name === 'mobile') {
    await menu.getByRole('button', { name: 'Fermer le menu' }).click()
    await expect(menu).toHaveCount(0)
    return
  }
  await page.keyboard.press('ArrowDown')
  await expect(
    menu.getByRole('link', { name: 'Synchronisation' }),
  ).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(button).toBeFocused()

  // Ctrl+K belongs to the field being typed in, then to the menu.
  const field = page.getByLabel('Adresse ou pseudo')
  await field.focus()
  await page.keyboard.press('Control+k')
  await expect(menu).toHaveCount(0)
  await field.blur()
  await page.keyboard.press('Control+k')
  await expect(search(page)).toBeFocused()
})

test('the menu finds pages, films and cinemas', async ({ page }) => {
  const state = await mockAdmin(page)
  await openPage(page, '/admin/accounts')
  await page
    .getByRole('button', { name: 'Administration', exact: true })
    .click()
  await search(page).fill('noël')
  const menu = adminMenu(page)
  await expect(
    menu.getByRole('link', { name: `Métadonnées ${FILM.values.title}` }),
  ).toHaveAttribute('href', /\/admin\/movies\?.*film=1232/)
  await expect(
    menu.getByRole('link', { name: `Identité ${FILM.values.title}` }),
  ).toHaveAttribute('href', '/admin/tmdb-matches?film=1232')
  await expect(
    menu.getByRole('link', { name: 'Source Ciné Noël' }),
  ).toHaveAttribute('href', '/admin/sync-sources?cinema=ticketingcine-EMS0573')
  await expect(menu.getByText('1 sur 12')).toBeVisible()
  await expectNoSideScroll(page)

  state.cinemasFail = true
  await search(page).fill('ernest')
  await expect(menu.getByRole('alert')).toContainText(
    'Recherche des cinémas indisponible.',
  )
  await expect(
    menu.getByRole('link', { name: `Métadonnées ${FILM.values.title}` }),
  ).toBeVisible()
  expect(state.searches).toEqual(['noël', 'ernest'])

  await search(page).fill('comptes')
  await search(page).press('Enter')
  await expect(menu).toHaveCount(0)
  await expect(page).toHaveURL(/\/admin\/accounts$/)
})

test('an expired session returns to the page that was asked for', async ({
  page,
}) => {
  const state = await mockAdmin(page)
  state.authenticated = false
  await openPage(page, '/admin/accounts?vue=1')
  await expect(page).toHaveURL(
    /\/admin\/login\?redirect=(\/|%2F)admin(\/|%2F)accounts(\?|%3F)vue(=|%3D)1$/,
  )
  await page.getByLabel('Mot de passe').fill('synthetic')
  await page.getByRole('button', { name: 'Se connecter' }).click()
  await expect(page).toHaveURL(/\/admin\/accounts\?vue=1$/)
  // Leaving while the list is asked for would send its request past the mock.
  await expect(page.locator('[data-account-row]')).toHaveCount(1)

  // Never outside the administration.
  for (const target of ['//exemple.fr', '/films', '/admin/%252e%252e/films']) {
    await openPage(page, `/admin/login?redirect=${encodeURIComponent(target)}`)
    await expect(page).toHaveURL(/\/admin$/)
  }
})

test('the logout of the menu shows its failure, then closes the session', async ({
  page,
}) => {
  const state = await mockAdmin(page)
  state.logoutFails = true
  await openPage(page, '/admin/accounts')
  await page
    .getByRole('button', { name: 'Administration', exact: true })
    .click()
  await adminMenu(page).getByRole('button', { name: 'Se déconnecter' }).click()
  await expect(page).toHaveURL(/\/admin$/)
  await expect(page.getByRole('main').getByRole('alert')).toBeVisible()
  state.logoutFails = false
  await page
    .getByRole('main')
    .getByRole('button', { name: 'Se déconnecter' })
    .click()
  await expect(page).toHaveURL(/\/admin\/login$/)
  expect(state.calls.filter((call) => call === 'POST logout')).toHaveLength(2)
})

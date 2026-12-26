import type { APIRequestContext, Page } from '@playwright/test'
import type {
  AccountDisplayPreferences,
  SaveAccountDisplayPreferences,
} from '../app/types/account'
import type { SessionType } from '../app/types/api'
import { isHideableSessionType } from '../app/utils/nonFilm'
import { expect, openPage, test } from './fixtures'
import { date, movie, showtimes, theater } from './data.mjs'

const endpoint = /\/api\/v1\/account\/display-preferences$/

async function signIn(request: APIRequestContext) {
  const seeded = await request.post('/__playwright/scenario', {
    data: { enabled: true, state: 'complete', selected_ids: [theater.id] },
  })
  expect(seeded.ok()).toBeTruthy()
}

/** Serves the preference from memory; writes fail while `refuse` is set. */
async function mockPreferences(
  page: Page,
  request: APIRequestContext,
  stored: Partial<AccountDisplayPreferences> = {},
) {
  const session = await (
    await request.get('/api/v1/auth/session', {
      headers: { 'Sec-Fetch-Site': 'same-origin' },
    })
  ).json()
  const username: string = session.account.username
  const writes: SaveAccountDisplayPreferences[] = []
  const mock = { refuse: false, writes }
  let value: AccountDisplayPreferences = {
    username,
    hidden_non_film_categories: [],
    reduced_non_film_categories: [],
    ...stored,
  }
  await page.route(endpoint, async (route) => {
    if (route.request().method() === 'POST') {
      const body: SaveAccountDisplayPreferences = route.request().postDataJSON()
      mock.writes.push(body)
      if (mock.refuse)
        return route.fulfill({
          status: 503,
          json: { error: { code: 'accounts_unavailable' } },
        })
      const list = (field: string) =>
        field.split(',').filter(isHideableSessionType)
      value = {
        username,
        hidden_non_film_categories: list(body.hidden_non_film_categories),
        reduced_non_film_categories: list(body.reduced_non_film_categories),
      }
    }
    return route.fulfill({ json: value })
  })
  await page.route(/\/api\/v1\/account$/, (route) =>
    route.fulfill({
      json: {
        ...session.account,
        google_email: null,
        pending_email: null,
        allowed_methods: ['password'],
      },
    }),
  )
  return mock
}

test('each session type is shown, reduced or hidden with a segmented selector saved at once', async ({
  page,
  request,
}, info) => {
  await signIn(request)
  const mock = await mockPreferences(page, request, {
    hidden_non_film_categories: ['activity'],
  })
  await openPage(page, '/compte/parametres?onglet=affichage')
  const section = page.getByRole('region', { name: 'Affichage', exact: true })
  const group = (name: string) =>
    section.getByRole('group', { name, exact: true })
  const choice = (name: string, value: string) =>
    group(name).getByRole('radio', { name: value, exact: true })
  for (const name of [
    'Activités',
    'Conférences',
    'Spectacles sur place',
    'Ciné-conférences',
    'Films surprise',
  ])
    await expect(group(name).locator('label span')).toHaveText([
      'Afficher',
      'Réduire',
      'Masquer',
    ])
  await expect(choice('Activités', 'Masquer')).toBeChecked()
  await expect(choice('Films surprise', 'Afficher')).toBeChecked()

  // Arrow keys go through « Réduire »: focus stays and the last choice wins.
  await choice('Films surprise', 'Afficher').focus()
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('ArrowRight')
  await expect(choice('Films surprise', 'Masquer')).toBeChecked()
  await expect(choice('Films surprise', 'Masquer')).toBeFocused()
  await expect(section.getByText('Préférences enregistrées.')).toBeVisible()
  await choice('Conférences', 'Réduire').check()
  await expect
    .poll(() => mock.writes.at(-1))
    .toMatchObject({
      hidden_non_film_categories: 'activity,surprise',
      reduced_non_film_categories: 'talk',
    })
  await page.screenshot({
    path: info.outputPath('display-preferences.png'),
    fullPage: true,
  })
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true)

  mock.refuse = true
  await choice('Conférences', 'Afficher').check()
  await expect(section.getByRole('alert')).toBeVisible()
  await expect(choice('Conférences', 'Réduire')).toBeChecked()

  await openPage(page, '/compte/parametres?onglet=affichage')
  await expect(choice('Films surprise', 'Masquer')).toBeChecked()
  await expect(choice('Conférences', 'Réduire')).toBeChecked()
})

test('the planning reduces activities by default, and any type the account picks', async ({
  page,
  request,
}) => {
  await signIn(request)
  await page.clock.setFixedTime(new Date(`${date}T13:00:00Z`))
  await page.route('**/api/v1/timeline?**', (route) => {
    const day = new URL(route.request().url()).searchParams.get('date') || date
    const session = (title: string, type: SessionType) => ({
      ...showtimes().showtimes[0],
      id: title,
      movie: { ...movie, slug: title, title, ...type },
      start_time: `${day}T14:00:00Z`,
      end_time: `${day}T16:00:00Z`,
      start_offset_minutes: 420,
      duration_minutes: 120,
      format: '2D',
    })
    return route.fulfill({
      json: {
        date: day,
        timezone: 'Europe/Paris',
        window_start_time: `${day}T07:00:00Z`,
        window_end_time: `${day}T22:00:00Z`,
        theaters: [
          {
            ...theater,
            showtimes: [
              session('Film ordinaire', {}),
              session('Séance mystère', { special_screening: 'surprise' }),
              session('Grand quiz', {
                non_film: { category: 'activity', kind: 'game' },
              }),
            ],
          },
        ],
      },
    })
  })
  await openPage(page, '/planning')
  const sessions = page.getByRole('region', { name: 'Horaires des séances' })
  const film = sessions.getByRole('button', { name: /^Film ordinaire,/ })
  const surprise = sessions.getByRole('button', { name: /^Séance mystère,/ })
  const activity = sessions.getByRole('button', { name: /^Grand quiz,/ })
  await expect(film).toBeVisible()
  await expect(surprise).toBeVisible()
  await expect(activity).toHaveCount(0)

  await mockPreferences(page, request, {
    reduced_non_film_categories: ['surprise'],
  })
  await openPage(page, '/planning')
  await expect(film).toBeVisible()
  await expect(activity).toBeVisible()
  await expect(surprise).toHaveCount(0)

  const filtered = page.waitForRequest((sent) => {
    const url = new URL(sent.url())
    return (
      url.pathname === '/api/v1/movies' &&
      url.searchParams.get('exclude_special_screenings') === 'surprise'
    )
  })
  await openPage(page, '/films')
  await filtered
})

test('cinema activity leaves out the types the account hides', async ({
  page,
  request,
}) => {
  await signIn(request)
  await mockPreferences(page, request, {
    hidden_non_film_categories: ['surprise'],
    reduced_non_film_categories: ['activity', 'film_lecture'],
  })
  const excluded = (path: RegExp, types: string) =>
    page.waitForRequest((sent) => {
      const url = new URL(sent.url())
      return (
        path.test(url.pathname) &&
        url.searchParams.get('exclude_special_screenings') === types
      )
    })
  // Reduced types stay on the cinema's own page only.
  const tab = excluded(/\/theaters\/[^/]+\/activity$/, 'surprise')
  await openPage(page, `/cinema/${theater.slug}?view=activity`)
  await tab
  await expect(
    page.getByRole('heading', { name: 'Les lumières reviennent' }),
  ).toBeVisible()

  const preview = excluded(
    /\/theaters\/activity-preview$/,
    'film_lecture,surprise',
  )
  await openPage(page, '/')
  await preview
})

import { test, expect, openPage } from './fixtures'
import type { Page } from '@playwright/test'
import type {
  AdminSetUpcomingDecisionRequest,
  AdminUpcomingMovie,
  AdminUpcomingSyncResponse,
  UpcomingReviewDecision,
  UpcomingReviewGroup,
} from '../app/types/api'

const DAY = 86_400_000
const date = (days: number) =>
  new Date(Date.now() + days * DAY).toISOString().slice(0, 10)

function film(
  id: number,
  title: string,
  group: UpcomingReviewGroup,
  overrides: Partial<AdminUpcomingMovie> = {},
): AdminUpcomingMovie {
  const release = date(group === 'upcoming' ? 30 : -30)
  return {
    tmdb_id: id,
    public_movie_id: String(id),
    slug: `film-${id}`,
    title,
    poster_url: null,
    french_release_date: release,
    active: true,
    in_window: group === 'upcoming',
    publicly_visible: group === 'upcoming',
    assessment_status: 'assessed',
    assessed_at: '2026-12-23T23:32:00Z',
    french_releases: [{ type: 2, date: release, note: '' }],
    reason_codes: ['limited_only'],
    decision: 'unreviewed',
    revision: 1,
    group,
    runtime_minutes: 95,
    genres: ['Drame'],
    directors: ['Une Autrice'],
    original_language: 'fr',
    overview: 'Un synopsis.',
    screenings: {
      total: group === 'screened' ? 12 : 0,
      theaters: group === 'screened' ? 3 : 0,
      upcoming: 0,
      upcoming_advance: 0,
      first_date: group === 'screened' ? release : null,
      last_date: group === 'screened' ? release : null,
    },
    ...overrides,
  }
}

interface ReviewMock {
  films: AdminUpcomingMovie[]
  lastSync: string
  job: AdminUpcomingSyncResponse['job']
  writes: string[]
  reads: string[]
  refuse: boolean
}

const DECISIONS = new Map<string | null, UpcomingReviewDecision>([
  ['needs_review', 'unreviewed'],
  ['approved', 'approved'],
  ['excluded', 'excluded'],
])

async function mockReview(page: Page) {
  const state: ReviewMock = {
    films: [
      film(1, 'Bientôt', 'upcoming', { runtime_minutes: 16 }),
      film(2, 'Projeté', 'screened', {
        french_releases: [
          { type: 4, date: date(-60), note: 'Arte.tv' },
          { type: 3, date: date(-30), note: '' },
        ],
        reason_codes: ['non_theatrical_before_or_same_day'],
      }),
      film(3, 'Oublié', 'unscreened', { runtime_minutes: 5 }),
      film(4, 'Discret', 'unscreened'),
    ],
    lastSync: '2026-12-23T23:32:00Z',
    job: null,
    writes: [],
    reads: [],
    refuse: false,
  }
  const count = (test: (item: AdminUpcomingMovie) => boolean) =>
    state.films.filter(test).length
  await page.route('**/api/v1/admin/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname
    if (path.endsWith('/session'))
      return route.fulfill({ json: { authenticated: true } })
    if (path.endsWith('/admin/syncs'))
      return route.fulfill({ json: { job: null, runs: [] } })
    if (path.endsWith('/tmdb-upcoming-movies/sync')) {
      if (request.method() === 'POST')
        state.job = {
          state: 'running',
          started_at: new Date().toISOString(),
          finished_at: null,
        }
      return route.fulfill({ json: { job: state.job } })
    }
    if (path.endsWith('/tmdb-upcoming-movies')) {
      const query = url.searchParams
      state.reads.push(url.search)
      const search = (query.get('search') ?? '').toLowerCase()
      const decision = DECISIONS.get(query.get('filter'))
      const items = state.films.filter(
        (item) =>
          (!decision || item.decision === decision) &&
          (!search ||
            item.title.toLowerCase().includes(search) ||
            String(item.tmdb_id) === search) &&
          (!query.get('group') || item.group === query.get('group')) &&
          (query.get('short') !== 'true' || item.runtime_minutes < 60),
      )
      const group = (value: UpcomingReviewGroup) =>
        items.filter((item) => item.group === value).length
      return route.fulfill({
        json: {
          items,
          total: items.length,
          limit: 50,
          offset: 0,
          summary: {
            last_sync_at: state.lastSync,
            filters: {
              needs_review: count((item) => item.decision === 'unreviewed'),
              pending_assessment: 0,
              approved: count((item) => item.decision === 'approved'),
              excluded: count((item) => item.decision === 'excluded'),
              all: state.films.length,
            },
            groups: {
              upcoming: group('upcoming'),
              screened: group('screened'),
              unscreened: group('unscreened'),
              undated: 0,
            },
            short: items.filter((item) => item.runtime_minutes < 60).length,
            reasons: {
              limited_only: 3,
              non_theatrical_before_or_same_day: 1,
              broadcaster_theatrical_note: 0,
              single_screening_note: 0,
            },
          },
        },
      })
    }
    const match = /\/tmdb-upcoming-movies\/(\d+)\/decision$/.exec(path)
    if (!match) throw new Error(`Unexpected admin endpoint: ${path}`)
    const id = Number(match[1])
    const input: AdminSetUpcomingDecisionRequest = request.postDataJSON()
    state.writes.push(`${id} ${input.decision} ${input.expected_revision}`)
    const current = state.films.find((item) => item.tmdb_id === id)!
    if (state.refuse || input.expected_revision !== current.revision)
      return route.fulfill({
        status: state.refuse ? 500 : 409,
        json: {
          error: {
            code: state.refuse
              ? 'upcoming_review_update_failed'
              : 'upcoming_review_conflict',
            message: '',
          },
        },
      })
    const saved = {
      ...current,
      decision: input.decision,
      revision: current.revision + 1,
    }
    state.films = state.films.map((item) => (item === current ? saved : item))
    return route.fulfill({ json: saved })
  })
  return state
}

const row = (page: Page, title: string) =>
  page.getByRole('row', { name: title, exact: true })
const tab = (page: Page, name: string) =>
  page.getByRole('tab', { name, exact: true })
const heading = (page: Page, name: string) =>
  page.getByRole('heading', { name, exact: true })
/** Longer than the guard against a double press. */
const pause = (page: Page) => page.waitForTimeout(450)

test('releases are decided from the keyboard, one after the other, and taken back', async ({
  page,
}, info) => {
  test.skip(info.project.name !== 'desktop', 'Keyboard and table.')
  const state = await mockReview(page)
  await openPage(page, '/admin/upcoming-movies')
  await expect(heading(page, 'Bientôt')).toBeVisible()
  await expect(tab(page, 'À examiner 4')).toHaveAttribute(
    'aria-selected',
    'true',
  )

  await page.keyboard.press('g')
  await page.keyboard.press('g')
  await expect(heading(page, 'Projeté')).toBeVisible()
  await expect(
    row(page, 'Bientôt').getByRole('button', { name: 'Gardé Bientôt' }),
  ).toHaveAttribute('aria-pressed', 'true')
  await expect(tab(page, 'À examiner 3')).toBeVisible()
  await expect(tab(page, 'Gardés 1')).toBeVisible()
  await pause(page)
  await page.keyboard.press('e')
  await expect(heading(page, 'Oublié')).toBeVisible()
  await expect
    .poll(() => state.writes)
    .toEqual(['1 approved 1', '2 excluded 1'])
  // The treated rows stay, and the list is not read again.
  await expect(row(page, 'Projeté')).toBeVisible()
  expect(state.reads).toHaveLength(1)

  await page.keyboard.press('z')
  await expect(heading(page, 'Projeté')).toBeVisible()
  await expect.poll(() => state.writes.at(-1)).toBe('2 unreviewed 2')
  // The active choice, pressed again, gives the film back to the review.
  await row(page, 'Bientôt')
    .getByRole('button', { name: 'Gardé Bientôt' })
    .click()
  await expect(tab(page, 'À examiner 4')).toBeVisible()
  await expect.poll(() => state.writes.at(-1)).toBe('1 unreviewed 2')
})

test('a batch is excluded after a confirmation and undone at once', async ({
  page,
}, info) => {
  test.skip(info.project.name !== 'desktop', 'No batch on a narrow screen.')
  const state = await mockReview(page)
  await openPage(page, '/admin/upcoming-movies')
  await page.getByRole('button', { name: /^Moins d’1 h/ }).click()
  await expect(page).toHaveURL(/short=1/)
  await expect(row(page, 'Projeté')).toHaveCount(0)
  await page.getByLabel('Tout sélectionner').check()
  await expect(heading(page, '2 films sélectionnés')).toBeVisible()

  await page.keyboard.press('e')
  await expect(page.getByText('Exclure 2 films ?')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByText('Exclure 2 films ?')).toHaveCount(0)
  expect(state.writes).toEqual([])
  await page.keyboard.press('e')
  await expect(page.getByRole('button', { name: 'Confirmer' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect
    .poll(() => state.writes)
    .toEqual(['1 excluded 1', '3 excluded 1'])
  await expect(tab(page, 'Exclus 2')).toBeVisible()

  await page.getByRole('button', { name: 'Annuler' }).click()
  await expect.poll(() => state.writes.length).toBe(4)
  await expect(tab(page, 'Exclus 0')).toBeVisible()
})

test('a film changed by someone else must be decided again', async ({
  page,
}, info) => {
  test.skip(info.project.name !== 'desktop', 'Checked on the table.')
  const state = await mockReview(page)
  await openPage(page, '/admin/upcoming-movies')
  await expect(heading(page, 'Bientôt')).toBeVisible()
  state.films[0]!.revision = 5
  await page.keyboard.press('g')
  await expect(row(page, 'Bientôt')).toContainText('Modifié depuis l’affichage')
  await page.getByRole('button', { name: '1 film à revoir' }).click()
  await expect(heading(page, 'Bientôt')).toBeVisible()
  await pause(page)
  await page.keyboard.press('g')
  await expect(
    page.getByRole('button', { name: '1 film à revoir' }),
  ).toHaveCount(0)
  expect(state.writes).toEqual(['1 approved 1', '1 approved 5'])
})

test('a refused decision is kept, protects the page, and can be sent again', async ({
  page,
}, info) => {
  test.skip(info.project.name !== 'desktop', 'Checked on the table.')
  const state = await mockReview(page)
  await openPage(page, '/admin/upcoming-movies')
  await expect(heading(page, 'Bientôt')).toBeVisible()
  state.refuse = true
  await page.keyboard.press('g')
  await page.getByRole('button', { name: '1 décision à vérifier' }).click()
  await expect(page.getByRole('alert')).toContainText(
    'Impossible de confirmer la décision',
  )
  page.once('dialog', (dialog) => dialog.dismiss())
  await page.getByRole('link', { name: 'Administration', exact: true }).click()
  await expect(page).toHaveURL(/upcoming-movies/)
  state.refuse = false
  await page.getByRole('button', { name: 'Réessayer' }).click()
  await expect(page.getByRole('alert')).toHaveCount(0)
  await page.getByRole('link', { name: 'Administration', exact: true }).click()
  await expect(page).toHaveURL(/\/admin$/)
})

test('search, tabs and links keep their place in the address', async ({
  page,
}, info) => {
  test.skip(info.project.name !== 'desktop', 'Checked on the table.')
  await mockReview(page)
  await openPage(page, '/admin/upcoming-movies?filter=all&q=2')
  await expect(heading(page, 'Projeté')).toBeVisible()
  await expect(page.getByRole('complementary')).toContainText(
    'Hors cinéma avant la sortie',
  )
  await expect(page.getByRole('link', { name: 'Métadonnées' })).toHaveAttribute(
    'href',
    /\/admin\/movies\?q=Projet/,
  )
  await page.keyboard.press('/')
  // Letters typed in a field decide nothing.
  await page.keyboard.type('ge')
  await expect(page.getByText('Aucune sortie ne correspond.')).toBeVisible()
  await expect(page).toHaveURL(/q=ge$/)
  await page.getByRole('button', { name: 'Effacer les filtres' }).click()
  await expect(row(page, 'Discret')).toBeVisible()
  await tab(page, 'Exclus 0').click()
  await expect(page.getByText('Aucune sortie exclue.')).toBeVisible()
})

test('the list is read again when a synchronization ends', async ({ page }) => {
  const state = await mockReview(page)
  await openPage(page, '/admin/upcoming-movies')
  const menu = page.getByRole('button', { name: /^TMDB/ })
  await menu.click()
  await page.getByRole('button', { name: 'Synchroniser' }).click()
  await expect(menu).toContainText('TMDB en cours')
  await expect(
    page.getByRole('button', { name: 'Synchroniser' }),
  ).toBeDisabled()
  const now = new Date().toISOString()
  state.films.push(film(5, 'Nouveau', 'upcoming'))
  state.lastSync = now
  state.job = { ...state.job!, state: 'succeeded', finished_at: now }
  await expect(page.getByText('Liste actualisée')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByText('Liste actualisée')).toBeHidden()
  await expect(page.getByRole('button', { name: /^Nouveau/ })).toBeVisible()
  expect(state.reads).toHaveLength(2)
})

test('on a phone the film replaces the list, and Back returns to it', async ({
  page,
}, info) => {
  test.skip(info.project.name !== 'mobile', 'Narrow layout.')
  const state = await mockReview(page)
  await openPage(page, '/admin/upcoming-movies')
  await page.getByRole('button', { name: /^Projeté/ }).click()
  await expect(heading(page, 'Projeté')).toBeVisible()
  await page.goBack()
  await expect(heading(page, 'Projeté')).toBeHidden()

  await page.getByRole('button', { name: /^Projeté/ }).click()
  await page.getByRole('button', { name: 'Garder', exact: true }).click()
  await expect(heading(page, 'Oublié')).toBeVisible()
  await expect.poll(() => state.writes).toEqual(['2 approved 1'])
  await page.getByRole('button', { name: 'Annuler' }).click()
  await expect(heading(page, 'Projeté')).toBeVisible()
  await page.getByRole('button', { name: 'Liste' }).click()
  await expect(page.getByRole('button', { name: /^Projeté/ })).toBeVisible()
  expect(state.reads).toHaveLength(1)
  for (const width of [320, 390]) {
    await page.setViewportSize({ width, height: 800 })
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth - window.innerWidth,
      ),
    ).toBeLessThanOrEqual(0)
  }
})

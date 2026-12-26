import { test, expect, openPage } from './fixtures'
import type { Page } from '@playwright/test'
import type {
  AdminTheaterGeocodingJob,
  AdminTheaterLocationCandidate,
  AdminTheaterLocationCandidatesResponse,
  AdminTheaterPosition,
  AdminTheaterPositionsResponse,
} from '../app/types/api'

const UPDATED = '2026-12-01T00:00:00Z'

function cinema(
  id: string,
  name: string,
  showtimes: number,
  change: Partial<AdminTheaterPosition> = {},
): AdminTheaterPosition {
  return {
    provider: 'ugc',
    provider_theater_id: id,
    theater_id: `ugc-${id}`,
    slug: `ugc-${id}`,
    name,
    address: `${id} rue de Béthune`,
    postal_code: '59000',
    city: 'Lille',
    status: 'none',
    updated_at: null,
    suggestion: null,
    can_accept_suggestion: false,
    upcoming_showtimes: showtimes,
    published: false,
    issue: 'new',
    ...change,
  }
}

const located = (latitude: number, longitude: number) => ({
  status: 'matched' as const,
  updated_at: UPDATED,
  published: true,
  latitude,
  longitude,
  label: 'Rue de Béthune 59000 Lille',
  score: 0.72,
  issue: undefined,
})

const candidate = (
  label: string,
  latitude: number,
  change: Partial<AdminTheaterLocationCandidate> = {},
): AdminTheaterLocationCandidate => ({
  label: `${label} 59000 Lille`,
  score: 0.96,
  latitude,
  longitude: 3.06,
  postal_code: '59000',
  city: 'Lille',
  type: 'housenumber',
  same_city: true,
  ...change,
})

const suggestion = (latitude: number) => ({
  status: 'ambiguous' as const,
  updated_at: UPDATED,
  issue: 'ambiguous' as const,
  can_accept_suggestion: true,
  suggestion: candidate('Rue Neuve', latitude, { score: 0.62 }),
})

const run = (
  state: AdminTheaterGeocodingJob['state'],
): AdminTheaterGeocodingJob => ({
  id: 'run-1',
  state,
  started_at: UPDATED,
  finished_at: state === 'running' ? null : UPDATED,
  error_code: null,
  summary:
    state === 'succeeded'
      ? {
          selected: 4,
          skipped: 2,
          matched: 3,
          ambiguous: 1,
          not_found: 0,
          failed: 0,
          written: 4,
        }
      : null,
})

async function mockLocations(page: Page) {
  const writes: { path: string; body: unknown }[] = []
  const runs: AdminTheaterGeocodingJob[] = []
  const state = {
    theaters: [
      cinema('1', 'Alpha', 90),
      cinema('2', 'Bravo', 80),
      cinema('3', 'Charlie', 70, suggestion(50.61)),
      cinema('4', 'Delta', 60, suggestion(50.62)),
      cinema('5', 'Echo', 50, {
        ...located(50.63, 3.06),
        check: { reason: 'low_score' },
      }),
      cinema('6', 'Foxtrot', 40, located(50.64, 3.07)),
    ],
    writes,
    listFails: false,
    /** Status answered to the next writes on this cinema. */
    refuse: { id: '', status: 409, code: 'theater_location_conflict' },
    runs,
  }
  // The map itself stays empty: no request leaves the test.
  await page.route('https://tiles.openfreemap.org/**', (route) =>
    route.fulfill({ json: { version: 8, sources: {}, layers: [] } }),
  )
  await page.route('**/api/v1/admin/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname
    const fail = (status: number, code: string) =>
      route.fulfill({ status, json: { error: { code, message: '' } } })
    if (path.endsWith('/session'))
      return route.fulfill({ json: { authenticated: true } })
    if (path.endsWith('/geocoding-runs')) {
      if (request.method() === 'POST') {
        state.runs = [run('running'), run('succeeded')]
        return route.fulfill({ status: 202, json: { job: state.runs[0] } })
      }
      const job = state.runs.length > 1 ? state.runs.shift() : state.runs[0]
      return route.fulfill({ json: { job: job ?? null } })
    }
    if (path.endsWith('/theater-locations')) {
      expect(url.searchParams.get('scope')).toBe('all')
      return state.listFails
        ? fail(502, 'theater_locations_failed')
        : route.fulfill({
            json: {
              items: state.theaters,
              limit: state.theaters.length,
              offset: 0,
            } satisfies AdminTheaterPositionsResponse,
          })
    }
    const match = /\/theater-locations\/ugc\/(\d)\/([a-z-]+)$/.exec(path)
    const item = state.theaters.find(
      (theater) => theater.provider_theater_id === match?.[1],
    )
    if (!item || !match) throw new Error(`Unexpected admin endpoint: ${path}`)
    const [, id, action] = match
    if (action === 'candidates') {
      const text = url.searchParams.get('q')
      return route.fulfill({
        json: {
          candidates: text
            ? [candidate(`Trouvé ${text}`, 50.7)]
            : [
                candidate(`${id} Rue de Béthune`, 50.65),
                candidate('Rue de Béthune', 50.66, { type: 'street' }),
              ],
        } satisfies AdminTheaterLocationCandidatesResponse,
      })
    }
    writes.push({ path: `${id}/${action}`, body: request.postDataJSON() })
    if (state.refuse.id === id)
      return fail(state.refuse.status, state.refuse.code)
    const input: { latitude?: number; longitude?: number } =
      request.postDataJSON()
    const updated_at = `2026-12-26T10:00:0${writes.length}Z`
    const { check, issue, ...kept } = item
    void [check, issue]
    state.theaters = state.theaters.map((theater) =>
      theater === item
        ? {
            ...kept,
            status: action === 'verify' ? item.status : 'manual',
            suggestion: null,
            can_accept_suggestion: false,
            published: true,
            updated_at,
            verified_at: updated_at,
            latitude:
              input.latitude ?? item.suggestion?.latitude ?? item.latitude,
            longitude:
              input.longitude ?? item.suggestion?.longitude ?? item.longitude,
          }
        : theater,
    )
    return route.fulfill({
      json:
        action === 'verify'
          ? { verified_at: updated_at, updated_at }
          : { status: 'manual', updated_at },
    })
  })
  return state
}

const row = (page: Page, name: string) =>
  page.getByRole('row', { name: new RegExp(`${name} `) })
const panel = (page: Page, name: string) =>
  page.getByRole('region', { name, exact: true })
const field = (page: Page) =>
  page.getByPlaceholder('Adresse, coordonnées ou lien')
const saveNext = (page: Page) =>
  page.getByRole('button', { name: 'Enregistrer et suivant' })

test.describe('locations beside the map', () => {
  test.skip(({ isMobile }) => isMobile, 'desktop layout')

  test('the keyboard opens, corrects and saves cinemas one after the other', async ({
    page,
  }) => {
    const state = await mockLocations(page)
    await openPage(page, '/admin/theater-locations')
    await expect(
      page.getByRole('button', { name: 'À traiter 4' }),
    ).toBeVisible()
    await expect(row(page, 'Foxtrot')).toHaveCount(0)

    await page.keyboard.press('ArrowDown')
    await expect(panel(page, 'Alpha')).toBeVisible()
    await expect(page).toHaveURL(/\?cinema=ugc-1$/)
    // The best address of the town is proposed; 2 takes the street.
    await expect(panel(page, 'Alpha')).toContainText('50,650000, 3,060000')
    await page.keyboard.press('2')
    await expect(panel(page, 'Alpha')).toContainText('50,660000, 3,060000')
    await page.keyboard.press('Control+Enter')
    await expect(page.getByText('Alpha enregistré')).toBeVisible()
    await expect(panel(page, 'Bravo')).toBeVisible()
    await expect(
      page.getByRole('button', { name: 'À traiter 3' }),
    ).toBeVisible()

    // Digits typed in the field are coordinates, not shortcuts.
    await field(page).fill('')
    await field(page).pressSequentially('50,7012, 3,1')
    await field(page).press('Enter')
    await expect(panel(page, 'Bravo')).toContainText('50,701200, 3,100000')
    await expect(row(page, 'Bravo')).toContainText('Non enregistré')
    await page.keyboard.press('Control+s')
    await expect(page.getByText('Bravo enregistré')).toBeVisible()
    await expect(panel(page, 'Bravo')).toBeVisible()
    expect(state.writes).toEqual([
      {
        path: '1/manual',
        body: {
          expected_updated_at: null,
          latitude: 50.66,
          longitude: 3.06,
          origin: 'ign',
        },
      },
      {
        path: '2/manual',
        body: {
          expected_updated_at: null,
          latitude: 50.7012,
          longitude: 3.1,
          origin: 'point',
        },
      },
    ])
  })

  test('the field reads links and searches addresses', async ({ page }) => {
    await mockLocations(page)
    await openPage(page, '/admin/theater-locations?cinema=ugc-1')
    await field(page).fill('https://maps.app.goo.gl/abc')
    await field(page).press('Enter')
    await expect(panel(page, 'Alpha').getByRole('alert')).toContainText(
      'Lien court',
    )
    await field(page).fill('https://www.google.com/maps/@50.71,3.2,17z')
    await field(page).press('Enter')
    await expect(panel(page, 'Alpha')).toContainText('50,710000, 3,200000')
    await field(page).fill('place du Lion d’Or')
    await field(page).press('Enter')
    await page.getByRole('button', { name: /Trouvé place du Lion/ }).click()
    await expect(panel(page, 'Alpha')).toContainText('50,700000, 3,060000')
  })

  test('a conflict keeps the point, a long move asks first', async ({
    page,
  }) => {
    const state = await mockLocations(page)
    state.refuse.id = '6'
    await openPage(page, '/admin/theater-locations?cinema=ugc-6')
    await field(page).fill('48.85, 2.35')
    await field(page).press('Enter')
    await saveNext(page).click()
    const dialog = page.getByRole('dialog', { name: /Déplacer/ })
    await expect(dialog).toContainText('km')
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    expect(state.writes).toEqual([])

    await saveNext(page).click()
    await dialog.getByRole('button', { name: 'Déplacer' }).click()
    await expect(panel(page, 'Foxtrot').getByRole('alert')).toContainText(
      'Votre point est conservé',
    )
    await expect(panel(page, 'Foxtrot')).toContainText('48,850000, 2,350000')
    state.refuse.id = ''
    await saveNext(page).click()
    await dialog.getByRole('button', { name: 'Déplacer' }).click()
    await expect(page.getByText('Foxtrot enregistré')).toBeVisible()
  })

  test('a doubtful position is confirmed without moving it', async ({
    page,
  }) => {
    const state = await mockLocations(page)
    await openPage(page, '/admin/theater-locations')
    await page.getByRole('button', { name: 'À vérifier 1' }).click()
    await row(page, 'Echo').click()
    await page.getByRole('button', { name: 'Position correcte' }).click()
    await expect(page.getByText('Echo enregistré')).toBeVisible()
    await expect(
      page.getByRole('button', { name: 'À vérifier 0' }),
    ).toBeVisible()
    expect(state.writes).toEqual([
      { path: '5/verify', body: { expected_updated_at: UPDATED } },
    ])
  })

  test('a refused cinema of a batch stays checked with its reason', async ({
    page,
  }) => {
    const state = await mockLocations(page)
    state.refuse.id = '4'
    await openPage(page, '/admin/theater-locations')
    await page.getByRole('checkbox', { name: 'Tout sélectionner' }).click()
    await page.getByRole('button', { name: 'Accepter les 2 cochées' }).click()
    await expect(page.getByText('1 enregistrée', { exact: true })).toBeVisible()
    await expect(
      page.getByText('Modifiée entre-temps : à revoir.'),
    ).toBeVisible()
    await expect(row(page, 'Charlie')).toHaveCount(0)
    await expect(
      row(page, 'Delta').getByRole('checkbox', { name: 'Sélectionner Delta' }),
    ).toBeChecked()
    expect(state.writes.map((write) => write.path)).toEqual([
      '3/accept-suggestion',
      '4/accept-suggestion',
    ])
  })

  test('geocoding follows its run and shows the result', async ({ page }) => {
    await mockLocations(page)
    await openPage(page, '/admin/theater-locations')
    await page.getByRole('button', { name: 'Géocoder les 4' }).click()
    await expect(
      page.getByRole('button', { name: 'Géocodage…' }),
    ).toBeDisabled()
    const result = page.getByText('3 trouvés · 1 à trancher')
    await expect(result).toBeVisible({ timeout: 10000 })
    await result.click()
    await expect(page.getByText('Ignorés')).toBeVisible()
  })

  test('a failed list can be loaded again', async ({ page }) => {
    const state = await mockLocations(page)
    state.listFails = true
    await openPage(page, '/admin/theater-locations?cinema=ugc-99')
    await expect(page.getByRole('main').getByRole('alert')).toBeVisible()
    state.listFails = false
    await page.getByRole('button', { name: 'Réessayer' }).click()
    await expect(
      page.getByText('Ce cinéma n’existe pas ou plus.'),
    ).toBeVisible()
    await expect(row(page, 'Alpha')).toBeVisible()
  })
})

test('locations: a link opens the list it names', async ({ page }) => {
  await mockLocations(page)
  await openPage(page, '/admin/theater-locations?view=check')
  await expect(row(page, 'Echo')).toBeVisible()
  await expect(row(page, 'Alpha')).toHaveCount(0)
  await openPage(page, '/admin/theater-locations?view=all')
  await expect(row(page, 'Foxtrot')).toBeVisible()
  await expect(row(page, 'Alpha')).toBeVisible()
})

test('locations: a phone opens the cinema in a sheet and Back closes it', async ({
  page,
  isMobile,
}) => {
  test.skip(!isMobile, 'phone layout')
  await mockLocations(page)
  await openPage(page, '/admin/theater-locations')
  await row(page, 'Alpha').click()
  const sheet = page.getByRole('dialog', { name: 'Alpha' })
  await expect(sheet).toBeVisible()
  await expect(saveNext(page)).toBeInViewport()
  await page.goBack()
  await expect(sheet).toBeHidden()
  for (const width of [375, 768, 1024, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    expect(
      await page.evaluate(
        () =>
          document.documentElement.scrollWidth -
          document.documentElement.clientWidth,
      ),
      `${width}`,
    ).toBeLessThanOrEqual(0)
  }
})

import type { Page } from '@playwright/test'
import { test, expect, openPage } from './fixtures'
import {
  date,
  locatedDirectoryTheaters,
  movie,
  secondTheater,
  theater,
} from './data.mjs'

// Lille centre: the fixture cinema is a few metres away, Roubaix about 8 km.
const LILLE = { latitude: 50.637, longitude: 3.063 }
const catalogIds = locatedDirectoryTheaters.map((venue) => venue.id)
const nearbyIds = [theater.id, secondTheater.id]

test.beforeEach(async ({ request, context }) => {
  await request.post('/__playwright/scenario', {
    data: { locatedDirectory: true },
  })
  await context.grantPermissions(['geolocation'])
  await context.setGeolocation(LILLE)
})

// Client-side schedule requests; answers keep catalog order like the API.
async function recordTimeline(page: Page) {
  const requested: string[][] = []
  await page.route('**/api/v1/timeline*', async (route) => {
    const params = new URL(route.request().url()).searchParams
    const ids = params.get('theaters')?.split(',') ?? []
    requested.push(ids)
    await route.fulfill({
      json: {
        date: params.get('date') ?? date,
        timezone: 'Europe/Paris',
        window_start_time: `${date}T06:00:00Z`,
        window_end_time: `${date}T23:59:00Z`,
        theaters: locatedDirectoryTheaters
          .filter((venue) => ids.includes(venue.id))
          .map((venue) => ({
            ...venue,
            showtimes: [
              {
                provider: venue.provider,
                id: `${venue.id}-session`,
                movie,
                start_time: `${date}T14:00:00+02:00`,
                end_time: `${date}T15:30:00+02:00`,
                estimated_end_time: null,
                estimated_end_ads_minutes: null,
                language: 'VF',
                format: '2D',
                room: '1',
                booking_url: null,
                start_offset_minutes: 360,
                duration_minutes: 90,
                poster_url: null,
                backdrop_url: null,
              },
            ],
          })),
      },
    })
  })
  return requested
}

async function recordSlotSearches(page: Page) {
  const requested: string[][] = []
  await page.route('**/api/v1/search/slot*', async (route) => {
    const params = new URL(route.request().url()).searchParams
    requested.push(params.get('theaters')?.split(',') ?? [])
    await route.fulfill({ json: [] })
  })
  return requested
}

test('planning nearby mode lists cinemas nearest first with their distance', async ({
  page,
}, info) => {
  const requested = await recordTimeline(page)
  await openPage(page, '/planning')
  await expect.poll(() => requested.at(-1)).toEqual(catalogIds)
  const rowLocations = page.locator('.timeline-row-heading > span')

  await page.getByRole('button', { name: 'Autour de moi', exact: true }).click()
  await expect(
    page.getByRole('status').filter({ hasText: 'Autour de vous' }),
  ).toContainText('cinémas à moins de 50 km')
  await expect.poll(() => requested.at(-1)).toEqual(nearbyIds)
  await expect(rowLocations).toHaveCount(2)
  await expect(rowLocations.first()).toHaveText(/Lille · à < 0,1 km/)
  await expect(rowLocations.nth(1)).toHaveText(/Roubaix · à \d+(,\d)? km/)
  await expect(
    page.getByRole('link', { name: 'Configurer mes cinémas', exact: true }),
  ).toBeVisible()
  await page.screenshot({ path: info.outputPath('planning-nearby.png') })

  await page
    .getByRole('button', { name: 'Toute la France', exact: true })
    .click()
  await expect.poll(() => requested.at(-1)).toEqual(catalogIds)
  await expect(rowLocations.first()).toHaveText(/^\s*Lille\s*$/)
})

test('search nearby mode checks the nearby cinemas in the list and searches them', async ({
  page,
}, info) => {
  const requested = await recordSlotSearches(page)
  await openPage(page, '/recherche')
  const scope = page.locator('#search-filters fieldset').first()
  await expect(scope).toContainText('Tous les cinémas')

  await scope
    .getByRole('button', { name: 'Autour de moi', exact: true })
    .click()
  await expect(scope.getByRole('status')).toContainText('Autour de vous')
  const list = scope.locator('#search-theater-list')
  await expect(list).toBeVisible()
  await expect(list.getByRole('checkbox')).toHaveCount(2)
  for (const box of await list.getByRole('checkbox').all())
    await expect(box).toBeChecked()
  await expect(list.locator('label').first()).toContainText('Cinéma Playwright')
  await expect(list.locator('label').first()).toContainText('< 0,1 km')
  await expect(scope.getByRole('combobox')).toHaveValue('10')
  await page.screenshot({ path: info.outputPath('search-nearby.png') })

  await scope.getByRole('combobox').selectOption('5')
  await expect(list.getByRole('checkbox')).toHaveCount(1)
  await scope.getByRole('combobox').selectOption('10')
  await page
    .locator('#search-filters')
    .getByRole('button', { name: 'Trouver une séance', exact: true })
    .click()
  await expect.poll(() => requested.at(-1)).toEqual(nearbyIds)
  await expect(page).toHaveURL(
    new RegExp(`[?&]theaters=${nearbyIds.join('(?:,|%2C)')}(&|$)`),
  )

  if (!(await scope.isVisible()))
    await page.getByRole('button', { name: /^Modifier les filtres/ }).click()
  await scope
    .getByRole('button', { name: 'Toute la France', exact: true })
    .click()
  await expect(scope).toContainText('Tous les cinémas')
  await expect(list).toHaveCount(0)
})

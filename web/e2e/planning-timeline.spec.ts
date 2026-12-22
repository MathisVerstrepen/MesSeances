import type { Page } from '@playwright/test'
import { test, expect, openPage } from './fixtures'
import { date, movie, theater, showtimes } from './data.mjs'

test.beforeEach(async ({ request }) => {
  await request.post('/__playwright/scenario', {
    data: { enabled: true, state: 'complete', selected_ids: [theater.id] },
  })
})

const nextDate = new Date(`${date}T12:00:00Z`)
nextDate.setUTCDate(nextDate.getUTCDate() + 1)
const tomorrow = nextDate.toISOString().slice(0, 10)

async function mockTimeline(page: Page) {
  // Fix wall time without pausing requestAnimationFrame or application timers.
  await page.clock.setFixedTime(new Date(`${date}T13:00:00Z`))
  await page.route('**/api/v1/timeline?**', async (route) => {
    const day = new URL(route.request().url()).searchParams.get('date') || date
    const start = new Date(`${day}T07:00:00Z`)
    await route.fulfill({
      json: {
        date: day,
        timezone: 'Europe/Paris',
        window_start_time: start.toISOString(),
        window_end_time: `${day}T22:00:00Z`,
        theaters: [
          theater,
          { ...theater, id: 'second', name: 'Deuxième cinéma' },
        ].map((venue) => ({
          ...venue,
          showtimes: Array.from({ length: 16 }, (_, index) => ({
            ...showtimes().showtimes[0],
            id: `${venue.id}-${index}`,
            movie: {
              ...movie,
              slug: `film-${index}`,
              title: `Film ${index + 1}`,
            },
            start_time: `${day}T09:00:00Z`,
            end_time: `${day}T19:00:00Z`,
            start_offset_minutes: 120,
            duration_minutes: 600,
            format: '2D',
          })),
        })),
      },
    })
  })
}

async function expectedScroll(page: Page, target: number) {
  return page
    .locator('.timeline-scroller')
    .evaluate(
      (element, left) =>
        Math.min(left, element.scrollWidth - element.clientWidth),
      target,
    )
}

test('today opens before now, the return button restores it, and clock ticks do not move a manual position', async ({
  page,
}) => {
  await mockTimeline(page)
  await openPage(page, '/planning')
  const scroller = page.getByRole('region', { name: 'Horaires des séances' })
  await expect(
    page
      .locator('#planning-date-title')
      .locator('../..')
      .getByRole('button', { name: 'Revenir à l’heure actuelle' }),
  ).toBeVisible()
  const target = await expectedScroll(page, (360 - 30) * 2)
  await expect
    .poll(() => scroller.evaluate((element) => element.scrollLeft))
    .toBe(target)
  await scroller.evaluate((element) => {
    element.scrollLeft = 100
  })
  await page.clock.setFixedTime(new Date(`${date}T13:01:00Z`))
  await page.evaluate(() =>
    document.dispatchEvent(new Event('visibilitychange')),
  )
  await expect
    .poll(() => scroller.evaluate((element) => element.scrollLeft))
    .toBe(100)
  await page.getByRole('button', { name: 'Revenir à l’heure actuelle' }).click()
  await expect
    .poll(() => scroller.evaluate((element) => element.scrollLeft))
    .toBe(await expectedScroll(page, (361 - 30) * 2))
})

test('another date opens near its earliest session and has no now action', async ({
  page,
}) => {
  await mockTimeline(page)
  await openPage(page, `/planning?date=${tomorrow}`)
  const scroller = page.getByRole('region', { name: 'Horaires des séances' })
  await expect
    .poll(() => scroller.evaluate((element) => element.scrollLeft))
    .toBe(await expectedScroll(page, 120 * 2 - 12))
  await expect(
    page.getByRole('button', { name: 'Revenir à l’heure actuelle' }),
  ).toHaveCount(0)
})

test('mobile cinema headings and the ruler stay visible across both scroll axes and switch cinemas', async ({
  page,
}, info) => {
  test.skip(
    info.project.name !== 'mobile',
    'Mobile row headings replace the desktop side column',
  )
  await mockTimeline(page)
  await openPage(page, '/planning')
  const scroller = page.getByRole('region', { name: 'Horaires des séances' })
  const ruler = page.locator('.timeline-ruler')
  const headings = page.locator('.timeline-row-heading')
  await scroller.scrollIntoViewIfNeeded()
  const bounds = (await scroller.boundingBox())!
  expect(bounds.height).toBeLessThan(page.viewportSize()!.height)
  expect(
    await scroller.evaluate((element) =>
      getComputedStyle(element)
        .getPropertyValue('--timeline-label-width')
        .trim(),
    ),
  ).toBe('0px')
  await scroller.evaluate((element) => {
    element.scrollTop = 600
    element.scrollLeft = 450
  })
  await expect
    .poll(async () => Math.round((await ruler.boundingBox())!.y))
    .toBe(Math.round(bounds.y + 2))
  await expect
    .poll(async () => Math.round((await headings.first().boundingBox())!.y))
    .toBe(Math.round(bounds.y + 46))
  const heading = (await headings.first().boundingBox())!
  expect(Math.round(heading.x)).toBe(Math.round(bounds.x + 2))
  expect(Math.round(heading.width)).toBe(Math.round(bounds.width - 4))
  await expect(
    headings.first().getByRole('heading', { name: /Cinéma Playwright/ }),
  ).toBeInViewport()
  await page.screenshot({ path: info.outputPath('planning-sticky-cinema.png') })
  await scroller.evaluate((element) => {
    const row = element.querySelectorAll<HTMLElement>('.timeline-row')[1]!
    element.scrollTop = row.offsetTop - 44 + 100
  })
  await expect
    .poll(async () => Math.round((await headings.nth(1).boundingBox())!.y))
    .toBe(Math.round(bounds.y + 46))
  await expect(
    headings.nth(1).getByRole('heading', { name: /Deuxième cinéma/ }),
  ).toBeInViewport()
  await page.screenshot({ path: info.outputPath('planning-next-cinema.png') })
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true)
})

test('the focused showtime stays behind the sticky cinema heading after closing its details on mobile', async ({
  page,
}, info) => {
  test.skip(info.project.name !== 'mobile', 'Mobile uses sticky row headings')
  await mockTimeline(page)
  await openPage(page, '/planning')
  const scroller = page.getByRole('region', { name: 'Horaires des séances' })
  const showtime = scroller.getByRole('button', { name: /^Film 1,/ }).first()
  await expect
    .poll(() => scroller.evaluate((element) => element.scrollLeft))
    .toBe(await expectedScroll(page, 660))
  // Give Vue's captured click a timestamp later than its attached handlers.
  await page.clock.setFixedTime(new Date(`${date}T13:00:01Z`))
  await showtime.tap()
  await expect(
    page.getByRole('heading', { name: 'Film 1', exact: true }),
  ).toBeVisible()
  await page
    .getByRole('button', { name: 'Fermer les détails de la séance' })
    .tap()
  await expect(page.locator('#timeline-showtime-inspector')).toHaveCount(0)
  await expect(showtime).toBeFocused()
  await scroller.evaluate((element) => {
    element.scrollTop = 36
  })

  expect(
    await showtime.evaluate((element) => {
      const heading = element.parentElement!.querySelector(
        '.timeline-row-heading',
      )!
      const card = element.getBoundingClientRect()
      const header = heading.getBoundingClientRect()
      const left = Math.max(card.left, header.left)
      const right = Math.min(card.right, header.right)
      const top = Math.max(card.top, header.top)
      const bottom = Math.min(card.bottom, header.bottom)
      const overlaps = left < right && top < bottom
      const front = document.elementFromPoint(
        (left + right) / 2,
        (top + bottom) / 2,
      )
      return { overlaps, headingOnTop: heading.contains(front) }
    }),
  ).toEqual({ overlaps: true, headingOnTop: true })
})

test('zoom preserves the visible time and a grid restored from an empty format starts near now', async ({
  page,
}) => {
  await mockTimeline(page)
  await openPage(page, '/planning')
  const scroller = page.getByRole('region', { name: 'Horaires des séances' })
  await expect
    .poll(() => scroller.evaluate((element) => element.scrollLeft))
    .toBe(await expectedScroll(page, 660))
  await scroller.evaluate((element) => {
    element.scrollLeft = 120
  })
  const settings = page.getByRole('button', {
    name: 'Modifier les paramètres du planning',
  })
  const apply = page.getByRole('button', {
    name: 'Afficher le planning',
    exact: true,
  })
  await settings.click()
  await page.getByRole('button', { name: '15 min', exact: true }).click()
  await apply.click()
  await expect
    .poll(() => scroller.evaluate((element) => element.scrollLeft))
    .toBe(240)
  await settings.click()
  await page.getByRole('button', { name: 'IMAX', exact: true }).click()
  await apply.click()
  await expect(scroller).toHaveCount(0)
  await settings.click()
  await page.getByRole('button', { name: '2D', exact: true }).click()
  await apply.click()
  await expect
    .poll(() => scroller.evaluate((element) => element.scrollLeft))
    .toBe(await expectedScroll(page, (360 - 30) * 4))
})

test('on a session image, chain logos stay readable', async ({
  page,
}, info) => {
  await page.route('https://image.tmdb.org/**', (route) =>
    route.fulfill({
      contentType: 'image/svg+xml',
      body: '<svg xmlns="http://www.w3.org/2000/svg" width="780" height="439"><rect width="780" height="439" fill="#4a5a6a"/></svg>',
    }),
  )
  await page.clock.setFixedTime(new Date(`${date}T13:00:00Z`))
  await page.route('**/api/v1/timeline?**', (route) =>
    route.fulfill({
      json: {
        date,
        timezone: 'Europe/Paris',
        window_start_time: `${date}T07:00:00Z`,
        window_end_time: `${date}T22:00:00Z`,
        theaters: (['ugc', 'kinepolis', 'pathe'] as const).map((provider) => ({
          ...theater,
          id: `${provider}-1`,
          name: `Cinéma ${provider}`,
          provider,
          showtimes: [
            {
              ...showtimes().showtimes[0],
              id: provider,
              movie: { ...movie, slug: 'film-1', title: 'Film' },
              backdrop_url: 'https://image.tmdb.org/t/p/w780/backdrop.jpg',
              start_time: `${date}T14:00:00Z`,
              end_time: `${date}T17:00:00Z`,
              start_offset_minutes: 420,
              duration_minutes: 180,
              format: 'IMAX',
            },
          ],
        })),
      },
    }),
  )
  await openPage(page, '/planning?mode=movie')
  const filters = (name: RegExp) =>
    page
      .getByRole('region', { name: 'Horaires des séances' })
      .getByRole('button', { name })
      .locator('img')
      .evaluateAll((logos) =>
        logos.map((logo) => getComputedStyle(logo).filter),
      )
  const white = 'brightness(0) invert(1)'
  // UGC and IMAX are drawn shapes; Kinepolis and Pathé are filled ones, which
  // the white filter would turn into a blank square.
  await expect.poll(() => filters(/Cinéma ugc/)).toEqual([white, white])
  await expect.poll(() => filters(/Cinéma kinepolis/)).toEqual(['none', white])
  await expect.poll(() => filters(/Cinéma pathe/)).toEqual(['none', white])
  await page.screenshot({ path: info.outputPath('logos.png') })
})

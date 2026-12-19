import { test, expect, openPage } from './fixtures'
import { date, movie, movieSchedule, secondTheater, theater } from './data.mjs'

const bookingUrl = 'https://www.ugc.fr/reservation'

function theaterSection(page: import('@playwright/test').Page, id: string) {
  return page.locator(`section[aria-labelledby="theater-${id}"]`)
}

// Only the first fixture cinema sells its sessions online.
async function openFilmWithBooking(page: import('@playwright/test').Page) {
  // Fixture sessions start at 12:00 UTC on `date`, and the details panel drops
  // the booking link of past sessions: fix wall time before them, without
  // pausing application timers, so the result does not depend on the hour.
  await page.clock.setFixedTime(new Date(`${date}T08:00:00Z`))
  await page.route('**/api/v1/movies/*/showtimes*', async (route) => {
    const payload = movieSchedule(
      movie.slug,
      new URL(route.request().url()).searchParams,
    )
    for (const venue of payload.theaters)
      for (const session of venue.showtimes)
        session.booking_url = venue.id === theater.id ? bookingUrl : null
    await route.fulfill({ json: payload })
  })
  // Client-side navigation, so the film request goes through the route above.
  // Home posters open the film on the saved cinemas, so both cinemas show.
  await openPage(page, '/')
  await page
    .locator(`ul[aria-label="Films à l’affiche"] a[href="/film/${movie.slug}"]`)
    .click()
  await expect(page).toHaveURL(new RegExp(`/film/${movie.slug}`))
}

test('film showtimes open their details instead of the booking site, and keep the real booking link', async ({
  page,
}, info) => {
  await openFilmWithBooking(page)
  const booking = theaterSection(page, theater.id)
    .locator(`a[href="${bookingUrl}"]`)
    .first()
  await expect(booking).toHaveAttribute('target', '_blank')
  await expect(booking).toHaveAttribute('aria-controls', 'showtime-inspector')
  await expect(booking).toHaveAttribute('aria-expanded', 'false')
  await expect(booking).toHaveAccessibleName(
    /réserver, voir les détails de la séance$/,
  )

  await booking.click()
  const panel = page.locator('#showtime-inspector')
  await expect(panel).toBeVisible()
  expect(page.context().pages()).toHaveLength(1)
  await expect(booking).toHaveAttribute('aria-expanded', 'true')
  await expect(
    panel.getByRole('heading', { name: movie.title, exact: true }),
  ).toBeVisible()
  await expect(
    panel.getByRole('link', { name: /Réserver sur UGC/ }),
  ).toHaveAttribute('href', bookingUrl)
  // The film page does not link to itself.
  await expect(
    panel.getByRole('link', { name: 'Détails du film' }),
  ).toHaveCount(0)
  const cinema = panel.getByRole('link', { name: new RegExp(theater.name) })
  await expect(cinema).toHaveAttribute('href', `/cinema/${theater.slug}`)
  await expect(cinema).toHaveCSS('text-decoration-line', 'none')
  // The logo opens the film on this cinema's own source, as on the film page.
  const source = panel.getByRole('link', {
    name: `Voir ${movie.title} sur UGC`,
  })
  await expect(source).toHaveAttribute(
    'href',
    'https://www.ugc.fr/film.html?id=17747',
  )
  await expect(source).toHaveAttribute('target', '_blank')
  const city = panel.getByRole('link', { name: theater.city, exact: true })
  await expect(city).toHaveAttribute(
    'href',
    `/ville/${theater.city_slug}/cinemas`,
  )
  await expect(city).toHaveCSS('text-decoration-line', 'none')

  const panelBox = await panel.boundingBox()
  const viewport = page.viewportSize()!
  if (info.project.name === 'mobile')
    expect(Math.round(panelBox!.width)).toBe(viewport.width)
  else expect(panelBox!.width).toBeLessThan(viewport.width / 2)
  await page.screenshot({
    path: info.outputPath('film-showtime-details.png'),
  })

  await page.keyboard.press('Escape')
  await expect(panel).toHaveCount(0)
  await expect(booking).toBeFocused()
  await expect(booking).toHaveAttribute('aria-expanded', 'false')
})

test('panel links lead to the cinema city and the back gesture reopens the panel', async ({
  page,
}) => {
  await openFilmWithBooking(page)
  const filmUrl = page.url()
  const booking = theaterSection(page, theater.id)
    .locator(`a[href="${bookingUrl}"]`)
    .first()
  await booking.click()
  const panel = page.locator('#showtime-inspector')
  await panel.getByRole('link', { name: theater.city, exact: true }).click()
  await expect(page).toHaveURL(
    new RegExp(`/ville/${theater.city_slug}/cinemas$`),
  )
  await expect(panel).toHaveCount(0)

  await page.goBack()
  await expect(page).toHaveURL(filmUrl)
  await expect(panel).toBeVisible()
  await expect(
    panel.getByRole('heading', { name: movie.title, exact: true }),
  ).toBeVisible()
  // The back gesture then closes the panel and stays on the film.
  await page.goBack()
  await expect(panel).toHaveCount(0)
  await expect(page).toHaveURL(filmUrl)
})

test('sessions without online booking still open their details', async ({
  page,
}) => {
  await openFilmWithBooking(page)
  const unavailable = theaterSection(page, secondTheater.id)
    .getByRole('button', {
      name: /réservation indisponible, voir les détails de la séance$/,
    })
    .first()
  await expect(unavailable).toContainText('Réservation indisponible')
  await expect(unavailable).not.toHaveAttribute('href')
  await unavailable.click()
  const panel = page.locator('#showtime-inspector')
  await expect(panel).toBeVisible()
  await expect(panel.getByRole('link', { name: /Réserver/ })).toHaveCount(0)
  await expect(panel).toContainText('Réservation indisponible')
  await expect(
    panel.getByRole('link', { name: secondTheater.city, exact: true }),
  ).toHaveAttribute('href', `/ville/${secondTheater.city_slug}/cinemas`)
  await expect(
    panel.getByRole('link', { name: new RegExp(secondTheater.name) }),
  ).toHaveAttribute('href', `/cinema/${secondTheater.slug}`)
  // This cinema's source route is unknown: its logo stays inert.
  await expect(panel.getByRole('link', { name: /^Voir .* sur / })).toHaveCount(
    0,
  )
  await panel
    .getByRole('button', { name: 'Fermer les détails de la séance' })
    .click()
  await expect(panel).toHaveCount(0)
})

test('modified clicks stay with the browser and only a plain click opens the panel', async ({
  page,
}, info) => {
  test.skip(info.project.name !== 'desktop', 'Modifier clicks need a keyboard')
  await openFilmWithBooking(page)
  const booking = theaterSection(page, theater.id)
    .locator(`a[href="${bookingUrl}"]`)
    .first()
  // Records whether the page claimed each click, then cancels it: headless
  // Chromium cannot open background tabs here, and only the page's own
  // handling is under test.
  await page.evaluate(() => {
    const root = document.documentElement
    root.dataset.claimedClicks = ''
    document.addEventListener('click', (event) => {
      root.dataset.claimedClicks += event.defaultPrevented ? 'y' : 'n'
      event.preventDefault()
    })
  })
  const claimed = page.locator('html')
  const panel = page.locator('#showtime-inspector')

  await booking.click({ modifiers: ['ControlOrMeta'] })
  await booking.click({ modifiers: ['Shift'] })
  await expect(claimed).toHaveAttribute('data-claimed-clicks', 'nn')
  await expect(panel).toHaveCount(0)
  await expect(booking).toHaveAttribute('aria-expanded', 'false')

  await booking.click()
  await expect(claimed).toHaveAttribute('data-claimed-clicks', 'nny')
  await expect(panel).toBeVisible()
  expect(page.context().pages()).toHaveLength(1)
})

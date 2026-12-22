import type { Page } from '@playwright/test'
import { expect, openPage, test } from './fixtures'
import { date, movie, showtimes, slotResults, theater } from './data.mjs'

const label = 'Avant-première'

function mockTimeline(page: Page, withAdvance = true) {
  const session = (title: string, hour: number, advance: boolean) => ({
    ...showtimes().showtimes[0],
    id: title,
    movie: { ...movie, slug: title, title },
    start_time: `${date}T${hour}:00:00Z`,
    end_time: `${date}T${hour + 2}:00:00Z`,
    start_offset_minutes: (hour - 7) * 60,
    duration_minutes: 120,
    // Left out of the JSON of an ordinary session, like the API does.
    advance_screening: advance || undefined,
    labels: advance ? undefined : ['ugc_family'],
  })
  return page.route('**/api/v1/timeline?**', (route) =>
    route.fulfill({
      json: {
        date,
        timezone: 'Europe/Paris',
        window_start_time: `${date}T07:00:00Z`,
        window_end_time: `${date}T22:00:00Z`,
        theaters: [
          {
            ...theater,
            showtimes: [
              session('Film sorti', 14, false),
              ...(withAdvance ? [session('Film attendu', 16, true)] : []),
            ],
          },
        ],
      },
    }),
  )
}

test('film and cinema pages name advance screenings, and stay unchanged otherwise', async ({
  page,
  request,
}, info) => {
  await page.clock.setFixedTime(new Date(`${date}T08:00:00Z`))
  const filmPath = `/film/${movie.slug}`
  const cinemaPath = `/cinema/${theater.slug}`
  for (const path of [filmPath, cinemaPath]) {
    await openPage(page, path)
    await expect(page.getByText(label, { exact: true })).toHaveCount(0)
  }

  await request.post('/__playwright/scenario', {
    data: { advanceScreenings: true },
  })
  for (const path of [filmPath, cinemaPath])
    expect(await (await request.get(path)).text()).toContain(label)

  await openPage(page, filmPath)
  // Every session card carries the label, and nothing else on the page.
  const cards = page.locator('.showtime-card')
  await expect(cards.filter({ hasText: label })).toHaveCount(3)
  await expect(page.getByText(label, { exact: true })).toHaveCount(3)
  await expect(cards.first()).toHaveAccessibleName(/Avant-première/)
  await page.screenshot({ path: info.outputPath('film.png'), fullPage: true })
  await page.locator('.showtime-card').first().click()
  const panel = page.locator('#showtime-inspector')
  await expect(panel.getByText(label, { exact: true })).toBeVisible()
  await page.screenshot({ path: info.outputPath('panel.png') })

  await openPage(page, cinemaPath)
  await expect(page.getByText(label, { exact: true }).first()).toBeVisible()
  await page.screenshot({ path: info.outputPath('cinema.png'), fullPage: true })
})

test('the city page names advance screenings next to the film', async ({
  page,
  request,
}, info) => {
  await page.clock.setFixedTime(new Date(`${date}T08:00:00Z`))
  for (const advanceScreenings of [false, true]) {
    await request.post('/__playwright/scenario', {
      data: { advanceScreenings },
    })
    await openPage(page, `/ville/${theater.city_slug}`)
    const film = page
      .getByRole('listitem')
      .filter({ has: page.getByRole('heading', { name: movie.title }) })
    await expect(film).toBeVisible()
    await expect(film.getByText(label, { exact: true })).toHaveCount(
      advanceScreenings ? 1 : 0,
    )
  }
  await page.screenshot({ path: info.outputPath('city.png') })
})

test('the search keeps only the special sessions on request', async ({
  page,
}, info) => {
  await page.clock.setFixedTime(new Date(`${date}T08:00:00Z`))
  const searches: (string | null)[] = []
  await page.route('**/api/v1/search/slot?**', (route) => {
    const only = new URL(route.request().url()).searchParams.get('special')
    searches.push(only)
    const [released, advance] = slotResults()
    return route.fulfill({
      json: [
        ...(only ? [] : [released]),
        {
          ...advance,
          showtime: { ...advance.showtime, advance_screening: true },
        },
      ],
    })
  })
  const query = new URLSearchParams({
    theaters: theater.id,
    date,
    start_after: '12:00',
    finish_before: '18:00',
  })
  await openPage(page, `/recherche?${query}`)
  const results = page.getByRole('region', { name: 'Résultats de recherche' })
  const released = results.getByRole('link', { name: movie.title, exact: true })
  await expect(released).toBeVisible()
  await expect(results.getByText(label, { exact: true })).toHaveCount(1)

  if ((page.viewportSize()?.width ?? 1440) < 1024)
    await page.getByRole('button', { name: /^Modifier les filtres/ }).click()
  const form = page.locator('#search-filters')
  await form.getByRole('button', { name: 'Options avancées' }).click()
  await form.getByLabel('Séances spéciales').selectOption('Avant-première')
  await page.screenshot({ path: info.outputPath('search-filter.png') })
  await form.getByRole('button', { name: 'Trouver une séance' }).click()
  await expect(page).toHaveURL(/special=advance_screening/)
  await expect(released).toHaveCount(0)
  // The summary of the filters, then the session.
  await expect(results.getByText(label, { exact: true })).toHaveCount(2)
  expect(searches).toEqual([null, 'advance_screening'])
  await page.screenshot({
    path: info.outputPath('search-results.png'),
    fullPage: true,
  })

  // The link alone restores the filter.
  await page.reload()
  await expect(results.getByText(label, { exact: true })).toHaveCount(2)
  expect(searches).toEqual([null, 'advance_screening', 'advance_screening'])
})

test('the planning keeps only the special sessions on request', async ({
  page,
}, info) => {
  await page.clock.setFixedTime(new Date(`${date}T13:00:00Z`))
  await mockTimeline(page)
  await openPage(page, '/planning')
  const sessions = page.getByRole('region', { name: 'Horaires des séances' })
  const released = sessions.getByRole('button', { name: /^Film sorti,/ })
  const advance = sessions.getByRole('button', {
    name: /^Film attendu,.*, Avant-première/,
  })
  await expect(released).toBeVisible()
  await expect(advance).toBeVisible()
  await page.screenshot({ path: info.outputPath('planning.png') })

  await page
    .getByRole('button', { name: 'Modifier les paramètres du planning' })
    .click()
  const sheet = page.getByRole('dialog', { name: 'Paramètres du planning' })
  const filter = sheet.getByRole('combobox', { name: 'Séances spéciales' })
  await expect(filter).toHaveValue('ALL')
  await filter.selectOption('Avant-première')
  await page.screenshot({ path: info.outputPath('planning-filter.png') })
  await sheet
    .getByRole('button', { name: 'Afficher le planning', exact: true })
    .click()
  await expect(page).toHaveURL(/special=advance_screening/)
  await expect(released).toHaveCount(0)
  await expect(advance).toBeVisible()

  await openPage(page, '/planning?special=any')
  await expect(advance).toBeVisible()
  await expect(released).toHaveCount(0)
  await openPage(page, '/planning?special=debate')
  await expect(
    page.getByText('Aucune séance « Ciné-débat » à cette date.'),
  ).toBeVisible()
  // Programmes of the chains have their own filters, across every chain.
  await openPage(page, '/planning?special=classics')
  await expect(
    page.getByText('Aucune séance « Classiques et cultes » à cette date.'),
  ).toBeVisible()
  await openPage(page, '/planning?special=young_audience')
  await expect(released).toBeVisible()
  await expect(advance).toHaveCount(0)
  await openPage(page, '/planning?special=advance_screening')
  // The request must be answered before its route goes away.
  await expect(advance).toBeVisible()

  await page.unroute('**/api/v1/timeline?**')
  await mockTimeline(page, false)
  await page.reload()
  await expect(
    page.getByText('Aucune séance « Avant-première » à cette date.'),
  ).toBeVisible()
})

test('each session carries what its cinema adds to it', async ({
  page,
  request,
}, info) => {
  await page.clock.setFixedTime(new Date(`${date}T08:00:00Z`))
  await request.post('/__playwright/scenario', {
    data: {
      watchedCatalog: true,
      advanceScreenings: true,
      sessionLabels: ['film_team', 'cine_club', 'ugc_culte'],
    },
  })
  await openPage(page, `/film/${movie.slug}`)
  const cards = page.locator('.showtime-card')
  const band = 'Avant-première · Équipe du film · Ciné-club · UGC Culte'
  await expect(cards.first().getByText(band, { exact: true })).toBeVisible()
  await expect(cards.first()).toHaveAccessibleName(
    /, Avant-première, Équipe du film, Ciné-club, UGC Culte/,
  )
  await page.screenshot({ path: info.outputPath('labels-film.png') })
  await cards.first().click()
  const panel = page.locator('#showtime-inspector')
  for (const name of [label, 'Équipe du film', 'Ciné-club', 'UGC Culte'])
    await expect(panel.getByText(name, { exact: true })).toBeVisible()
  await page.screenshot({ path: info.outputPath('labels-panel.png') })

  // Elsewhere the film already says « Avant-première »: a session adds the rest.
  await openPage(page, `/cinema/${theater.slug}`)
  const session = page
    .getByText('Équipe du film · Ciné-club · UGC Culte', { exact: true })
    .first()
  await session.scrollIntoViewIfNeeded()
  await expect(session).toBeVisible()
  await page.screenshot({ path: info.outputPath('labels-cinema.png') })

  // A city box has room for one badge; its name and its panel say them all.
  await openPage(page, `/ville/${theater.city_slug}`)
  const box = page.locator('.city-box').filter({ visible: true }).first()
  await expect(box.getByText('Équipe', { exact: true })).toBeVisible()
  await expect(box).toHaveAccessibleName(
    /, Équipe du film, Ciné-club, UGC Culte/,
  )
  await box.scrollIntoViewIfNeeded()
  await page.screenshot({ path: info.outputPath('labels-city.png') })
  await box.click()
  await expect(panel.getByText('Ciné-club', { exact: true })).toBeVisible()
})

test('search results carry the session labels in every layout', async ({
  page,
}, info) => {
  await page.clock.setFixedTime(new Date(`${date}T08:00:00Z`))
  await page.route('**/api/v1/search/slot?**', (route) => {
    const [ordinary, labeled] = slotResults()
    return route.fulfill({
      json: [
        ordinary,
        {
          ...labeled,
          showtime: {
            ...labeled.showtime,
            labels: ['debate', 'cineville_je_decouvre_le_cinema'],
          },
        },
      ],
    })
  })
  for (const grouping of ['movie', 'chronological'])
    for (const layout of ['lines', 'boxes']) {
      const query = new URLSearchParams({
        theaters: theater.id,
        date,
        start_after: '12:00',
        finish_before: '18:00',
        grouping,
        layout,
      })
      await openPage(page, `/recherche?${query}`)
      const results = page.getByRole('region', {
        name: 'Résultats de recherche',
      })
      await expect(
        results.getByText('Ciné-débat · Je découvre le cinéma', {
          exact: true,
        }),
      ).toHaveCount(1)
      await page.screenshot({
        path: info.outputPath(`labels-${grouping}-${layout}.png`),
        fullPage: true,
      })
    }
})

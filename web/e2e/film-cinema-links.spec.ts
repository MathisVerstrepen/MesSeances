import { test, expect, openPage } from './fixtures'
import { date, movie, theater } from './data.mjs'

test('film headings separate the chain film link from the cinema link', async ({
  page,
}, testInfo) => {
  await openPage(page, `/film/${movie.slug}`)
  const heading = page.locator(`#theater-${theater.id}`)
  const logo = heading.getByRole('link', {
    name: `Voir ${movie.title} sur UGC`,
  })
  const cinema = heading.getByRole('link', { name: theater.name, exact: true })
  await expect(logo).toHaveAttribute(
    'href',
    'https://www.ugc.fr/film.html?id=17747',
  )
  await expect(logo.locator('img')).toHaveCount(1)
  await expect(logo).toHaveAttribute('target', '_blank')
  await expect(logo).toHaveAttribute('rel', 'noopener noreferrer')
  await expect(cinema).toHaveAttribute('href', `/cinema/${theater.slug}`)
  await expect(heading.locator('a a')).toHaveCount(0)
  const logoBounds = await logo.boundingBox()
  const nameBounds = await cinema.boundingBox()
  expect(
    nameBounds!.x - logoBounds!.x - logoBounds!.width,
  ).toBeGreaterThanOrEqual(6)
  await logo.focus()
  await logo.press('Tab')
  await expect(cinema).toBeFocused()
  // Fulfil the destination locally so this verifies a real new tab without
  // contacting the provider or relaxing the fixture's external-request guard.
  await page.context().route('https://www.ugc.fr/film.html?id=17747', (route) =>
    route.fulfill({
      contentType: 'text/html',
      body: '<title>Film UGC</title>',
    }),
  )
  const popupPromise = page.waitForEvent('popup')
  await logo.click()
  const popup = await popupPromise
  await expect(popup).toHaveURL('https://www.ugc.fr/film.html?id=17747')
  await expect(page).toHaveURL(new RegExp(`/film/${movie.slug}$`))
  await popup.close()
  // Other fixture cinemas have no source film URL: the name remains navigable.
  const fallback = page.locator('#theater-fixture-second')
  await expect(fallback.getByRole('link')).toHaveCount(1)
  await expect(fallback.locator('img')).toHaveCount(1)
  await page.screenshot({
    path: testInfo.outputPath('film-cinema-links.png'),
    fullPage: true,
  })
  await cinema.click()
  await expect(page).toHaveURL(new RegExp(`/cinema/${theater.slug}$`))
  await expect(
    page.getByRole('heading', { name: new RegExp(theater.name) }),
  ).toBeVisible()
})

test('the server links films cleanly and the browser adds the cinema', async ({
  page,
  request,
}) => {
  for (const [path, watchedCatalog] of [
    [`/cinema/${theater.slug}`, false],
    [`/cinema/${theater.slug}?view=films`, false],
    [`/cinema/${theater.slug}?view=activity`, false],
    [`/ville/${theater.city_slug}`, true],
  ] as const) {
    await request.post('/__playwright/scenario', { data: { watchedCatalog } })
    const html = await (await request.get(path)).text()
    expect(html, path).toContain('href="/film/')
    expect(html, path).not.toMatch(/href="\/film\/[^"]*\?/)
    await openPage(page, path)
    await expect(
      page.locator('main a[href*="?shared_theaters="]').first(),
      path,
    ).toBeAttached()
  }
})

test('a film page for a cinema selection stays out of search results', async ({
  page,
  request,
}) => {
  const path = `/film/${movie.slug}`
  const clean = await request.get(path)
  expect(clean.headers()['x-robots-tag'] ?? '').not.toContain('noindex')
  const shared = await request.get(`${path}?shared_theaters=${theater.id}`)
  expect(shared.status()).toBe(200)
  expect(shared.headers()['x-robots-tag']).toBe('noindex,follow')
  // The browser still applies the selection the server did not render, next to
  // the parameters the server did.
  for (const query of ['', '&language=ALL', '&sort=next']) {
    await openPage(page, `${path}?shared_theaters=${theater.id}${query}`)
    await expect(page).toHaveURL(new RegExp(`shared_theaters=${theater.id}`))
    await expect(page.locator(`#theater-${theater.id}`)).toBeVisible()
    await expect(page.locator('#theater-fixture-second')).toHaveCount(0)
  }
})

test('cinema films and activity share their render across days', async ({
  page,
  request,
}) => {
  const cinema = `/cinema/${theater.slug}`
  const next = new Date(`${date}T12:00:00Z`)
  next.setUTCDate(next.getUTCDate() + 1)
  const day = next.toISOString().slice(0, 10)
  const programme = await (await request.get(`${cinema}?date=${day}`)).text()
  expect(programme).toContain(`href="${cinema}?view=films"`)
  expect(programme).toContain(`href="${cinema}?view=activity"`)
  for (const [view, tab] of [
    ['films', 'Films'],
    ['activity', 'Activité'],
  ]) {
    const url = `${cinema}?date=${day}&view=${view}`
    const response = await request.get(url)
    expect(response.headers()['x-robots-tag']).toBe('noindex,follow')
    expect(await response.text()).not.toContain(day)
    const programmeDays: (string | null)[] = []
    page.on('request', (sent) => {
      const { pathname, searchParams } = new URL(sent.url())
      if (pathname === `/api/v1/theaters/${theater.slug}/showtimes`)
        programmeDays.push(searchParams.get('date'))
    })
    await openPage(page, url)
    const views = page.getByRole('navigation', {
      name: 'Vue de la programmation',
    })
    await expect(
      views.getByRole('link', { name: tab, exact: true }),
    ).toHaveAttribute('aria-current', 'page')
    // The day of the URL is only loaded with the programme, and only once.
    expect(programmeDays).toEqual([])
    await views.getByRole('link', { name: 'Séances', exact: true }).click()
    await expect(page).toHaveURL(`${cinema}?date=${day}`)
    await expect(
      page.locator(`#cinema-showtimes-heading + p time[datetime="${day}"]`),
    ).toBeVisible()
    await views.getByRole('link', { name: tab, exact: true }).click()
    await expect(page).toHaveURL(url)
    await views.getByRole('link', { name: 'Séances', exact: true }).click()
    await expect(page).toHaveURL(`${cinema}?date=${day}`)
    expect(programmeDays).toEqual([day])
    page.removeAllListeners('request')
  }
})

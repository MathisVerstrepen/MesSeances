import { test, expect, openPage } from './fixtures'
import { movie, theater } from './data.mjs'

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

import { test, expect, openPage } from './fixtures'
import { movie, theater } from './data.mjs'

for (const privateFeed of [false, true]) {
  const path = privateFeed
    ? '/compte/activite'
    : `/cinema/${theater.slug}?view=activity`
  const endpoint = privateFeed
    ? '/api/v1/account/activity'
    : `/api/v1/theaters/${theater.slug}/activity`
  const signal = privateFeed ? '#account-activity' : '#cinema-activity'

  test(`${privateFeed ? 'account' : 'cinema'} activity restores loaded continuation and scroll on Back and Forward`, async ({
    page,
    request,
  }) => {
    await request.post('/__playwright/scenario', {
      data: {
        enabled: privateFeed,
        state: privateFeed ? 'complete' : 'anonymous',
        theater_ids: [theater.id],
        feed: 'scroll',
        publicFeed: 'scroll',
      },
    })
    const rows = page.locator('main [data-event-id]')
    await openPage(page, `/cinemas?ville=${theater.city_slug}`)
    if (privateFeed) {
      await page.locator('header a[href="/compte"]').click()
      await page
        .getByRole('navigation', { name: 'Rubriques du compte' })
        .getByRole('link', { name: 'Activité', exact: true })
        .click()
    } else {
      await page
        .locator(`main a[href="/cinema/${theater.slug}"]`)
        .first()
        .click()
      await page
        .getByRole('navigation', { name: 'Vue de la programmation' })
        .getByRole('link', { name: 'Activité', exact: true })
        .click()
    }
    await expect(page).toHaveURL(path)
    await expect(rows).toHaveCount(20)
    await page
      .getByRole('button', { name: 'Afficher plus', exact: true })
      .click()
    await expect(rows).toHaveCount(40)
    await expect(page.locator('main [data-activity-status="new"]')).toHaveCount(
      40,
    )
    await page.evaluate(() => document.fonts.ready)
    const rowHeights = await rows.evaluateAll((elements) =>
      elements.map((element) => element.getBoundingClientRect().height),
    )
    const lastMovie = rows
      .last()
      .getByRole('link', { name: movie.title, exact: true })
      .first()
    await lastMovie.scrollIntoViewIfNeeded()
    const saved = await page.evaluate(() => window.scrollY)
    expect(saved).toBeGreaterThan(1000)
    await lastMovie.click()
    await expect(page).toHaveURL(/\/film\/film-playwright/)

    let release!: () => void
    const held = new Promise<void>((resolve) => {
      release = resolve
    })
    await page.route(`**${endpoint}*`, async (route) => {
      await held
      await route.continue()
    })
    try {
      await page.goBack()
      await expect(page).toHaveURL(path)
      await expect(page.locator(signal)).toHaveAttribute('aria-busy', 'true')
    } finally {
      release()
    }
    await expect(rows).toHaveCount(40)
    await expect(page.locator(signal)).toHaveAttribute('aria-busy', 'false')
    await expect(page.locator('main [data-activity-status="old"]')).toHaveCount(
      40,
    )
    // A return visit removes the new badges, but must preserve row geometry
    // so the saved position remains reachable before and after read tracking.
    expect(
      await rows.evaluateAll((elements) =>
        elements.map((element) => element.getBoundingClientRect().height),
      ),
    ).toEqual(rowHeights)
    await expect
      .poll(async () =>
        Math.abs((await page.evaluate(() => window.scrollY)) - saved),
      )
      .toBeLessThanOrEqual(5)

    // A second continuation remains usable after restoring the previous walk.
    await page
      .getByRole('button', { name: 'Afficher plus', exact: true })
      .click()
    await expect(rows).toHaveCount(45)
    await rows.last().scrollIntoViewIfNeeded()
    const forwardSaved = await page.evaluate(() => window.scrollY)
    await page.goBack()
    await expect(page).not.toHaveURL(path)
    await page.goForward()
    await expect(page).toHaveURL(path)
    await expect(rows).toHaveCount(45)
    await expect
      .poll(async () =>
        Math.abs((await page.evaluate(() => window.scrollY)) - forwardSaved),
      )
      .toBeLessThanOrEqual(5)
  })
}

test('a city restores its bottom and query after movie detail, and « Voir plus » stays in place', async ({
  page,
  request,
}) => {
  await request.post('/__playwright/scenario', {
    data: {
      enabled: true,
      state: 'complete',
      scrollCatalog: 'long',
      discovery: 'populated',
    },
  })
  const watched = page.waitForResponse('**/api/v1/account/watched')
  await openPage(page, '/ville/lille?sort=title')
  // The server-rendered list is replaced while the account's watched films
  // load: only interact with the one that stays.
  await watched
  await expect(page.locator('#city-programme')).toHaveAttribute(
    'aria-busy',
    'false',
  )
  const films = page.locator('#city-programme h3 a[href^="/film/"]')
  await expect(films).toHaveCount(40)
  const more = page.getByRole('link', { name: 'Voir plus de films' })
  await more.scrollIntoViewIfNeeded()
  const before = await page.evaluate(() => window.scrollY)
  await more.click()
  await expect(films).toHaveCount(72)
  await expect(more).toHaveCount(0)
  expect(
    Math.abs((await page.evaluate(() => window.scrollY)) - before),
  ).toBeLessThanOrEqual(5)
  const path = '/ville/lille?sort=title&page=2'
  await expect(page).toHaveURL(path)

  const last = page.locator(
    `#city-programme h3 a[href^="/film/film-playwright"]`,
  )
  await last.scrollIntoViewIfNeeded()
  const saved = await page.evaluate(() => window.scrollY)
  expect(saved).toBeGreaterThan(1000)
  await last.click()
  await expect(page).toHaveURL(/\/film\/film-playwright/)
  await page.goBack()
  await expect(page).toHaveURL(path)
  await expect(films).toHaveCount(72)
  await expect(page.locator('#city-programme')).toHaveAttribute(
    'aria-busy',
    'false',
  )
  await expect
    .poll(async () =>
      Math.abs((await page.evaluate(() => window.scrollY)) - saved),
    )
    .toBeLessThanOrEqual(5)
})

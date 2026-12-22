import { test, expect, openPage } from './fixtures'
import {
  alternativeTheater,
  date,
  discoveryCities,
  discoveryMovies,
  discoveryWindow,
  movie,
  secondTheater,
  theater,
} from './data.mjs'

const filmPath = `/film/${movie.slug}?date=${date}`
const cinemaPath = `/cinema/${theater.slug}?date=${date}`
const cityPath = '/ville/lille'
const encoded = (value: string) => encodeURIComponent(value)
const longDate = (value: string) =>
  new Intl.DateTimeFormat('fr-FR', {
    weekday: 'long',
    day: 'numeric',
    month: 'long',
    timeZone: 'Europe/Paris',
  }).format(new Date(`${value}T12:00:00Z`))
const range = `du ${longDate(discoveryWindow.from)} au ${longDate(discoveryWindow.through)}`
const headings = {
  film: `Où voir ce film ${range}`,
  cinema: `Films ${range}`,
  city: 'Cinéma à Lille.',
  alternatives: `Autres cinémas à Lille ${range}`,
}

async function noOverflow(page: import('@playwright/test').Page) {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBeTruthy()
}

async function keyboardFocus(
  page: import('@playwright/test').Page,
  link: import('@playwright/test').Locator,
) {
  await page.keyboard.press('Tab')
  await link.focus()
  await expect(link).toBeFocused()
  const indicator = await link.evaluate((element) => ({
    visible: element.matches(':focus-visible'),
    shadow: getComputedStyle(element).boxShadow,
  }))
  expect(indicator.visible).toBeTruthy()
  // Existing public focus treatment: 2px teal ring with 2px canvas offset.
  expect(indicator.shadow).toContain('rgb(31, 111, 120) 0px 0px 0px 4px')
}

async function localFilmScope(
  page: import('@playwright/test').Page,
  ids: string[],
) {
  await page.addInitScript((selected) => {
    localStorage.setItem(
      'messeances.favoriteTheaterIds.v1',
      JSON.stringify(selected),
    )
  }, ids)
}

async function closedFilmDiscovery(page: import('@playwright/test').Page) {
  const section = page.getByRole('region', { name: headings.film })
  await expect(section.locator('details')).toHaveJSProperty('open', false)
  await expect(section.getByRole('link')).toHaveCount(0)
  await expect(section.getByRole('link', { includeHidden: true })).toHaveCount(
    6,
  )
  await expect(page.locator('#film-discovery-heading')).toHaveCount(1)
  await expect(section.locator('ul')).toHaveCount(1)
  expect(
    await section.evaluate((element) =>
      element.previousElementSibling?.matches('.schedule-section'),
    ),
  ).toBeTruthy()
  return section
}

async function expandedFilmDiscovery(page: import('@playwright/test').Page) {
  const section = page.getByRole('region', { name: headings.film })
  await expect(section.getByRole('link')).toHaveCount(6)
  await expect(section.locator('details')).toHaveCount(0)
  await expect(page.locator('#film-discovery-heading')).toHaveCount(1)
  expect(
    await section.evaluate((element) =>
      element.previousElementSibling?.matches('.schedule-section'),
    ),
  ).toBeTruthy()
  return section
}

test('SSR emits bounded canonical contextual anchors, period labels and scoped counts before hydration', async ({
  request,
}) => {
  for (const [path, heading, anchors, counts] of [
    [
      filmPath,
      headings.film,
      discoveryCities.map((city) => `/ville/${encoded(city.slug)}`),
      ['2 cinémas · 20 séances', '1 cinéma · 4 séances'],
    ],
    [
      cinemaPath,
      headings.cinema,
      [
        ...discoveryMovies.map(
          // The browser adds the cinema once the page is hydrated.
          (entry) => `/film/${encoded(entry.slug)}`,
        ),
        `/cinema/${encoded(alternativeTheater.slug)}`,
      ],
      ['12 séances', '9 séances', '3 films · 8 séances'],
    ],
    [
      cityPath,
      headings.city,
      [
        `/cinema/${theater.slug}`,
        `/cinema/${encoded(alternativeTheater.slug)}`,
      ],
      ['6 films dans 2 cinémas, du ', 'Les 3 cinémas'],
    ],
  ] as const) {
    const response = await request.get(path)
    expect(response.status()).toBe(200)
    // Payload scripts are not HTML evidence: inspect only actual server markup.
    const html = (await response.text())
      .replace(/<script\b[^>]*>[\s\S]*?<\/script>/g, '')
      .replace(/<!--.*?-->/g, '')
    expect(html.replace(/<[^>]+>/g, '')).toContain(heading)
    for (const href of anchors) expect(html).toContain(`href="${href}"`)
    for (const count of counts) expect(html).toContain(count)
    expect(html).not.toContain('merged-film')
  }
})

test('film geography remains server ordered through hydration, preferences, filters and canonical redirects', async ({
  page,
  request,
}, testInfo) => {
  // Different browser time must not recompute serialized discovery dates.
  await page.clock.setFixedTime(new Date('2032-01-01T12:00:00Z'))
  await page.addInitScript(() => {
    localStorage.setItem(
      'messeances.favoriteTheaterIds.v1',
      JSON.stringify(['fixture-second']),
    )
  })
  await openPage(page, `${filmPath}&shared_theaters=fixture-second`)
  const section = await closedFilmDiscovery(page)
  await section.locator('summary').click()
  await expect(section.getByRole('link')).toHaveCount(6)
  for (const [index, city] of discoveryCities.entries()) {
    const link = section.getByRole('link').nth(index)
    await expect(link).toHaveAttribute('href', `/ville/${encoded(city.slug)}`)
    await expect(link).toContainText(city.name)
    await expect(link).toContainText(
      `${city.theater_count} cinéma${city.theater_count > 1 ? 's' : ''} · ${city.showtime_count} séances`,
    )
  }
  await noOverflow(page)
  await keyboardFocus(page, section.getByRole('link').first())
  await page.screenshot({
    path: testInfo.outputPath('film-discovery.png'),
    fullPage: true,
  })
  await section.getByRole('link').first().click()
  await expect(
    page.getByRole('heading', { name: headings.city, exact: true }),
  ).toBeVisible()
  const redirected = await request.get(`/film/merged-film?date=${date}`, {
    maxRedirects: 0,
  })
  expect(redirected.status()).toBe(308)
  expect(redirected.headers().location).toContain(`/film/${movie.slug}`)
  await openPage(page, `${filmPath}&language=VOF&page=2`)
  await (await closedFilmDiscovery(page)).locator('summary').click()
  await expect(
    page.getByRole('region', { name: headings.film }).getByRole('link'),
  ).toHaveCount(6)
})

test('saved film cinemas show sessions first and open nationwide links without fetching', async ({
  page,
}, testInfo) => {
  await localFilmScope(page, [theater.id])
  let scheduleReads = 0
  page.on('request', (request) => {
    if (
      /\/api\/v1\/movies\/[^/]+\/showtimes/.test(
        new URL(request.url()).pathname,
      )
    )
      scheduleReads++
  })
  await openPage(page, filmPath)
  await expect(page.locator('.theater-section')).toHaveCount(1)
  await expect(
    page.locator('.theater-section').getByRole('heading', { level: 3 }),
  ).toContainText(theater.name)
  const section = await closedFilmDiscovery(page)
  await noOverflow(page)
  await page.screenshot({
    path: testInfo.outputPath('film-scoped-closed.png'),
    fullPage: true,
  })
  const beforeOpen = scheduleReads
  await keyboardFocus(page, section.locator('summary'))
  await page.keyboard.press('Enter')
  await expect(section.getByRole('link')).toHaveCount(6)
  await expect(section).toContainText('2 cinémas · 20 séances')
  expect(scheduleReads).toBe(beforeOpen)
  await noOverflow(page)
  await page.screenshot({
    path: testInfo.outputPath('film-scoped-open.png'),
    fullPage: true,
  })
  await section.locator('summary').click()
  await closedFilmDiscovery(page)
  await section.locator('summary').click()
  await keyboardFocus(page, section.getByRole('link').nth(4))
  await section.getByRole('link').nth(4).click()
  await expect(page).toHaveURL(/\/ville\/paris%20%26%20proche$/)
})

test('shared film cinemas restore saved scope with disclosure closed again', async ({
  page,
}) => {
  await localFilmScope(page, [theater.id])
  await openPage(page, `${filmPath}&shared_theaters=${secondTheater.id}`)
  await expect(page.locator('.theater-section')).toHaveCount(1)
  await expect(
    page.locator('.theater-section').getByRole('heading', { level: 3 }),
  ).toContainText(secondTheater.name)
  const section = await closedFilmDiscovery(page)
  await section.locator('summary').click()
  await expect(section.getByRole('link')).toHaveCount(6)
  await page
    .locator('.schedule-section')
    .getByRole('button', { name: 'Utiliser mes cinémas', exact: true })
    .click()
  await expect(page).not.toHaveURL(/shared_theaters/)
  await expect(
    page.locator('.theater-section').getByRole('heading', { level: 3 }),
  ).toContainText(theater.name)
  await closedFilmDiscovery(page)
  await noOverflow(page)
})

test('shared film scope switches to all cinemas with expanded discovery below sessions', async ({
  page,
}) => {
  await localFilmScope(page, [])
  await openPage(page, `${filmPath}&shared_theaters=${secondTheater.id}`)
  const section = await closedFilmDiscovery(page)
  await section.locator('summary').click()
  await page
    .locator('.schedule-section')
    .getByRole('button', { name: 'Utiliser mes cinémas', exact: true })
    .click()
  await expect(page).not.toHaveURL(/shared_theaters/)
  await expandedFilmDiscovery(page)
  await expect(page.locator('.theater-section')).toHaveCount(3)
  await noOverflow(page)
})

test('film empty local programme broadens explicitly without hiding nationwide discovery', async ({
  page,
  request,
}, testInfo) => {
  await request.post('/__playwright/scenario', {
    data: { discovery: 'no-local-programme' },
  })
  await localFilmScope(page, [secondTheater.id])
  await openPage(page, filmPath)
  const broaden = page.getByRole('button', {
    name: 'Rechercher dans toute la France',
    exact: true,
  })
  await expect(broaden).toBeVisible()
  await expect(page.locator('.theater-section')).toHaveCount(0)
  await closedFilmDiscovery(page)
  await broaden.click()
  await expandedFilmDiscovery(page)
  await expect(page.locator('.theater-section')).toHaveCount(2)
  await noOverflow(page)
  await page.screenshot({
    path: testInfo.outputPath('film-broadened.png'),
    fullPage: true,
  })
})

test('scoped film omits both disclosure and links when server discovery is missing', async ({
  page,
  request,
}) => {
  await localFilmScope(page, [theater.id])
  for (const mode of ['empty', 'null-window']) {
    await request.post('/__playwright/scenario', { data: { discovery: mode } })
    await openPage(page, filmPath)
    await expect(page.locator('.schedule-section')).toBeVisible()
    await expect(page.locator('#film-discovery-heading')).toHaveCount(0)
    await expect(page.locator('main details')).toHaveCount(0)
    await noOverflow(page)
  }
})

test('cinema teaser exposes unknown-runtime counts, canonical scoped targets and only same-city alternatives', async ({
  page,
}, testInfo) => {
  await openPage(page, cinemaPath)
  const teaser = page.getByRole('region', { name: headings.cinema })
  await expect(teaser.getByRole('link')).toHaveCount(6)
  await expect(
    teaser
      .getByRole('heading', { level: 3 })
      .filter({ hasNotText: headings.cinema }),
  ).toHaveText(discoveryMovies.map((entry) => entry.title))
  await expect(teaser.getByText('9 séances', { exact: true })).toBeVisible()
  await expect(teaser.getByRole('link').nth(1)).toHaveAttribute(
    'href',
    `/film/${encoded(discoveryMovies[1].slug)}?shared_theaters=${theater.id}`,
  )
  const alternatives = page.getByRole('region', { name: headings.alternatives })
  await expect(alternatives.getByRole('link')).toHaveCount(1)
  await expect(alternatives.getByRole('link')).toHaveAttribute(
    'href',
    `/cinema/${encoded(alternativeTheater.slug)}`,
  )
  await expect(alternatives).toContainText('3 films · 8 séances')
  await expect(alternatives).not.toContainText('Roubaix')
  await noOverflow(page)
  await page.screenshot({
    path: testInfo.outputPath('cinema-discovery.png'),
    fullPage: true,
  })
  await teaser.getByRole('link').nth(1).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(
    discoveryMovies[1].title,
  )
  await expect(page).toHaveURL(/shared_theaters=fixture-cinema/)
  await openPage(page, cinemaPath)
  await page
    .getByRole('region', { name: headings.alternatives })
    .getByRole('link')
    .click()
  await expect(page.getByRole('heading', { level: 1 })).toContainText(
    alternativeTheater.name,
  )
})

test('cinema discovery scrolls one poster row on mobile and tablet, reveals keyboard focus and retains desktop grid', async ({
  page,
}, testInfo) => {
  await openPage(page, cinemaPath)
  const teaser = page.getByRole('region', { name: headings.cinema })
  const list = teaser.getByRole('list')
  const links = list.getByRole('link')
  await expect(links).toHaveCount(6)
  for (const [index, entry] of discoveryMovies.entries()) {
    await expect(links.nth(index)).toHaveAttribute(
      'href',
      `/film/${encoded(entry.slug)}?shared_theaters=${theater.id}`,
    )
  }

  const geometry = () =>
    list.evaluate((element) => {
      const style = getComputedStyle(element)
      return {
        display: style.display,
        columns: style.gridTemplateColumns.split(' ').length,
        snap: style.scrollSnapType,
        width: element.clientWidth,
        scrollWidth: element.scrollWidth,
        tops: Array.from(
          element.children,
          (card) => card.getBoundingClientRect().top,
        ),
        lefts: Array.from(
          element.children,
          (card) => card.getBoundingClientRect().left,
        ),
      }
    })
  const fullyRevealed = (link: import('@playwright/test').Locator) =>
    link.evaluate((link) => {
      const card = link.getBoundingClientRect()
      const row = link.closest('ul')!.getBoundingClientRect()
      return card.left >= row.left && card.right <= row.right
    })

  for (const width of [320, 390, 768, 1023]) {
    await links.last().blur()
    await page.setViewportSize({ width, height: 900 })
    await list.evaluate((element) => element.scrollTo({ left: 0 }))
    await expect
      .poll(() => list.evaluate((element) => element.scrollLeft))
      .toBe(0)
    const row = await geometry()
    expect(row.display).toBe('flex')
    expect(row.snap).toBe('x mandatory')
    expect(row.scrollWidth).toBeGreaterThan(row.width)
    expect(Math.max(...row.tops) - Math.min(...row.tops)).toBeLessThan(1)
    expect(row.lefts[5]).toBeGreaterThan(row.lefts[0] + row.width)
    await noOverflow(page)
    if (width === 390 || width === 768) {
      await teaser.scrollIntoViewIfNeeded()
      await page.screenshot({
        path: testInfo.outputPath(`cinema-carousel-${width}.png`),
        fullPage: true,
      })
    }

    // Native scrolling alone must expose the final card, without clicking it.
    await list.evaluate((element) =>
      element.scrollTo({ left: element.scrollWidth }),
    )
    await expect.poll(() => fullyRevealed(links.last())).toBe(true)
    await expect
      .poll(() => list.evaluate((element) => element.scrollLeft))
      .toBeGreaterThan(0)
    await list.evaluate((element) => element.scrollTo({ left: 0 }))
    await expect
      .poll(() => list.evaluate((element) => element.scrollLeft))
      .toBe(0)

    // Tab follows server order and browser focus scrolls off-screen links into view.
    await links.first().focus()
    for (let index = 1; index < 6; index++) {
      await page.keyboard.press('Tab')
      await expect(links.nth(index)).toBeFocused()
      await expect.poll(() => fullyRevealed(links.nth(index))).toBe(true)
    }
    await expect.poll(() => fullyRevealed(links.last())).toBe(true)
    expect(
      await links.last().evaluate((link) => link.matches(':focus-visible')),
    ).toBe(true)
    expect(
      await links.last().evaluate((link) => getComputedStyle(link).boxShadow),
    ).toContain('rgb(31, 111, 120)')
    await noOverflow(page)
  }

  await page.setViewportSize({ width: 1440, height: 900 })
  const grid = await geometry()
  expect(grid.display).toBe('grid')
  expect(grid.columns).toBe(6)
  expect(grid.snap).toBe('none')
  expect(grid.scrollWidth).toBeLessThanOrEqual(grid.width + 5)
  expect(Math.max(...grid.tops) - Math.min(...grid.tops)).toBeLessThan(1)
  expect(new Set(grid.lefts).size).toBe(6)
  await noOverflow(page)
  await links.last().blur()
  await page.screenshot({
    path: testInfo.outputPath('cinema-carousel-desktop.png'),
    fullPage: true,
  })
  await links.last().click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(
    discoveryMovies[5].title,
  )
  await expect(page).toHaveURL(/shared_theaters=fixture-cinema/)
})

test('a small city lists its films with the sessions of each cinema, then every cinema', async ({
  page,
}, testInfo) => {
  await page.clock.setFixedTime(new Date(`${date}T08:00:00Z`))
  await openPage(page, cityPath)
  await expect(
    page.getByRole('heading', { name: headings.city, level: 1 }),
  ).toBeVisible()
  await expect(
    page
      .getByRole('group', { name: 'Cinémas affichés' })
      .getByRole('button', { name: new RegExp(theater.name) })
      .locator('img'),
  ).toBeVisible()
  // It opens on the week, without the tabs and filters of a dense city.
  const cinemas = page.getByRole('group', { name: 'Cinémas affichés' })
  await expect(page.getByText(/6 films dans 2 cinémas, du /)).toBeVisible()
  await expect(
    page.getByRole('tab', { name: 'Cette semaine' }),
  ).toHaveAttribute('aria-selected', 'true')
  await expect(
    page.getByRole('navigation', { name: 'Films affichés' }),
  ).toHaveCount(0)
  await expect(cinemas).toBeVisible()
  await noOverflow(page)
  await page.screenshot({ path: testInfo.outputPath('city-small-week.png') })

  await page.getByRole('tab').nth(1).click()
  await expect(page).toHaveURL(new RegExp(`${cityPath}\\?date=${date}$`))
  await expect(page.getByText('9 séances dans 2 cinémas.')).toBeVisible()
  const film = page
    .getByRole('listitem')
    .filter({ has: page.getByRole('heading', { name: movie.title }) })
  await expect(film.locator('.city-box')).toHaveCount(2)
  await expect(film.getByRole('heading').getByRole('link')).toHaveAttribute(
    'href',
    new RegExp(`^/film/${movie.slug}\\?shared_theaters=`),
  )
  // Every session box of the page has one size.
  const sizes = await page.locator('.city-box').evaluateAll((boxes) =>
    boxes.map((box) => {
      const { width, height } = box.getBoundingClientRect()
      return `${Math.round(width)}x${Math.round(height)}`
    }),
  )
  expect(new Set(sizes).size).toBe(1)

  // One cinema at a time, without leaving a step in the history.
  await cinemas
    .getByRole('button', { name: new RegExp(alternativeTheater.name) })
    .click()
  await expect(page).toHaveURL(/theaters=fixture-alternative/)
  await expect(page.locator('.city-box')).toHaveCount(3)
  await cinemas.getByRole('button', { name: 'Tous' }).click()
  await expect(page).toHaveURL(new RegExp(`${cityPath}\\?date=${date}$`))
  await expect(page.locator('.city-box')).toHaveCount(9)

  const venues = page.getByRole('region', { name: 'Les 3 cinémas' })
  await expect(venues.getByRole('listitem')).toHaveCount(3)
  await expect(venues.getByRole('listitem').first()).toContainText(
    theater.address,
  )
  const first = venues.getByRole('link').first()
  // The underline starts at the name, not at the space after the logo.
  await expect(first).toHaveCSS('text-decoration-line', 'none')
  await expect(first.getByText(theater.name, { exact: true })).toHaveCSS(
    'text-decoration-line',
    'underline',
  )
  await keyboardFocus(page, first)
  await noOverflow(page)
  await page.screenshot({
    path: testInfo.outputPath('city-discovery.png'),
    fullPage: true,
  })
  await first.click()
  await expect(page.getByRole('heading', { level: 1 })).toContainText(
    theater.name,
  )
})

test('a dense city lists compact rows with tabs, week and filters in its address', async ({
  page,
  request,
}, testInfo) => {
  await page.clock.setFixedTime(new Date(`${date}T08:00:00Z`))
  await request.post('/__playwright/scenario', {
    data: { scrollCatalog: 'long' },
  })
  await openPage(page, cityPath)
  await expect(page.getByText(/72 films dans 1 cinéma, du /)).toBeVisible()
  await expect(
    page.getByRole('tab', { name: 'Cette semaine' }),
  ).toHaveAttribute('aria-selected', 'true')
  const films = page.getByRole('region', { name: 'Films' })
  await expect(films.getByRole('heading', { level: 3 })).toHaveCount(40)
  await noOverflow(page)
  await page.screenshot({ path: testInfo.outputPath('city-dense.png') })

  await page
    .getByRole('navigation', { name: 'Films affichés' })
    .getByRole('link', { name: /^Nouveautés/ })
    .click()
  await expect(page).toHaveURL(/\/ville\/lille\?selection=new$/)
  await expect(page.getByText(/72 nouveautés dans 1 cinéma, du /)).toBeVisible()
  // Any day keeps its date in the address, the first one included.
  await page.getByRole('tab').nth(1).click()
  await expect(page).toHaveURL(/selection=new&date=\d{4}-\d{2}-\d{2}$/)
  await expect(page.getByText('72 nouveautés dans 1 cinéma.')).toBeVisible()
  await noOverflow(page)
  await page.getByRole('tab', { name: 'Cette semaine' }).click()
  await expect(page).toHaveURL(/\/ville\/lille\?selection=new$/)
  await expect(page.getByText(/72 nouveautés dans 1 cinéma, du /)).toBeVisible()
  await openPage(page, `${cityPath}?period=week`)
  await expect(page.getByText(/72 films dans 1 cinéma, du /)).toBeVisible()
})

test('a small city with many films gets the tabs, filters and sort of a dense one', async ({
  page,
  request,
}, testInfo) => {
  await page.clock.setFixedTime(new Date(`${date}T08:00:00Z`))
  await request.post('/__playwright/scenario', { data: { cityWeekMovies: 15 } })
  await openPage(page, cityPath)
  const tabs = page.getByRole('navigation', { name: 'Films affichés' })
  await expect(tabs.getByRole('link')).toHaveCount(2)
  await expect(
    page.getByRole('button', { name: /^Trier : plus de séances/ }),
  ).toBeVisible()
  await expect(
    page.getByRole('group', { name: 'Cinémas affichés' }),
  ).toHaveCount(0)
  await noOverflow(page)

  // A day keeps them, above every session cinema by cinema.
  await page.getByRole('tab').nth(1).click()
  await expect(page.getByText(/: 6 films dans 2 cinémas\.$/)).toBeVisible()
  await expect(tabs).toBeVisible()
  await expect(page.locator('.city-box')).toHaveCount(9)
  await tabs.getByRole('link', { name: /^Nouveautés/ }).click()
  await expect(page).toHaveURL(/selection=new&date=/)
  await expect(page.locator('.city-box')).toHaveCount(9)

  if (testInfo.project.name === 'mobile') {
    await page.getByRole('button', { name: /^Filtres/ }).click()
    const dialog = page.getByRole('dialog', { name: 'Filtres' })
    await dialog
      .getByRole('checkbox', { name: new RegExp(alternativeTheater.name) })
      .check()
    await dialog.getByRole('button', { name: 'Appliquer' }).click()
  } else {
    await page.getByRole('button', { name: 'Cinémas', exact: true }).click()
    await page
      .getByRole('checkbox', { name: new RegExp(alternativeTheater.name) })
      .check()
  }
  await expect(page).toHaveURL(/theaters=fixture-alternative/)
  await expect(page.locator('.city-box')).toHaveCount(3)
})

test('a dense city filters from a bottom sheet on phones', async ({
  page,
  request,
}, testInfo) => {
  test.skip(testInfo.project.name !== 'mobile', 'Wider screens use menus')
  await page.clock.setFixedTime(new Date(`${date}T08:00:00Z`))
  await request.post('/__playwright/scenario', {
    data: { scrollCatalog: 'long' },
  })
  await openPage(page, cityPath)
  const trigger = page.getByRole('button', { name: /^Filtres/ })
  await expect(trigger.locator('svg')).toBeVisible()
  await expect(
    page.getByRole('button', { name: /^Trier : / }).locator('svg'),
  ).toBeVisible()
  await trigger.click()
  const dialog = page.getByRole('dialog', { name: 'Filtres' })
  await expect(
    dialog.getByRole('button', { name: 'Fermer les filtres' }),
  ).toBeFocused()
  const sheet = (await dialog.locator('form').boundingBox())!
  const viewport = page.viewportSize()!
  expect(sheet.width).toBe(viewport.width)
  expect(sheet.y).toBeGreaterThan(0)
  expect(sheet.y + sheet.height).toBe(viewport.height)
  await page.screenshot({ path: testInfo.outputPath('city-filters.png') })

  const version = dialog.getByRole('combobox', { name: 'Version' })
  // Nothing changes behind the sheet before « Appliquer ».
  await version.selectOption('VOSTFR')
  await expect(page).toHaveURL(new RegExp(`${cityPath}$`))
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(trigger).toBeFocused()
  await trigger.click()
  await expect(version).toHaveValue('ALL')
  await version.selectOption('VOSTFR')
  await expect(
    dialog.locator('label').filter({ hasText: theater.name }).locator('img'),
  ).toBeVisible()
  await dialog.getByRole('checkbox', { name: new RegExp(theater.name) }).check()
  await dialog.getByRole('button', { name: 'Appliquer' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(page).toHaveURL(
    new RegExp(`${cityPath}\\?theaters=${theater.id}&language=VOSTFR$`),
  )
  await expect(trigger).toHaveText('Filtres : 2')
  await expect(page.getByText(/36 films dans 1 cinéma, du /)).toBeVisible()

  await trigger.click()
  await dialog.getByRole('button', { name: 'Effacer les filtres' }).click()
  await expect(page).toHaveURL(new RegExp(`${cityPath}$`))
  await page.mouse.click(1, 1)
  await expect(dialog).toHaveCount(0)
  await expect(page.getByText(/72 films dans 1 cinéma, du /)).toBeVisible()
  expect(await page.evaluate(() => document.body.style.overflow)).toBe('')
  await noOverflow(page)
})

test('the former directory of a city moved to its page, with the shared cinemas only', async ({
  request,
}) => {
  const response = await request.get(
    '/ville/lille/cinemas?q=Film&page=2&shared_theaters=fixture-cinema',
    { maxRedirects: 0 },
  )
  expect(response.status()).toBe(301)
  expect(response.headers().location).toBe(
    '/ville/lille?shared_theaters=fixture-cinema',
  )
  expect((await request.get('/ville/inconnue')).status()).toBe(404)
})

for (const mode of ['empty', 'null-window', 'single-cinema']) {
  test(`${mode} preserves main pages without fabricated optional discovery`, async ({
    page,
    request,
  }) => {
    await request.post('/__playwright/scenario', { data: { discovery: mode } })
    const cinemaHtml = (await (await request.get(cinemaPath)).text()).replace(
      /<script\b[^>]*>[\s\S]*?<\/script>/g,
      '',
    )
    expect(cinemaHtml.includes('cinema-discovery-films-heading')).toBe(
      mode === 'single-cinema',
    )
    await openPage(page, cinemaPath)
    await expect(
      page.getByRole('heading', { name: headings.alternatives }),
    ).toHaveCount(0)
    await expect(
      page.getByRole('heading', { name: headings.cinema }),
    ).toHaveCount(mode === 'single-cinema' ? 1 : 0)
    await expect(
      page.getByRole('heading', { name: 'Séances', exact: true }),
    ).toBeVisible()
    await noOverflow(page)
    await openPage(page, cityPath)
    await expect(
      page.getByRole('heading', { name: headings.city }),
    ).toBeVisible()
    await expect(
      page.getByRole('heading', { name: 'Aucune séance trouvée' }),
    ).toHaveCount(mode === 'empty' ? 1 : 0)
    // A single cinema is named under the title instead of listed.
    await expect(
      page.getByRole('region', { name: /^Les \d+ cinémas/ }),
    ).toHaveCount(mode === 'single-cinema' ? 0 : 1)
    await openPage(page, filmPath)
    await expect(
      page.getByRole('heading', { name: headings.film }),
    ).toHaveCount(mode === 'single-cinema' ? 1 : 0)
    await noOverflow(page)
  })
}

test('ended and upcoming film details omit empty geography without dropping detail identity', async ({
  page,
  request,
}) => {
  for (const [slug, title] of [
    ['film-ended', 'Film terminé'],
    ['film-upcoming', 'Film à venir'],
  ]) {
    const response = await request.get(`/film/${slug}`)
    expect(response.status()).toBe(200)
    const html = (await response.text()).replace(
      /<script\b[^>]*>[\s\S]*?<\/script>/g,
      '',
    )
    expect(html).toContain(title)
    expect(html).not.toContain('film-discovery-heading')
    await openPage(page, `/film/${slug}`)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(title)
    await expect(page.locator('#film-discovery-heading')).toHaveCount(0)
  }
})

test('same-entity cinema refresh failure retains discovery; failed entity navigation clears it', async ({
  page,
}) => {
  await openPage(page, cinemaPath)
  await page.route(`**/api/v1/theaters/${theater.slug}/showtimes*`, (route) =>
    route.fulfill({
      status: 503,
      json: { error: { code: 'schedule_unavailable' } },
    }),
  )
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('tab', { name: 'Demain', exact: true }).click()
  await expect(
    page.getByRole('heading', { name: 'Impossible de charger ces séances' }),
  ).toBeVisible()
  await expect(
    page.getByRole('region', { name: headings.cinema }).getByRole('link'),
  ).toHaveCount(6)
  await page.route('**/api/v1/theaters/*/showtimes*', (route) =>
    route.fulfill({
      status: 503,
      json: { error: { code: 'schedule_unavailable' } },
    }),
  )
  await page
    .getByRole('region', { name: headings.alternatives })
    .getByRole('link')
    .click()
  await expect(page.locator('#cinema-discovery-films-heading')).toHaveCount(0)
  await expect(
    page.locator('#cinema-discovery-alternatives-heading'),
  ).toHaveCount(0)
})

test('synthetic sitemap child XML retains URLs, null baselines, observed dates and undated hubs', async ({
  request,
}) => {
  for (const family of ['films', 'cinemas', 'cities']) {
    const response = await request.get(`/sitemaps/${family}.xml`)
    expect(response.status()).toBe(200)
    const xml = await response.text()
    expect(xml).toContain('<urlset')
    expect(xml).toContain('<lastmod>')
    if (family === 'films') {
      expect(xml).toContain('/films/prochainement</loc>\n  </url>')
      expect(xml).toContain('/film/film-100</loc>\n  </url>')
      expect(xml).toContain('/film/film-106</loc>')
      expect(xml).not.toContain('/film/film-107</loc>')
      expect(xml).toContain('/films</loc>\n  </url>')
    } else if (family === 'cinemas')
      expect(xml).toContain('/cinemas</loc>\n  </url>')
  }
})

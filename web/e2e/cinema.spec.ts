import type { Locator, Page } from '@playwright/test'
import {
  test,
  expect,
  openPage,
  openDirectoryFilters,
  closeDirectoryFilters,
} from './fixtures'
import {
  date,
  movie,
  movieSchedule,
  showtimes,
  theater,
  veoTheaters,
  cineodeTheaters,
  cinemovidaTheaters,
  ocineTheaters,
} from './data.mjs'

const path = `/cinema/${theater.slug}?date=${date}`

// The directory search opens a chain on Enter when it is the best suggestion.
async function chooseDirectoryChain(page: Page, query: string) {
  const search = page.getByRole('combobox', { name: /^Ville, code postal/ })
  await search.focus()
  await page.keyboard.type(query)
  await expect(page.getByRole('listbox', { name: 'Suggestions' })).toBeVisible()
  await page.keyboard.press('Enter')
}

test('cinema identity and programme render on the server', async ({
  request,
}) => {
  const response = await request.get(path)
  expect(response.status()).toBe(200)
  const html = await response.text()
  expect(html).toContain(theater.name)
  expect(html).toContain(theater.address)
  expect(html).toContain(movie.title)
  for (const viewport of ['mobile', 'desktop']) {
    expect(html).toMatch(
      new RegExp(`id="cinema-${viewport}-result-layout"[\\s\\S]*?</button>`),
    )
    const selector = html.match(
      new RegExp(`id="cinema-${viewport}-result-layout"[\\s\\S]*?</button>`),
    )![0]
    expect(selector).toContain('Boîtes')
    expect(selector).not.toContain('Lignes')
  }
  expect(html).toContain(
    `/statistiques?period=all&amp;theater=${encodeURIComponent(theater.id)}`,
  )
})

test('film synopsis resets on changed schedule and external menu keeps real keyboard focus and safe destinations', async ({
  page,
  isMobile,
  baseURL,
}) => {
  const tomorrow = new Date(`${date}T12:00:00Z`)
  tomorrow.setUTCDate(tomorrow.getUTCDate() + 1)
  const nextDate = tomorrow.toISOString().slice(0, 10)
  const overview =
    'Un synopsis volontairement long pour vérifier le déploiement du texte et son retour au mode réduit. '.repeat(
      40,
    )
  await page.route('**/api/v1/movies/*/showtimes*', async (route) => {
    const query = new URL(route.request().url()).searchParams
    const payload = movieSchedule('film-playwright', query)
    payload.available_dates = [date, nextDate]
    Object.assign(payload.movie, {
      overview: query.get('date') === nextDate ? 'Résumé court.' : overview,
      tmdb_id: 123,
      imdb_id: 'tt1234567',
      metacritic_id: 'movie/fixture-film',
      senscritique_id: 133869221,
    })
    await route.fulfill({ json: payload })
  })
  await openPage(page, `/cinema/${theater.slug}`)
  // The catalog card and the showtimes title both open the film here.
  await page
    .locator('a[href="/film/film-playwright?shared_theaters=fixture-cinema"]')
    .first()
    .click()
  const synopsis = page.getByRole('button', {
    name: overview.trim(),
    exact: true,
  })
  await expect(synopsis).toHaveAttribute('aria-expanded', 'false')
  await synopsis.press('Enter')
  await expect(synopsis).toHaveAttribute('aria-expanded', 'true')
  await expect(synopsis).toHaveJSProperty(
    'scrollHeight',
    await synopsis.evaluate((el) => el.clientHeight),
  )
  const menuTrigger = page.getByRole('button', {
    name: 'Voir les liens externes de Film Playwright',
  })
  await menuTrigger.press('ArrowDown')
  const menu = page.getByRole('menu', {
    name: 'Liens externes de Film Playwright',
  })
  const links = menu.getByRole('menuitem')
  await expect(links).toHaveCount(6)
  await expect(links.first()).toBeFocused()
  for (const [key, target] of [
    ['ArrowUp', links.last()],
    ['ArrowDown', links.first()],
    ['End', links.last()],
    ['Home', links.first()],
  ] as const) {
    await page.keyboard.press(key)
    await expect(target).toBeFocused()
  }
  for (const link of await links.all()) {
    await expect(link).toHaveAttribute('href', /^https:\/\//)
    await expect(link).toHaveAttribute('target', '_blank')
    await expect(link).toHaveAttribute('rel', 'noopener noreferrer')
    await expect(link).toHaveAccessibleName(/nouvel onglet/)
  }
  await page.keyboard.press('Escape')
  await expect(menu).toBeHidden()
  await expect(menuTrigger).toBeFocused()
  // Structured data belongs to nationwide SSR, not this client-side scoped view.
  const document = await page.request.get('/film/film-playwright')
  expect(document.ok()).toBe(true)
  const schemas = [
    ...(await document.text()).matchAll(
      /<script\b[^>]*type="application\/ld\+json"[^>]*>([\s\S]*?)<\/script>/g,
    ),
  ].map((match) => JSON.parse(match[1]))
  expect(
    schemas
      .flatMap((schema) => schema['@graph'] || [schema])
      .find((schema) => schema['@type'] === 'Movie').url,
  ).toBe(new URL('/film/film-playwright', baseURL).href)
  if (isMobile) await page.locator('#mobile-date-trigger').click()
  const tabs = page.locator('[role="tablist"]:visible').getByRole('tab')
  await tabs.filter({ hasText: 'Demain' }).click()
  await expect(page).toHaveURL(new RegExp(`date=${nextDate}`))
  await expect(
    page.getByRole('button', { name: 'Résumé court.', exact: true }),
  ).toBeDisabled()
  if (isMobile) await expect(page.locator('#mobile-date-panel')).toBeVisible()
  await tabs.filter({ hasText: 'Aujourd’hui' }).click()
  await expect(synopsis).toHaveAttribute('aria-expanded', 'false')
  await expect
    .poll(() => synopsis.evaluate((el) => el.scrollHeight > el.clientHeight))
    .toBe(true)
})

test('estimated end descriptions have unique associations, focus/Escape behavior and never activate booking', async ({
  page,
}) => {
  await page.route('**/api/v1/movies/*/showtimes*', async (route) => {
    const payload = movieSchedule(
      'film-playwright',
      new URL(route.request().url()).searchParams,
    )
    for (const theater of payload.theaters)
      for (const session of theater.showtimes) {
        session.end_time = session.start_time
        session.estimated_end_time = `${date}T15:45:00+02:00`
        session.estimated_end_ads_minutes = 15
        session.booking_url = 'https://www.ugc.fr/reservation'
      }
    await route.fulfill({ json: payload })
  })
  // Home posters open the film on the saved cinemas, client-side.
  await openPage(page, '/')
  await page
    .locator(
      'ul[aria-label="Films à l’affiche"] a[href="/film/film-playwright"]',
    )
    .click()
  await expect(
    page.locator('a[href="https://www.ugc.fr/reservation"]').first(),
  ).toBeVisible()
  const triggers = page.locator('span[tabindex="0"][aria-describedby]:visible')
  await expect(triggers).toHaveCount(3)
  const trigger = triggers.first()
  const id = await trigger.getAttribute('aria-describedby')
  const tooltip = page.locator(`[id="${id}"]`)
  await expect(tooltip).toBeHidden()
  await trigger.focus()
  await expect(tooltip).toBeVisible()
  await expect(tooltip).toContainText(
    /début annoncé à .* \+ 15min de publicités \+ 1h 30min de film/,
  )
  const url = page.url()
  await trigger.click()
  await expect(page).toHaveURL(url)
  expect(page.context().pages()).toHaveLength(1)
  await page.keyboard.press('Escape')
  await expect(tooltip).toBeHidden()
  await expect(trigger).toBeFocused()
  const ids = await page
    .locator('[role="tooltip"]')
    .evaluateAll((nodes) => nodes.map((node) => node.id))
  expect(new Set(ids).size).toBe(ids.length)
})

test('rendered legal pages retain privacy disclosures, credit links and canonical robots policy', async ({
  page,
  baseURL,
}) => {
  for (const [path, title, robots] of [
    ['/confidentialite', 'Confidentialité', 'index,follow'],
    ['/contact', 'Contact', 'index,follow'],
    ['/credits', 'Crédits', 'noindex,follow'],
  ]) {
    await openPage(page, path)
    await expect(
      page.getByRole('heading', { name: title, exact: true, level: 1 }),
    ).toBeVisible()
    await expect(page.locator('meta[name="robots"]')).toHaveAttribute(
      'content',
      robots,
    )
    await expect(page.locator('link[rel="canonical"]')).toHaveAttribute(
      'href',
      new URL(path, baseURL).href,
    )
    const content = page.getByRole('main')
    if (path === '/confidentialite')
      for (const disclosure of [
        /messeances.favoriteTheaterIds.v1/,
        /distincte de celle du compte/,
        /enregistrés sur le serveur et associés à ce compte/,
        /Ce sont des données personnelles/,
        /sélection du compte prévaut sur celle de chaque appareil/,
        /sans remplacer la sélection locale du navigateur/,
        /importés une seule fois dans le compte/,
        /aucun import n’a lieu et le compte attend un enregistrement explicite/,
        /pas d’une synchronisation instantanée entre appareils/,
        /changements non enregistrés doivent être réappliqués/,
        /suppression du compte ne supprime pas la sélection locale/,
        /supprime cette sélection locale, sans supprimer celle du compte/,
        /Jusqu’à leur remplacement ou la suppression du compte dans la base active/,
        /aucune suppression immédiate de ces copies n’est promise/,
        /cette notice n’annonce pas leur activation en production/,
        /efface cette liste et ses tags/,
      ])
        await expect(content).toContainText(disclosure)
    else if (path === '/credits') {
      await expect(content).toContainText(
        /uses the TMDB API but is not endorsed or certified by TMDB/,
      )
      for (const host of [
        'themoviedb.org',
        'infinityvisiontickets.com',
        'ugc.fr',
        'kinepolis.fr',
        'pathe.fr',
        'cgrcinemas.fr',
        'openfreemap.org',
        'openmaptiles.org',
        'openstreetmap.org',
        'cineville.fr',
        'cinewest.fr',
        'grandecran.fr',
        'megarama.fr',
        'mk2.com',
      ])
        await expect(
          content.locator(`a[href*="${host}"]`).first(),
        ).toHaveAttribute('rel', 'noopener noreferrer')
    }
  }
})

async function expectHeaderLayout(
  header: Locator,
  desktop: boolean,
  expectedAddress = theater.address,
) {
  await expect(header.getByText('Programmation', { exact: true })).toHaveCount(
    0,
  )
  await expect(header.getByText(/dates? disponibles?/)).toHaveCount(0)
  const statistics = header.getByRole('link', {
    name: 'Statistiques',
    exact: true,
  })
  await expect(statistics).toHaveCount(1)
  await expect(statistics).toBeVisible()
  await expect(statistics).toHaveAttribute(
    'href',
    `/statistiques?period=all&theater=${encodeURIComponent(theater.id)}`,
  )
  const heroElement = header.locator(':scope > div').first()
  const stripElement = header.locator(':scope > div').last()
  await expect(heroElement.locator('p:visible')).toContainText(
    desktop ? expectedAddress || theater.city : theater.city,
  )
  const hero = await heroElement.boundingBox()
  const button = await statistics.boundingBox()
  const follow = header.getByRole('button', {
    name: /^(Ajouter .+ à|Retirer .+ de) mes cinémas$/,
  })
  const followBox = (await follow.count()) ? await follow.boundingBox() : null
  if (followBox) {
    expect(followBox.width).toBeGreaterThanOrEqual(44)
    expect(followBox.height).toBeGreaterThanOrEqual(44)
    expect(button!.x - followBox.x - followBox.width).toBeCloseTo(8, 0)
  }
  expect(hero).not.toBeNull()
  expect(button).not.toBeNull()
  expect(button!.width).toBeGreaterThanOrEqual(44)
  expect(button!.height).toBeGreaterThanOrEqual(44)
  if (desktop) {
    await expect(stripElement).toBeHidden()
    await statistics.focus()
    await header.page().keyboard.press('Shift+Tab')
    await header.page().keyboard.press('Tab')
    await expect(statistics).toBeFocused()
    expect(
      await statistics.evaluate((link) => getComputedStyle(link).outlineStyle),
    ).toBe('solid')
    const headerBox = await header.boundingBox()
    expect(headerBox!.height).toBeCloseTo(hero!.height + 4, 0)
    expect(hero!.x + hero!.width - button!.x - button!.width).toBeCloseTo(32, 0)
    expect(hero!.y + hero!.height - button!.y - button!.height).toBeCloseTo(
      32,
      0,
    )
    for (const text of [
      heroElement.locator('h1'),
      heroElement.locator('p:visible'),
    ]) {
      const box = await text.boundingBox()
      expect(box!.x + box!.width).toBeLessThanOrEqual(followBox?.x ?? button!.x)
    }
  } else {
    await expect(stripElement).toBeVisible()
    await expect(stripElement.locator('dd')).toContainText(
      expectedAddress || theater.city,
    )
    const strip = await stripElement.boundingBox()
    const address = await stripElement.locator('dd').boundingBox()
    expect(strip!.width).toBeCloseTo(hero!.width, 0)
    expect(strip!.y).toBeCloseTo(hero!.y + hero!.height, 0)
    expect(address!.x + address!.width).toBeLessThanOrEqual(
      followBox?.x ?? button!.x,
    )
    expect(strip!.x + strip!.width - button!.x - button!.width).toBeCloseTo(
      16,
      0,
    )
  }
}

test('cinema boxes default and explicit lines survive date, grouping, tabs and history', async ({
  page,
}, testInfo) => {
  await openPage(page, `${path}&other=keep`)
  const layout = page.getByRole('button', { name: 'Vue Boîtes', exact: true })
  await expect(layout).toBeVisible()
  const sessions = page.getByRole('list', {
    name: `Séances de ${movie.title}`,
    exact: true,
  })
  await expect(sessions).toHaveCSS('display', 'grid')
  await layout.click()
  await expect(
    page.getByRole('menuitemradio', { name: 'Boîtes', exact: true }),
  ).toHaveAttribute('aria-checked', 'true')
  await page.getByRole('menuitemradio', { name: 'Lignes', exact: true }).click()
  await expect(page).toHaveURL(/layout=lines/)
  await expect(
    page.getByRole('button', { name: 'Vue Lignes', exact: true }),
  ).toBeVisible()
  await expect(sessions).not.toHaveCSS('display', 'grid')
  const preserved = () => {
    const query = new URL(page.url()).searchParams
    expect(query.get('layout')).toBe('lines')
    expect(query.get('other')).toBe('keep')
  }
  await page
    .getByRole('button', { name: 'Groupement Par film', exact: true })
    .click()
  await page
    .getByRole('menuitemradio', { name: 'Chronologique', exact: true })
    .click()
  await expect(page).toHaveURL(/grouping=chronological/)
  preserved()
  const nextDate = new Date(`${date}T12:00:00Z`)
  nextDate.setUTCDate(nextDate.getUTCDate() + 1)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('tab', { name: 'Demain', exact: true }).click()
  await expect(page).toHaveURL(
    new RegExp(`date=${nextDate.toISOString().slice(0, 10)}`),
  )
  preserved()
  await page.getByRole('tab', { name: 'Aujourd’hui', exact: true }).click()
  await page.setViewportSize(testInfo.project.use.viewport!)
  await expect(
    page.getByRole('button', { name: 'Vue Lignes', exact: true }),
  ).toBeVisible()
  preserved()
  const navigation = page.getByRole('navigation', {
    name: 'Vue de la programmation',
  })
  for (const tab of ['Films', 'Activité', 'Séances']) {
    await navigation.getByRole('link', { name: tab, exact: true }).click()
    await expect(
      navigation.getByRole('link', { name: tab, exact: true }),
    ).toHaveAttribute('aria-current', 'page')
    preserved()
  }
  await page.getByRole('button', { name: 'Vue Lignes', exact: true }).click()
  await page.getByRole('menuitemradio', { name: 'Boîtes', exact: true }).click()
  await expect(page).not.toHaveURL(/layout=/)
  await expect(layout).toBeVisible()
  await expect(
    page.getByRole('list', {
      name: 'Séances par ordre chronologique',
      exact: true,
    }),
  ).toHaveCSS('display', 'grid')
  expect(new URL(page.url()).searchParams.get('other')).toBe('keep')
  expect(new URL(page.url()).searchParams.get('grouping')).toBe('chronological')
  await page.goBack()
  await expect(
    page.getByRole('button', { name: 'Vue Lignes', exact: true }),
  ).toBeVisible()
  preserved()
  await page.goForward()
  await expect(layout).toBeVisible()
  await expect(page).not.toHaveURL(/layout=/)
})

test('cinema is usable without horizontal overflow', async ({
  page,
}, testInfo) => {
  await openPage(page, path)
  await expect(page.getByRole('heading', { level: 1 })).toContainText(
    theater.name,
  )
  await expect(
    page.getByRole('heading', { name: 'Séances', exact: true }),
  ).toBeVisible()
  const header = page.locator('main > header')
  const hero = header.locator(':scope > div').first()
  await expect(
    header.getByRole('list', { name: 'Technologies du cinéma' }),
  ).toHaveCount(0)
  expect((await hero.boundingBox())!.height).toBeLessThanOrEqual(
    testInfo.project.name === 'mobile' ? 220 : 320,
  )
  await expectHeaderLayout(header, testInfo.project.name === 'desktop')
  await expect(
    page.getByText(movie.title, { exact: true }).first(),
  ).toBeVisible()
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBeTruthy()
  await page.screenshot({
    path: testInfo.outputPath('cinema.png'),
    fullPage: true,
  })
})

for (const imageState of ['photo', 'missing', 'failed']) {
  test(`cinema ${imageState} hero preserves long identity`, async ({
    page,
    request,
  }, testInfo) => {
    await request.post('/__playwright/scenario', {
      data: { enabled: true, state: 'complete' },
    })
    await openPage(page, path)
    const imageLoads = imageState === 'photo'
    const longName =
      'Cinéma des Grandes Salles et des Rencontres Internationales'
    const longAddress = `12 rue des Rencontres ${'QuartierInternational'.repeat(5)}`
    const imageUrl = '/api/v1/theaters/ugc/fixture-cinema/image/1'
    // The browser picks the original or a reduced copy (/800) from srcset.
    await page.route(new RegExp(`${imageUrl}(?:/800)?$`), (route) =>
      imageLoads
        ? route.fulfill({
            contentType: 'image/svg+xml',
            body: '<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="800"><rect width="1200" height="800" fill="#54636e"/></svg>',
          })
        : route.abort(),
    )
    await page.route(
      `**/api/v1/theaters/${theater.slug}/showtimes*`,
      (route) => {
        const payload = showtimes()
        return route.fulfill({
          json: {
            ...payload,
            available_formats: [
              '2D',
              '3D',
              'IMAX',
              'DOLBY',
              'SCREENX',
              'LASER_ULTRA',
              '4DX',
              'ICE',
              'INFINITY_VISION',
              'IMAX',
            ],
            theater: {
              ...payload.theater,
              name: longName,
              address: longAddress,
              image:
                imageState === 'missing'
                  ? null
                  : { url: imageUrl, width: 1200, height: 800 },
            },
          },
        })
      },
    )
    // Tomorrow triggers a client fetch; browser interception cannot mock SSR.
    await page.setViewportSize({ width: 390, height: 844 })
    await page.getByRole('tab', { name: 'Demain', exact: true }).click()
    const header = page.locator('main > header')
    const photo = header.locator('img[fetchpriority="high"]')
    await expect(header.getByRole('heading', { level: 1 })).toContainText(
      longName,
    )
    // Chromium fires no error event for a responsive image whose viewport
    // changes while it loads: let the photo fail before widening the page.
    if (imageState === 'failed') await expect(photo).toHaveCount(0)
    await page.setViewportSize(testInfo.project.use.viewport!)
    const technologies = header.getByRole('list', {
      name: 'Technologies du cinéma',
    })
    await expect(technologies).toBeVisible()
    await expect(technologies.getByRole('listitem')).toHaveCount(8)
    for (const label of [
      '3D',
      'IMAX',
      'Dolby',
      'ScreenX',
      'Laser ULTRA by Kinepolis',
      '4DX',
      'ICE',
      'Infinity Vision',
    ]) {
      await expect(
        technologies.getByTitle(label, { exact: true }),
      ).toBeVisible()
    }
    await expect(technologies.getByText('2D', { exact: true })).toHaveCount(0)
    for (const logo of await technologies.locator('img').all()) {
      await expect(logo).toHaveJSProperty('complete', true)
      expect(
        await logo.evaluate((image) =>
          image instanceof HTMLImageElement ? image.naturalWidth : 0,
        ),
      ).toBeGreaterThan(0)
    }
    const placeholder = header.locator('svg.lucide-clapperboard')
    if (imageLoads) {
      await expect(photo).toBeVisible()
      await expect(placeholder).toHaveCount(0)
      await expect(photo).toHaveJSProperty('complete', true)
      expect(
        await photo.evaluate((image) =>
          image instanceof HTMLImageElement ? image.naturalWidth : 0,
        ),
      ).toBeGreaterThan(0)
    } else {
      await expect(photo).toHaveCount(0)
      await expect(placeholder).toHaveCSS('stroke', 'rgb(39, 39, 42)')
      await expect(placeholder).toHaveCSS('opacity', '0.12')
    }
    await expectHeaderLayout(
      header,
      testInfo.project.name === 'desktop',
      longAddress,
    )
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBeTruthy()
    await page.screenshot({
      path: testInfo.outputPath(`cinema-${imageState}.png`),
      fullPage: true,
    })
  })
}

test('cinema without an address keeps city identity', async ({
  page,
  request,
}, testInfo) => {
  await request.post('/__playwright/scenario', {
    data: { enabled: true, state: 'complete' },
  })
  await openPage(page, path)
  await page.route(`**/api/v1/theaters/${theater.slug}/showtimes*`, (route) => {
    const payload = showtimes()
    return route.fulfill({
      json: { ...payload, theater: { ...payload.theater, address: '' } },
    })
  })
  await page.setViewportSize({ width: 390, height: 844 })
  const updated = page.waitForResponse(
    `**/api/v1/theaters/${theater.slug}/showtimes*`,
  )
  await page.getByRole('tab', { name: 'Demain', exact: true }).click()
  await updated
  await expect(page.locator('main > header dd')).not.toContainText(
    theater.address,
  )
  await page.setViewportSize(testInfo.project.use.viewport!)
  await expectHeaderLayout(
    page.locator('main > header'),
    testInfo.project.name === 'desktop',
    '',
  )
})

test('films tab, search and browser history preserve the programme', async ({
  page,
}) => {
  await openPage(page, path)
  await page
    .getByRole('navigation', { name: 'Vue de la programmation' })
    .getByRole('link', { name: 'Films', exact: true })
    .click()
  await expect(page).toHaveURL(/view=films/)
  await expect(
    page.getByRole('heading', { name: 'Films', exact: true }),
  ).toBeVisible()
  const search = page.getByRole('searchbox', { name: 'Rechercher un film' })
  await search.fill('absent')
  await search.press('Enter')
  await expect(page).toHaveURL(/q=absent/)
  await expect(
    page.getByRole('heading', { name: movie.title, level: 3, exact: true }),
  ).toHaveCount(0)
  await page.goBack()
  await expect(
    page.getByRole('heading', { name: 'Séances', exact: true }),
  ).toBeVisible()
  await page.goForward()
  await expect(page).toHaveURL(/q=absent/)
  await expect(search).toHaveValue('absent')
  await search.fill('')
  await search.press('Enter')
  await expect(page).not.toHaveURL(/q=absent/)
  await expect(
    page
      .getByRole('heading', { name: movie.title, level: 3, exact: true })
      .first(),
  ).toBeVisible()
})

test('missing cinema returns an SSR 404 and useful page', async ({ page }) => {
  const response = await openPage(page, '/cinema/missing')
  expect(response?.status()).toBe(404)
  await expect(
    page.getByRole('heading', { name: 'Cinéma introuvable', exact: true }),
  ).toBeVisible()
})

test('ICE showtime logo loads without duplicate labels or overflow', async ({
  page,
}, info) => {
  await openPage(page, path)
  await page.route(`**/api/v1/theaters/${theater.slug}/showtimes*`, (route) => {
    const payload = showtimes()
    return route.fulfill({
      json: {
        ...payload,
        date: new URL(route.request().url()).searchParams.get('date'),
        showtimes: payload.showtimes.map((showtime) => ({
          ...showtime,
          format: 'ICE',
        })),
      },
    })
  })
  // Trigger a client fetch, reusing the synthetic SSR fixture for page identity.
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('tab', { name: 'Demain', exact: true }).click()
  await page.setViewportSize(info.project.use.viewport!)
  const logo = page.locator('main img[src*="ice_logo_small"]:visible')
  await expect(logo).toHaveCount(1)
  await expect(logo).toHaveAttribute('alt', '')
  await expect(logo).toHaveAttribute('aria-hidden', 'true')
  await expect(logo.locator('..').locator('.sr-only')).toHaveText('ICE')
  await expect(logo).toHaveJSProperty('complete', true)
  expect(
    await logo.evaluate((image: HTMLImageElement) => image.naturalWidth),
  ).toBeGreaterThan(0)
  const box = await logo.boundingBox()
  expect(box!.height).toBeGreaterThanOrEqual(18)
  expect(box!.width / box!.height).toBeCloseTo(
    await logo.evaluate(
      (image: HTMLImageElement) => image.naturalWidth / image.naturalHeight,
    ),
    2,
  )
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true)
  await page.screenshot({
    path: info.outputPath('ice-showtime.png'),
    fullPage: true,
  })
})

test('ICE planning filter preserves selected inversion and canonical value', async ({
  page,
}, info) => {
  await page.route('**/api/v1/timeline?**', (route) =>
    route.fulfill({
      json: {
        date,
        timezone: 'Europe/Paris',
        window_start_time: `${date}T06:00:00+02:00`,
        window_end_time: `${date}T23:59:00+02:00`,
        theaters: [],
      },
    }),
  )
  await openPage(page, '/planning')
  const settings = page.getByRole('button', {
    name: 'Modifier les paramètres du planning',
  })
  await settings.click()
  const button = page.getByRole('button', { name: 'ICE', exact: true })
  const logo = button.locator('img')
  await expect(button).toHaveCount(1)
  await expect(button).toHaveAttribute('aria-pressed', 'false')
  await expect(logo).toHaveAttribute('src', /ice_logo_small/)
  await expect(logo).toHaveAttribute('alt', '')
  await expect(logo).toHaveAttribute('aria-hidden', 'true')
  await expect(logo).toHaveJSProperty('complete', true)
  expect(
    await logo.evaluate((image: HTMLImageElement) => image.naturalWidth),
  ).toBeGreaterThan(0)
  await expect(logo).not.toHaveClass(/invert/)
  await button.scrollIntoViewIfNeeded()
  await button.screenshot({ path: info.outputPath('ice-filter-default.png') })
  await button.click()
  await expect(button).toHaveAttribute('aria-pressed', 'true')
  await expect(logo).toHaveClass(/brightness-0 invert/)
  expect(await logo.evaluate((image) => getComputedStyle(image).filter)).toBe(
    'brightness(0) invert(1)',
  )
  const box = await logo.boundingBox()
  expect(box!.height).toBeCloseTo(24, 0)
  expect(box!.width / box!.height).toBeCloseTo(
    await logo.evaluate(
      (image: HTMLImageElement) => image.naturalWidth / image.naturalHeight,
    ),
    2,
  )
  await button.screenshot({ path: info.outputPath('ice-filter-selected.png') })
  await page
    .getByRole('button', { name: 'Afficher le planning', exact: true })
    .click()
  await expect(page).toHaveURL(/format=ICE/)
  await settings.click()
  await page
    .getByRole('button', { name: 'Tous les formats', exact: true })
    .click()
  await expect(button).toHaveAttribute('aria-pressed', 'false')
  await expect(logo).not.toHaveClass(/invert/)
  await page
    .getByRole('button', { name: 'Afficher le planning', exact: true })
    .click()
  await expect(page).not.toHaveURL(/format=ICE/)
})

test('ICE technology credit uses supplied display logo and official attribution', async ({
  page,
}, info) => {
  await openPage(page, '/credits')
  const credit = page.locator('section[aria-labelledby="credit-ICE"]')
  const link = credit.getByRole('link', {
    name: 'Site officiel ICE, ouverture dans un nouvel onglet',
    exact: true,
  })
  await expect(link).toHaveAttribute('href', 'https://www.icetheaters.com/')
  await expect(link).toHaveAttribute('target', '_blank')
  await expect(link).toHaveAttribute('rel', 'noopener noreferrer')
  const logo = link.locator('img')
  await expect(logo).toHaveAttribute('src', /ice_logo_large/)
  await expect(logo).toHaveAttribute('alt', '')
  await expect(logo).toHaveAttribute('aria-hidden', 'true')
  await expect(logo).toHaveJSProperty('complete', true)
  expect(
    await logo.evaluate((image: HTMLImageElement) => image.naturalWidth),
  ).toBeGreaterThan(0)
  const box = await logo.boundingBox()
  expect(box!.height).toBeCloseTo(64, 0)
  expect(box!.width / box!.height).toBeCloseTo(
    await logo.evaluate(
      (image: HTMLImageElement) => image.naturalWidth / image.naturalHeight,
    ),
    2,
  )
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true)
  await credit.screenshot({ path: info.outputPath('ice-credit.png') })
})

test('Ciné-Movida SSR and hydrated programme preserve source ends, premium rooms, booking and square logo', async ({
  page,
  request,
}, info) => {
  await request.post('/__playwright/scenario', { data: { cinemovida: true } })
  const url = `/cinema/${cinemovidaTheaters[0].slug}?date=${date}`
  const response = await request.get(url)
  expect(response.status()).toBe(200)
  const html = await response.text()
  for (const value of [
    'cinemovida_logo',
    'Perpignan - Castillet',
    'PREMIUM MX4D',
    'PREMIUM ICE',
    'VOSTFR',
    'VFSTF',
    '15:07',
    'Fin estimée',
  ])
    expect(html).toContain(value)
  expect(html).not.toContain('href="https://relay.mvtx.us/')
  await openPage(page, url)
  const logo = page.locator('main > header img[src*="cinemovida_logo"]')
  await expect(logo).toHaveAttribute('alt', 'Ciné-Movida')
  await expect(logo).toHaveJSProperty('complete', true)
  expect(
    await logo.evaluate(
      (image: HTMLImageElement) => image.naturalWidth / image.naturalHeight,
    ),
  ).toBe(1)
  await expect(logo).toHaveCSS('object-fit', 'contain')
  const logoBox = (await logo.boundingBox())!
  const frameBox = (await logo.locator('..').boundingBox())!
  expect(logoBox.width / logoBox.height).toBeCloseTo(1, 2)
  expect(logoBox.height).toBeGreaterThanOrEqual(60)
  expect(logoBox.y).toBeGreaterThanOrEqual(frameBox.y)
  expect(logoBox.y + logoBox.height).toBeLessThanOrEqual(
    frameBox.y + frameBox.height,
  )
  async function checkProgramme() {
    const links = page.locator('main a[data-showtime-id]')
    await expect(links).toHaveCount(2)
    for (const link of await links.all()) {
      await expect(link).toHaveAttribute(
        'href',
        /^https:\/\/achat\.cinema-castillet\.com\/reserver\/r\/12[34]$/,
      )
      await expect(link).toHaveAttribute('target', '_blank')
      await expect(link).toHaveAttribute('rel', 'noopener noreferrer')
      await expect(link).toHaveAttribute(
        'aria-label',
        /voir les détails de la séance$/,
      )
    }
    await expect(links.first()).toContainText('15h07')
    await expect(links.first()).not.toContainText('Fin estimée')
    await expect(links.first()).toContainText('PREMIUM MX4D')
    await expect(links.first()).toContainText('4DX')
    await expect(links.nth(1)).toContainText('PREMIUM ICE')
    await expect(links.nth(1)).toContainText('2D')
    await expect(links.nth(1)).toContainText('VFSTF')
    const disabled = page.locator('main button[data-showtime-id]')
    await expect(disabled).toHaveCount(1)
    await expect(disabled).not.toHaveAttribute('href')
    await expect(disabled).toContainText('Réservation indisponible')
    await expect(disabled).not.toContainText(/fin|0 min/i)
    await expect(
      page.locator('main [data-movie-slug="cinemovida-film-c123"] header'),
    ).not.toContainText(/\b0\s*min/)
    const estimate = page
      .locator('main [tabindex="0"][aria-describedby]')
      .filter({ hasText: 'Fin estimée' })
    await expect(estimate).toHaveCount(1)
    await estimate.focus()
    await expect(page.getByRole('tooltip')).toContainText('1h 40min de film')
    await page.keyboard.press('Escape')
    await expect(page.getByRole('tooltip')).toBeHidden()
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true)
  }
  await checkProgramme()
  await page.screenshot({
    path: info.outputPath('cinemovida-cinema.png'),
    fullPage: true,
  })
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('tab', { name: 'Demain', exact: true }).click()
  await expect(page).not.toHaveURL(new RegExp(`date=${date}`))
  await page.setViewportSize(info.project.use.viewport!)
  await checkProgramme()
})

test('Ciné-Movida film SSR and hydration retain canonical/estimated ends and unknown metadata', async ({
  page,
  request,
}, info) => {
  await request.post('/__playwright/scenario', { data: { cinemovida: true } })
  for (const film of ['269068', 'c123']) {
    const url = `/film/cinemovida-film-${film}?date=${date}`
    const response = await request.get(url)
    expect(response.status()).toBe(200)
    const html = await response.text()
    expect(html).toContain('cinemovida_logo')
    expect(html).not.toMatch(/>\s*0\s*min/)
    await openPage(page, url)
    if (film === '269068') {
      await expect(page.locator('main')).toContainText('15h07')
      await expect(page.locator('main')).toContainText('Fin estimée')
      const booking = page.getByRole('link', {
        name: /^Séance de .*réserver, voir les détails de la séance$/,
      })
      await expect(booking).toHaveCount(2)
      await expect(booking.first()).toHaveAttribute(
        'href',
        'https://achat.cinema-castillet.com/reserver/r/123',
      )
      await expect(booking.first()).toHaveAccessibleName(
        /Perpignan - Castillet.*réserver, voir les détails de la séance$/,
      )
      await booking.first().focus()
      await expect(booking.first()).toBeFocused()
    } else {
      await expect(page.locator('main a[href*="/reserver/"]')).toHaveCount(0)
      await expect(page.locator('main')).toContainText(
        'Réservation indisponible',
      )
      await expect(page.locator('main')).not.toContainText(/Fin estimée|0 min/)
    }
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true)
    await page.screenshot({
      path: info.outputPath(`cinemovida-film-${film}.png`),
      fullPage: true,
    })
  }
})

test('Ciné-Movida directory chain/theater persistence, empty venue and credit stay accessible', async ({
  page,
  request,
}, info) => {
  await request.post('/__playwright/scenario', { data: { cinemovida: true } })
  await openPage(page, '/cinemas')
  await chooseDirectoryChain(page, 'Ciné-Movida')
  await expect(page).toHaveURL(/chains=cinemovida/)
  await expect(
    (await openDirectoryFilters(page))
      .getByRole('group', { name: 'Enseigne', exact: true })
      .getByRole('button', { name: /^Ciné-Movida/ }),
  ).toHaveAttribute('aria-pressed', 'true')
  await closeDirectoryFilters(page)
  await page.reload()
  await expect(page).toHaveURL(/chains=cinemovida/)
  const selected = page
    .getByRole('button', { name: /^Ajouter Perpignan - Castillet à mes/ })
    .first()
  await expect(selected).toBeEnabled()
  await selected.focus()
  await page.keyboard.press('Space')
  await expect(
    page.getByRole('button', { name: /^Retirer Perpignan - Castillet de mes/ }),
  ).toHaveAttribute('aria-pressed', 'true')
  await page.reload()
  await expect(
    page
      .getByRole('button', { name: /^Retirer Perpignan - Castillet de mes/ })
      .first(),
  ).toHaveAttribute('aria-pressed', 'true')
  const empty = cinemovidaTheaters[3]
  await openPage(page, `/cinema/${empty.slug}?date=${date}`)
  // The heading drops the "Moissac - " prefix that repeats the venue's city.
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Concorde')
  await expect(page.locator('main')).toContainText(empty.city)
  await expect(
    page.getByRole('heading', {
      name: 'Aucune séance à cette date',
      exact: true,
    }),
  ).toBeVisible()
  await expect(page.locator('main a[data-showtime-id]')).toHaveCount(0)
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true)
  await page.screenshot({
    path: info.outputPath('cinemovida-empty.png'),
    fullPage: true,
  })
  await openPage(page, '/credits')
  const credit = page.getByRole('link', {
    name: 'Site officiel Ciné-Movida, ouverture dans un nouvel onglet',
    exact: true,
  })
  await expect(credit).toHaveAttribute('href', 'https://www.cine-movida.com/')
  await expect(credit).toHaveAttribute('target', '_blank')
  await expect(credit).toHaveAttribute('rel', 'noopener noreferrer')
  await expect(credit.locator('img')).toHaveAttribute('aria-hidden', 'true')
})

test('Ciné-Movida search selection and selected-only shared URL survive reload', async ({
  page,
  request,
}) => {
  await request.post('/__playwright/scenario', { data: { cinemovida: true } })
  await openPage(
    page,
    `/recherche?theaters=cinemovida-P0176&date=${date}&start_after=12:00&finish_before=23:00`,
  )
  const add = page.getByRole('button', {
    name: /^Ajouter la séance de Programme Ciné-Movida/,
  })
  await expect(add).toHaveCount(2)
  await add.first().click()
  await expect(page).toHaveURL(/selected=dP0176-/)
  const shared = new URL(page.url())
  shared.searchParams.set('selected_only', '1')
  await openPage(page, shared.pathname + shared.search)
  await expect(
    page.getByRole('button', {
      name: /^Retirer la séance de Programme Ciné-Movida/,
    }),
  ).toHaveCount(1)
  await expect(
    page.getByRole('button', { name: /^Ajouter la séance/ }),
  ).toHaveCount(0)
  await page.reload()
  await expect(
    page.getByRole('button', {
      name: /^Retirer la séance de Programme Ciné-Movida/,
    }),
  ).toHaveCount(1)
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true)
})

for (const venue of ocineTheaters) {
  test(`Ociné ${venue.id} SSR and hydrated programme preserve session checkout and source versus estimated ends`, async ({
    page,
    request,
  }, info) => {
    await request.post('/__playwright/scenario', { data: { ocine: true } })
    const url = `/cinema/${venue.slug}?date=${date}`
    const response = await request.get(url)
    expect(response.status()).toBe(200)
    const html = await response.text()
    expect(html).toContain(venue.name)
    expect(html).toContain('ocine_logo')
    expect(html).toContain('VOSTFR')
    expect(html).toContain('Salle 4')
    expect(html).toContain(`/reserver/F631242/`)
    await openPage(page, url)
    const logo = page.locator('main > header img[src*="ocine_logo"]')
    await expect(logo).toHaveAttribute('alt', '')
    await expect(logo).toHaveAttribute('aria-hidden', 'true')
    await expect(logo).toHaveJSProperty('complete', true)
    await expect(logo).toHaveCSS('object-fit', 'contain')
    expect(
      await logo.evaluate(
        (image: HTMLImageElement) => image.naturalWidth / image.naturalHeight,
      ),
    ).toBeCloseTo(369 / 261, 2)
    const bounds = (await logo.boundingBox())!
    const frame = (await logo.locator('..').boundingBox())!
    expect(bounds.x).toBeGreaterThanOrEqual(frame.x)
    expect(bounds.y).toBeGreaterThanOrEqual(frame.y)
    expect(bounds.x + bounds.width).toBeLessThanOrEqual(frame.x + frame.width)
    expect(bounds.y + bounds.height).toBeLessThanOrEqual(frame.y + frame.height)
    async function checkProgramme() {
      const links = page.locator('main a[data-showtime-id]')
      await expect(links).toHaveCount(3)
      for (const link of await links.all()) {
        const id = (await link.getAttribute('data-showtime-id'))!
        const identity = /^ocine-showing-(309|310|461)-(.+)-(\d+)-(\d+)$/.exec(
          id,
        )!
        const film = identity[2] === 'atelier-local' ? '636416' : identity[2]
        await expect(link).toHaveAttribute(
          'href',
          new RegExp(
            `^https://www\\.ocine\\.fr/${venue.sourceSlug}/reserver/F${film}/D${identity[3]}/(VF|VO)/${identity[4]}/$`,
          ),
        )
        await expect(link).toHaveAttribute('target', '_blank')
        await expect(link).toHaveAttribute('rel', 'noopener noreferrer')
        await expect(link).toHaveAttribute(
          'aria-label',
          /voir les détails de la séance$/,
        )
      }
      const canonical = links.filter({ hasText: '14h00' })
      await expect(canonical).toContainText('15h45')
      await expect(canonical).toContainText('VOSTFR')
      await expect(canonical).not.toContainText('Fin estimée')
      const vf = links.filter({ hasText: '16h00' })
      await expect(vf).toContainText('VF')
      await expect(vf).toContainText('3D')
      const estimate = page
        .locator('main [tabindex="0"][aria-describedby]')
        .filter({ hasText: 'Fin estimée' })
      await expect(estimate).toHaveCount(1)
      await estimate.focus()
      await expect(page.getByRole('tooltip')).toContainText('1h 40min de film')
      await page.keyboard.press('Escape')
      await expect(page.getByRole('tooltip')).toBeHidden()
      const unknown = links.filter({ hasText: '18h00' })
      await expect(unknown).not.toContainText(/fin|0 min/i)
      const past = page.locator('main [data-showtime-id$="-past"]')
      await expect(past).toHaveCount(1)
      await expect(past).toHaveAttribute(
        'aria-label',
        /réservation indisponible, voir les détails de la séance$/,
      )
      await expect(past).not.toHaveAttribute('href')
      await expect(past).toContainText('Réservation indisponible')
      await expect(past).not.toContainText(/VF|VO|Muet|Salle|fin|0 min/i)
      await expect(
        page.locator(
          'main [data-movie-slug="ocine-film-atelier-local"] header',
        ),
      ).not.toContainText(/\b0\s*min/i)
      if (venue.id === 'ocine-461')
        await expect(page.locator('main > header')).not.toContainText(
          /59000|rue du cinéma/,
        )
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBe(true)
    }
    await checkProgramme()
    await page.screenshot({
      path: info.outputPath(`${venue.id}-cinema.png`),
      fullPage: true,
    })
    await page.setViewportSize({ width: 390, height: 844 })
    await page.getByRole('tab', { name: 'Demain', exact: true }).click()
    await expect(page).not.toHaveURL(new RegExp(`date=${date}`))
    await page.setViewportSize(info.project.use.viewport!)
    await checkProgramme()
  })
}

test('Ociné film SSR and hydrated mixed-language programme preserve all cinemas and missing metadata', async ({
  page,
  request,
}, info) => {
  await request.post('/__playwright/scenario', { data: { ocine: true } })
  for (const film of ['631242', 'atelier-local']) {
    const url = `/film/ocine-film-${film}?date=${date}`
    const response = await request.get(url)
    expect(response.status()).toBe(200)
    const html = await response.text()
    for (const venue of ocineTheaters) expect(html).toContain(venue.name)
    expect(html).toContain('ocine_logo')
    await openPage(page, url)
    const links = page.locator('main a[href^="https://www.ocine.fr/"]')
    await expect(links).toHaveCount(film === '631242' ? 6 : 3)
    const unavailable = page.locator(
      'main button[aria-controls="showtime-inspector"]',
    )
    await expect(unavailable).toHaveCount(film === '631242' ? 0 : 3)
    if (film === 'atelier-local') {
      await expect(page.locator('main')).not.toContainText(/\b0\s*min|Muet/)
      for (const past of await unavailable.all()) {
        await expect(past).not.toContainText(/VF|VO|Salle|fin/i)
        await expect(past).not.toHaveAttribute('href')
      }
    } else {
      await expect(page.locator('main')).toContainText('VOSTFR')
      await expect(page.locator('main')).toContainText('VF')
      await expect(page.locator('main')).toContainText('15h45')
      await expect(page.locator('main')).toContainText('17h55')
    }
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true)
    await page.screenshot({
      path: info.outputPath(`ocine-film-${film}.png`),
      fullPage: true,
    })
  }
})

test('Ociné directory chain keyboard selection, URL reload and official credit remain accessible', async ({
  page,
  request,
}, info) => {
  await request.post('/__playwright/scenario', { data: { ocine: true } })
  await openPage(page, '/cinemas')
  await chooseDirectoryChain(page, 'Ociné')
  await expect(page).toHaveURL(/chains=ocine/)
  for (const venue of ocineTheaters)
    await expect(
      page.getByRole('link', { name: new RegExp(venue.name) }).first(),
    ).toBeVisible()
  await page.reload()
  await expect(page).toHaveURL(/chains=ocine/)
  await expect(
    page.getByRole('link', { name: /Cinéma Playwright/ }),
  ).toHaveCount(0)
  await page.screenshot({
    path: info.outputPath('ocine-directory.png'),
    fullPage: true,
  })
  await openPage(page, '/credits')
  const credit = page.getByRole('link', {
    name: 'Site officiel Ociné, ouverture dans un nouvel onglet',
    exact: true,
  })
  await expect(credit).toHaveAttribute('href', 'https://www.ocine.fr')
  await expect(credit).toHaveAttribute('target', '_blank')
  await expect(credit).toHaveAttribute('rel', 'noopener noreferrer')
  await expect(credit.locator('img')).toHaveAttribute('aria-hidden', 'true')
  await expect(credit.locator('img')).toHaveAttribute('src', /ocine_logo/)
})

test('Ociné search selection and selected-only shared URL round-trip composite session identity', async ({
  page,
  request,
}) => {
  await request.post('/__playwright/scenario', { data: { ocine: true } })
  await openPage(
    page,
    `/recherche?theaters=ocine-309&date=${date}&start_after=12:00&finish_before=23:00`,
  )
  const add = page.getByRole('button', {
    name: /^Ajouter la séance de Programme Ociné/,
  })
  await expect(add).toHaveCount(2)
  await add.first().click()
  await expect(page).toHaveURL(/selected=q309-631242-/)
  const shared = new URL(page.url())
  shared.searchParams.set('selected_only', '1')
  await openPage(page, shared.pathname + shared.search)
  await expect(
    page.getByRole('button', { name: /^Retirer la séance de Programme Ociné/ }),
  ).toHaveCount(1)
  await expect(
    page.getByRole('button', { name: /^Ajouter la séance/ }),
  ).toHaveCount(0)
  await page.reload()
  await expect(
    page.getByRole('button', { name: /^Retirer la séance de Programme Ociné/ }),
  ).toHaveCount(1)
})

test('Cinéode SSR and hydrated cinema programme preserve website links, missing metadata and estimated ends', async ({
  page,
  request,
}, info) => {
  await request.post('/__playwright/scenario', { data: { cineode: true } })
  const venue = cineodeTheaters[0]
  const url = `/cinema/${venue.slug}?date=${date}`
  const response = await request.get(url)
  expect(response.status()).toBe(200)
  const html = await response.text()
  expect(html).toContain(venue.name)
  expect(html).toContain('cineode_logo')
  expect(html).toContain('L&#39;été')
  expect(html).toContain('VOSTFR')
  expect(html).toMatch(
    /aria-label="Séance de [^"]*, Site du cinéma Cinéode, voir les détails de la séance"/,
  )
  expect(html).not.toMatch(/>\s*Site du cinéma Cinéode\s*</)
  expect(html).not.toContain('href="https://www.cineode.fr/la-grange/seances/"')
  await openPage(page, url)
  const logo = page.locator('main > header img[src*="cineode_logo"]')
  await expect(logo).toHaveAttribute('alt', 'Cinéode')
  await expect(logo).toHaveJSProperty('complete', true)
  expect(
    await logo.evaluate(
      (image: HTMLImageElement) => image.naturalWidth / image.naturalHeight,
    ),
  ).toBeCloseTo(310 / 139, 2)
  await expect(logo).toHaveCSS('object-fit', 'contain')
  async function checkProgramme() {
    const links = page.locator('main a[data-showtime-id]')
    await expect(links).toHaveCount(2)
    for (const link of await links.all()) {
      await expect(link).toHaveAttribute(
        'href',
        'https://www.cineode.fr/le-don-camillo/seances/',
      )
      await expect(link).toHaveAttribute(
        'aria-label',
        /^Séance de .*, Site du cinéma Cinéode, voir les détails de la séance$/,
      )
      await expect(link).toHaveAccessibleName(
        /^Séance de .*, Site du cinéma Cinéode, voir les détails de la séance$/,
      )
      await expect(link).not.toContainText(/Site du cinéma|Réserver/)
      await expect(link).toHaveAttribute('target', '_blank')
      await expect(link).toHaveAttribute('rel', 'noopener noreferrer')
    }
    const disabled = page.locator('main button[data-showtime-id]')
    await expect(disabled).toHaveCount(1)
    await expect(disabled).not.toHaveAttribute('href')
    await expect(disabled).toContainText('Réservation indisponible')
    const unknown = page.locator('main [data-showtime-id*="atelier-local"]')
    await expect(unknown).toContainText('VOSTFR')
    await expect(unknown).not.toContainText(/fin|Salle|0 min/i)
    await expect(
      page.locator(
        'main [data-movie-slug="cineode-film-atelier-local"] header',
      ),
    ).not.toContainText(/\b0\s*min/i)
    await expect(page.locator('main').getByText(/^Salle(?:\s|$)/)).toHaveCount(
      0,
    )
    const estimate = page
      .locator('main [tabindex="0"][aria-describedby]')
      .filter({ hasText: 'Fin estimée' })
    await expect(estimate).toHaveCount(1)
    await estimate.focus()
    await expect(estimate).toBeFocused()
    await expect(page.getByRole('tooltip')).toContainText('Fin estimée')
    await expect(page.getByRole('tooltip')).toContainText('1h 40min de film')
    await page.keyboard.press('Escape')
    await expect(page.getByRole('tooltip')).toBeHidden()
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true)
  }
  await checkProgramme()
  await page.screenshot({
    path: info.outputPath('cineode-cinema.png'),
    fullPage: true,
  })
  // Same owned synthetic transport serves SSR and dated client fetches.
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('tab', { name: 'Demain', exact: true }).click()
  await expect(page).not.toHaveURL(new RegExp(`date=${date}`))
  await page.setViewportSize(info.project.use.viewport!)
  await checkProgramme()
})

test('Cinéode film SSR and hydrated programme keep local IDs, unknown metadata and safe website labeling', async ({
  page,
  request,
}, info) => {
  await request.post('/__playwright/scenario', { data: { cineode: true } })
  const url = `/film/cineode-film-atelier-local?date=${date}`
  const response = await request.get(url)
  expect(response.status()).toBe(200)
  const html = await response.text()
  expect(html).toContain('Le Don Camillo')
  expect(html).toContain('cineode_logo')
  expect(html).toContain('VOSTFR')
  expect(html).not.toMatch(/>0\s*min/)
  await openPage(page, url)
  const website = page.getByRole('link', {
    name: /^Séance de .*, Site du cinéma Cinéode, voir les détails de la séance$/,
  })
  await expect(website).toHaveCount(1)
  await expect(website).toHaveAttribute(
    'href',
    'https://www.cineode.fr/le-don-camillo/seances/',
  )
  await expect(website).toContainText('Site du cinéma Cinéode')
  await expect(website).not.toContainText(/fin|Salle/i)
  await website.focus()
  await expect(website).toBeFocused()
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true)
  await page.screenshot({
    path: info.outputPath('cineode-film.png'),
    fullPage: true,
  })
})

test('Cinéode directory keyboard selection, URL state, empty programme and official credit remain accessible', async ({
  page,
  request,
}, info) => {
  await request.post('/__playwright/scenario', { data: { cineode: true } })
  await openPage(page, '/cinemas')
  await chooseDirectoryChain(page, 'Cinéode')
  await expect(page).toHaveURL(/chains=cineode/)
  const empty = cineodeTheaters[1]
  await expect(
    page.getByRole('link', { name: new RegExp(empty.name) }).first(),
  ).toBeVisible()
  await page.reload()
  await expect(page).toHaveURL(/chains=cineode/)
  await openPage(page, `/cinema/${empty.slug}?date=${date}`)
  await expect(page.locator('main')).toContainText(empty.name)
  await expect(
    page.getByRole('heading', {
      name: 'Aucune séance à cette date',
      exact: true,
    }),
  ).toBeVisible()
  await expect(page.locator('main a[data-showtime-id]')).toHaveCount(0)
  await expect(page.locator('main')).not.toContainText('02300')
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true)
  await page.screenshot({
    path: info.outputPath('cineode-empty.png'),
    fullPage: true,
  })
  await openPage(page, '/credits')
  const credit = page.getByRole('link', {
    name: 'Site officiel Cinéode, ouverture dans un nouvel onglet',
    exact: true,
  })
  await expect(credit).toHaveAttribute('href', 'https://www.cineode.fr/')
  await expect(credit).toHaveAttribute('target', '_blank')
  await expect(credit).toHaveAttribute('rel', 'noopener noreferrer')
  await expect(credit.locator('img')).toHaveAttribute('aria-hidden', 'true')
  await expect(credit.locator('img')).toHaveAttribute('src', /cineode_logo/)
})

for (const venue of veoTheaters) {
  test(`Véo ${venue.id} SSR and hydrated reservations preserve missing metadata and safe links`, async ({
    page,
    request,
  }, info) => {
    await request.post('/__playwright/scenario', { data: { veo: true } })
    const url = `/cinema/${venue.slug}?date=${date}`
    const response = await request.get(url)
    expect(response.status()).toBe(200)
    const html = await response.text()
    expect(html).toContain(venue.name)
    expect(html).toContain('veocinema_logo')
    expect(html).toContain('Événement Véo')
    expect(html).toContain('VOSTFR')
    expect(html).not.toMatch(/>\s*Site du cinéma Véo\s*</)
    expect(html).not.toContain('href="https://achat.veocinemas.fr.evil.test')
    expect(html).toContain(
      venue.id === 'veo-EMS1361'
        ? 'href="https://castelginest.miracinemas.fr/#showsession?id=emsx136100000001"'
        : 'href="https://achat.veocinemas.fr/muret-veo/r/19"',
    )
    await openPage(page, url)
    const logo = page.locator('main > header img[src*="veocinema_logo"]')
    await expect(logo).toHaveCount(1)
    await expect(logo).toHaveAttribute('alt', '')
    await expect(logo).toHaveAttribute('aria-hidden', 'true')
    await expect(logo).toHaveJSProperty('complete', true)
    expect(
      await logo.evaluate((image: HTMLImageElement) => image.naturalWidth),
    ).toBeGreaterThan(0)
    // Hero constrains its image box in both axes; contain preserves artwork ratio.
    await expect(logo).toHaveCSS('object-fit', 'contain')
    expect(
      await logo.evaluate(
        (image: HTMLImageElement) => image.naturalWidth / image.naturalHeight,
      ),
    ).toBeCloseTo(2357 / 1485, 2)
    async function checkProgramme() {
      const booking = page.locator('main a[data-showtime-id]').first()
      await expect(booking).toHaveAttribute(
        'href',
        venue.id === 'veo-EMS1361'
          ? 'https://castelginest.miracinemas.fr/#showsession?id=emsx136100000001'
          : 'https://achat.veocinemas.fr/muret-veo/r/19',
      )
      await expect(booking).toHaveAttribute('target', '_blank')
      await expect(booking).toHaveAttribute('rel', 'noopener noreferrer')
      await expect(booking).toHaveAttribute(
        'aria-label',
        /voir les détails de la séance$/,
      )
      // Sessions without booking still open their details.
      await expect(page.locator('main button[data-showtime-id]')).toHaveCount(1)
      await expect(page.locator('main a[href*="evil.test"]')).toHaveCount(0)
      await expect(
        page.locator('main').getByText(/^Salle(?:\s|$)/),
      ).toHaveCount(0)
      await expect(page.locator('main').getByText(/^fin(?:\s|$)/i)).toHaveCount(
        0,
      )
      if (venue.id === 'veo-EMS1361') {
        const website = page.getByRole('link', {
          name: /, Site du cinéma Véo, voir les détails de la séance$/,
        })
        await expect(website).toHaveAttribute(
          'href',
          'https://castelginest.miracinemas.fr/',
        )
        await expect(website).toHaveAccessibleName(
          /^Séance de .*, Site du cinéma Véo, voir les détails de la séance$/,
        )
        await expect(website).not.toContainText(/Site du cinéma|Réserver/)
        await expect(website).toHaveAttribute('target', '_blank')
        await expect(website).toHaveAttribute('rel', 'noopener noreferrer')
      }
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBe(true)
    }
    await checkProgramme()
    await page.screenshot({
      path: info.outputPath(`${venue.id}.png`),
      fullPage: true,
    })
    // Exercise a real client fetch after SSR, without replacing server responses by routes.
    await page.setViewportSize({ width: 390, height: 844 })
    await page.getByRole('tab', { name: 'Demain', exact: true }).click()
    await page.setViewportSize(info.project.use.viewport!)
    await expect(page).not.toHaveURL(new RegExp(`date=${date}`))
    await checkProgramme()
  })
}

test('chain facets keep every chain reachable by keyboard at desktop and mobile widths', async ({
  page,
  request,
}, info) => {
  await request.post('/__playwright/scenario', {
    data: { veo: true, allChains: true },
  })
  const mobile = info.project.name === 'mobile'
  for (const width of mobile ? [320, 390] : [1440, 1024]) {
    await page.setViewportSize({ width, height: mobile ? 844 : 900 })
    await openPage(page, '/cinemas?region=hauts-de-france')
    const filters = await openDirectoryFilters(page)
    const chains = filters.getByRole('group', { name: 'Enseigne', exact: true })
    const options = chains.getByRole('button')
    await expect(options).toHaveCount(11)
    const veo = chains.getByRole('button', { name: /^Véo Cinémas/ })
    await expect(veo).toHaveAttribute('aria-pressed', 'false')
    await options.first().focus()
    const count = await options.count()
    for (let index = 0; index < count; index++) {
      if (await veo.evaluate((element) => element === document.activeElement))
        break
      await page.keyboard.press('Tab')
    }
    await expect(veo).toBeFocused()
    await page.keyboard.press('Space')
    await expect(page).toHaveURL(/chains=veo/)
    await expect(veo).toHaveAttribute('aria-pressed', 'true')
    await expect(
      page
        .locator('#cinema-results')
        .getByRole('link', { name: /^Voir les séances/ }),
    ).toHaveCount(veoTheaters.length)
    await page.screenshot({
      path: info.outputPath(`facettes-enseignes-${width}.png`),
    })
    await veo.click()
    await expect(page).not.toHaveURL(/chains=/)
    await closeDirectoryFilters(page)
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBe(true)
  }
})

test('Véo directory filtering and operator credit retain brand identity on desktop and mobile', async ({
  page,
  request,
}, info) => {
  await request.post('/__playwright/scenario', { data: { veo: true } })
  await openPage(page, '/cinemas')
  await chooseDirectoryChain(page, 'Véo')
  await expect(page).toHaveURL(/chains=veo/)
  for (const venue of veoTheaters)
    await expect(
      page.getByRole('link', { name: new RegExp(venue.name) }).first(),
    ).toBeVisible()
  await expect(
    page.getByRole('link', { name: /Cinéma Playwright/ }),
  ).toHaveCount(0)
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute(
    'data-playwright-ready',
    'true',
  )
  await expect(page).toHaveURL(/chains=veo/)
  await openPage(page, '/credits')
  const credit = page.getByRole('link', {
    name: 'Site officiel Véo Cinémas, ouverture dans un nouvel onglet',
    exact: true,
  })
  await expect(credit).toHaveAttribute('href', 'https://veocinemas.fr')
  await expect(credit.locator('img')).toHaveAttribute('alt', '')
  await expect(credit.locator('img')).toHaveJSProperty('complete', true)
})

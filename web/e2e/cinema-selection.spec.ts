import { test, expect, openPage } from './fixtures'
import { date, secondTheater, theater } from './data.mjs'

const path = `/cinema/${theater.slug}?date=${date}`
const add = /^Ajouter .+ à mes cinémas$/
const remove = /^Retirer .+ de mes cinémas$/
const complete = {
  enabled: true,
  state: 'complete',
  theater_ids: [secondTheater.id],
  selected_ids: [secondTheater.id],
}

test('guests add a cinema to their device selection from its page', async ({
  page,
  request,
}) => {
  await openPage(page, path)
  const button = page
    .locator('main header')
    .getByRole('button', { name: add })
    .first()
  await expect(button).toHaveAttribute('aria-pressed', 'false')
  await button.click()
  await expect(
    page.locator('main header').getByRole('button', { name: remove }).first(),
  ).toHaveAttribute('aria-pressed', 'true')
  const stored = await page.evaluate(() =>
    localStorage.getItem('messeances.favoriteTheaterIds.v1'),
  )
  expect(JSON.parse(stored ?? '[]')).toContain(theater.id)
  const state = await (await request.get('/__playwright/state')).json()
  expect(state.selectionPosts).toBe(0)
  expect(state.followGets).toBe(0)
  await page.reload()
  await expect(
    page.locator('main header').getByRole('button', { name: remove }).first(),
  ).toHaveAttribute('aria-pressed', 'true')
  await expect(
    page
      .locator('main header')
      .getByRole('link', { name: 'Statistiques', exact: true })
      .first(),
  ).toBeVisible()
})

test('a selected cinema is followed; the Cinémas tab hides and shows its activity', async ({
  page,
  request,
}, testInfo) => {
  await request.post('/__playwright/scenario', { data: complete })
  const html = await (await request.get(path)).text()
  expect(html).not.toContain('theater_ids')
  expect(html).not.toContain('follows_revision')
  await openPage(page, path)
  const header = page.locator('main header')
  const button = header.getByRole('button', { name: add }).first()
  await expect(button).toBeEnabled()
  expect(await button.textContent()).toBe('')
  await button.focus()
  await page.keyboard.press('Enter')
  const selected = header.getByRole('button', { name: remove }).first()
  await expect(selected).toHaveAttribute('aria-pressed', 'true')
  await expect(selected).toBeFocused()
  await page.screenshot({
    path: testInfo.outputPath('selected-header.png'),
    fullPage: true,
  })
  let state = await (await request.get('/__playwright/state')).json()
  expect(state.selectionPosts).toBe(1)
  expect(state.followPosts).toBe(0)
  expect(state.selected.theater_ids).toEqual([theater.id, secondTheater.id])
  expect(state.follows.theater_ids).toEqual([theater.id, secondTheater.id])

  await page
    .getByRole('navigation', { name: 'Navigation principale' })
    .getByRole('link', { name: 'Mon compte', exact: true })
    .click()
  await page
    .getByRole('navigation', { name: 'Rubriques du compte' })
    .getByRole('link', { name: 'Activité', exact: true })
    .click()
  await expect(page.locator('[data-event-id="103"]')).toHaveCount(1)

  await page.getByRole('tab', { name: 'Cinémas', exact: true }).click()
  await expect(page).toHaveURL(/\/compte\/activite\?onglet=cinemas$/)
  const panel = page.getByRole('tabpanel', { name: 'Cinémas' })
  await expect(panel.getByText('2 cinémas suivis sur 2')).toBeVisible()
  const own = panel.getByRole('switch', {
    name: `Afficher l’activité de ${theater.name}`,
  })
  await expect(own).toBeChecked()
  // The switch is a visually hidden checkbox: click its visible label.
  await own.locator('xpath=..').click()
  await expect(own).not.toBeChecked()
  await expect(
    panel.getByText('Activité masquée', { exact: true }),
  ).toHaveCount(1)
  await expect(panel.getByText('1 cinéma suivi sur 2')).toBeVisible()
  await page.screenshot({
    path: testInfo.outputPath('activity-cinemas-tab.png'),
    fullPage: true,
  })
  state = await (await request.get('/__playwright/state')).json()
  expect(state.followPosts).toBe(1)
  expect(state.follows.hidden_theater_ids).toEqual([theater.id])
  expect(state.selected.theater_ids).toEqual([theater.id, secondTheater.id])

  await page.getByRole('tab', { name: 'Activité', exact: true }).click()
  await expect(page.locator('[data-event-id="102"]')).toHaveCount(1)
  await expect(page.locator('[data-event-id="103"]')).toHaveCount(0)

  await page.getByRole('tab', { name: 'Cinémas', exact: true }).click()
  await panel
    .getByRole('searchbox', { name: 'Rechercher un cinéma' })
    .fill('roubaix')
  await expect(panel.getByRole('switch')).toHaveCount(1)
  await panel.getByRole('button', { name: 'Masquer les résultats' }).click()
  await expect(panel.getByText('0 cinéma suivi sur 2')).toBeVisible()
  await panel.getByRole('searchbox', { name: 'Rechercher un cinéma' }).fill('')
  await panel
    .getByRole('button', { name: 'Tout afficher', exact: true })
    .click()
  await expect(panel.getByText('2 cinémas suivis sur 2')).toBeVisible()
  state = await (await request.get('/__playwright/state')).json()
  expect(state.followPosts).toBe(3)
  expect(state.follows.hidden_theater_ids).toEqual([])

  const storage = await page.evaluate(() => ({
    local: { ...localStorage },
    session: { ...sessionStorage },
  }))
  expect(JSON.stringify(storage)).not.toMatch(/follow|follows_revision/)
})

test('an account with every cinema hidden is sent to the Cinémas tab', async ({
  page,
  request,
}) => {
  await request.post('/__playwright/scenario', {
    data: { ...complete, theater_ids: [] },
  })
  await openPage(page, '/compte/activite')
  await expect(
    page.getByRole('heading', {
      name: 'Activité masquée pour tous vos cinémas',
      exact: true,
    }),
  ).toBeVisible()
  await page
    .getByRole('button', { name: 'Choisir les cinémas suivis', exact: true })
    .click()
  await expect(page).toHaveURL(/\/compte\/activite\?onglet=cinemas$/)
  await expect(
    page.getByRole('switch', {
      name: `Afficher l’activité de ${secondTheater.name}`,
    }),
  ).not.toBeChecked()
  // Opening the tab writes nothing.
  const state = await (await request.get('/__playwright/state')).json()
  expect(state.followPosts).toBe(0)
})

test('pending selection disables both buttons, focus restored only to the initiating one', async ({
  page,
  request,
}) => {
  await request.post('/__playwright/scenario', { data: complete })
  await openPage(page, path)
  let release!: () => void
  const pending = new Promise<void>((resolve) => {
    release = resolve
  })
  let entered!: () => void
  const intercepted = new Promise<void>((resolve) => {
    entered = resolve
  })
  await page.route('**/api/v1/account/theaters', async (route) => {
    if (route.request().method() !== 'POST') return route.continue()
    entered()
    await pending
    await route.continue()
  })
  const header = page.locator('main header')
  const button = header.getByRole('button', { name: add }).first()
  await expect(button).toBeEnabled()
  await button.focus()
  await page.keyboard.press('Enter')
  await intercepted
  const both = header.locator('button[title$="à mes cinémas"]')
  await expect(both).toHaveCount(2)
  for (const each of await both.all()) await expect(each).toBeDisabled()
  release()
  await expect(
    header.getByRole('button', { name: remove }).first(),
  ).toBeFocused()
})

test('a refused selection save shows an alert and recovers on retry without replay', async ({
  page,
  request,
}) => {
  await request.post('/__playwright/scenario', { data: complete })
  await openPage(page, path)
  let posts = 0
  await page.route('**/api/v1/account/theaters', (route) => {
    if (route.request().method() !== 'POST') return route.continue()
    posts++
    return route.fulfill({
      status: 409,
      json: { error: { code: 'theater_selection_changed' } },
    })
  })
  const header = page.locator('main header')
  await header.getByRole('button', { name: add }).first().click()
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(
    header.getByRole('button', { name: add }).first(),
  ).toHaveAttribute('aria-pressed', 'false')
  expect(posts).toBe(1)
  await page.getByRole('button', { name: 'Réessayer', exact: true }).click()
  await expect(page.getByRole('alert')).toHaveCount(0)
  expect(posts).toBe(1)
})

test('a hiding conflict reconciles once without replay', async ({
  page,
  request,
}) => {
  await request.post('/__playwright/scenario', { data: complete })
  await openPage(page, '/compte/activite?onglet=cinemas')
  let posts = 0
  await page.route('**/api/v1/account/theater-follows', (route) => {
    if (route.request().method() !== 'POST') return route.continue()
    posts++
    return route.fulfill({
      status: 409,
      json: { error: { code: 'theater_follows_changed' } },
    })
  })
  const toggle = page.getByRole('switch', {
    name: `Afficher l’activité de ${secondTheater.name}`,
  })
  await expect(toggle).toBeEnabled()
  await toggle.locator('xpath=..').click()
  await expect(page.getByRole('alert')).toContainText(
    'Vos cinémas ou leur activité ont changé.',
  )
  await expect(toggle).toBeChecked()
  expect(posts).toBe(1)
})

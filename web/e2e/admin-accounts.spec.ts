import { test, expect, openPage } from './fixtures'
import type { Page } from '@playwright/test'
import type { AdminAccountItem } from '../app/types/api'

const DAY = 24 * 60 * 60 * 1000

function account(
  email: string,
  daysAgo: number,
  overrides: Partial<AdminAccountItem> = {},
): AdminAccountItem {
  const created = new Date(Date.now() - daysAgo * DAY).toISOString()
  return {
    email,
    username: email.split('@')[0]!.replaceAll('.', '_'),
    state: 'complete',
    created_at: created,
    email_verified_at: created,
    has_password: true,
    google_linked: false,
    ...overrides,
  }
}

const known = [
  account('cleo@exemple.fr', 1, { has_password: false, google_linked: true }),
  account('sonia.k@exemple.fr', 2, {
    username: null,
    state: 'pending_email',
    email_verified_at: null,
  }),
  account('leo@exemple.fr', 20),
]

interface AccountsApi {
  accounts: AdminAccountItem[]
  queries: string[]
  /** Every request of the page, with its body. */
  urls: string[]
  failAt: number
  hold: Promise<void> | null
}

async function mockAccounts(page: Page, accounts = known) {
  const state: AccountsApi = {
    accounts,
    queries: [],
    urls: [],
    failAt: -1,
    hold: null,
  }
  page.on('request', (request) => {
    state.urls.push(request.url())
    state.urls.push(request.postData() ?? '')
  })
  await page.route('**/api/v1/admin/**', async (route) => {
    const url = new URL(route.request().url())
    if (url.pathname.endsWith('/session'))
      return route.fulfill({ json: { authenticated: true } })
    if (!url.pathname.endsWith('/admin/accounts'))
      throw new Error(`Unexpected admin endpoint: ${url.pathname}`)
    state.queries.push(url.search)
    const offset = Number(url.searchParams.get('offset'))
    const limit = Number(url.searchParams.get('limit'))
    if (offset > 0) await state.hold
    if (offset === state.failAt)
      return route.fulfill({
        status: 503,
        json: { error: { code: 'admin_accounts_unavailable', message: '' } },
      })
    return route.fulfill({
      json: {
        items: state.accounts.slice(offset, offset + limit),
        total: state.accounts.length,
        limit,
        offset,
      },
    })
  })
  return state
}

const field = (page: Page) =>
  page.getByRole('textbox', { name: 'Adresse ou pseudo' })
const grid = (page: Page) => page.getByRole('grid', { name: 'Comptes' })
const row = (page: Page, email: string) =>
  page.getByRole('row').filter({ has: page.getByTitle(email, { exact: true }) })
const isDesktop = (project: string) => project === 'desktop'
/** Beside the list on desktop, over the page on a phone. */
const record = (page: Page, email: string, desktop: boolean) =>
  desktop
    ? page.getByRole('complementary', { name: 'Fiche du compte' })
    : page.getByRole('dialog', { name: email })

test('a pasted address opens the account and says what blocks it, without leaving the page', async ({
  page,
}, info) => {
  const desktop = isDesktop(info.project.name)
  const state = await mockAccounts(page)
  await openPage(page, '/admin/accounts')
  await expect(grid(page).getByRole('row', { selected: true })).toContainText(
    'cleo@exemple.fr',
  )

  await field(page).fill('Sonia K. <Sonia.K@exemple.fr>')
  await expect(page.locator('[data-account-row]')).toHaveCount(1)
  if (!desktop) await row(page, 'sonia.k@exemple.fr').click()
  const sheet = record(page, 'sonia.k@exemple.fr', desktop)
  await expect(sheet).toContainText('Effacement prévu')
  await expect(sheet).toContainText('Mène à la vérification')
  await expect(sheet).toContainText('Aucun e-mail envoyé')
  await expect(sheet).toContainText('Navigateur d’inscription seulement')
  if (!desktop) {
    await sheet.getByRole('button', { name: 'Retour à la liste' }).click()
    await expect(sheet).toHaveCount(0)
    await expect(row(page, 'sonia.k@exemple.fr')).toBeFocused()
  }

  await field(page).fill('leo@exemple.fr')
  await expect(page.locator('[data-account-row]')).toHaveCount(2)
  await expect(row(page, 'leo@exemple.fr')).toHaveAttribute(
    'aria-selected',
    'true',
  )

  expect(state.queries).toEqual(['?limit=100&offset=0'])
  expect(page.url()).toMatch(/\/admin\/accounts$/)
  expect(state.urls.filter((url) => /sonia|leo|exemple/i.test(url))).toEqual([])
  expect(
    await page.evaluate(() =>
      JSON.stringify([
        { ...localStorage },
        { ...sessionStorage },
        history.state,
        document.cookie,
      ]),
    ),
  ).not.toMatch(/sonia|leo@/i)
})

test('an unknown address proposes the closest account', async ({
  page,
}, info) => {
  await mockAccounts(page)
  await openPage(page, '/admin/accounts')
  await field(page).fill('leo@gmail.exemple')
  await expect(
    page.getByRole('heading', { name: 'Aucun compte pour leo@gmail.exemple' }),
  ).toBeVisible()
  const near = page.getByRole('grid', { name: 'Adresses proches' })
  await expect(near.locator('[data-account-row]')).toHaveCount(1)
  await expect(near).toContainText('leo@exemple.fr')
  if (isDesktop(info.project.name))
    await expect(record(page, '', true)).toContainText('leo@exemple.fr')
  await page.getByRole('button', { name: 'Effacer la recherche' }).click()
  await expect(field(page)).toBeFocused()
  await expect(page.locator('[data-account-row]')).toHaveCount(3)
})

test('tabs, connection filter and column order', async ({ page }, info) => {
  await mockAccounts(page)
  await openPage(page, '/admin/accounts')
  await page.getByRole('button', { name: 'Incomplets 1' }).click()
  await expect(page.locator('[data-account-row]')).toHaveCount(1)
  await expect(grid(page)).toContainText('E-mail à vérifier')
  test.skip(!isDesktop(info.project.name), 'desktop controls')
  await page.getByRole('button', { name: 'Google', exact: true }).click()
  await expect(page.getByText('Aucun compte avec ce filtre')).toBeVisible()
  await expect(record(page, '', true)).toHaveCount(0)
  await page.getByRole('button', { name: 'Tout afficher' }).click()
  await page.getByRole('button', { name: 'Pseudo', exact: true }).click()
  await expect(
    page.getByRole('columnheader', { name: 'Pseudo' }),
  ).toHaveAttribute('aria-sort', 'ascending')
  await expect(page.locator('[data-account-row]')).toContainText([
    'cleo@',
    'leo@',
    'sonia.k@',
  ])
})

test('the accounts are followed from the keyboard', async ({ page }, info) => {
  test.skip(!isDesktop(info.project.name), 'keyboard')
  await mockAccounts(page)
  await openPage(page, '/admin/accounts')
  await expect(grid(page)).toBeVisible()
  const sheet = record(page, '', true)
  await page.keyboard.press('ArrowDown')
  await expect(sheet).toContainText('sonia.k@exemple.fr')
  await page.keyboard.press('/')
  await expect(field(page)).toBeFocused()
  await page.keyboard.type('exemple')
  await page.keyboard.press('ArrowDown')
  await expect(sheet).toContainText('cleo@exemple.fr')
  await page.keyboard.press('Enter')
  await expect(row(page, 'cleo@exemple.fr')).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(row(page, 'sonia.k@exemple.fr')).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(field(page)).toHaveValue('')
  await expect(sheet).toContainText('sonia.k@exemple.fr')
  await page.keyboard.press('Escape')
  await expect(sheet).toHaveCount(0)
  await expect(row(page, 'sonia.k@exemple.fr')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(sheet).toBeVisible()
})

test('the list shows from its first page and resumes after a failure in the middle', async ({
  page,
}) => {
  const many = Array.from({ length: 250 }, (_, index) =>
    account(`personne${index}@exemple.fr`, index / 10),
  )
  const state = await mockAccounts(page, many)
  let release = () => {}
  state.hold = new Promise((resolve) => {
    release = resolve
  })
  state.failAt = 200
  await openPage(page, '/admin/accounts')
  await expect(page.locator('[data-account-row]')).toHaveCount(100)
  await expect(page.getByText('Chargement 100 / 250')).toBeVisible()
  await field(page).fill('personne249@exemple.fr')
  await expect(page.getByText('Recherche en cours…')).toBeVisible()
  await expect(page.getByText('Aucun compte pour')).toHaveCount(0)

  release()
  await expect(page.getByRole('alert')).toContainText('200 comptes sur 250')
  await expect(
    page.getByText('Tous les comptes ne sont pas chargés.'),
  ).toBeVisible()
  await expect(page.getByRole('button', { name: 'Tous 0+' })).toBeVisible()
  state.failAt = -1
  await page.getByRole('button', { name: 'Réessayer' }).click()
  await expect(row(page, 'personne249@exemple.fr')).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
  expect(state.queries).toEqual([
    '?limit=100&offset=0',
    '?limit=100&offset=100',
    '?limit=100&offset=200',
    '?limit=100&offset=200',
  ])
})

test('the first page can be asked again after a failure', async ({ page }) => {
  const state = await mockAccounts(page)
  state.failAt = 0
  await openPage(page, '/admin/accounts')
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(field(page)).toHaveCount(0)
  state.failAt = -1
  await page.getByRole('button', { name: 'Réessayer' }).click()
  await expect(grid(page)).toBeVisible()
})

test('no width makes the page scroll sideways', async ({ page }, info) => {
  test.skip(!isDesktop(info.project.name), 'sets its own widths')
  await mockAccounts(page, [
    account(`${'adresse.tres.longue.'.repeat(3)}x@exemple.fr`, 1, {
      username: 'un_pseudo_de_trente_caracteres',
    }),
    ...known,
  ])
  await openPage(page, '/admin/accounts')
  await expect(grid(page)).toBeVisible()
  for (const width of [320, 375, 700, 768, 1024, 1279, 1280, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    // The page moves the account beside the list, or away, just after a resize.
    await expect(record(page, '', true)).toHaveCount(width >= 1280 ? 1 : 0)
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth - innerWidth,
      ),
      `${width} px`,
    ).toBeLessThanOrEqual(0)
  }
})

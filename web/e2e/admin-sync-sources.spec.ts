import type { Page } from '@playwright/test'
import type {
  AdminSyncConnector,
  AdminSyncSource,
  AdminSyncSourcesResponse,
  Provider,
} from '../app/types/api'
import { expect, openPage, test } from './fixtures'

const TODAY = '2026-12-24'

function source(
  provider: Provider,
  key: string,
  name: string,
  upcoming: number,
  more: Partial<AdminSyncSource> = {},
): AdminSyncSource {
  return {
    provider,
    key,
    name: `${name} (Lyon)`,
    enabled: true,
    created_at: '2026-11-25T08:00:00Z',
    updated_at: '2026-12-01T08:00:00Z',
    city: 'Lyon',
    city_slug: 'lyon',
    address: '13 avenue Berthelot, 69007 Lyon',
    website: 'https://cinema.example/',
    theater: {
      id: `${provider}-${key}`,
      name,
      upcoming_showtimes: upcoming,
      first_upcoming_date: upcoming ? TODAY : null,
      last_upcoming_date: upcoming ? '2026-12-30' : null,
      last_past_date: '2026-12-20',
    },
    ...more,
  }
}

function added(key: string): AdminSyncSource {
  return source('scare', key, `Nouveau ${key}`, 0, {
    enabled: false,
    updated_at: '2026-11-25T08:00:00Z',
    theater: undefined,
  })
}

function connector(provider: Provider): AdminSyncConnector {
  return {
    provider,
    last_run_at: '2026-12-24T05:00:00Z',
    last_success_at: '2026-12-24T05:00:00Z',
    median_duration_seconds: 240,
    failures: [],
  }
}

async function mockSources(page: Page) {
  const list: AdminSyncSourcesResponse = {
    today: TODAY,
    sources: [
      source('webedia', 'P3757', 'Comoedia', 120),
      source('webedia', 'W0001', 'Lumière Terreaux', 30),
      source('scare', '10', 'Le Zola', 0),
      source('scare', '11', 'Aquarium', 8, { enabled: false }),
      added('20'),
      added('21'),
    ],
    chains: [
      {
        provider: 'ugc',
        city: 'Lyon',
        city_slug: 'lyon',
        address: 'Lyon',
        theater: {
          id: 'ugc-32',
          name: 'UGC Part-Dieu',
          upcoming_showtimes: 300,
          first_upcoming_date: TODAY,
          last_upcoming_date: '2026-12-31',
          last_past_date: TODAY,
        },
      },
    ],
    connectors: [connector('webedia'), connector('scare')],
  }
  const writes: string[] = []
  const state = { list, writes, listFails: false, refuse: false }
  await page.route('**/api/v1/admin/**', async (route) => {
    const request = route.request()
    const { pathname, search } = new URL(request.url())
    const path = pathname.replace('/api/v1/admin', '')
    const sync = { job: null, runs: [], queue: [] }
    if (path === '/session')
      return route.fulfill({ json: { authenticated: true } })
    if (path === '/syncs') return route.fulfill({ json: sync })
    if (path === '/sync-schedules')
      return route.fulfill({
        json: {
          timezone: 'Europe/Paris',
          available_targets: [],
          schedules: [],
        },
      })
    if (path === '/sync-sources')
      return state.listFails
        ? route.fulfill({
            status: 502,
            json: { error: { code: 'sync_source_failed', message: '' } },
          })
        : route.fulfill({ json: state.list })
    if (path === '/sync-sources/showtimes')
      return route.fulfill({
        json: {
          from: '2026-12-10',
          today: TODAY,
          through: '2027-01-06',
          theaters: {
            'webedia-P3757': Array.from({ length: 28 }, (_, day) => day % 9),
          },
        },
      })
    if (path === '/sync-sources/enabled') {
      const body: {
        enabled: boolean
        sources: { provider: Provider; key: string }[]
      } = request.postDataJSON()
      state.writes.push(
        `${body.enabled ? 'enable' : 'disable'} ${body.sources.map((item) => `${item.provider}/${item.key}`).join(' ')}`,
      )
      if (state.refuse)
        return route.fulfill({
          status: 404,
          json: { error: { code: 'sync_source_not_found', message: '' } },
        })
      const changed = new Set(
        body.sources.map((item) => `${item.provider}/${item.key}`),
      )
      state.list = {
        ...state.list,
        sources: state.list.sources.map((item) =>
          changed.has(`${item.provider}/${item.key}`)
            ? {
                ...item,
                enabled: body.enabled,
                updated_at: '2026-12-24T10:00:00Z',
              }
            : item,
        ),
      }
      return route.fulfill({ json: { updated: changed.size } })
    }
    if (request.method() === 'POST' && path.startsWith('/syncs/')) {
      state.writes.push(`sync ${path.slice('/syncs/'.length)}${search}`)
      return route.fulfill({ status: 202, json: sync })
    }
    throw new Error(`Unexpected admin endpoint: ${path}`)
  })
  return state
}

const row = (page: Page, name: string) =>
  page.getByRole('row', { name: `${name}, Lyon`, exact: true })
const record = (page: Page, name: string) =>
  page.getByRole('region', { name, exact: true })
const selection = (page: Page) =>
  page.getByRole('region', { name: 'Sélection', exact: true })
const search = (page: Page) => page.getByRole('searchbox')
const dialog = (page: Page) => page.getByRole('dialog', { name: /\?$/ })
const checkbox = (page: Page, name: string) =>
  page.getByRole('checkbox', { name: `Sélectionner ${name}, Lyon` })

function failWebedia(state: Awaited<ReturnType<typeof mockSources>>) {
  const [webedia] = state.list.connectors
  if (webedia)
    webedia.failures = [
      {
        started_at: '2026-12-24T08:00:00Z',
        error_code: 'provider_sync_failed',
        source_key: 'P3757',
        operation: 'cinemas',
        category: 'http_status',
        http_status: 404,
        detail: 'GET https://cinema.example/; HTTP 404',
      },
    ]
}

test('the cinema that blocks its connector comes first and is disabled then relaunched', async ({
  page,
}) => {
  const state = await mockSources(page)
  failWebedia(state)
  await openPage(page, '/admin/sync-sources?etat=echec')
  await expect(page.locator('[data-source-id]')).toHaveCount(1)
  await row(page, 'Comoedia').click()
  const panel = record(page, 'Comoedia')
  await expect(panel).toContainText('HTTP 404 sur la liste des cinémas')
  await panel.getByRole('button', { name: 'Désactiver et relancer' }).click()
  await expect(dialog(page)).toContainText('120')
  expect(state.writes).toEqual([])
  await dialog(page).getByRole('button', { name: 'Annuler' }).click()
  await expect(dialog(page)).toHaveCount(0)
  expect(state.writes).toEqual([])

  await panel.getByRole('button', { name: 'Désactiver et relancer' }).click()
  await dialog(page)
    .getByRole('button', { name: 'Désactiver et relancer' })
    .click()
  await expect
    .poll(() => state.writes)
    .toEqual(['disable webedia/P3757', 'sync webedia?queue=true'])
  await expect(page.locator('header [role=status]')).toContainText(
    'Comoedia désactivé',
  )
})

test('added cinemas are activated and synchronized from their selection', async ({
  page,
  isMobile,
}) => {
  const state = await mockSources(page)
  await openPage(page, '/admin/sync-sources?etat=a-activer')
  await expect(page.locator('[data-source-id]')).toHaveCount(2)
  if (isMobile) {
    // A phone treats one cinema at a time.
    await row(page, 'Nouveau 20').click()
    await record(page, 'Nouveau 20')
      .getByRole('button', { name: 'Activer et synchroniser' })
      .click()
    await expect
      .poll(() => state.writes)
      .toEqual(['enable scare/20', 'sync scare?queue=true'])
    return
  }
  await page.getByRole('checkbox', { name: 'Tout sélectionner' }).click()
  await expect(selection(page)).toContainText('2 cinémas')
  await expect(selection(page)).toContainText('≈ 4 min')
  await selection(page)
    .getByRole('button', { name: 'Activer et synchroniser' })
    .click()
  await expect
    .poll(() => state.writes)
    .toEqual(['enable scare/20 scare/21', 'sync scare?queue=true'])
  await expect(page.locator('header [role=status]')).toContainText(
    '2 cinémas activés · 1 synchronisation lancée',
  )
  await expect(page.locator('[data-source-id]')).toHaveCount(0)
})

test('the keyboard selects and disables, and stays silent in a field or a dialog', async ({
  page,
  isMobile,
}) => {
  test.skip(isMobile, 'Keyboard shortcuts are a desktop feature.')
  const state = await mockSources(page)
  await openPage(page, '/admin/sync-sources?source=webedia')
  await row(page, 'Comoedia').waitFor()
  await page.keyboard.press('/')
  await expect(search(page)).toBeFocused()
  await page.keyboard.type('ad')
  await expect(search(page)).toHaveValue('ad')
  await expect(dialog(page)).toHaveCount(0)
  await search(page).fill('')
  await page.keyboard.press('Enter')
  await expect(row(page, 'Comoedia')).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(record(page, 'Lumière Terreaux')).toBeVisible()
  await page.keyboard.press('Space')
  await expect(selection(page)).toContainText('1 cinéma sélectionné')
  await page.keyboard.press('Escape')
  await expect(selection(page)).toHaveCount(0)

  await page.keyboard.press('Control+a')
  await expect(selection(page)).toContainText('2 cinémas sélectionnés')
  await page.keyboard.press('d')
  await expect(dialog(page)).toContainText(
    'Webedia n’aura plus aucun cinéma actif',
  )
  await page.keyboard.press('a')
  expect(state.writes).toEqual([])
  await dialog(page).getByRole('button', { name: 'Désactiver' }).click()
  await expect
    .poll(() => state.writes)
    .toEqual(['disable webedia/P3757 webedia/W0001'])
})

test('20 cinemas or more are confirmed by typing their number', async ({
  page,
  isMobile,
}) => {
  test.skip(isMobile, 'Selections are a desktop feature.')
  const state = await mockSources(page)
  state.list.sources = Array.from({ length: 20 }, (_, index) =>
    source('scare', String(index), `Salle ${index}`, 1),
  )
  await openPage(page, '/admin/sync-sources')
  await page.getByRole('checkbox', { name: 'Tout sélectionner' }).click()
  await selection(page).getByRole('button', { name: 'Désactiver' }).click()
  const confirm = dialog(page).getByRole('button', { name: 'Désactiver' })
  await expect(confirm).toBeDisabled()
  await dialog(page).getByRole('textbox').fill('19')
  await expect(confirm).toBeDisabled()
  await dialog(page).getByRole('textbox').fill('20')
  await confirm.click()
  await expect.poll(() => state.writes.length).toBe(1)
})

test('a filter drops from the selection what it hides', async ({
  page,
  isMobile,
}) => {
  test.skip(isMobile, 'Selections are a desktop feature.')
  await mockSources(page)
  await openPage(page, '/admin/sync-sources')
  await checkbox(page, 'Comoedia').click()
  await checkbox(page, 'Le Zola').click()
  await expect(selection(page)).toContainText('2 cinémas sélectionnés')
  await search(page).fill('zola')
  await expect(selection(page)).toContainText('1 cinéma sélectionné')
})

test('search finds the chains, which cannot be changed', async ({ page }) => {
  await mockSources(page)
  await openPage(page, '/admin/sync-sources')
  await expect(row(page, 'UGC Part-Dieu')).toHaveCount(0)
  await search(page).fill('part-dieu')
  await expect(page).toHaveURL(/[?&]q=part-dieu/)
  await row(page, 'UGC Part-Dieu').click()
  const panel = record(page, 'UGC Part-Dieu')
  await expect(panel).toContainText('Toujours actif')
  await expect(panel.getByRole('button', { name: /activer/i })).toHaveCount(0)
  await expect(checkbox(page, 'UGC Part-Dieu')).toHaveCount(0)
})

test('a cinema opens from the URL, and an unknown one is named', async ({
  page,
}) => {
  await mockSources(page)
  await openPage(page, '/admin/sync-sources?cinema=scare-11')
  await expect(record(page, 'Aquarium')).toContainText('Berthelot')
  await openPage(page, '/admin/sync-sources?cinema=scare-404')
  await expect(page.getByText('Cinéma introuvable : scare-404')).toBeVisible()
})

test('a list that fails is read again, and a refused change keeps the cinema', async ({
  page,
}) => {
  const state = await mockSources(page)
  state.listFails = true
  await openPage(page, '/admin/sync-sources?cinema=scare-11')
  await expect(page.getByRole('alert')).toBeVisible()
  state.listFails = false
  await page.getByRole('button', { name: 'Réessayer' }).click()
  state.refuse = true
  await record(page, 'Aquarium')
    .getByRole('button', { name: 'Activer', exact: true })
    .click()
  await expect(page.getByRole('alert')).toContainText('n’existe plus')
  expect(state.writes).toEqual(['enable scare/11'])
  await expect(record(page, 'Aquarium')).toBeVisible()
})

test('the page never scrolls sideways', async ({ page, isMobile }) => {
  const state = await mockSources(page)
  failWebedia(state)
  await openPage(page, '/admin/sync-sources')
  for (const width of isMobile ? [320, 375] : [768, 1024, 1280, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    await expect(row(page, 'Comoedia')).toBeVisible()
    expect(
      await page.evaluate(
        () =>
          document.documentElement.scrollWidth -
          document.documentElement.clientWidth,
      ),
      `${width} px`,
    ).toBeLessThanOrEqual(0)
  }
})

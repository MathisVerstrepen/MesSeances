import { test, expect, openPage } from './fixtures'
import { holdSession } from './adminSession'
import type { Page } from '@playwright/test'
import type {
  AdminSyncCurrentResponse,
  AdminSyncSourceRun,
  Provider,
} from '../app/types/api'
import {
  sourceOverview,
  sourceRun,
  syncJob,
} from '../tests/helpers/syncOverview'

const NOW = new Date('2026-12-24T13:32:00Z')
const LOG =
  'ts=2026-12-24T02:52:01Z level=error requests=8 message="La récupération a échoué." detail="invalid movie poster"'

async function mockSync(page: Page) {
  const current: AdminSyncCurrentResponse = {
    job: null,
    queue: [],
    retries: [{ target: 'cgr', attempt: 1, at: '2026-12-24T13:40:00Z' }],
    latest_run_id: '20',
  }
  const launches: string[] = []
  const state = { current, launches, fails: false }
  const failed = sourceRun('cgr', {
    id: '20',
    startedAt: '2026-12-24T02:51:57Z',
    seconds: 4,
    failed: true,
  })
  const sources = [
    sourceOverview('ugc'),
    sourceOverview('kinepolis'),
    sourceOverview('pathe', {
      attention: ['cinemas'],
      missing_cinemas: [
        {
          name: 'Le Cézanne',
          city: 'Aix-en-Provence',
          last_seen_at: '2026-12-23T11:05:56Z',
        },
      ],
    }),
    sourceOverview('cgr', { last_run: failed, failures: 1 }),
  ]
  const runs = (source: Provider): AdminSyncSourceRun[] => [
    ...(source === 'cgr' ? [{ ...failed, log: [LOG] }] : []),
    { ...sourceRun(source), reference_id: '1' },
    sourceRun(source, {
      id: '1',
      startedAt: '2026-12-17T11:05:00Z',
      showtimes: 28399,
    }),
  ]
  await page.clock.setFixedTime(NOW)
  await page.route('**/api/v1/admin/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname.split('/admin/')[1]
    if (path === 'session')
      return route.fulfill({ json: { authenticated: true } })
    if (path === 'sync-schedules')
      return route.fulfill({
        json: {
          timezone: 'Europe/Paris',
          available_targets: ['ugc'],
          schedules: [
            {
              id: '1',
              target: 'ugc',
              revision: 1,
              enabled: true,
              schedule: { kind: 'daily', time: '14:35' },
              next_runs: ['2026-12-24T13:35:00Z'],
              updated_at: '2026-12-01T00:00:00Z',
            },
          ],
        },
      })
    if (state.fails)
      return route.fulfill({
        status: 502,
        json: { error: { code: 'sync_state_failed', message: '' } },
      })
    if (path === 'syncs/current') return route.fulfill({ json: state.current })
    if (path === 'syncs/overview') return route.fulfill({ json: { sources } })
    const listed = sources.find(({ target }) => path === `syncs/${target}/runs`)
    if (listed) return route.fulfill({ json: { runs: runs(listed.target) } })
    const name =
      path === 'syncs/all'
        ? 'all'
        : sources.find(({ target }) => path === `syncs/${target}`)?.target
    if (request.method() !== 'POST' || !name)
      throw new Error(`Unexpected admin endpoint: ${path}`)
    state.launches.push(`${name}${url.search}`)
    const { job, queue } = state.current
    state.current = {
      ...state.current,
      job:
        job ??
        syncJob(
          name,
          name === 'all'
            ? {
                ugc: { state: 'running', started_at: NOW.toISOString() },
                kinepolis: { state: 'pending' },
              }
            : { [name]: { state: 'running', started_at: NOW.toISOString() } },
          NOW.toISOString(),
        ),
      queue: job
        ? [
            ...queue,
            { target: name, trigger: 'manual', enqueued_at: NOW.toISOString() },
          ]
        : queue,
    }
    return route.fulfill({
      status: 202,
      json: { job: state.current.job, runs: [], queue: state.current.queue },
    })
  })
  return state
}

const row = (page: Page, name: string) =>
  page.getByRole('row', { name, exact: true })

test('problems come first and a failure gives its cause and its journal', async ({
  page,
}, info) => {
  await mockSync(page)
  await openPage(page, '/admin/sync')
  const names = page.locator('[data-source-key]')
  await expect(names).toHaveCount(4)
  expect(
    await names.evaluateAll((rows) =>
      rows.map((item) => item.getAttribute('data-source-key')),
    ),
  ).toEqual(['cgr', 'pathe', 'ugc', 'kinepolis'])
  if (info.project.name === 'mobile') await row(page, 'CGR').click()
  const panel = page.getByLabel('CGR', { exact: true }).last()
  await expect(panel).toContainText(
    'Échec · Récupération des données impossible',
  )
  await expect(panel).toContainText('Nouvel essai à 14:40')
  await expect(panel).toContainText('La récupération a échoué.')
  await expect(panel).toContainText('Encore en ligne')
  await expect(panel).toContainText('27 382')

  // An older run shows its own counters.
  await panel.getByRole('button', { name: /24\/12 12:05/ }).click()
  await expect(
    panel.getByRole('row', { name: 'Séances', exact: false }).first(),
  ).toContainText('−4 %')
  await expect(panel).not.toContainText('Encore en ligne')
})

test('a missing cinema is named and the address follows the source', async ({
  page,
}) => {
  await mockSync(page)
  await openPage(page, '/admin/sync')
  await row(page, 'Pathé').click()
  await expect(page.getByText('1 cinéma absent')).toBeVisible()
  await expect(
    page.getByText('Le Cézanne, Aix-en-Provence · vu le 23/12 12:05'),
  ).toBeVisible()
  await expect(page).toHaveURL(/\/admin\/sync\?source=pathe$/)
})

test('a link opens the right source', async ({ page }) => {
  await mockSync(page)
  await openPage(page, '/admin/sync?source=kinepolis')
  await expect(page.getByRole('heading', { name: 'Kinepolis' })).toBeVisible()
})

test('a link opens the list of a problem', async ({ page }) => {
  await mockSync(page)
  await openPage(page, '/admin/sync?filter=failed')
  await expect(page.locator('[data-source-key]')).toHaveCount(1)
  await expect(row(page, 'CGR')).toBeVisible()
  await openPage(page, '/admin/sync?filter=attention')
  await expect(page.locator('[data-source-key]')).toHaveCount(1)
  await expect(row(page, 'Pathé')).toBeVisible()
})

test('a launch during a run waits in the queue', async ({ page }, info) => {
  test.skip(info.project.name === 'mobile', 'the panel covers the list')
  const state = await mockSync(page)
  await openPage(page, '/admin/sync')
  await page.getByRole('button', { name: 'Relancer Pathé' }).click()
  await expect(row(page, 'Pathé')).toContainText('En cours')
  await expect(
    page.getByRole('button', { name: 'Relancer Pathé' }),
  ).toHaveCount(0)
  await page.getByRole('button', { name: 'Relancer UGC' }).click()
  await expect(row(page, 'UGC')).toContainText('File 1')
  await expect(row(page, 'UGC')).toBeFocused()
  expect(state.launches).toEqual(['pathe?queue=true', 'ugc?queue=true'])

  await page.getByRole('button', { name: /fin vers/ }).click()
  await expect(
    page.getByRole('heading', { name: 'File d’attente' }),
  ).toBeVisible()
  await page.getByRole('button', { name: /UGC Manuelle/ }).click()
  await expect(page.getByRole('heading', { name: 'UGC' })).toBeVisible()
})

test('on a phone, the list tells which source waits', async ({
  page,
}, info) => {
  test.skip(info.project.name !== 'mobile', 'the table has a column for it')
  const state = await mockSync(page)
  state.current = {
    ...state.current,
    queue: [
      { target: 'ugc', trigger: 'manual', enqueued_at: NOW.toISOString() },
    ],
  }
  await openPage(page, '/admin/sync')
  await expect(row(page, 'UGC').getByText('File 1').first()).toBeVisible()
  await expect(row(page, 'UGC').getByText('12:05')).toBeHidden()
})

test('synchronizing every source asks first and tells what it delays', async ({
  page,
}) => {
  const state = await mockSync(page)
  await openPage(page, '/admin/sync')
  await page.getByRole('button', { name: 'Tout synchroniser' }).click()
  const dialog = page.getByRole('dialog', { name: 'Tout synchroniser ?' })
  await expect(dialog).toContainText('23, l’une après l’autre')
  await expect(dialog).toContainText('≈ 23 min')
  await expect(dialog).toContainText('14:55')
  await expect(dialog).toContainText('UGC 14:35')
  await dialog.getByRole('button', { name: 'Annuler' }).click()
  expect(state.launches).toEqual([])

  await page.getByRole('button', { name: 'Tout synchroniser' }).click()
  await dialog.getByRole('button', { name: 'Tout synchroniser' }).click()
  await expect(
    page.getByRole('heading', { name: 'En cours et à suivre' }),
  ).toBeVisible()
  expect(state.launches).toEqual(['all?queue=true'])
})

test('the page works from the keyboard', async ({ page }, info) => {
  test.skip(info.project.name === 'mobile', 'no keyboard')
  const state = await mockSync(page)
  await openPage(page, '/admin/sync')
  await expect(page.getByRole('heading', { name: 'CGR' })).toBeVisible()
  await page.keyboard.press('ArrowDown')
  await expect(row(page, 'Pathé')).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(page.getByRole('heading', { name: 'UGC' })).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'UGC' })).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(row(page, 'UGC')).toBeFocused()

  await page.keyboard.press('/')
  await page.keyboard.type('r')
  await expect(page.getByRole('searchbox')).toHaveValue('r')
  expect(state.launches).toEqual([])
  await page.getByRole('searchbox').fill('')

  await page.getByRole('button', { name: 'Tout synchroniser' }).click()
  await page.keyboard.press('r')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  expect(state.launches).toEqual([])
  await page.keyboard.press('r')
  await expect(row(page, 'UGC')).toContainText('En cours')
  expect(state.launches).toEqual(['ugc?queue=true'])
})

test('filters and search narrow the sources', async ({ page }) => {
  await mockSync(page)
  await openPage(page, '/admin/sync')
  await page.getByRole('button', { name: 'Échec 1' }).click()
  await expect(page.locator('[data-source-key]')).toHaveCount(1)
  await page.getByRole('button', { name: 'Toutes 4' }).click()
  await page.getByRole('searchbox').fill('pathe')
  await expect(page.locator('[data-source-key]')).toHaveCount(1)
  await page.getByRole('searchbox').fill('zzz')
  await expect(page.getByText('Aucune source.')).toBeVisible()
})

test('a filter left while its address waits does not come back', async ({
  page,
}) => {
  await mockSync(page)
  await openPage(page, '/admin/sync')
  await expect(row(page, 'UGC')).toBeVisible()
  // The address waits for the session check.
  const answer = await holdSession(page)
  await page.getByRole('button', { name: 'Échec 1' }).click()
  await expect(page.locator('[data-source-key]')).toHaveCount(1)
  await page.getByRole('button', { name: 'Toutes 4' }).click()
  await answer()
  // A later address change shows what the first one left behind.
  await row(page, 'UGC').click()
  await expect(page).toHaveURL(/\/admin\/sync\?source=ugc$/)
  await expect(page.locator('[data-source-key]')).toHaveCount(4)
})

test('on a phone, Back closes the source and never overflows', async ({
  page,
}, info) => {
  test.skip(info.project.name !== 'mobile', 'the panel stays beside the table')
  await mockSync(page)
  await openPage(page, '/admin/sync')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await row(page, 'UGC').click()
  const panel = page.getByRole('dialog', { name: 'UGC' })
  await expect(panel.getByRole('button', { name: 'Relancer' })).toBeVisible()
  await expect(page).toHaveURL(/source=ugc/)
  await page.goBack()
  await expect(panel).toHaveCount(0)
  await expect(row(page, 'UGC')).toBeFocused()
  await row(page, 'UGC').click()
  await panel.getByRole('button', { name: 'Retour' }).click()
  await expect(panel).toHaveCount(0)
  await expect(page).toHaveURL(/\/admin\/sync$/)
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth - window.innerWidth,
    ),
  ).toBeLessThanOrEqual(0)
})

test('on a phone, closing a source while it opens stays on the page', async ({
  page,
}, info) => {
  test.skip(info.project.name !== 'mobile', 'the panel stays beside the table')
  await mockSync(page)
  await openPage(page, '/admin/sync')
  await expect(row(page, 'UGC')).toBeVisible()
  // The history entry waits for the session check.
  const answer = await holdSession(page)
  await row(page, 'UGC').click()
  const panel = page.getByRole('dialog', { name: 'UGC' })
  await panel.getByRole('button', { name: 'Retour' }).click()
  await answer()
  await expect(panel).toHaveCount(0)
  await expect(page).toHaveURL(/\/admin\/sync$/)
  await expect(row(page, 'UGC')).toBeVisible()
})

test('the state can be loaded again after a failure', async ({ page }) => {
  const state = await mockSync(page)
  state.fails = true
  await openPage(page, '/admin/sync')
  await expect(page.getByRole('alert')).toContainText(
    'Impossible de charger les synchronisations.',
  )
  state.fails = false
  await page.getByRole('button', { name: 'Réessayer' }).click()
  await expect(row(page, 'UGC')).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
})

import { test, expect, openPage } from './fixtures'
import { leaveByMenu } from './adminMenu'
import type { Page } from '@playwright/test'
import type {
  AdminSaveSyncScheduleRequest,
  AdminSyncScheduleItem,
  AdminSyncScheduleTarget,
} from '../app/types/api'

const TARGETS: AdminSyncScheduleTarget[] = [
  'ugc',
  'pathe',
  'cgr',
  'tmdb_upcoming_movies',
]

function schedule(
  id: string,
  target: AdminSyncScheduleTarget,
  time: string,
): AdminSyncScheduleItem {
  return {
    id,
    target,
    enabled: true,
    schedule: { kind: 'daily', time },
    next_runs: [],
    history: {
      median_duration_seconds: 120,
      max_duration_seconds: 360,
      recent_runs: [],
    },
  }
}

async function mockSchedules(page: Page) {
  const failed = schedule('3', 'cgr', '18:00')
  failed.history?.recent_runs.push({
    scheduled_for: '2026-12-21T17:00:00Z',
    wait_seconds: 0,
    attempts: [0, 1, 2].map((attempt) => ({
      attempt,
      state: 'failed',
      started_at: `2026-12-21T17:${attempt * 15 || '00'}:00Z`,
      finished_at: `2026-12-21T17:${attempt * 15 || '00'}:07Z`,
      error_code: 'provider_sync_failed',
      error_detail: 'showtime language is unknown',
    })),
  })
  const writes: string[] = []
  const state = {
    schedules: [
      schedule('1', 'ugc', '01:00'),
      schedule('2', 'pathe', '01:05'),
      failed,
    ],
    writes,
    refuse: '',
    listFails: false,
  }
  await page.route('**/api/v1/admin/**', async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    const method = request.method()
    if (path.endsWith('/session'))
      return route.fulfill({ json: { authenticated: true } })
    if (path.endsWith('/admin/syncs'))
      return route.fulfill({ json: { job: null, runs: [], queue: [] } })
    if (path.endsWith('/sync-schedules')) {
      if (state.listFails)
        return route.fulfill({
          status: 502,
          json: { error: { code: 'sync_schedule_failed', message: '' } },
        })
      return route.fulfill({
        json: {
          timezone: 'Europe/Paris',
          available_targets: TARGETS,
          schedules: state.schedules,
        },
      })
    }
    const match = /\/sync-schedules\/([a-z_]+)(?:\/(\d+))?$/.exec(path)
    const target = TARGETS.find((item) => item === match?.[1])
    if (!target) throw new Error(`Unexpected admin endpoint: ${path}`)
    const id = match?.[2] ?? '9'
    state.writes.push(`${method} ${target}/${match?.[2] ?? ''}`)
    if (state.refuse === id)
      return route.fulfill({
        status: 502,
        json: { error: { code: 'sync_schedule_failed', message: '' } },
      })
    if (method === 'DELETE') {
      state.schedules = state.schedules.filter((item) => item.id !== id)
      return route.fulfill({ status: 204 })
    }
    const input: AdminSaveSyncScheduleRequest = request.postDataJSON()
    const { history, ...saved } = { ...schedule(id, target, ''), ...input }
    state.schedules = [
      ...state.schedules.filter((item) => item.id !== id),
      { ...saved, history },
    ]
    return route.fulfill({ json: saved })
  })
  return state
}

const row = (page: Page, name: string) =>
  page.getByRole('row', { name, exact: true })
const save = (page: Page) => page.getByRole('button', { name: 'Enregistrer' })

test('sync schedules save every change at once and keep refused ones pending', async ({
  page,
}) => {
  const state = await mockSchedules(page)
  await openPage(page, '/admin/sync-schedules')
  await row(page, 'UGC 01:00').getByRole('switch').click()
  await row(page, 'Pathé 01:05').getByRole('switch').click()
  await expect(page.getByText('2 modifications')).toBeVisible()
  expect(state.writes).toEqual([])

  state.refuse = '1'
  await save(page).click()
  await expect(page.getByText('1 modification', { exact: true })).toBeVisible()
  expect(state.writes).toEqual(['PUT ugc/1', 'PUT pathe/2'])
  await expect(row(page, 'UGC 01:00')).toContainText(
    'Vos modifications sont conservées',
  )

  state.refuse = ''
  await save(page).click()
  await expect(page.getByText('1 enregistrée')).toBeVisible()
  await expect(save(page)).toHaveCount(0)
})

test('a sync schedule shows its own last run and is deleted after confirmation', async ({
  page,
}) => {
  const state = await mockSchedules(page)
  await openPage(page, '/admin/sync-schedules')
  await row(page, 'CGR 18:00').click()
  await expect(page.getByText('Échec · essai 3/3')).toBeVisible()
  await expect(page.getByText('showtime language is unknown')).toBeVisible()
  await page.getByRole('button', { name: 'Supprimer la planification' }).click()
  await page.getByRole('button', { name: 'Fermer' }).click()
  expect(state.writes).toEqual([])

  await save(page).click()
  const dialog = page.getByRole('dialog', { name: 'Supprimer' })
  await expect(dialog).toContainText('CGR 18:00')
  await dialog.getByRole('button', { name: 'Annuler' }).click()
  expect(state.writes).toEqual([])
  await save(page).click()
  await dialog.getByRole('button', { name: 'Supprimer et enregistrer' }).click()
  await expect(row(page, 'CGR 18:00')).toHaveCount(0)
  expect(state.writes).toEqual(['DELETE cgr/3'])
})

test('a source without sync schedule is planned from its row', async ({
  page,
}) => {
  const state = await mockSchedules(page)
  await openPage(page, '/admin/sync-schedules')
  await page
    .getByRole('button', { name: 'Planifier TMDB - Prochainement' })
    .click()
  const time = page.getByLabel('Heure', { exact: true })
  await time.fill('0h30')
  await time.press('Enter')
  await expect(time).toHaveValue('00:30')
  await page.getByRole('button', { name: 'Fermer' }).click()
  await save(page).click()
  await expect(row(page, 'TMDB - Prochainement 00:30')).toBeVisible()
  expect(state.writes).toEqual(['POST tmdb_upcoming_movies/'])
})

test('leaving with unsaved sync schedules asks first', async ({ page }) => {
  await mockSchedules(page)
  await openPage(page, '/admin/sync-schedules')
  await row(page, 'UGC 01:00').getByRole('switch').click()
  page.once('dialog', (dialog) => dialog.dismiss())
  await leaveByMenu(page)
  await expect(page.getByText('1 modification', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Annuler' }).click()
  await leaveByMenu(page)
  await expect(page).toHaveURL(/\/admin$/)
})

test('a link opens one sync schedule, a source without any, or a filter', async ({
  page,
}) => {
  await mockSchedules(page)
  await openPage(page, '/admin/sync-schedules?schedule=schedule-2')
  await expect(page.getByLabel('Heure', { exact: true })).toHaveValue('01:05')
  // The address only names it once.
  await expect(page).toHaveURL(/\/admin\/sync-schedules$/)

  await openPage(
    page,
    '/admin/sync-schedules?schedule=source-tmdb_upcoming_movies',
  )
  const source = page.locator(
    '[data-schedule-key="source-tmdb_upcoming_movies"]',
  )
  await expect(source).toBeInViewport()
  await expect(page).toHaveURL(/\/admin\/sync-schedules$/)

  await openPage(page, '/admin/sync-schedules?filter=failed')
  await expect(row(page, 'CGR 18:00')).toBeVisible()
  await expect(row(page, 'UGC 01:00')).toHaveCount(0)
})

test('sync schedules can be loaded again after a failure', async ({ page }) => {
  const state = await mockSchedules(page)
  state.listFails = true
  await openPage(page, '/admin/sync-schedules')
  await expect(page.getByRole('alert')).toContainText('n’ont pas pu être')
  state.listFails = false
  await page.getByRole('button', { name: 'Réessayer' }).click()
  await expect(row(page, 'UGC 01:00')).toBeVisible()
})

test('sync schedules are managed from the keyboard and in bulk', async ({
  page,
}, info) => {
  test.skip(info.project.name === 'mobile', 'no keyboard nor selection')
  const state = await mockSchedules(page)
  await openPage(page, '/admin/sync-schedules')
  await expect(row(page, 'UGC 01:00')).toBeVisible()
  await page.keyboard.press('ArrowDown')
  await expect(row(page, 'UGC 01:00')).toBeFocused()
  await page.keyboard.press('+')
  await page.keyboard.press('+')
  // The row moved below Pathé and kept the focus.
  await expect(row(page, 'UGC 01:10')).toBeFocused()
  await page.keyboard.press('Space')
  await page.keyboard.press('ArrowUp')
  await page.keyboard.press('Space')
  await expect(page.getByText('2 sélectionnées')).toBeVisible()
  await page.getByRole('button', { name: 'Retarder de 5 minutes' }).click()
  await expect(row(page, 'UGC 01:15')).toBeVisible()
  await expect(row(page, 'Pathé 01:10')).toBeVisible()
  await page.keyboard.press('Escape')

  await page.keyboard.press('/')
  await page.keyboard.type('ugc')
  await expect(page.getByText('2 modifications')).toBeVisible()
  // Letters typed in the search field are not shortcuts: no panel opened.
  await expect(page.getByRole('heading', { name: 'UGC' })).toHaveCount(0)
  await page.keyboard.press('Control+s')
  await expect(page.getByText('2 enregistrées')).toBeVisible()
  expect(state.writes.toSorted()).toEqual(['PUT pathe/2', 'PUT ugc/1'])
})

test('deleting selected sync schedules clears them from the selection', async ({
  page,
}, info) => {
  test.skip(info.project.name === 'mobile', 'no selection')
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  page.on('console', (message) => {
    if (message.type() === 'error' && message.text().includes('TypeError'))
      errors.push(message.text())
  })
  await mockSchedules(page)
  await openPage(page, '/admin/sync-schedules')
  await row(page, 'UGC 01:00').getByRole('checkbox').click()
  await row(page, 'Pathé 01:05').getByRole('checkbox').click()
  await expect(page.getByText('2 sélectionnées')).toBeVisible()
  await page.getByRole('button', { name: 'Supprimer', exact: true }).click()
  await save(page).click()
  await page
    .getByRole('dialog', { name: 'Supprimer' })
    .getByRole('button', { name: 'Supprimer et enregistrer' })
    .click()
  await expect(row(page, 'Pathé 01:05')).toHaveCount(0)
  await expect(page.getByText(/sélectionnées?$/)).toHaveCount(0)
  await expect(row(page, 'CGR 18:00')).toBeVisible()
  expect(errors).toEqual([])
})

test('sync schedules are saved from a field with Ctrl+S', async ({
  page,
}, info) => {
  const state = await mockSchedules(page)
  await openPage(page, '/admin/sync-schedules')
  // Runs after the page: tells whether the browser would save the page.
  await page.evaluate(() => {
    window.addEventListener('keydown', (event) => {
      if (event.key === 's' && !event.defaultPrevented)
        document.title = 'browser save'
    })
  })

  // In the panel, a dialog on mobile: the time is taken without leaving it.
  await row(page, 'UGC 01:00').click()
  const time = page.getByLabel('Heure', { exact: true })
  await time.fill('0h30')
  await time.press('Control+s')
  await expect(page.getByText('1 enregistrée')).toBeVisible()
  await expect(time).toHaveValue('00:30')
  await expect(time).toBeFocused()
  expect(state.writes).toEqual(['PUT ugc/1'])
  expect(state.schedules.find((item) => item.id === '1')?.schedule).toEqual({
    kind: 'daily',
    time: '00:30',
  })

  await time.fill('99')
  await time.press('Meta+s')
  await expect(page.getByText('1 refusée')).toBeAttached()
  await expect(time).toHaveAttribute('aria-invalid', 'true')
  await expect(time).toHaveValue('99')
  expect(state.writes).toHaveLength(1)
  await time.fill('0h30')
  await time.press('Enter')

  // A deletion still asks first, and Ctrl+S does not confirm it.
  await page.getByRole('button', { name: 'Fermer' }).click()
  await row(page, 'CGR 18:00').click()
  await page.getByRole('button', { name: 'Supprimer la planification' }).click()
  await page.keyboard.press('Control+s')
  const dialog = page.getByRole('dialog', { name: 'Supprimer' })
  await expect(dialog).toContainText('CGR 18:00')
  await page.keyboard.press('Control+s')
  await expect(dialog).toBeVisible()
  expect(state.writes).toHaveLength(1)
  await dialog.getByRole('button', { name: 'Supprimer et enregistrer' }).click()
  await expect(row(page, 'CGR 18:00')).toHaveCount(0)
  expect(state.writes).toEqual(['PUT ugc/1', 'DELETE cgr/3'])

  // In the table; an invalid time stays pending while the others are saved.
  if (info.project.name !== 'mobile') {
    await row(page, 'UGC 00:30').getByRole('switch').click()
    await page
      .getByRole('button', { name: 'Modifier l’heure de Pathé 01:05' })
      .click()
    const typed = page.getByLabel('Heure de Pathé 01:05')
    await typed.fill('25h')
    await typed.press('Control+s')
    await expect(page.getByText('1 refusée')).toBeVisible()
    await expect(page.getByText('1 enregistrée')).toBeVisible()
    await expect(row(page, 'Pathé 25h')).toBeFocused()
    await page
      .getByRole('button', { name: 'Modifier l’heure de Pathé 25h' })
      .click()
    await page.getByLabel('Heure de Pathé 25h').fill('1h20')
    await page.getByLabel('Heure de Pathé 25h').press('Control+s')
    await expect(page.getByText('1 enregistrée')).toBeVisible()
    await expect(row(page, 'Pathé 01:20')).toBeFocused()
    expect(state.writes.slice(2)).toEqual(['PUT ugc/1', 'PUT pathe/2'])
  }
  await expect(page).not.toHaveTitle('browser save')
})

test('sync schedules fit the screen width', async ({ page }) => {
  await mockSchedules(page)
  await openPage(page, '/admin/sync-schedules')
  await expect(row(page, 'UGC 01:00')).toBeVisible()
  const overflow = () =>
    page.evaluate(
      () => document.documentElement.scrollWidth - window.innerWidth,
    )
  expect(await overflow()).toBeLessThanOrEqual(0)
  await row(page, 'UGC 01:00').click()
  await expect(page.getByRole('heading', { name: 'UGC' })).toBeVisible()
  expect(await overflow()).toBeLessThanOrEqual(0)
})

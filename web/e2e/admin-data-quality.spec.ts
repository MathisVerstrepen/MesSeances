import { test, expect, openPage } from './fixtures'
import type { Page } from '@playwright/test'
import type { AdminDataQualityResponse } from '../app/types/api'
import { dataQuality } from '../tests/helpers/adminDataQuality'
import { SUMMARY_NOW } from '../tests/helpers/adminSummary'

interface DataQualityMock {
  /** Null when the API cannot answer. */
  answer: AdminDataQualityResponse | null
  /** The next change is refused: the alert is closed. */
  refused: boolean
  changes: string[]
}

async function mockDataQuality(page: Page) {
  const state: DataQualityMock = {
    answer: dataQuality(),
    refused: false,
    changes: [],
  }
  await page.clock.setFixedTime(SUMMARY_NOW)
  await page.route('**/api/v1/admin/**', (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path.endsWith('/session'))
      return route.fulfill({ json: { authenticated: true } })
    if (path.endsWith('/admin/data-quality') && state.answer)
      return route.fulfill({ json: state.answer })
    const id = /\/data-quality\/alerts\/(\d+)\/dismissal$/.exec(path)?.[1]
    if (id && state.refused)
      return route.fulfill({
        status: 404,
        json: { error: { code: 'alert_not_found', message: '' } },
      })
    if (id && state.answer) {
      state.changes.push(
        [request.method(), id, request.postData()].filter(Boolean).join(' '),
      )
      const { alerts, dismissed } = state.answer
      state.answer = {
        ...state.answer,
        alerts: alerts.filter((alert) => alert.id !== id),
        dismissed: dismissed.filter((alert) => alert.id !== id),
      }
      return route.fulfill({ status: 204 })
    }
    return route.fulfill({
      status: 503,
      json: { error: { code: 'data_quality_unavailable', message: '' } },
    })
  })
  return state
}

const check = (page: Page, name: string) => page.getByRole('region', { name })
const view = (page: Page, name: string) =>
  page
    .getByRole('group', { name: 'Alertes affichées' })
    .getByRole('button', { name })
const row = (page: Page, name: string) =>
  page.getByRole('listitem').filter({ hasText: name })

async function expectNoSideScroll(page: Page) {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true)
}

test('alerts are grouped by check with their cinema and its links', async ({
  page,
}) => {
  await mockDataQuality(page)
  await openPage(page, '/admin/data-quality')
  await expect(
    page.getByRole('main').getByRole('heading', { level: 2 }),
  ).toHaveText([
    'Cinéma qui se vide',
    'Presque aucune séance',
    'Deux films dans la même salle à la même heure',
    'Aucun lien de réservation',
  ])
  await expect(page.getByText('Évaluée à 13:02')).toBeVisible()
  const cafe = row(page, 'Café des Images')
  await expect(cafe).toContainText('Hérouville-Saint-Clair · Cotecine')
  await expect(cafe).toContainText(
    '1 séance sur 7 jours, contre 69 par semaine d’habitude',
  )
  await expect(cafe).toContainText('depuis le 22 déc.')
  await expect(cafe.getByRole('link', { name: /^Page/ })).toHaveAttribute(
    'href',
    '/cinema/cotecine-4019',
  )
  await expect(cafe.getByRole('link', { name: /^Source/ })).toHaveAttribute(
    'href',
    '/admin/sync-sources?cinema=cotecine-4019',
  )
  // It has no public page any more.
  const gone = row(page, 'Le Cézanne')
  await expect(gone.getByRole('link', { name: /^Page/ })).toHaveCount(0)
  await expect(gone.getByRole('link', { name: /^Source/ })).toHaveAttribute(
    'href',
    '/admin/sync?source=pathe',
  )
  await expectNoSideScroll(page)
  await page.setViewportSize({ width: 320, height: 640 })
  await expectNoSideScroll(page)

  await view(page, 'Importantes 2').click()
  await expect(page).toHaveURL(/\?etat=importantes$/)
  await expect(
    page.getByRole('main').getByRole('heading', { level: 2 }),
  ).toHaveCount(1)
})

test('an alert is declared normal with a reason and an end', async ({
  page,
}) => {
  const state = await mockDataQuality(page)
  await openPage(page, '/admin/data-quality')
  const open = page.getByRole('button', {
    name: 'C’est normal pour Café des Images',
  })
  await open.click()
  const dialog = page.getByRole('dialog', { name: 'C’est normal' })
  await expect(dialog.getByLabel('Motif')).toBeFocused()
  const confirm = dialog.getByRole('button', { name: 'Écarter l’alerte' })
  await expect(confirm).toBeDisabled()
  await expectNoSideScroll(page)
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(open).toBeFocused()

  await open.click()
  await dialog.getByLabel('Motif').fill('  Fermé  ')
  await dialog.getByLabel('Jusqu’au (facultatif)').fill('2027-02-02')
  state.refused = true
  await confirm.click()
  await expect(dialog.getByRole('alert')).toContainText(
    'Cette alerte n’est plus dans la liste.',
  )
  state.refused = false
  await confirm.click()
  await expect(dialog).toHaveCount(0)
  await expect(page.getByRole('status')).toHaveText(
    'Café des Images : alerte écartée',
  )
  await expect(row(page, 'Café des Images')).toHaveCount(0)
  expect(state.changes).toEqual([
    'PUT 1 {"reason":"Fermé","until":"2027-02-02"}',
  ])
})

test('dismissed alerts keep their reason and can be restored', async ({
  page,
}) => {
  const state = await mockDataQuality(page)
  await openPage(page, '/admin/data-quality?etat=ecartees')
  await expect(row(page, 'Le Molière')).toContainText('« Fermé pour travaux »')
  await expect(row(page, 'Le Molière')).toContainText(
    'Écartée le 23 déc. · jusqu’au 2 févr. 2027',
  )
  await expect(row(page, 'Utopia Bordeaux')).toContainText(
    'sans date de fin · problème disparu',
  )
  await expectNoSideScroll(page)
  await page
    .getByRole('button', { name: 'Rétablir l’alerte de Le Molière' })
    .click()
  await expect(row(page, 'Le Molière')).toHaveCount(0)
  expect(state.changes).toEqual(['DELETE 7'])
})

test('the cinemas that cannot be judged yet are counted', async ({ page }) => {
  const state = await mockDataQuality(page)
  state.answer = dataQuality({ undetermined: 54 })
  await openPage(page, '/admin/data-quality')
  await expect(
    page.getByText('54 cinémas en attente du programme de mercredi'),
  ).toBeVisible()
  await expectNoSideScroll(page)
})

test('the address opens one alert', async ({ page }) => {
  await mockDataQuality(page)
  await openPage(page, '/admin/data-quality?alerte=6')
  await expect(page.locator('#alerte-6')).toHaveAttribute(
    'aria-current',
    'true',
  )
  await expect(page.locator('#alerte-6')).toBeInViewport()
})

test('nothing to show and no answer are not the same', async ({ page }) => {
  const state = await mockDataQuality(page)
  state.answer = null
  await openPage(page, '/admin/data-quality')
  await expect(page.getByRole('alert')).toContainText(
    'Les alertes de qualité sont temporairement indisponibles.',
  )
  state.answer = dataQuality({ alerts: [], dismissed: [] })
  await page.getByRole('button', { name: 'Réessayer' }).click()
  await expect(
    page.getByRole('heading', { name: 'Aucune alerte' }),
  ).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
  state.answer = dataQuality({ evaluated_at: null, alerts: [], dismissed: [] })
  await page.getByRole('button', { name: 'Actualiser' }).click()
  await expect(
    page.getByRole('heading', { name: 'Première évaluation à venir' }),
  ).toBeVisible()
})

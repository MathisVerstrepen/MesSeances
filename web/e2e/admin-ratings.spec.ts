import { test, expect, openPage } from './fixtures'
import type { Page } from '@playwright/test'
import type { AdminRatingsResponse } from '../app/types/api'
import { ratingRun, ratingsOverview } from '../tests/helpers/adminRatings'
import { SUMMARY_NOW } from '../tests/helpers/adminSummary'

const PROBLEM = {
  tmdb_id: 389,
  title: '12 Hommes en colère',
  status: 'mismatch' as const,
  url: 'https://letterboxd.com/film/12-angry-men/',
  checked_at: '2026-12-24T05:00:00Z',
  next_check_at: '2026-12-31T05:00:00Z',
}

const overview = () =>
  ratingsOverview({
    allocine: {
      running: true,
      runs: [
        ratingRun({
          finished_at: null,
          outcome: null,
          total: 1000,
          rated: 240,
          unrated: 10,
          not_found: 0,
          mismatch: 0,
        }),
      ],
    },
    letterboxd: {
      runs: [ratingRun({ outcome: 'blocked' }), ratingRun()],
      films: {
        rated: 592,
        unrated: 207,
        not_found: 0,
        mismatch: 1,
        failed: 0,
      },
      problems: [PROBLEM],
    },
  })

interface RatingsMock {
  /** Null when the API cannot answer. */
  answer: AdminRatingsResponse | null
}

async function mockRatings(page: Page) {
  const state: RatingsMock = { answer: overview() }
  await page.clock.setFixedTime(SUMMARY_NOW)
  await page.route('**/api/v1/admin/**', (route) => {
    const path = new URL(route.request().url()).pathname
    if (path.endsWith('/session'))
      return route.fulfill({ json: { authenticated: true } })
    if (path.endsWith('/admin/ratings') && state.answer)
      return route.fulfill({ json: state.answer })
    return route.fulfill({
      status: 503,
      json: { error: { code: 'internal_error', message: '' } },
    })
  })
  return state
}

const site = (page: Page, name: string) =>
  page.getByRole('table').getByRole('button', { name, exact: true })

async function expectNoSideScroll(page: Page) {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true)
}

test('the page shows how the reading of each site goes', async ({
  page,
}, info) => {
  await mockRatings(page)
  await openPage(page, '/admin/ratings')
  const table = page.getByRole('table')
  await expect(table.getByRole('rowheader')).toHaveText([
    'AlloCiné',
    'UGC',
    'SensCritique',
    'IMDb',
    'Letterboxd',
  ])
  await expect(table.getByRole('row', { name: /AlloCiné/ })).toContainText(
    'En cours',
  )
  await expect(table.getByRole('row', { name: /Letterboxd/ })).toContainText(
    'Échec',
  )
  await expect(table.getByRole('row', { name: /Letterboxd/ })).toContainText(
    '592 / 2 149',
  )
  await expectNoSideScroll(page)

  const panel = page.getByRole(
    info.project.name === 'desktop' ? 'complementary' : 'dialog',
    { name: 'Letterboxd' },
  )
  if (info.project.name === 'desktop')
    // The failing site is open without asking.
    await expect(site(page, 'Letterboxd')).toHaveAttribute(
      'aria-expanded',
      'true',
    )
  else await site(page, 'Letterboxd').click()
  await expect(
    panel.getByText('Les notes déjà lues restent affichées.'),
  ).toBeVisible()
  await expect(
    panel.getByRole('link', { name: `Identité de ${PROBLEM.title}` }),
  ).toHaveAttribute('href', '/admin/tmdb-matches?tab=matched&q=389')
  await expect(
    panel.getByRole('link', { name: `Page de ${PROBLEM.title}` }),
  ).toHaveAttribute('href', PROBLEM.url)
  await expectNoSideScroll(page)
  if (info.project.name === 'desktop') return
  await page.setViewportSize({ width: 320, height: 640 })
  await expectNoSideScroll(page)
  await panel.getByRole('button', { name: 'Retour' }).click()
  await expect(panel).toHaveCount(0)
  await expectNoSideScroll(page)
})

test('the address opens a site', async ({ page }) => {
  await mockRatings(page)
  await openPage(page, '/admin/ratings?site=allocine')
  await expect(
    page.getByRole('group', { name: 'Lecture en cours' }),
  ).toContainText('250 / 1 000')
})

test('a failed answer keeps the last state and can be tried again', async ({
  page,
}) => {
  const state = await mockRatings(page)
  state.answer = null
  await openPage(page, '/admin/ratings')
  await expect(page.getByRole('alert')).toBeVisible()
  state.answer = overview()
  await page.getByRole('button', { name: 'Réessayer' }).click()
  await expect(site(page, 'UGC')).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
  state.answer = null
  await page.getByRole('button', { name: 'Actualiser' }).click()
  await expect(page.getByRole('alert')).toContainText('État de 14:32')
  await expect(site(page, 'UGC')).toBeVisible()
})

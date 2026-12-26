import type { Page } from '@playwright/test'
import type { AdminSummaryResponse } from '../app/types/api'
import { adminSummary } from '../tests/helpers/adminSummary'

export const adminMenu = (page: Page) =>
  page.getByRole('dialog', { name: 'Menu d’administration' })

/** Answers the numbers of the home page and of the menu; `null` fails. */
export async function mockAdminSummary(
  page: Page,
  answer: () => AdminSummaryResponse | null = adminSummary,
) {
  const reads: string[] = []
  await page.route('**/api/v1/admin/summary*', (route) => {
    reads.push(new URL(route.request().url()).search)
    const json = answer()
    return json
      ? route.fulfill({ json })
      : route.fulfill({
          status: 500,
          json: { error: { code: 'internal_error', message: '' } },
        })
  })
  return reads
}

/** Leaves an admin page as people do: through its menu. */
export async function leaveByMenu(page: Page) {
  await mockAdminSummary(page)
  await page
    .getByRole('button', { name: 'Administration', exact: true })
    .click()
  await adminMenu(page).getByRole('link', { name: 'Accueil' }).click()
}

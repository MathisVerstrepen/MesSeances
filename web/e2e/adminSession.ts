import type { Page } from '@playwright/test'

/**
 * Keeps the admin session check of the next navigation waiting. The returned
 * function waits for that check, then lets every answer through.
 */
export async function holdSession(page: Page) {
  let release = () => {}
  const released = new Promise<void>((resolve) => (release = resolve))
  const asked = page.waitForRequest('**/api/v1/admin/session')
  await page.route('**/api/v1/admin/session', async (route) => {
    await released
    await route.fulfill({ json: { authenticated: true } })
  })
  return async () => {
    await asked
    release()
  }
}

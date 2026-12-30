import { test, expect, openPage } from './fixtures'

test('the developer page shows its examples, reference and terms', async ({
  page,
}) => {
  let fail = true
  await page.route('**/api/v1/theaters?near=*', async (route) => {
    await (fail
      ? route.fulfill({
          status: 503,
          json: { error: { code: 'schedule_unavailable', message: 'x' } },
        })
      : route.fulfill({
          json: [
            {
              id: 'near-1',
              slug: 'near-1',
              name: 'Cinéma du coin',
              city: 'Lille',
              distance_km: 1.2,
              available_dates: [],
            },
          ],
        }))
  })
  await openPage(page, '/developpeurs')
  const examples = page.getByTestId('api-examples')
  await expect(examples.getByRole('alert')).toHaveCount(0)
  await expect(examples.getByLabel('Ville')).toHaveValue('0')
  await expect(examples).toContainText('/api/v1/cities/lille/programme?date=')

  // A failed example explains itself and can be asked again.
  await examples
    .getByRole('button', { name: 'Les cinémas autour d’un point' })
    .click()
  await expect(examples.getByRole('alert')).toBeVisible()
  fail = false
  await examples.getByRole('button', { name: 'Réessayer' }).click()
  await expect(examples.getByRole('alert')).toHaveCount(0)
  await expect(
    examples.getByRole('heading', { name: 'Cinéma du coin' }),
  ).toBeVisible()

  await examples.getByRole('button', { name: 'Python' }).click()
  await expect(examples).toContainText("'near': '50.637,3.064'")

  const route = page.locator('#reference details')
  await expect(route).toHaveCount(1)
  const marker = route.locator('summary [aria-hidden]')
  await expect(marker.getByText('+')).toBeVisible()
  await route.locator('summary').press('Enter')
  await expect(marker.getByText('−')).toBeVisible()
  await expect(marker.getByText('+')).toBeHidden()
  await expect(route).toContainText('texte, obligatoire')
  await expect(route).toContainText('distance_km')

  await page.getByText('Lire le texte complet').click()
  await expect(page.getByText('Conditions de fixture.')).toBeVisible()

  await page
    .getByRole('contentinfo')
    .getByRole('link', { name: 'Agents IA' })
    .click()
  await expect(page).toHaveURL(/\/agents$/)
  await page
    .getByRole('main')
    .getByRole('link', { name: 'API publique' })
    .click()
  await expect(page).toHaveURL(/\/developpeurs$/)
})

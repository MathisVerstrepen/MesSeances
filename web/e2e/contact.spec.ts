import { test, expect, openPage } from './fixtures'

test('the contact form keeps the draft on failure and confirms a sent message', async ({
  page,
}) => {
  const bodies: unknown[] = []
  let status = 503
  await page.route('**/api/v1/contact', async (route) => {
    bodies.push(route.request().postDataJSON())
    await route.fulfill(
      status === 204
        ? { status }
        : {
            status,
            json: { error: { code: 'contact_unavailable', message: 'x' } },
          },
    )
  })
  await openPage(page, '/contact')
  const email = page.getByLabel('Votre e-mail')
  const message = page.getByLabel('Votre message')
  const send = page.getByRole('button', { name: 'Envoyer' })
  await email.fill('visiteur@example.com')
  await message.fill('Court')
  await message.press('End')
  await send.click()
  expect(bodies).toHaveLength(0)

  // Typed rather than filled: browsers only enforce minlength on user input.
  await message.pressSequentially(' puis assez long.')
  await send.click()
  await expect(page.getByRole('main').getByRole('alert')).toContainText(
    'contact@messeances.fr',
  )
  await expect(message).toHaveValue('Court puis assez long.')

  status = 204
  await send.click()
  const confirmation = page.getByText('Message envoyé')
  await expect(confirmation).toBeVisible()
  await expect(confirmation.locator('..')).toBeFocused()
  await expect(page.getByRole('main')).toContainText('visiteur@example.com')
  expect(bodies).toEqual(
    Array(2).fill({
      email: 'visiteur@example.com',
      message: 'Court puis assez long.',
      website: '',
    }),
  )
  await page.getByRole('button', { name: 'Écrire un autre message' }).click()
  await expect(message).toHaveValue('')
  await expect(email).toHaveValue('visiteur@example.com')
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth - window.innerWidth,
    ),
  ).toBeLessThanOrEqual(0)
})

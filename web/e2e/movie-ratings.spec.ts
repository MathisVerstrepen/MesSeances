import type { APIRequestContext, Page } from '@playwright/test'
import type {
  AccountRatingWeights,
  MovieRating,
  SaveAccountRatingWeights,
} from '../app/types/ratings'
import { ratingKeys } from '../app/utils/movieRatings'
import { expect, openPage, test } from './fixtures'
import { longTitleMovie, theater } from './data.mjs'

const film = `/film/${longTitleMovie.slug}`

function rating(
  key: MovieRating['key'],
  score: number,
  scale: number,
  detail: Partial<MovieRating> = {},
): MovieRating {
  return {
    key,
    kind: key === 'allocine_press' ? 'press' : 'audience',
    score,
    scale,
    count: 300,
    url: `https://example.test/${key}`,
    observed_at: '2026-12-26T09:00:00Z',
    ...detail,
  }
}

// 6 and 8 out of 10, then 9 from too few votes to count.
const ratings = [
  rating('allocine_press', 3, 5, {
    count: 6,
    reviews: [
      { outlet: 'Le Monde', score: 4 },
      { outlet: 'Télérama', score: 2 },
    ],
  }),
  rating('imdb', 8, 10),
  rating('letterboxd', 4.5, 5, {
    count: 12,
    votes: [0, 0, 0, 0, 0, 0, 0, 3, 6, 3],
  }),
]

async function mockRatings(page: Page) {
  await page.route(/\/api\/v1\/movies\/[^/]+\/ratings$/, (route) =>
    route.fulfill({ json: { ratings } }),
  )
  await page.route(/\/api\/v1\/ratings\/examples$/, (route) =>
    route.fulfill({
      json: {
        movies: [
          { slug: 'exemple', title: 'Exemple', poster_url: null, ratings },
        ],
      },
    }),
  )
}

/** Signs in and serves the weights from memory. */
async function signIn(page: Page, request: APIRequestContext) {
  const seeded = await request.post('/__playwright/scenario', {
    data: { enabled: true, state: 'complete', selected_ids: [theater.id] },
  })
  expect(seeded.ok()).toBeTruthy()
  const session = await (
    await request.get('/api/v1/auth/session', {
      headers: { 'Sec-Fetch-Site': 'same-origin' },
    })
  ).json()
  const username: string = session.account.username
  const writes: SaveAccountRatingWeights[] = []
  let value: AccountRatingWeights = {
    username,
    ignored: [],
    half: [],
    double: [],
  }
  await page.route(/\/api\/v1\/account\/rating-weights$/, async (route) => {
    if (route.request().method() === 'POST') {
      const body: SaveAccountRatingWeights = route.request().postDataJSON()
      writes.push(body)
      const list = (field: string) =>
        ratingKeys.filter((key) => field.split(',').includes(key))
      value = {
        username,
        ignored: list(body.ignored),
        half: list(body.half),
        double: list(body.double),
      }
    }
    return route.fulfill({ json: value })
  })
  await page.route(/\/api\/v1\/account$/, (route) =>
    route.fulfill({
      json: {
        ...session.account,
        google_email: null,
        pending_email: null,
        allowed_methods: ['password'],
      },
    }),
  )
  return writes
}

test('a film shows the average of its ratings, with the details of each site', async ({
  page,
}) => {
  await mockRatings(page)
  await openPage(page, film)
  const trigger = page.getByRole('button', { name: /^Note 7,0 sur 10/ })
  await expect(trigger).toBeVisible()
  await expect(trigger).toContainText('300 votes')
  const panel = page.getByRole('dialog', { name: /Moyenne de 2 notes/ })
  await expect(panel).toBeHidden()
  await trigger.focus()
  await trigger.press('Enter')
  await expect(panel).toBeVisible()
  await expect(
    panel.getByText('Trop peu pour compter', { exact: true }),
  ).toHaveCount(1)
  await expect(
    panel.getByRole('link', { name: 'IMDb, nouvel onglet' }),
  ).toHaveAttribute('href', 'https://example.test/imdb')
  // The average runs unbroken through the rows, the taller ones included.
  const gaps = await panel.locator('li[data-rating]').evaluateAll((rows) => {
    const lines = rows.map((row) =>
      row.querySelector('[style*="left"]')!.getBoundingClientRect(),
    )
    return lines.slice(1).map((line, index) => line.top - lines[index]!.bottom)
  })
  expect(gaps).toHaveLength(2)
  expect(Math.max(...gaps)).toBeLessThanOrEqual(1.5)
  const press = panel.getByRole('button', { name: /^AlloCiné presse/ })
  await press.click()
  await expect(press).toHaveAttribute('aria-expanded', 'true')
  await expect(panel.getByText('Télérama')).toBeVisible()
  await panel.getByRole('button', { name: /^Letterboxd/ }).click()
  await expect(
    panel.getByText(/^\s*% des votes :\s*4,5\s*sur 5\s*$/).locator('..'),
  ).toContainText('50')
  await page.keyboard.press('Escape')
  await expect(panel).toBeHidden()
  await expect(trigger).toBeFocused()
})

test('a film without ratings shows none', async ({ page }) => {
  const answered = page.waitForResponse(/\/ratings$/)
  await openPage(page, film)
  await answered
  await expect(page.getByRole('button', { name: /^Note / })).toHaveCount(0)
})

test('the ratings stay out of the page sent by the server', async ({
  request,
}) => {
  const html = await (await request.get(film)).text()
  expect(html).toContain(longTitleMovie.title)
  expect(html).not.toMatch(/Letterboxd|SensCritique, nouvel|sur 10/)
})

test('an account sets how much each rating counts, saved at once and applied to films', async ({
  page,
  request,
}) => {
  const writes = await signIn(page, request)
  await mockRatings(page)
  await openPage(page, film)
  await page.getByRole('button', { name: /^Note 7,0 sur 10/ }).click()
  await page.getByRole('link', { name: 'Modifier mes poids' }).click()
  const section = page.getByRole('region', { name: 'Note', exact: true })
  await expect(section).toBeVisible()
  const tab = (name: string) => page.getByRole('tab', { name, exact: true })
  await expect(tab('Note')).toHaveAttribute('aria-selected', 'true')
  await tab('Compte').click()
  await expect(page).toHaveURL(/\/compte\/parametres$/)
  await expect(page.getByRole('region', { name: 'Identité' })).toBeVisible()
  await expect(section).toBeHidden()
  await tab('Compte').press('ArrowRight')
  await expect(page).toHaveURL(/\?onglet=affichage$/)
  await expect(page.getByRole('region', { name: 'Affichage' })).toBeVisible()
  await tab('Affichage').press('ArrowRight')
  const choice = (name: string, value: string) =>
    section
      .getByRole('group', { name, exact: true })
      .getByRole('radio', { name: value, exact: true })
  await expect(choice('IMDb', 'Normal')).toBeChecked()
  await choice('IMDb', 'Plus').check()
  await expect(section.getByText('Vos poids', { exact: true })).toBeVisible()
  // (6 + 2 × 8) / 3
  await expect(section.getByText('7,3', { exact: true })).toBeVisible()
  await expect(section.getByText('Enregistré', { exact: true })).toBeVisible()
  expect(writes.at(-1)).toMatchObject({ ignored: '', half: '', double: 'imdb' })

  await openPage(page, film)
  await expect(
    page.getByRole('button', { name: /^Note 7,3 sur 10.*avec vos poids/ }),
  ).toBeVisible()

  await openPage(page, '/compte/parametres?onglet=note')
  await section.getByRole('button', { name: 'Rétablir par défaut' }).click()
  await expect(section.getByText('Poids par défaut')).toBeVisible()
  await expect(section.getByText('Enregistré', { exact: true })).toBeVisible()
  expect(writes.at(-1)).toMatchObject({ ignored: '', half: '', double: '' })
})

import { test, expect, openPage } from './fixtures'
import { leaveByMenu } from './adminMenu'
import type { Page } from '@playwright/test'
import type {
  AdminMovieItem,
  AdminMoviePatchRequest,
  AdminMoviePoster,
} from '../app/types/api'

const IMAGE = '<svg xmlns="http://www.w3.org/2000/svg" width="20" height="30"/>'

function movie(index: number): AdminMovieItem {
  const metadata = {
    title: `Film ${index}`,
    runtime_minutes: 90 + index,
    release_date: '2026-12-16',
    genres: ['Drame'],
    overview: `Synopsis ${index}`,
    poster_url: `https://image.tmdb.org/t/p/w500/auto${index}.jpg`,
    backdrop_url: null,
    trailer_vf_youtube_key: null,
    trailer_vo_youtube_key: null,
    non_film: null,
  }
  return {
    id: String(index),
    updated_at: '2026-12-24T10:00:00Z',
    showtime_count: 100 - index,
    automatic: metadata,
    values: metadata,
    overridden_fields: [],
  }
}

const posters: AdminMoviePoster[] = ['fr', 'en', null, 'ja'].map(
  (language, index) => ({
    url: `https://image.tmdb.org/t/p/w500/choice${index + 1}.jpg`,
    width: 1000,
    height: 1500,
    language,
  }),
)

/** A small in-memory movie list behind the admin API. */
async function mockMovies(page: Page) {
  const items = new Map([1, 2, 3, 4, 5].map((id) => [String(id), movie(id)]))
  const patches: Array<{ id: string; patch: AdminMoviePatchRequest }> = []
  const lists: URLSearchParams[] = []
  const failures = new Map<string, number>()

  function apply(id: string, patch: AdminMoviePatchRequest) {
    const item = items.get(id)
    if (!item) throw new Error(`Unknown movie ${id}`)
    const next = {
      ...item,
      updated_at: `2026-12-24T11:00:00.${patches.length + 1}Z`,
      values: { ...item.values, ...patch.overrides },
      overridden_fields: item.overridden_fields.concat(
        // SAFETY: the override keys are the metadata field names.
        Object.keys(
          patch.overrides ?? {},
        ) as AdminMovieItem['overridden_fields'],
      ),
    }
    items.set(id, next)
    return next
  }

  await page.route('https://image.tmdb.org/**', (route) =>
    route.fulfill({ contentType: 'image/svg+xml', body: IMAGE }),
  )
  await page.route('**/api/v1/admin/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    if (url.pathname.endsWith('/session'))
      return route.fulfill({ json: { authenticated: true } })
    if (url.pathname.endsWith('/posters'))
      return route.fulfill({ json: { posters } })
    if (request.method() === 'PATCH') {
      const id = url.pathname.split('/').at(-1) ?? ''
      const patch: AdminMoviePatchRequest = request.postDataJSON()
      patches.push({ id, patch })
      const failure = failures.get(id)
      if (failure) {
        failures.delete(id)
        return route.fulfill({
          status: failure,
          json: {
            error: {
              code:
                failure === 409
                  ? 'admin_movie_conflict'
                  : 'admin_movie_update_failed',
            },
          },
        })
      }
      return route.fulfill({ json: apply(id, patch) })
    }
    if (url.pathname.endsWith('/admin/movies')) {
      lists.push(url.searchParams)
      const search = url.searchParams.get('search') ?? ''
      const found = [...items.values()].filter((item) =>
        item.values.title.includes(search),
      )
      const totals = { all: 5, upcoming: 4, missing_poster: 0, incomplete: 1 }
      return route.fulfill({
        json: {
          items: found,
          total: found.length,
          limit: 50,
          offset: 0,
          totals,
        },
      })
    }
    throw new Error(`Unexpected admin endpoint: ${url.pathname}`)
  })
  return { patches, lists, failures, apply }
}

async function openEditor(page: Page, query = '') {
  await openPage(page, `/admin/movies${query}`)
  await expect(page.locator('.ag-row')).not.toHaveCount(0)
}

const film = (page: Page, title: string) =>
  page.getByRole('heading', { name: title, level: 2, exact: true })
const row = (page: Page, index: number) =>
  page.locator(`.ag-row[row-id="${index}"]`)

async function expectNoSideScroll(page: Page) {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true)
}

/** Whether the page kept the last Ctrl+S from opening the browser dialog. */
async function watchSaveKey(page: Page) {
  await page.evaluate(() => {
    window.addEventListener('keydown', (event) => {
      if (event.key === 's')
        document.body.dataset.saveKept = String(event.defaultPrevented)
    })
  })
  return async () => {
    const kept = await page.evaluate(() => {
      const value = document.body.dataset.saveKept
      delete document.body.dataset.saveKept
      return value
    })
    expect(kept).toBe('true')
  }
}

test.describe('desktop movie editor', () => {
  test.skip(({ isMobile }) => isMobile, 'desktop layout')

  test('changes a poster with the keyboard and moves to the next film', async ({
    page,
  }) => {
    const mock = await mockMovies(page)
    await openEditor(page)
    await expect(film(page, 'Film 1')).toBeVisible()
    expect(mock.lists[0]?.get('showtimes')).toBe('upcoming')
    expect(mock.lists[0]?.get('sort')).toBe('showtime_count')
    await expect(page.getByRole('button', { name: 'À venir 4' })).toBeVisible()
    await expectNoSideScroll(page)

    await page.keyboard.press('ArrowDown')
    await expect(film(page, 'Film 2')).toBeVisible()
    await expect(
      page.getByRole('button', { name: /^Affiche 2, EN/ }),
    ).toBeVisible()
    await page.keyboard.press('Digit2')
    await expect(
      page.getByRole('button', { name: /^Affiche 2, EN/ }),
    ).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByText('1 film modifié')).toBeVisible()
    expect(mock.patches).toEqual([])

    await page.keyboard.press('Control+Enter')
    await expect(film(page, 'Film 3')).toBeVisible()
    expect(mock.patches).toEqual([
      {
        id: '2',
        patch: {
          expected_updated_at: '2026-12-24T10:00:00Z',
          overrides: { poster_url: posters[1]!.url },
        },
      },
    ])
    await expect(row(page, 2).getByText('Manuel')).toBeVisible()
    await expect(page.getByText('1 film modifié')).toHaveCount(0)
  })

  test('other keys typed in a field or a cell stay there', async ({ page }) => {
    const mock = await mockMovies(page)
    await openEditor(page)
    const overview = page.getByRole('textbox', { name: 'Synopsis' })
    await overview.fill('')
    await overview.pressSequentially('1/2 3')
    await overview.press('ArrowDown')
    await expect(overview).toHaveValue('1/2 3')
    await expect(film(page, 'Film 1')).toBeVisible()
    expect(mock.patches).toEqual([])

    // A digit on a cell picks a poster; only a double-click edits.
    await row(page, 2).locator('[col-id="runtime_minutes"]').click()
    await page.keyboard.press('Digit3')
    await expect(page.locator('.ag-cell-inline-editing')).toHaveCount(0)
    await row(page, 2).locator('[col-id="runtime_minutes"]').dblclick()
    await page.keyboard.press('Control+A')
    await page.keyboard.type('123')
    await page.keyboard.press('Enter')
    await expect(row(page, 2).getByText('2h 03min')).toBeVisible()
    await expect(
      page.getByRole('textbox', { name: 'Durée (min)' }),
    ).toHaveValue('123')
  })

  test('saves while typing in the panel and goes on in the same field', async ({
    page,
  }) => {
    const mock = await mockMovies(page)
    await openEditor(page)
    const expectSaveKept = await watchSaveKey(page)
    const overview = page.getByRole('textbox', { name: 'Synopsis' })
    await overview.fill('Un')
    await overview.press('Control+s')
    await expect(page.getByText('1 film enregistré')).toBeVisible()
    await expectSaveKept()
    // The focus stays: digits go on in the text instead of picking posters.
    await expect(overview).toBeFocused()
    await page.keyboard.press('End')
    await page.keyboard.type(' 2')
    await page.keyboard.press('Meta+Enter')
    await expect(film(page, 'Film 2')).toBeVisible()
    await expect(overview).toBeFocused()
    await expect(overview).toHaveValue('Synopsis 2')
    expect(
      mock.patches.map(({ id, patch }) => [id, patch.overrides?.overview]),
    ).toEqual([
      ['1', 'Un'],
      ['1', 'Un 2'],
    ])

    // Nothing to save: still no browser dialog.
    await page.keyboard.press('Meta+s')
    await expectSaveKept()
    await page.getByLabel('Rechercher un titre').press('Control+s')
    await expectSaveKept()
    expect(mock.patches).toHaveLength(2)

    const type = page.getByLabel('Type de séance', { exact: true }).last()
    await type.selectOption({ label: 'Spectacle sur place' })
    await type.press('Control+s')
    await expect(page.getByText('1 film enregistré')).toBeVisible()
    await expect(type).toBeFocused()
  })

  test('explains an invalid value typed before a shortcut instead of sending it', async ({
    page,
  }) => {
    const mock = await mockMovies(page)
    await openEditor(page)
    const expectSaveKept = await watchSaveKey(page)
    const runtime = page.getByRole('textbox', { name: 'Durée (min)' })
    await runtime.fill('1h30')
    await runtime.press('Control+Enter')
    await expect(page.getByRole('alert')).toContainText('durée entière')
    await expect(runtime).toHaveAttribute('aria-invalid', 'true')
    await expect(runtime).toBeFocused()
    await expect(film(page, 'Film 1')).toBeVisible()
    await runtime.press('Control+s')
    await expectSaveKept()
    await runtime.fill('91')

    // A date typed halfway reads as empty: it must not erase the saved date.
    const date = page.getByLabel('Date de sortie', { exact: true })
    await date.focus()
    await page.keyboard.press('Backspace')
    await page.keyboard.press('Control+s')
    await expectSaveKept()
    await expect(page.getByRole('alert')).toContainText('date valide')
    await expect(date).toBeFocused()
    expect(mock.patches).toEqual([])

    // Cancelling leaves no fragment behind.
    await page.getByRole('button', { name: 'Annuler', exact: true }).click()
    await expect(date).toHaveValue('2026-12-16')
    await expect(page.getByRole('alert')).toHaveCount(0)

    await date.fill('2026-12-20')
    await date.press('Control+s')
    await expect(page.getByText('1 film enregistré')).toBeVisible()
    expect(mock.patches[0]?.patch.overrides?.release_date).toBe('2026-12-20')
  })

  test('saves a cell being edited, or explains why it cannot', async ({
    page,
  }) => {
    const mock = await mockMovies(page)
    await openEditor(page)
    const expectSaveKept = await watchSaveKey(page)
    const cell = (index: number, field: string) =>
      row(page, index).locator(`[col-id="${field}"]`)
    await cell(2, 'title').dblclick()
    await page.keyboard.press('Control+A')
    await page.keyboard.type('Titre 2')
    await page.keyboard.press('Control+s')
    await expect(page.getByText('1 film enregistré')).toBeVisible()
    await expectSaveKept()
    await expect(cell(2, 'title')).toContainText('Titre 2')
    await expect(page.locator('.ag-cell-inline-editing')).toHaveCount(0)

    await cell(3, 'runtime_minutes').dblclick()
    await page.keyboard.press('Control+A')
    await page.keyboard.type('123')
    await page.keyboard.press('Control+Enter')
    await expect(film(page, 'Film 4')).toBeVisible()
    expect(mock.patches.map(({ id, patch }) => [id, patch.overrides])).toEqual([
      ['2', { title: 'Titre 2' }],
      ['3', { runtime_minutes: 123 }],
    ])

    await cell(4, 'title').dblclick()
    await page.keyboard.press('Control+A')
    await page.keyboard.press('Delete')
    await page.keyboard.press('Control+Enter')
    await expect(page.getByRole('alert')).toHaveText('Indiquez un titre.')
    await page.getByRole('button', { name: 'Annuler', exact: true }).click()

    await cell(4, 'release_date').dblclick()
    await page.keyboard.press('Backspace')
    await page.keyboard.press('Control+s')
    await expect(page.getByRole('alert')).toContainText('date valide')
    expect(mock.patches).toHaveLength(2)
  })

  test('sets the type of several films and opens the one that fails', async ({
    page,
  }) => {
    const mock = await mockMovies(page)
    await openEditor(page)
    await row(page, 2).getByRole('checkbox').click()
    await row(page, 4)
      .getByRole('checkbox')
      .click({ modifiers: ['Shift'] })
    const panel = page.getByRole('region', { name: '3 films sélectionnés' })
    await panel
      .getByLabel('Type de séance')
      .selectOption({ label: 'Spectacle sur place' })
    await expect(panel.getByText('Film → Spectacle sur place')).toHaveCount(3)

    mock.failures.set('3', 500)
    await page.getByRole('button', { name: 'Enregistrer les 3' }).click()
    await expect(film(page, 'Film 3')).toBeVisible()
    await expect(page.getByRole('alert')).toHaveText(
      'Impossible d’enregistrer le film.',
    )
    await expect(page.getByText('1 film modifié')).toBeVisible()
    expect(mock.patches.map(({ id }) => id)).toEqual(['2', '3', '4'])

    await page.getByRole('heading', { level: 1 }).click()
    await page.keyboard.press('Control+s')
    await expect(page.getByText('1 film enregistré')).toBeVisible()
    await expect(page.getByRole('alert')).toHaveCount(0)
  })

  test('a conflict keeps what was typed', async ({ page }) => {
    const mock = await mockMovies(page)
    await openEditor(page)
    const overview = page.getByRole('textbox', { name: 'Synopsis' })
    await overview.fill('Mon texte')
    mock.apply('1', {
      expected_updated_at: '',
      overrides: { overview: 'Autre texte' },
    })
    mock.failures.set('1', 409)
    const save = page.getByRole('button', { name: 'Enregistrer et suivant' })
    await save.click()
    await expect(page.getByRole('alert')).toContainText('(Synopsis)')
    await expect(overview).toHaveValue('Mon texte')
    await expect(
      page.getByText('Enregistré entre-temps : Autre texte'),
    ).toBeVisible()
    await save.click()
    await expect(film(page, 'Film 2')).toBeVisible()
    expect(mock.patches.at(-1)?.patch).toEqual({
      expected_updated_at: '2026-12-24T11:00:00.1Z',
      overrides: { overview: 'Mon texte' },
    })
  })

  test('asks before leaving with unsaved changes', async ({ page }) => {
    await mockMovies(page)
    await openEditor(page)
    await page.getByRole('textbox', { name: 'Titre' }).fill('Autre titre')
    page.once('dialog', (dialog) => dialog.dismiss())
    await leaveByMenu(page)
    await expect(page).toHaveURL(/\/admin\/movies/)
    await expect(page.getByText('1 film modifié')).toBeVisible()
    page.once('dialog', (dialog) => dialog.accept())
    await page.getByRole('button', { name: 'Tout annuler' }).click()
    await expect(page.getByRole('textbox', { name: 'Titre' })).toHaveValue(
      'Film 1',
    )
  })

  test('a link with a search opens every film, and a new view drops the selection', async ({
    page,
  }) => {
    const mock = await mockMovies(page)
    await openEditor(page, '?q=Film%204')
    await expect(
      page.getByRole('button', { name: /^Tous/, pressed: true }),
    ).toBeVisible()
    expect(mock.lists[0]?.get('search')).toBe('Film 4')
    expect(mock.lists[0]?.has('showtimes')).toBe(false)
    await expect(film(page, 'Film 4')).toBeVisible()
    await page.keyboard.press('Space')
    await expect(film(page, '1 film sélectionné')).toBeVisible()
    await page.getByRole('button', { name: /^Incomplets/ }).click()
    await expect(film(page, 'Film 4')).toBeVisible()
    expect(mock.lists.at(-1)?.get('missing')).toBe('any')
    expect(mock.lists.at(-1)?.get('non_film')).toBe('film')
  })
})

test.describe('phone movie editor', () => {
  test.skip(({ isMobile }) => !isMobile, 'phone layout')

  test('opens a film over the list, saves it and comes back', async ({
    page,
  }) => {
    const mock = await mockMovies(page)
    await openEditor(page)
    await expectNoSideScroll(page)
    await expect(page.getByRole('checkbox')).toHaveCount(0)
    await row(page, 2).tap()
    const dialog = page.getByRole('dialog', { name: 'Film 2' })
    await dialog.getByRole('button', { name: /^Affiche 2, EN/ }).tap()
    await dialog.getByRole('button', { name: 'Enregistrer' }).tap()
    await expect(
      dialog.getByRole('button', { name: 'Enregistrer' }),
    ).toBeDisabled()
    expect(mock.patches.map(({ id }) => id)).toEqual(['2'])
    await expectNoSideScroll(page)
    await dialog.getByRole('button', { name: 'Retour à la liste' }).tap()
    await expect(dialog).toHaveCount(0)
    await expect(row(page, 2).getByText('Manuel')).toBeVisible()
  })

  test('saves with the keyboard inside the film dialog', async ({ page }) => {
    const mock = await mockMovies(page)
    await openEditor(page)
    const expectSaveKept = await watchSaveKey(page)
    await row(page, 1).tap()
    const dialog = page.getByRole('dialog', { name: 'Film 1' })
    const overview = dialog.getByRole('textbox', { name: 'Synopsis' })
    await overview.fill('Un')
    await overview.press('Control+s')
    await expect.poll(() => mock.patches.length).toBe(1)
    await expectSaveKept()
    await overview.fill('Deux')
    await overview.press('Control+Enter')
    await expect.poll(() => mock.patches.length).toBe(2)
    await expect(overview).toBeFocused()
    await expect(dialog).toBeVisible()
  })

  test('sorts and filters from the « Filtres » panel', async ({ page }) => {
    const mock = await mockMovies(page)
    await openEditor(page)
    await page.getByRole('button', { name: 'Filtres' }).tap()
    await page.getByLabel('Trier par').selectOption('title')
    await expect.poll(() => mock.lists.at(-1)?.get('sort')).toBe('title')
    await page.getByLabel('Genre').fill('Drame')
    await page.getByLabel('Genre').blur()
    await expect.poll(() => mock.lists.at(-1)?.get('genre')).toBe('Drame')
    expect(mock.lists.at(-1)?.get('sort')).toBe('title')
  })
})

test('a link opens one film among those of its search', async ({ page }) => {
  await mockMovies(page)
  await openEditor(page, '?q=Film&film=3')
  await expect(film(page, 'Film 3')).toBeVisible()
})

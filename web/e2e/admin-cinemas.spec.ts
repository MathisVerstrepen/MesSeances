import { test, expect, openPage } from './fixtures'
import { leaveByMenu } from './adminMenu'
import { holdSession } from './adminSession'
import type { Page, Request } from '@playwright/test'
import type { AdminTheater, ImageFocus } from '../app/types/api'

const SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="800"><rect width="1200" height="800" fill="#446"/></svg>'

function cinema(
  index: number,
  name: string,
  city: string,
  width = 0,
): AdminTheater {
  const path = `/api/v1/admin/theaters/scare/${index}/image`
  return {
    provider: 'scare',
    provider_theater_id: String(index),
    theater_id: `scare-${index}`,
    slug: `cinema-${index}`,
    name,
    city,
    address: `${index} rue du Test`,
    postal_code: '59000',
    upcoming_showtimes: 1000 - index,
    image_revision: width ? 1 : 0,
    image: width
      ? { url: `${path}/1`, width, height: 800, size_bytes: 1000 }
      : null,
  }
}

interface Edit {
  kind: string
  id: string
  body: string
}

/** A small in-memory cinema list behind the admin API. */
async function mockCinemas(page: Page) {
  const items = new Map(
    [
      cinema(1, 'Studio', 'Tours'),
      cinema(2, 'Le Rex', 'Pontivy'),
      cinema(3, 'Le Rex', 'Mamers'),
      cinema(4, 'Utopia', 'Bordeaux', 1200),
      cinema(5, 'Eldorado', 'Dijon', 2400),
    ].map((item) => [item.provider_theater_id, item]),
  )
  const edits: Edit[] = []
  const failures: { status: number; code: string }[] = []
  const lists: URLSearchParams[] = []

  function apply(id: string, request: Request) {
    const item = items.get(id)!
    const { pathname } = new URL(request.url())
    if (pathname.endsWith('/focus')) {
      const { focus }: { focus: ImageFocus | null } = request.postDataJSON()
      item.image = { ...item.image!, focus: focus ?? undefined }
    } else {
      item.image_revision++
      item.image =
        request.method() === 'DELETE'
          ? null
          : {
              url: `/api/v1/admin/theaters/scare/${id}/image/${item.image_revision}`,
              width: 2000,
              height: 1000,
              size_bytes: 1000,
            }
    }
    return { image_revision: item.image_revision, image: item.image }
  }

  await page.route('**/api/v1/admin/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    if (url.pathname.endsWith('/session'))
      return route.fulfill({ json: { authenticated: true } })
    if (url.pathname.endsWith('/admin/theaters')) {
      lists.push(url.searchParams)
      const list = [...items.values()]
      return route.fulfill({
        json: {
          items: list,
          total: list.length,
          limit: list.length,
          offset: 0,
          imports_enabled: true,
        },
      })
    }
    const [, id, action = ''] =
      /\/theaters\/scare\/(\d+)\/image(?:\/(.+))?$/.exec(url.pathname) ?? []
    if (!id) throw new Error(`Unexpected admin endpoint: ${url.pathname}`)
    if (request.method() === 'GET')
      return route.fulfill({ contentType: 'image/svg+xml', body: SVG })
    edits.push({
      kind: action || (request.method() === 'DELETE' ? 'remove' : 'upload'),
      id,
      body: request.postDataBuffer()?.toString('latin1') ?? '',
    })
    const failure = failures.shift()
    if (failure)
      return route.fulfill({
        status: failure.status,
        json: { error: { code: failure.code } },
      })
    return route.fulfill({ json: apply(id, request) })
  })
  return { items, edits, failures, lists }
}

async function photoFile(page: Page, name: string, width = 2000) {
  const data = await page.evaluate((size) => {
    const canvas = document.createElement('canvas')
    canvas.width = size
    canvas.height = size / 2
    canvas.getContext('2d')?.fillRect(0, 0, size / 2, size / 4)
    return canvas.toDataURL('image/png').split(',')[1]!
  }, width)
  return { name, mimeType: 'image/png', buffer: Buffer.from(data, 'base64') }
}

async function openCinemas(page: Page, query = '') {
  await openPage(page, `/admin/cinemas${query}`)
  await expect(rows(page)).not.toHaveCount(0)
}

const rows = (page: Page) =>
  page.getByRole('list', { name: 'Cinémas', exact: true }).getByRole('listitem')
const heading = (page: Page, name: string) =>
  page.getByRole('heading', { name, level: 2, exact: true })
const point = (page: Page) => page.getByRole('slider')
const chooseFile = (page: Page) =>
  page.locator('input[type="file"]:not([multiple])')

async function expectNoSideScroll(page: Page) {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true)
}

test.describe('desktop cinema photos', () => {
  test.skip(({ isMobile }) => isMobile, 'desktop layout')

  test('adds a framed photo with the keyboard and opens the next cinema', async ({
    page,
  }) => {
    const mock = await mockCinemas(page)
    await openCinemas(page)
    expect(mock.lists[0]?.get('all')).toBe('true')
    await expect(heading(page, 'Studio')).toBeVisible()
    await expect(rows(page)).toHaveCount(3)
    await expect(
      page.getByRole('button', { name: 'Trop petites 1' }),
    ).toBeVisible()
    await expectNoSideScroll(page)

    await page.keyboard.press('ArrowDown')
    await expect(page.getByText('2 rue du Test, 59000 Pontivy')).toBeVisible()
    await page.keyboard.press('ArrowUp')
    await chooseFile(page).setInputFiles(await photoFile(page, 'studio.png'))
    await expect(page.getByText('2 000 × 1 000 px')).toBeVisible()
    await point(page).press('ArrowRight')
    await point(page).press('Shift+ArrowUp')
    await expect(point(page)).toHaveAttribute(
      'aria-valuetext',
      '51 % depuis la gauche, 30 % depuis le haut',
    )
    // The arrow keys of the point do not change cinema.
    await expect(heading(page, 'Studio')).toBeVisible()
    await page.keyboard.press('Control+Enter')
    await expect(page.getByText('2 rue du Test, 59000 Pontivy')).toBeVisible()
    await expect(page.getByText('Photo enregistrée : Studio')).toBeVisible()
    await expect(rows(page)).toHaveCount(2)
    expect(mock.edits).toHaveLength(1)
    expect(mock.edits[0]).toMatchObject({ kind: 'upload', id: '1' })
    expect(mock.edits[0]!.body).toMatch(/name="focus_x"\s+51\s/)
    expect(mock.edits[0]!.body).toMatch(/name="focus_y"\s+30\s/)
  })

  test('sends a batch in sequence, once its replacements are confirmed', async ({
    page,
  }) => {
    const mock = await mockCinemas(page)
    await openCinemas(page)
    await page
      .locator('input[type="file"][multiple]')
      .setInputFiles([
        await photoFile(page, '01-studio.png'),
        await photoFile(page, '02-le-rex.png'),
        await photoFile(page, '03-utopia-bordeaux.png'),
        await photoFile(page, '04-eldorado.png', 1000),
        { name: 'casse.png', mimeType: 'image/png', buffer: Buffer.from('x') },
      ])
    const queue = page.getByRole('list', { name: 'Photos à envoyer' })
    await expect(queue.getByRole('listitem')).toHaveCount(5)
    await expect(queue.getByText('À associer')).toHaveCount(1)
    await expect(queue.getByText('Trop petite')).toHaveCount(1)
    await expect(queue.getByText('Illisible')).toHaveCount(1)
    await expect(heading(page, '02-le-rex.png')).toBeVisible()
    await page
      .getByRole('button', { name: 'Associer à Le Rex, Mamers' })
      .click()
    await expect(heading(page, 'Le Rex')).toBeVisible()

    mock.failures.push({ status: 422, code: 'cinema_image_invalid' })
    await page.keyboard.press('Control+s')
    const dialog = page.getByRole('dialog')
    await expect(
      dialog.getByRole('heading', { name: 'Remplacer 2 photos ?' }),
    ).toBeVisible()
    expect(mock.edits).toEqual([])
    await dialog.getByRole('button', { name: 'Remplacer' }).click()
    await expect(page.getByText('3 modifications enregistrées')).toBeVisible()
    expect(mock.edits.map(({ id }) => id)).toEqual(['1', '3', '4', '5'])
    // The refused file stays, with its reason.
    await expect(queue.getByRole('listitem')).toHaveCount(2)
    await queue.getByRole('button', { name: /Studio/ }).click()
    await expect(page.getByText('L’image est endommagée')).toBeVisible()

    await page.getByRole('button', { name: 'Tout retirer' }).click()
    await dialog.getByRole('button', { name: 'Tout retirer' }).click()
    await expect(queue).toHaveCount(0)
    await expect(page.getByRole('button', { name: /^À envoyer/ })).toHaveCount(
      0,
    )
  })

  test('imports a pasted link and keeps it after a failure', async ({
    page,
  }) => {
    const mock = await mockCinemas(page)
    await openCinemas(page)
    await page.evaluate(() => {
      const clipboardData = new DataTransfer()
      clipboardData.setData('text/plain', 'https://photos.example.test/a.jpg')
      document.body.dispatchEvent(
        new ClipboardEvent('paste', {
          clipboardData,
          bubbles: true,
          cancelable: true,
        }),
      )
    })
    const link = page.getByRole('textbox', { name: 'Lien HTTPS de l’image' })
    await expect(link).toHaveValue('https://photos.example.test/a.jpg')
    mock.failures.push({ status: 502, code: 'cinema_image_download_failed' })
    await page.getByRole('button', { name: 'Importer' }).click()
    await expect(page.getByText('Le téléchargement a échoué')).toBeVisible()
    await expect(link).toHaveValue('https://photos.example.test/a.jpg')
    await link.press('Control+Enter')
    await expect(page.getByText('Photo enregistrée : Studio')).toBeVisible()
    await expect(heading(page, 'Le Rex')).toBeVisible()
    expect(mock.edits.map(({ kind }) => kind)).toEqual(['import', 'import'])
    expect(JSON.parse(mock.edits[1]!.body)).toEqual({
      expected_revision: 0,
      url: 'https://photos.example.test/a.jpg',
    })
  })

  test('opens the cinema of a link, reframes, then deletes its photo', async ({
    page,
  }) => {
    const mock = await mockCinemas(page)
    await openCinemas(page, '?cinema=scare-4')
    await expect(heading(page, 'Utopia')).toBeVisible()
    await expect(page.getByRole('button', { name: /^Toutes/ })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    await expect(
      page.getByText('Trop petite, 1 800 px conseillés'),
    ).toBeVisible()
    await point(page).press('ArrowDown')
    await page.getByRole('button', { name: 'Enregistrer', exact: true }).click()
    await expect(page.getByText('Cadrage enregistré : Utopia')).toBeVisible()
    expect(JSON.parse(mock.edits[0]!.body)).toEqual({
      expected_revision: 1,
      focus: { x: 50, y: 41 },
    })
    await page.getByRole('button', { name: 'Cadrage par défaut' }).click()
    await page.getByRole('button', { name: 'Enregistrer', exact: true }).click()
    await expect.poll(() => mock.edits.length).toBe(2)
    expect(JSON.parse(mock.edits[1]!.body).focus).toBeNull()

    await page.getByRole('button', { name: 'Supprimer' }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByRole('button', { name: 'Annuler' })).toBeFocused()
    await dialog.getByRole('button', { name: 'Supprimer' }).click()
    await expect(page.getByText('Photo supprimée : Utopia')).toBeVisible()
    await expect(heading(page, 'Déposer ou coller une photo')).toHaveCount(0)
    await expect(page.getByText('Déposer ou coller une photo')).toBeVisible()
  })

  test('warns before leaving with an unsent photo', async ({ page }) => {
    await mockCinemas(page)
    await openCinemas(page)
    await chooseFile(page).setInputFiles(await photoFile(page, 'studio.png'))
    await expect(point(page)).toBeVisible()
    const message = page.waitForEvent('dialog').then(async (dialog) => {
      await dialog.dismiss()
      return dialog.message()
    })
    await leaveByMenu(page)
    expect(await message).toContain('non envoyés')
    await expect(point(page)).toBeVisible()
  })

  test('filters without losing what is typed and resets an empty list', async ({
    page,
  }) => {
    await mockCinemas(page)
    await openCinemas(page)
    await page.keyboard.press('/')
    await page.keyboard.type('mamers ')
    await expect(rows(page)).toHaveCount(1)
    await expect(page).toHaveURL(/q=mamers/)
    await expect(page.getByLabel('Cinéma ou ville')).toHaveValue('mamers ')
    await page.keyboard.type('introuvable')
    await expect(
      page.getByText('Aucun cinéma ne correspond aux filtres'),
    ).toBeVisible()
    await page.getByRole('button', { name: 'Réinitialiser' }).click()
    await expect(rows(page)).toHaveCount(3)
  })
})

test.describe('phone cinema photos', () => {
  test.skip(({ isMobile }) => !isMobile, 'phone layout')

  test('opens a cinema full screen and comes back with the browser', async ({
    page,
  }) => {
    const mock = await mockCinemas(page)
    await openCinemas(page)
    await expectNoSideScroll(page)
    await expect(
      page.getByRole('button', { name: 'Ajouter des photos' }),
    ).toHaveCount(0)
    await rows(page).nth(1).getByRole('button').click()
    const panel = page.getByRole('dialog', { name: 'Le Rex' })
    await expect(panel).toBeVisible()
    // The panel opens just before its history entry: Back would leave the page.
    await expect(page).toHaveURL(/[?&]cinema=scare-2$/)
    await page.goBack()
    await expect(panel).toHaveCount(0)
    await expect(rows(page)).toHaveCount(3)

    await rows(page).nth(1).getByRole('button').click()
    await chooseFile(page).setInputFiles(await photoFile(page, 'rex.png'))
    await panel.getByRole('button', { name: 'Enregistrer' }).click()
    await expect(panel.getByRole('button', { name: 'Supprimer' })).toBeVisible()
    expect(mock.edits.map(({ id }) => id)).toEqual(['2'])
    await panel.getByRole('button', { name: 'Retour à la liste' }).click()
    await expect(panel).toHaveCount(0)
  })

  test('closing a cinema while it opens stays on the page', async ({
    page,
  }) => {
    await mockCinemas(page)
    await openCinemas(page)
    // The history entry waits for the session check.
    const answer = await holdSession(page)
    await rows(page).nth(1).getByRole('button').click()
    const panel = page.getByRole('dialog', { name: 'Le Rex' })
    await panel.getByRole('button', { name: 'Retour à la liste' }).click()
    await answer()
    await expect(panel).toHaveCount(0)
    await expect(page).toHaveURL(/\/admin\/cinemas$/)
    await expect(rows(page)).toHaveCount(3)
  })
})

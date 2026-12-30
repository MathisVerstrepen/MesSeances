import { createRequire } from 'node:module'
import type { Readability } from '@mozilla/readability'
import { date } from './data.mjs'
import { expect, test } from './fixtures'

declare global {
  interface Window {
    Readability: typeof Readability
  }
}

const readability = createRequire(import.meta.url).resolve(
  '@mozilla/readability/Readability.js',
)

// The day of a small city and its week use one component each.
for (const [name, path] of [
  ['the day', `/ville/lille?date=${date}`],
  ['the week', '/ville/lille'],
]) {
  test(`a reader mode keeps the film titles of ${name} of a city`, async ({
    page,
    request,
  }) => {
    // Too short a page has the reader fall back on the address of the cinema.
    await request.post('/__playwright/scenario', {
      data: { scrollCatalog: 'long', cityCompact: false },
    })
    const response = await request.get(path)
    expect(response.ok()).toBe(true)
    await page.addScriptTag({ path: readability })
    const { titles, text } = await page.evaluate(
      (html) => {
        const read = new DOMParser().parseFromString(html, 'text/html')
        const links = read.querySelectorAll(
          '#city-programme h2 a, #city-programme h3 a',
        )
        return {
          titles: [...links].map((link) => link.textContent.trim()),
          text: new window.Readability(read).parse()?.textContent ?? '',
        }
      },
      await response.text(),
    )
    expect(titles).toHaveLength(40)
    expect(titles.filter((title) => !text.includes(title))).toEqual([])
  })
}

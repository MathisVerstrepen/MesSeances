import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { renderLlmsTxt } from '../server/utils/llms.ts'

const read = (path: string) =>
  readFile(new URL(`../app/${path}`, import.meta.url), 'utf8')

test('date tabs can render as real links while plain clicks stay in-page', async () => {
  const bar = await read('components/ShowtimeDateBar.vue')
  assert.match(bar, /dateHref\?: \(date: string\) => string/)
  assert.match(bar, /:is="tabHref\(option\) \? 'a' : 'button'"/)
  assert.match(bar, /:href="tabHref\(option\)"/)
  // Crawlers must not be sent to days without screenings.
  assert.match(
    bar,
    /props\.availableDates\.includes\(date\)\s*\? props\.dateHref\?\.\(date\)\s*: undefined/,
  )
  assert.match(bar, /@click="selectDateFromTab\(\$event, option\)"/)
  assert.match(
    bar,
    /event\.button !== 0 \|\|\s*event\.metaKey \|\|\s*event\.ctrlKey \|\|\s*event\.shiftKey \|\|\s*event\.altKey/,
  )
  for (const [page, helper] of [
    ['pages/cinema/[slug].vue', 'cinemaDateHref'],
    ['pages/film/[slug].vue', 'filmDateHref'],
    ['pages/ville/[slug]/index.vue', '(date) => viewHref(dayChange(date))'],
  ] as const) {
    const source = await read(page)
    assert.ok(source.includes(`:date-href="${helper}"`), page)
    assert.match(source, /formatLongDateWithYear\(/, page)
  }
})

test('city page is indexable only in its default view and links its Markdown version', async () => {
  const page = await read('pages/ville/[slug]/index.vue')
  assert.match(
    page,
    /isDefaultView\.value\s*\? 'index,follow'\s*: 'noindex,follow'/,
  )
  assert.match(
    page,
    /rel: 'alternate',\s*type: 'text\/markdown',\s*href: `\$\{canonicalUrl\.value\}\.md`/,
  )
  // The former directory of its cinemas moved there for good.
  const directory = await read('pages/ville/[slug]/cinemas.vue')
  assert.match(
    directory,
    /path: `\/ville\/\$\{encodeURIComponent\(slug \?\? ''\)\}`/,
  )
  assert.match(directory, /redirectCode: 301/)
})

test('llms.txt documents every public API path of the OpenAPI description', async () => {
  const description = await readFile(
    new URL('../../api/internal/httpapi/public_openapi.yaml', import.meta.url),
    'utf8',
  )
  const paths = [...description.matchAll(/^ {2}(\/api\/v1\/\S+):$/gm)].map(
    (match) => match[1]!,
  )
  assert.ok(paths.length >= 12)
  const guide = renderLlmsTxt('https://site.test')
  const missing = paths.filter(
    (path) =>
      !new RegExp(
        `\\]\\(https://site\\.test${path.replace(/[{}]/g, '\\$&')}[?)]`,
      ).test(guide),
  )
  assert.deepEqual(missing, [])
})

test('the agents page leads to the guides and to the API page', async () => {
  const page = await read('pages/agents.vue')
  for (const link of [
    '/llms.txt',
    '/llms-full.txt',
    '/api/v1/openapi.json',
    '/ville/lille.md',
    'to="/developpeurs"',
  ])
    assert.ok(page.includes(link), link)
  assert.match(page, /robots: 'index,follow'/)
})

test('every page footer and the homepage lead agents and visitors to cities and the guide', async () => {
  const footer = await read('components/AppFooter.vue')
  assert.match(footer, /to="\/agents"[^>]*>Agents IA</)
  assert.match(footer, /to="\/developpeurs"[^>]*>API publique</)
  const home = await read('pages/index.vue')
  assert.match(home, /<HomeCityLinks \/>/)
  const cities = await read('components/HomeCityLinks.vue')
  assert.match(
    cities,
    /:to="`\/ville\/\$\{encodeURIComponent\(city\.slug\)\}`"/,
  )
  assert.match(cities, /'paris',\s*'marseille',\s*'lyon'/)
  assert.match(cities, /'lille'/)
  assert.match(
    renderLlmsTxt('https://site.test'),
    /\[Guide en HTML\]\(https:\/\/site\.test\/agents\)/,
  )
})

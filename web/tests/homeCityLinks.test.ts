import assert from 'node:assert/strict'
import test from 'node:test'
import type { CityInventoryItem } from '../app/types/api.ts'
import { homeCityLinks } from '../app/utils/homeCityLinks.ts'

function city(slug: string, theaters: number): CityInventoryItem {
  return {
    name: slug.toUpperCase(),
    slug,
    theaters: Array.from({ length: theaters }, (_, index) => ({
      provider: 'ugc',
      id: `ugc-${slug}-${index}`,
      slug: `ugc-${slug}-${index}`,
      name: `Cinéma ${index}`,
    })),
  }
}

test('home city links list covered major cities first, then the most equipped cities', () => {
  const items = [
    city('abbeville', 2),
    city('lille', 4),
    city('roubaix', 3),
    city('paris', 40),
    city('amiens', 3),
    city('arras', 1),
  ]
  assert.deepEqual(
    homeCityLinks(items, ['paris', 'marseille', 'lille'], 5).map(
      (link) => link.slug,
    ),
    ['paris', 'lille', 'amiens', 'roubaix', 'abbeville'],
  )
})

test('home city links keep only what the links display, never the cinemas', () => {
  const [link] = homeCityLinks([city('lille', 4)], ['lille'], 12)
  assert.deepEqual(link, { name: 'LILLE', slug: 'lille', theaterCount: 4 })
  assert.deepEqual(homeCityLinks([], ['lille'], 12), [])
})

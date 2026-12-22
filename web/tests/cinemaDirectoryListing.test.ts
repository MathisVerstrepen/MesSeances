import assert from 'node:assert/strict'
import test from 'node:test'
import type { Theater } from '../app/types/api.ts'
import { buildCinemaDirectoryIndex } from '../app/utils/cinemaDirectoryIndex.ts'
import { cinemaDirectoryListing } from '../app/utils/cinemaDirectoryListing.ts'

function theater(
  slug: string,
  city: string,
  citySlug: string,
  postalCode: string,
): Theater {
  return {
    id: slug,
    provider: 'ugc',
    slug,
    name: slug,
    address: '',
    city,
    city_slug: citySlug,
    postal_code: postalCode,
    available_dates: [],
    accepted_passes: [],
  }
}

const theaters = [
  theater('lyon-b', 'Lyon', 'lyon', '69002'),
  theater('lyon-a', 'Lyon', 'lyon', '69001'),
  theater('bron', 'Bron', 'bron', '69500'),
  theater('annecy', 'Annecy', 'annecy', '74000'),
  theater('lille', 'Lille', 'lille', '59000'),
  theater('sans-code', 'Ailleurs', 'ailleurs', ''),
]

test('lists cities and their cinemas by region and department', () => {
  const listing = cinemaDirectoryListing(buildCinemaDirectoryIndex(theaters))
  assert.deepEqual(
    listing.map((region) => [region.name, region.count]),
    [
      ['Auvergne-Rhône-Alpes', 4],
      ['Hauts-de-France', 1],
      ['Autres territoires', 1],
    ],
  )
  const rhone = listing[0]?.departments.find((row) => row.code === '69')
  assert.equal(rhone?.label, 'Rhône (69)')
  assert.deepEqual(
    rhone?.cities.map((city) => [
      city.path,
      city.theaters.map((row) => row.path),
    ]),
    [
      ['/ville/bron', ['/cinema/bron']],
      ['/ville/lyon', ['/cinema/lyon-a', '/cinema/lyon-b']],
    ],
  )
})

test('links every city page and every cinema page exactly once', () => {
  const cities = cinemaDirectoryListing(
    buildCinemaDirectoryIndex(theaters),
  ).flatMap((region) => region.departments.flatMap((row) => row.cities))
  assert.deepEqual(
    cities.map((city) => city.path).sort(),
    [...new Set(theaters.map((row) => `/ville/${row.city_slug}`))].sort(),
  )
  assert.deepEqual(
    cities.flatMap((city) => city.theaters.map((row) => row.path)).sort(),
    theaters.map((row) => `/cinema/${row.slug}`).sort(),
  )
})

test('lists nothing for an empty directory', () => {
  assert.deepEqual(cinemaDirectoryListing(buildCinemaDirectoryIndex([])), [])
})

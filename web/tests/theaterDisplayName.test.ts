import assert from 'node:assert/strict'
import { readdir, readFile } from 'node:fs/promises'
import test from 'node:test'
import { planningTheaterName } from '../app/utils/personalPlanning.ts'
import { toSlotShowtimeResults } from '../app/utils/showtimeResults.ts'
import { theaterDisplayName } from '../app/utils/theaterDisplayName.ts'

test('brand-only cinema names include the city', () => {
  for (const city of ['Annecy', 'Boulogne sur Mer']) {
    assert.equal(
      theaterDisplayName({ name: 'Megarama', city }),
      `Megarama ${city}`,
    )
  }
  for (const name of [
    'UGC',
    'CGR',
    'IMAX',
    'Kinepolis',
    'Pathé',
    'Pathe',
    'Cinéville',
    'Cineville',
    'MK2',
    'Cinewest',
    'Utopia',
    'Cinéparadis',
  ]) {
    assert.equal(theaterDisplayName({ name, city: 'Paris' }), `${name} Paris`)
  }
})

test('existing cinema names remain unchanged', () => {
  for (const name of [
    'Megarama Le Palace Cambrai',
    'Megarama Annecy',
    'Le Palace',
    'MegaramaX',
    'Katorza',
    'Cinéville Laval',
    'CinevilleX',
    'Cinewest Royan',
    'CinewestX',
    'Capitole Studios',
    'Utopia Borderouge',
  ]) {
    assert.equal(theaterDisplayName({ name, city: 'Cambrai' }), name)
  }
})

test('brand matching ignores case and surrounding whitespace', () => {
  assert.equal(
    theaterDisplayName({ name: ' megarama ', city: ' Annecy ' }),
    'megarama Annecy',
  )
  assert.equal(
    theaterDisplayName({ name: ' cinéville ', city: ' Laval ' }),
    'cinéville Laval',
  )
  assert.equal(
    theaterDisplayName({ name: ' cinewest ', city: ' Royan ' }),
    'cinewest Royan',
  )
})

test('missing city does not add whitespace or alter the name', () => {
  assert.equal(theaterDisplayName({ name: 'Megarama', city: '  ' }), 'Megarama')
})

test('every cinema name the site shows includes the city of chain-only names', async () => {
  // Builders behind search results, the showtime panel and the planning.
  const megarama = { name: 'Megarama', city: 'Annecy' }
  const [result] = toSlotShowtimeResults([
    {
      showtime: {
        provider: 'megarama',
        id: 'megarama-showing-1',
        movie: {
          slug: 'film-1',
          title: 'Dune',
          original_language: null,
          runtime_minutes: 120,
          updated_at: '2026-12-01T00:00:00Z',
        },
        start_time: '2026-12-13T14:00:00+01:00',
        end_time: '2026-12-13T16:00:00+01:00',
        estimated_end_time: null,
        estimated_end_ads_minutes: null,
        language: 'VF',
        format: '2D',
        room: '1',
        booking_url: null,
        movie_url: null,
      },
      theater: {
        provider: 'megarama',
        id: 'megarama-1',
        slug: 'megarama-annecy',
        city_slug: 'annecy',
        ...megarama,
      },
      poster_url: null,
      backdrop_url: null,
      effective_start_time: '2026-12-13T14:00:00+01:00',
      effective_end_time: '2026-12-13T16:00:00+01:00',
      buffer_ads_minutes: 15,
      slack_before_minutes: 0,
      slack_after_minutes: 0,
    },
  ])
  assert.equal(result!.theaterName, 'Megarama Annecy')
  assert.equal(
    planningTheaterName({ theater_name: 'Megarama', city: 'Annecy' }),
    'Megarama Annecy',
  )

  // Templates never pass a raw source name to TheaterName.
  const files = async (dir: string): Promise<string[]> =>
    (
      await Promise.all(
        (
          await readdir(new URL(`../app/${dir}/`, import.meta.url), {
            withFileTypes: true,
          })
        ).map((entry) =>
          entry.isDirectory()
            ? files(`${dir}/${entry.name}`)
            : entry.name.endsWith('.vue')
              ? [`${dir}/${entry.name}`]
              : [],
        ),
      )
    ).flat()
  for (const path of [
    ...(await files('components')),
    ...(await files('pages')),
  ]) {
    const value = await readFile(
      new URL(`../app/${path}`, import.meta.url),
      'utf8',
    )
    for (const tag of value.match(/<TheaterName\b.*?\/>/gs) ?? []) {
      assert.doesNotMatch(tag, /:name="[^"]*(?:\.name|theater_name)"/, path)
    }
  }
})

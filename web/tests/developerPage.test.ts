import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { apiAnnouncedChanges, apiChangelog } from '../app/utils/apiChangelog.ts'
import {
  apiExampleAnswer,
  type ApiExampleResponses,
  apiExampleFilms,
  apiExamples,
  apiSnippet,
  jsonTokens,
} from '../app/utils/apiExamples.ts'
import {
  buildApiReference,
  type OpenApiDocument,
} from '../app/utils/apiReference.ts'
import { apiTextBlocks, apiTextParts } from '../app/utils/apiText.ts'
import { publicPageCacheRoutes } from '../shared/publicPageCache.ts'

const description = await readFile(
  new URL('../../api/internal/httpapi/public_openapi.yaml', import.meta.url),
  'utf8',
)

const document: OpenApiDocument = {
  info: {
    description:
      "Guide.\n\n## Conditions d'utilisation\n\nL'API est libre :\n\n- un `lien`,\n- un cache.\n\n## Horaires\n\nEn UTC.",
  },
  paths: {
    '/api/v1/openapi.json': {
      get: { summary: 'Document', tags: ['Méta'], responses: {} },
    },
    '/api/v1/theaters/{slug}': {
      get: {
        summary: "Fiche d'un cinéma",
        tags: ['Cinémas'],
        parameters: [{ $ref: '#/components/parameters/Sort' }],
        responses: {
          '200': {
            content: {
              'application/json': {
                schema: {
                  type: 'array',
                  items: { $ref: '#/components/schemas/Theater' },
                },
              },
            },
          },
        },
      },
    },
    '/api/v1/slot': {
      get: { summary: 'Créneau', tags: ['Séances'], responses: {} },
    },
    '/api/v1/other': {
      get: { summary: 'Autre', tags: ['Nouveau'], responses: {} },
    },
  },
  components: {
    parameters: {
      Sort: {
        name: 'sort',
        required: true,
        description: 'Ordre avec `next`.',
        schema: { type: 'string', enum: ['title', 'next'], default: 'title' },
      },
    },
    schemas: {
      Theater: {
        type: 'object',
        properties: {
          id: { type: 'string', description: 'Pour `theaters`.' },
          latitude: { type: ['number', 'null'] },
          updated_at: { type: 'string', format: 'date-time' },
          dates: { type: 'array', items: { type: 'string' } },
          image: {
            oneOf: [{ $ref: '#/components/schemas/Image' }, { type: 'null' }],
          },
        },
      },
      Image: { type: 'object', properties: {} },
    },
  },
}

test('the reference keeps the public routes, grouped and resolved', () => {
  const { groups } = buildApiReference(document)
  assert.deepEqual(
    groups.map(({ name, routes }) => [name, routes.map(({ path }) => path)]),
    [
      ['Séances', ['/slot']],
      ['Cinémas', ['/theaters/{slug}']],
      ['Nouveau', ['/other']],
    ],
  )
  assert.deepEqual(groups[1]!.routes[0], {
    id: 'route-theaters-slug',
    path: '/theaters/{slug}',
    summary: 'Fiche d’un cinéma',
    description: [],
    parameters: [
      {
        name: 'sort',
        type: 'choix',
        required: true,
        description: [
          { text: 'Ordre avec ', code: false },
          { text: 'next', code: true },
          { text: '.', code: false },
        ],
        values: ['title', 'next'],
        defaultValue: 'title',
      },
    ],
    list: true,
    fields: [
      {
        name: 'id',
        type: 'texte',
        description: [
          { text: 'Pour ', code: false },
          { text: 'theaters', code: true },
          { text: '.', code: false },
        ],
      },
      { name: 'latitude', type: 'nombre ou null', description: [] },
      { name: 'updated_at', type: 'date et heure', description: [] },
      { name: 'dates', type: 'liste', description: [] },
      { name: 'image', type: 'objet ou null', description: [] },
    ],
  })
})

test('the full terms come from their own section of the description', () => {
  assert.deepEqual(buildApiReference(document).terms, [
    {
      kind: 'paragraph',
      parts: [{ text: 'L’API est libre :', code: false }],
    },
    {
      kind: 'list',
      items: [
        [
          { text: 'un ', code: false },
          { text: 'lien', code: true },
          { text: ',', code: false },
        ],
        [{ text: 'un cache.', code: false }],
      ],
    },
  ])
  // The page looks the section and the groups up by these names.
  assert.match(description, /^ {4}## Conditions d'utilisation$/m)
  for (const tag of ['Séances', 'Films', 'Cinémas', 'Méta'])
    assert.ok(description.includes(`tags: [${tag}]`), tag)
})

test('an unknown reference fails instead of showing an empty route', () => {
  assert.throws(
    () =>
      buildApiReference({
        ...document,
        components: { ...document.components, parameters: {} },
      }),
    /Unknown API parameter/,
  )
})

test('API text keeps apostrophes as typed inside code only', () => {
  assert.deepEqual(apiTextParts("l'id `'a'`"), [
    { text: 'l’id ', code: false },
    { text: "'a'", code: true },
  ])
  assert.deepEqual(apiTextBlocks('  \n\n '), [])
})

test('examples skip films without TMDB id and the film example without films', () => {
  assert.deepEqual(
    apiExamples('2026-12-27', apiExampleFilms([])).map(({ id }) => id),
    ['city', 'nearby', 'slot'],
  )
  const examples = apiExamples('2026-12-27', [{ tmdbId: 12, title: 'Un film' }])
  assert.deepEqual(examples[2]!.options, [
    {
      label: 'Un film',
      path: '/api/v1/movies/tmdb-film-12/showtimes?city=lille&date=2026-12-27',
    },
  ])
})

test('an example explains VOF only when it shows it', () => {
  const notes = (original_language: string) => {
    const movie: ApiExampleResponses['film']['movie'] = {
      slug: 'film-1',
      title: 'Film',
      original_language,
      runtime_minutes: 100,
      updated_at: '2026-12-30T08:00:00Z',
      poster_url: null,
      tmdb_id: null,
      imdb_id: null,
      metacritic_id: null,
      senscritique_id: null,
      overview: null,
      release_date: null,
      french_release_date: null,
      genres: [],
    }
    return apiExampleAnswer('film', {
      discovery: { window: null, cities: [] },
      release_status: 'showing',
      movie,
      backdrop_url: null,
      date: '2026-12-30',
      currently_screened: true,
      available_dates: ['2026-12-30'],
      theaters: [
        {
          provider: 'ugc',
          id: 'ugc-1',
          slug: 'ugc-1',
          name: 'Cinéma',
          city: 'Lille',
          city_slug: 'lille',
          showtimes: [
            {
              provider: 'ugc',
              id: 'ugc-seance-1',
              movie,
              start_time: '2026-12-30T18:00:00Z',
              end_time: '2026-12-30T18:00:00Z',
              estimated_end_time: '2026-12-30T20:00:00Z',
              estimated_end_ads_minutes: 15,
              language: 'VF',
              format: '2D',
              room: '1',
              booking_url: null,
              movie_url: null,
            },
          ],
        },
      ],
      catalog_revision: 'schedule:1',
      available_languages: ['VF'],
      available_formats: ['2D'],
      pagination: null,
    }).notes
  }
  const [version, end] = notes('fr')
  assert.match(version ?? '', /`original_language` à `fr`/)
  assert.match(end ?? '', /`estimated_end_time`/)
  assert.deepEqual(notes('en'), [end])
})

test('each language asks for the same address', () => {
  const site = 'https://site.test'
  const path = '/api/v1/theaters?near=50.637,3.064&radius_km=5'
  assert.ok(apiSnippet(site, path, 'curl').includes(`'${site}${path}'`))
  assert.ok(apiSnippet(site, path, 'JavaScript').includes(`'${site}${path}'`))
  const python = apiSnippet(site, path, 'Python')
  assert.ok(python.includes(`'${site}/api/v1/theaters'`))
  assert.ok(python.includes("        'near': '50.637,3.064',\n"))
  for (const language of ['curl', 'JavaScript', 'Python'] as const)
    assert.ok(apiSnippet(site, path, language).includes('MonSite/1.0'))
})

test('coloured JSON reads back as the same text', () => {
  const json = '{\n  "a": "b: 1",\n  "n": -1.5,\n  "ok": true\n}'
  const tokens = jsonTokens(json)
  assert.equal(tokens.map(({ text }) => text).join(''), json)
  assert.deepEqual(
    tokens.filter(({ kind }) => kind !== 'plain'),
    [
      { text: '"a"', kind: 'key' },
      { text: '"b: 1"', kind: 'string' },
      { text: '"n"', kind: 'key' },
      { text: '-1.5', kind: 'number' },
      { text: '"ok"', kind: 'key' },
    ],
  )
})

test('changelog entries are dated once each, newest first', () => {
  const dates = apiChangelog.map(({ date }) => date)
  assert.deepEqual(dates, [...new Set(dates)].sort().reverse())
  for (const { date, changes } of [...apiAnnouncedChanges, ...apiChangelog]) {
    assert.equal(new Date(date).toISOString().slice(0, 10), date)
    assert.ok(changes.length > 0)
    for (const change of changes)
      assert.equal(change.split('`').length % 2, 1, change)
  }
})

test('the developer page is cached and in the sitemap', async () => {
  assert.ok(publicPageCacheRoutes.includes('/developpeurs'))
  const sitemap = await readFile(
    new URL('../server/routes/sitemaps/articles.xml.ts', import.meta.url),
    'utf8',
  )
  assert.ok(sitemap.includes('/developpeurs'))
})

test('the anchors used by the data.gouv.fr listing stay on the page', async () => {
  const page = await readFile(
    new URL('../app/pages/developpeurs.vue', import.meta.url),
    'utf8',
  )
  for (const id of ['couverture', 'conditions'])
    assert.ok(page.includes(`id="${id}"`), id)
})

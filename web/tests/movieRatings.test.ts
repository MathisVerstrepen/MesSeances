import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { createSSRApp, ref } from 'vue'
import { renderToString } from '@vue/server-renderer'
import type { useRatingWeights } from '../app/composables/useRatingWeights.ts'
import type {
  AccountRatingWeights,
  MovieRating,
  RatingKey,
  RatingWeights,
  SaveAccountRatingWeights,
} from '../app/types/ratings.ts'
import * as movieRatings from '../app/utils/movieRatings.ts'
import {
  accountSnapshotFixture,
  clientModule,
} from './helpers/accountSnapshot.ts'
import { compileComponent } from './helpers/renderVue.ts'

const {
  defaultRatingWeights,
  formatAverage,
  formatRatingCount,
  formatScore,
  formatVoteTotal,
  ratingShares,
  summarizeRatings,
} = movieRatings

function rating(
  key: RatingKey,
  score: number,
  count = 1000,
  extra: Partial<MovieRating> = {},
): MovieRating {
  return {
    key,
    kind: key === 'allocine_press' ? 'press' : 'audience',
    score,
    scale: key === 'senscritique' || key === 'imdb' ? 10 : 5,
    count,
    url: `https://example.com/${key}`,
    observed_at: '2026-12-26T03:00:00Z',
    ...extra,
  }
}
function weights(chosen: Partial<RatingWeights>): RatingWeights {
  return { ...defaultRatingWeights, ...chosen }
}

// « Changer l’eau des fleurs », as read on 26 December 2026.
const flowers = [
  rating('allocine_press', 3.3, 35, {
    reviews: [
      { outlet: 'Télérama', score: 1 },
      { outlet: 'Abus de Ciné', score: 5 },
      { outlet: 'Ouest-France', score: 3.5 },
      { outlet: 'Voici', score: 5 },
    ],
  }),
  rating('allocine_audience', 4.1, 3520),
  rating('ugc', 4.2, 19941),
  rating('senscritique', 6.4, 2190, {
    observed_at: '2026-12-24T03:00:00Z',
    votes: [2, 10, 40, 120, 300, 700, 600, 300, 100, 18],
  }),
  rating('imdb', 6.6, 2500),
  rating('letterboxd', 3.63, 9000),
]

test('the average brings every rating to 10 and counts each once', () => {
  const summary = summarizeRatings(flowers, defaultRatingWeights)!
  assert.equal(formatAverage(summary.average), '7,2')
  assert.equal(summary.counted.length, 6)
  assert.equal(summary.custom, false)
  assert.equal(summary.average, summary.defaultAverage)
})

test('the weights change the average, not the default one', () => {
  const two = [rating('ugc', 4), rating('imdb', 5)] // 8 and 5 out of 10
  const average = (chosen: Partial<RatingWeights>) =>
    summarizeRatings(two, weights(chosen))!
  assert.equal(average({ ugc: 'double' }).average, 7)
  assert.equal(average({ ugc: 'half' }).average, 6)
  assert.equal(average({ ugc: 'ignored' }).average, 5)
  assert.equal(average({ ugc: 'double' }).defaultAverage, 6.5)
  assert.equal(average({ ugc: 'double' }).custom, true)
  // The same weight everywhere, or one this film does not have, changes nothing.
  assert.equal(average({ ugc: 'double', imdb: 'double' }).custom, false)
  assert.equal(average({ letterboxd: 'ignored' }).custom, false)
  const none = average({ ugc: 'ignored', imdb: 'ignored' })
  assert.equal(none.average, null)
  assert.equal(none.custom, true)
  assert.equal(none.counted.length, 0)
})

// The API computes the averages of the lists: api/internal/ratings.
test('the average is the one of the API', async () => {
  // SAFETY: a checked-in fixture, which the API tests read too.
  const cases = JSON.parse(
    await readFile(
      new URL('./fixtures/rating-averages.json', import.meta.url),
      'utf8',
    ),
  ) as {
    name: string
    ratings: Pick<MovieRating, 'key' | 'kind' | 'score' | 'scale' | 'count'>[]
    weights: Pick<AccountRatingWeights, 'ignored' | 'half' | 'double'>
    average: number | null
  }[]
  for (const { name, ratings, weights: lists, average } of cases) {
    const chosen: Partial<RatingWeights> = {}
    for (const weight of ['ignored', 'half', 'double'] as const)
      for (const key of lists[weight]) chosen[key] = weight
    const summary = summarizeRatings(
      ratings.map((value) => ({ ...value, url: '', observed_at: '' })),
      weights(chosen),
    )
    assert.equal(
      formatAverage(summary?.average ?? null),
      formatAverage(average),
      name,
    )
  }
})

test('a rating with too few votes is listed without counting', () => {
  const summary = summarizeRatings(
    [
      rating('allocine_press', 1, 4),
      rating('ugc', 4, 20),
      rating('imdb', 2, 19),
    ],
    defaultRatingWeights,
  )!
  assert.equal(summary.lines.length, 3)
  assert.deepEqual(
    summary.counted.map((line) => line.rating.key),
    ['ugc'],
  )
  assert.equal(summary.average, 8)
  assert.equal(summarizeRatings([], defaultRatingWeights), null)
  assert.equal(
    summarizeRatings([rating('imdb', 9, 19)], defaultRatingWeights),
    null,
  )
})

test('the total of votes leaves out the press and what does not count', () => {
  const total = (...ratings: MovieRating[]) =>
    formatVoteTotal(
      summarizeRatings(ratings, weights({ letterboxd: 'ignored' }))!.counted,
    ).replace(/\s/g, ' ')
  assert.equal(
    total(
      rating('allocine_press', 3, 35),
      rating('ugc', 4, 5000),
      rating('senscritique', 7, 4999),
      rating('imdb', 7, 19),
      rating('letterboxd', 4, 90_000),
    ),
    '9 999 votes',
  )
  const written = (count: number) => total(rating('imdb', 7, count))
  assert.deepEqual([842, 17_122, 530_865, 999_999, 9_764_937].map(written), [
    '842 votes',
    '17 k votes',
    '531 k votes',
    '1 M votes',
    '9,8 M votes',
  ])
})

test('numbers are written the French way', () => {
  assert.deepEqual([7.243, 6.65, 10, 9.96, 5, null].map(formatAverage), [
    '7,2',
    '6,7',
    '10',
    '10',
    '5,0',
    '–',
  ])
  assert.deepEqual([4.1, 4, 3.28].map(formatScore), ['4,1', '4,0', '3,28'])
  assert.equal(formatRatingCount(flowers[0]!), '35 critiques')
  assert.equal(formatRatingCount(rating('ugc', 4, 1)), '1 vote')
  const shares = ratingShares(weights({ ugc: 'double', imdb: 'ignored' }))
  assert.equal(shares.ugc, (2 / 6) * 100)
  assert.equal(shares.imdb, 0)
})

const composable = await clientModule('useRatingWeights.ts')
function weightsFixture(
  stored: Partial<AccountRatingWeights> = {},
  signedIn = true,
) {
  const status = ref('loading')
  const writes: SaveAccountRatingWeights[] = []
  let current: AccountRatingWeights = {
    username: 'alice',
    ignored: [],
    half: [],
    double: [],
    ...stored,
  }
  const keys = (value: string) =>
    movieRatings.ratingKeys.filter((key) => value.split(',').includes(key))
  const { store, stop } = accountSnapshotFixture(
    composable,
    (exports: { useRatingWeights: typeof useRatingWeights }) =>
      exports.useRatingWeights(),
    {
      ratingWeights: async () => current,
      saveRatingWeights: async (input: SaveAccountRatingWeights) => {
        writes.push(input)
        current = {
          username: 'alice',
          ignored: keys(input.ignored),
          half: keys(input.half),
          double: keys(input.double),
        }
        return current
      },
    },
    { '~/utils/movieRatings': movieRatings },
    { signedIn, status },
  )
  return { store, status, writes, stop }
}
const settle = () => new Promise((resolve) => setImmediate(resolve))

test('the account weights are awaited, then saved as three lists', async (t) => {
  const f = weightsFixture({ double: ['allocine_press'] })
  t.after(f.stop)
  // No average is shown before the weights are known: it would change.
  assert.equal(f.store.settled.value, false)
  f.status.value = 'ready'
  await settle()
  assert.equal(f.store.settled.value, true)
  assert.deepEqual(f.store.weights.value, weights({ allocine_press: 'double' }))
  const chosen = weights({
    letterboxd: 'ignored',
    ugc: 'ignored',
    imdb: 'half',
  })
  assert.equal(await f.store.save(chosen), '')
  assert.deepEqual(f.writes, [
    {
      expected_username: 'alice',
      ignored: 'ugc,letterboxd',
      half: 'imdb',
      double: '',
    },
  ])
  assert.deepEqual(f.store.weights.value, chosen)
})

test('a visitor gets the default weights once the session is known', async (t) => {
  const f = weightsFixture({ double: ['ugc'] }, false)
  t.after(f.stop)
  assert.equal(f.store.settled.value, false)
  f.status.value = 'ready'
  await settle()
  assert.equal(f.store.settled.value, true)
  assert.deepEqual(f.store.weights.value, defaultRatingWeights)
})

const logos = {
  '~/utils/ratingLogos': {
    ratingLogos: Object.fromEntries(
      movieRatings.ratingKeys.map((key) => [key, `/${key}.svg`]),
    ),
  },
}
const breakdown = await compileComponent(
  'components/MovieRatingBreakdown.vue',
  {
    '~/utils/movieRatings': movieRatings,
  },
)
async function details(
  ratings: MovieRating[],
  chosen: Partial<RatingWeights> = {},
  state: 'complete' | 'anonymous' = 'complete',
) {
  const component = await compileComponent(
    'components/MovieRatingDetails.vue',
    { '~/utils/movieRatings': movieRatings, ...logos },
    {
      useAccountSession: () => ({ session: ref({ enabled: true, state }) }),
    },
  )
  const html = await renderToString(
    createSSRApp(component, {
      summary: summarizeRatings(ratings, weights(chosen)),
      titleId: 'title',
    })
      .component('MovieRatingBreakdown', breakdown)
      .component('NuxtLink', {
        props: ['to'],
        template: '<a :href="to"><slot /></a>',
      }),
  )
  return html.replaceAll(/<!--.*?-->/g, '').replaceAll(/\s+/g, ' ')
}

test('the panel lists each rating with its logo and its own count', async () => {
  const html = await details(flowers)
  assert.equal(html.match(/<img /g)?.length, 6)
  assert.match(html, /Moyenne de 6 notes/)
  assert.match(html, /De 6,4 à 8,4/)
  assert.match(
    html,
    /AlloCiné presse : 3,3 sur 5, soit 6,6 sur 10, 35 critiques\./,
  )
  assert.match(html, /Letterboxd : 3,63 sur 5/)
  // Only the ratings with a detail open.
  assert.equal(html.match(/aria-expanded/g)?.length, 2)
  // The oldest reading.
  assert.match(html, /Notes lues le 24 décembre 2026/)
  assert.match(html, /Chaque note compte autant/)
  assert.match(html, /href="\/compte\/parametres\?onglet=note"/)
  assert.doesNotMatch(html, /Pas de note relevée/)
})

test('the panel tells what the weights change, and what is missing', async () => {
  const chosen = {
    allocine_press: 'double',
    ugc: 'ignored',
    imdb: 'half',
  } as const
  const html = await details(flowers.slice(0, 5), chosen)
  assert.match(html, /Compte double/)
  assert.match(html, /Compte moitié/)
  assert.match(html, /Ignorée/)
  assert.match(html, /Vos poids<\/span> \(\d,\d par défaut\)/)
  assert.match(html, /Pas de note relevée : Letterboxd\./)
  const ignored = await details([rating('imdb', 8), rating('ugc', 4)], {
    imdb: 'ignored',
    ugc: 'ignored',
  })
  assert.match(ignored, /Vous ignorez toutes les notes de ce film/)
  assert.match(ignored, /8,0 avec les poids par défaut/)
  assert.doesNotMatch(ignored, /Ignorée/)
})

test('a visitor is invited to create an account, a single rating stands alone', async () => {
  assert.match(
    await details(flowers, {}, 'anonymous'),
    /href="\/inscription"[^>]*>Créer un compte pour choisir vos poids/,
  )
  const html = await details([rating('imdb', 8.6, 2_100_000)])
  assert.match(html, /Note IMDb/)
  assert.match(html, /Seule note relevée pour ce film/)
  assert.match(html, /Voir sur IMDb/)
  assert.doesNotMatch(html, /<li/)
})

test('the breakdown groups the press by score and writes every share', async () => {
  const render = async (item: MovieRating) =>
    (
      await renderToString(createSSRApp(breakdown, { rating: item }))
    ).replaceAll(/<[^>]*>/g, '|')
  const press = await render(flowers[0]!)
  assert.match(
    press,
    /5\|\/5\|.*Abus\u00a0de\u00a0Ciné, Voici\|.*3,5\|\/5\|.*Ouest\u2011France\|.*1\|\/5\|.*Télérama/s,
  )
  const votes = await render(flowers[3]!)
  assert.match(votes, /&lt;1/) // 2 votes out of 2,190
  assert.match(votes, /32\|\s*% des votes : 6 sur 10/)
  // Half stars, whole stars given in percent, and reviews from 0 to 5.
  const half = await render(
    rating('letterboxd', 3.4, 200, {
      votes: [10, 10, 10, 10, 10, 10, 10, 10, 20, 100],
    }),
  )
  assert.match(half, /5\|\s*% des votes : 0,5 sur 5/)
  assert.match(half, /50\|\s*% des votes : 5 sur 5/)
  const certified = await render(
    rating('ugc', 4.4, 2393, { votes: [0, 1, 9, 37, 53] }),
  )
  assert.match(certified, /53\|\s*% des votes : 5 sur 5/)
  assert.match(certified, /0\|\s*% des votes : 1 sur 5/)
  const reviews = await render(
    rating('allocine_audience', 3, 4651, {
      votes: [118, 145, 162, 161, 257, 291],
    }),
  )
  assert.match(reviews, /Seulement les 1\s134\s+critiques écrites, sur 4\s651/)
  assert.match(reviews, /10\|\s*% des critiques : 0 sur 5/)
})

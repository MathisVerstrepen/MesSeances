import assert from 'node:assert/strict'
import test from 'node:test'
import { computed, effectScope, nextTick, ref, shallowRef, watch } from 'vue'
import type { useMovieScores } from '../app/composables/useMovieScores.ts'
import type { MovieScore, RatingWeightParams } from '../app/types/ratings.ts'
import { isWellRated } from '../app/utils/movieRatings.ts'
import { clientModule } from './helpers/accountSnapshot.ts'
import { executeModule } from './helpers/renderVue.ts'

const source = await clientModule('useMovieScores.ts')
const tick = () => new Promise((resolve) => setImmediate(resolve))

function fixture() {
  const app = {}
  const calls: { slugs: string[]; weights: RatingWeightParams }[] = []
  const params = ref<RatingWeightParams>({})
  const settled = ref(false)
  const failing = ref(false)
  const scores = executeModule<{ useMovieScores: typeof useMovieScores }>(
    source,
    {
      ref,
      shallowRef,
      watch,
      effectScope,
      queueMicrotask,
      useNuxtApp: () => app,
      useRatingWeights: () => ({
        settled,
        params,
        paramsKey: computed(() => JSON.stringify(params.value)),
      }),
      useMesSeancesApi: () => ({
        movieScores: async (movies: string, weights: RatingWeightParams) => {
          const slugs = movies.split(',')
          calls.push({ slugs, weights })
          if (failing.value) throw new Error('unavailable')
          const found: Record<string, MovieScore> = {}
          for (const slug of slugs)
            if (slug !== 'unrated')
              found[slug] = { average: weights.ignored ? 6 : 7.5, rank: 7 }
          return { movies: found }
        },
      }),
    },
    {},
  ).useMovieScores()
  return { scores, calls, params, settled, failing }
}

test('the posters drawn together ask once, when the weights are known', async () => {
  const f = fixture()
  f.scores.request(['a'])
  f.scores.request(['unrated', 'a'])
  await tick()
  assert.equal(f.calls.length, 0)
  assert.equal(f.scores.state(['a']), 'loading')
  f.settled.value = true
  await nextTick()
  await tick()
  assert.deepEqual(
    f.calls.map(({ slugs }) => slugs),
    [['a', 'unrated']],
  )
  assert.equal(f.scores.known.value.get('a')?.average, 7.5)
  assert.equal(f.scores.known.value.get('unrated'), null)
  assert.equal(f.scores.state(['a', 'unrated']), 'ready')
  assert.equal(isWellRated(f.scores.known.value.get('a')), true)
  assert.equal(isWellRated(f.scores.known.value.get('unrated')), false)
  f.scores.request(['a'])
  await tick()
  assert.equal(f.calls.length, 1)
})

test('a long list is read a hundred films at a time', async () => {
  const f = fixture()
  f.settled.value = true
  f.scores.request(Array.from({ length: 230 }, (_, index) => `film-${index}`))
  await tick()
  assert.deepEqual(
    f.calls.map(({ slugs }) => slugs.length),
    [100, 100, 30],
  )
})

test('other weights read every film again', async () => {
  const f = fixture()
  f.settled.value = true
  f.scores.request(['a'])
  await tick()
  f.params.value = { ignored: 'ugc' }
  await nextTick()
  await tick()
  assert.deepEqual(f.calls.at(-1), {
    slugs: ['a'],
    weights: { ignored: 'ugc' },
  })
  assert.equal(f.scores.known.value.get('a')?.average, 6)
})

test('a failed read can be tried again', async () => {
  const f = fixture()
  f.settled.value = true
  f.failing.value = true
  f.scores.request(['a'])
  await tick()
  assert.equal(f.scores.state(['a']), 'failed')
  f.failing.value = false
  f.scores.retry()
  await tick()
  assert.equal(f.scores.state(['a']), 'ready')
})

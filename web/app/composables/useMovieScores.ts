import type { MovieScore } from '~/types/ratings'

declare module '#app' {
  interface NuxtApp {
    _movieScores?: ReturnType<typeof createMovieScores>
  }
}

const REQUEST_SIZE = 100

/**
 * The averages shown on posters, under the weights of the account. Read by the
 * browser only, once per tab: ratings of other sites stay out of the public
 * pages' HTML.
 */
export function useMovieScores() {
  const app = useNuxtApp()
  return (app._movieScores ??= createMovieScores())
}

function createMovieScores() {
  const api = useMesSeancesApi()
  const weights = useRatingWeights()
  // The answers: null for a film without a score.
  const known = shallowRef<ReadonlyMap<string, MovieScore | null>>(new Map())
  const failed = shallowRef<ReadonlySet<string>>(new Set())
  const asked = new Set<string>()
  const waiting = new Set<string>()
  let scheduled = false
  let generation = 0

  // Asks in one call for the films of every poster drawn together.
  function request(slugs: readonly string[]) {
    if (!import.meta.client) return
    for (const slug of slugs) {
      if (asked.has(slug)) continue
      asked.add(slug)
      waiting.add(slug)
    }
    schedule()
  }
  function schedule() {
    if (scheduled || !waiting.size || !weights.settled.value) return
    scheduled = true
    queueMicrotask(() => {
      scheduled = false
      // The weights may have become unknown again since.
      if (!weights.settled.value) return
      const slugs = [...waiting]
      waiting.clear()
      for (let start = 0; start < slugs.length; start += REQUEST_SIZE)
        void read(slugs.slice(start, start + REQUEST_SIZE))
    })
  }
  async function read(slugs: string[]) {
    const current = generation
    try {
      const { movies } = await api.movieScores(
        slugs.join(','),
        weights.params.value,
      )
      if (current !== generation) return
      const next = new Map(known.value)
      for (const slug of slugs) next.set(slug, movies[slug] ?? null)
      known.value = next
    } catch {
      // Posters are complete without their score.
      if (current === generation)
        failed.value = new Set([...failed.value, ...slugs])
    }
  }
  function retry() {
    const slugs = [...failed.value]
    failed.value = new Set()
    for (const slug of slugs) waiting.add(slug)
    schedule()
  }

  // Other weights, other scores.
  if (import.meta.client)
    effectScope(true).run(() => {
      watch(weights.paramsKey, () => {
        generation++
        known.value = new Map()
        failed.value = new Set()
        for (const slug of asked) waiting.add(slug)
        schedule()
      })
      watch(weights.settled, schedule)
    })

  return {
    known,
    request,
    retry,
    /** Whether a list can be sorted or filtered by these scores. */
    state(slugs: readonly string[]): 'loading' | 'ready' | 'failed' {
      if (slugs.some((slug) => failed.value.has(slug))) return 'failed'
      return slugs.every((slug) => known.value.has(slug)) ? 'ready' : 'loading'
    },
  }
}

import type {
  RatingWeight,
  RatingWeightParams,
  RatingWeights,
} from '~/types/ratings'
import { createAccountSnapshot } from '~/composables/useAccountSnapshot'
import { defaultRatingWeights, ratingKeys } from '~/utils/movieRatings'

declare module '#app' {
  interface NuxtApp {
    _ratingWeights?: ReturnType<typeof createRatingWeights>
  }
}

// How much each rating counts in the average the account sees on film pages.
// Visitors, and accounts that chose nothing, count them all once.
export function useRatingWeights() {
  const app = useNuxtApp()
  const weights = (app._ratingWeights ??= createRatingWeights())
  weights.startSynchronization()
  return weights
}

function createRatingWeights() {
  const account = useAccountSession()
  const api = useAccountApi()
  const store = createAccountSnapshot({
    read: api.ratingWeights,
    write: api.saveRatingWeights,
  })
  const weights = computed<RatingWeights>(() => {
    const chosen = { ...defaultRatingWeights }
    for (const weight of ['ignored', 'half', 'double'] as const)
      for (const key of store.snapshot.value?.[weight] ?? [])
        if (key in chosen) chosen[key] = weight
    return chosen
  })
  /** Whether the weights are final: an average shown before would change. */
  const settled = computed(() => {
    if (account.status.value === 'idle' || account.status.value === 'loading')
      return false
    return !store.owner.value || !!store.snapshot.value || !!store.error.value
  })
  // Replaces every weight. Resolves to an error message, '' on success.
  function save(choices: RatingWeights): Promise<string> {
    const chosen = (weight: RatingWeight) =>
      ratingKeys.filter((key) => choices[key] === weight).join(',')
    return store.save((username) => ({
      expected_username: username,
      ignored: chosen('ignored'),
      half: chosen('half'),
      double: chosen('double'),
    }))
  }
  /** The weights as the API reads them, without the empty lists. */
  const params = computed<RatingWeightParams>(() => {
    const list = (weight: RatingWeight) =>
      ratingKeys.filter((key) => weights.value[key] === weight).join(',') ||
      undefined
    return {
      ignored: list('ignored'),
      half: list('half'),
      double: list('double'),
    }
  })
  const paramsKey = computed(() => JSON.stringify(params.value))
  return {
    params,
    paramsKey,
    owner: store.owner,
    ready: store.ready,
    editable: store.editable,
    error: store.error,
    loading: store.loading,
    weights,
    settled,
    save,
    retry: store.retry,
    startSynchronization: store.startSynchronization,
  }
}

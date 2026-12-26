/**
 * For lists the API sorts or filters by rating. They wait for the browser and
 * for the weights of the account: the server HTML holds no rating, not even
 * through an order.
 */
export function useRatedView(rated: () => boolean) {
  const weights = useRatingWeights()
  const mounted = useLinksReady()
  /** Whether the list can be read now. */
  const ready = computed(() => mounted.value && weights.settled.value)
  /** Added to the query of the list: nothing unless it is rated and ready. */
  const params = computed(() =>
    rated() && ready.value ? weights.params.value : null,
  )
  return { ready, params }
}

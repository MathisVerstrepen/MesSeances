import {
  enumQueryValue,
  mergeOwnedQuery,
  singularQueryValue,
} from '~/utils/routeQuery'

/** A filter of a page kept in the address, absent for the first value. */
export function useAdminQueryFilter<const T extends string>(
  key: string,
  values: readonly [T, ...T[]],
): Ref<T> {
  const route = useRoute()
  const router = useRouter()
  const read = () =>
    enumQueryValue(singularQueryValue(route.query[key]), values) ?? values[0]
  const filter: Ref<T> = shallowRef(read())
  let pending: Promise<unknown> | undefined

  watch(
    () => route.query[key],
    () => {
      filter.value = read()
    },
  )
  watch(filter, (value) => {
    // The address changes only after the session check of the page. Going back
    // to its current value before that must still cancel the pending change, or
    // it would land and bring the old filter back.
    if (value === read() && !pending) return
    const navigation = router
      .replace({
        query: mergeOwnedQuery(route.query, [key], {
          [key]: value === values[0] ? undefined : value,
        }),
      })
      .finally(() => {
        if (pending === navigation) pending = undefined
      })
    pending = navigation
  })

  return filter
}

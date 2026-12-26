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

  watch(
    () => route.query[key],
    () => {
      filter.value = read()
    },
  )
  watch(filter, (value) => {
    if (value === read()) return
    void router.replace({
      query: mergeOwnedQuery(route.query, [key], {
        [key]: value === values[0] ? undefined : value,
      }),
    })
  })

  return filter
}

import type { AdminLocalMovieGroup, AdminPendingMatch } from '~/types/api'
import {
  localMovieMemberSimilarities,
  rankLocalMovieGroups,
  rankSimilarSources,
} from '~/utils/adminLocalMovieGroups'
import {
  defaultPrimaryKey,
  referenceRuntime,
  reviewSourceKey,
  runtimeSpread,
} from '~/utils/adminTmdbReview'

/** Below this similarity, another film or group is not worth showing. */
export const NEAR_TITLE_THRESHOLD = 0.6

export interface GroupDraftBase {
  /** Changes when the draft must start again, such as for another suggestion. */
  key: string
  members: readonly AdminPendingMatch[]
  /** Existing group suggested for these films, or null for a new one. */
  target: AdminLocalMovieGroup | null
}

/** Films about to become one local film, or to join an existing one. */
export function useAdminTmdbGroupDraft(base: () => GroupDraftBase) {
  const { unresolved, nonFilm, rejected, groups, queue } = useAdminTmdbReview()

  const added = shallowRef<readonly AdminPendingMatch[]>([])
  const excluded = shallowRef<ReadonlySet<string>>(new Set())
  const chosenPrimary = ref('')
  const current = computed(base)

  watch(
    () => current.value.key,
    () => {
      added.value = []
      excluded.value = new Set()
      chosenPrimary.value = ''
    },
  )

  const members = computed(() => [
    ...new Map(
      [...current.value.members, ...added.value].map((match) => [
        reviewSourceKey(match),
        match,
      ]),
    ).values(),
  ])
  const included = computed(() =>
    members.value.filter(
      (match) => !excluded.value.has(reviewSourceKey(match)),
    ),
  )
  const primaryKey = computed(() =>
    included.value.some(
      (match) => reviewSourceKey(match) === chosenPrimary.value,
    )
      ? chosenPrimary.value
      : defaultPrimaryKey(included.value),
  )
  const primary = computed(
    () =>
      included.value.find(
        (match) => reviewSourceKey(match) === primaryKey.value,
      ) ?? null,
  )
  const target = computed(() => current.value.target)
  const similarities = computed(() =>
    localMovieMemberSimilarities(
      members.value.map((match) => match.source_title),
      target.value?.members.map((member) => member.source_title) ?? [],
    ),
  )
  const runtimes = computed(() =>
    included.value.map((match) => match.source_runtime_minutes),
  )
  const runtime = computed(() => referenceRuntime(runtimes.value))
  const spread = computed(() => runtimeSpread(runtimes.value))
  const titles = computed(() =>
    included.value.map((match) => match.source_title),
  )

  const nearFilms = computed(() => {
    if (!titles.value.length) return []
    const known = new Set(members.value.map(reviewSourceKey))
    return rankSimilarSources(
      titles.value,
      [
        ...rejected.items.value,
        ...nonFilm.items.value,
        ...unresolved.items.value,
      ].filter((match) => {
        const key = reviewSourceKey(match)
        return !known.has(key) && !queue.jobByKey.value.has(key)
      }),
      NEAR_TITLE_THRESHOLD,
    ).slice(0, 8)
  })
  const rankedGroups = computed(() =>
    rankLocalMovieGroups(groups.items.value, titles.value),
  )

  function toggle(match: AdminPendingMatch) {
    const next = new Set(excluded.value)
    const key = reviewSourceKey(match)
    if (!next.delete(key)) next.add(key)
    excluded.value = next
  }

  function add(match: AdminPendingMatch) {
    added.value = [...added.value, match]
  }

  function setPrimary(match: AdminPendingMatch) {
    chosenPrimary.value = reviewSourceKey(match)
  }

  return {
    members,
    included,
    primary,
    primaryKey,
    target,
    similarities,
    runtime,
    spread,
    nearFilms,
    rankedGroups,
    toggle,
    add,
    setPrimary,
  }
}

export type AdminTmdbGroupDraft = ReturnType<typeof useAdminTmdbGroupDraft>

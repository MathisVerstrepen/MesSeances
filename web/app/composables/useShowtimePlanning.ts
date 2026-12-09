import type { ShowtimeInspectorItem } from '~/types/showtimeInspector'
import { accountDestination } from '~/utils/accountState'
import { formatParisTime } from '~/utils/date'
import {
  blockLabel,
  formatClockLabel,
  planningConflicts,
  planningItemKey,
  UNKNOWN_PLANNING_DURATION_MINUTES,
} from '~/utils/personalPlanning'

/**
 * Personal planning state and actions of the showtime shown in the details
 * panel. The planning loads the first time a showtime is shown.
 */
export function useShowtimePlanning(
  source: () => ShowtimeInspectorItem | null,
  past: () => boolean,
) {
  const route = useRoute()
  const account = useAccountSession()
  const planning = usePersonalPlanning()
  const item = computed(source)
  const planned = computed(() =>
    item.value
      ? planning.find(item.value.theaterId, item.value.showtimeId)
      : undefined,
  )
  const signedIn = computed(() => !!planning.owner.value)
  // Planned showtimes stay removable once past; past ones cannot be added.
  const visible = computed(
    () =>
      account.session.value?.enabled !== false && (!!planned.value || !past()),
  )
  const onPlanningPage = computed(
    () => route.path.toLowerCase().replace(/\/+$/, '') === '/compte/planning',
  )
  const blocked = computed(
    () =>
      planning.saving.value ||
      account.writesBlocked.value ||
      (signedIn.value && !planning.ready.value),
  )
  const atLimit = computed(
    () => signedIn.value && !planned.value && planning.atItemLimit.value,
  )
  const conflictLabels = computed(() => {
    const current = item.value
    if (!current || !planning.ready.value) return []
    const start = current.advertisedStartTime
    const minutes =
      current.movieRuntimeMinutes > 0
        ? current.movieRuntimeMinutes
        : UNKNOWN_PLANNING_DURATION_MINUTES
    const end =
      current.end?.time ??
      new Date(Date.parse(start) + minutes * 60_000).toISOString()
    const conflicts = planningConflicts(
      { start, end },
      planning.items.value,
      planning.blocks.value,
      planned.value ? planningItemKey(planned.value) : current.key,
    )
    return [
      ...conflicts.blocks.map(
        (block) =>
          `${blockLabel(block)} (${formatClockLabel(block.start)}–${formatClockLabel(block.end)})`,
      ),
      ...conflicts.items.map(
        (other) =>
          `${other.movie_title} à ${formatParisTime(other.start_time)}`,
      ),
    ]
  })
  const planningLink = computed(() => ({
    path: '/compte/planning',
    // The account's default view applies.
    query: { date: planned.value?.service_date },
  }))
  const error = computed(
    () =>
      planning.actionError.value ||
      (signedIn.value ? planning.error.value : ''),
  )

  async function add() {
    const current = item.value
    if (!current || blocked.value) return
    if (!signedIn.value) {
      measureAccountPrompt('planning', account.session.value)
      await navigateTo(
        account.session.value
          ? accountDestination(account.session.value)
          : '/connexion',
      )
      return
    }
    await planning.add(current.theaterId, current.showtimeId)
  }

  async function remove() {
    if (blocked.value || !planned.value) return
    await planning.removeItem(planned.value.id)
  }

  watch(
    () => item.value?.key,
    (key) => {
      if (!key) return
      planning.clearActionError()
      planning.ensure()
    },
    { immediate: true },
  )

  return {
    planned,
    signedIn,
    visible,
    onPlanningPage,
    blocked,
    atLimit,
    conflictLabels,
    planningLink,
    error,
    saving: planning.saving,
    canRetry: computed(() => !!planning.error.value && !planning.ready.value),
    retry: () => planning.reload(),
    add,
    remove,
  }
}

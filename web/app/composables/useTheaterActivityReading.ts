import type { MaybeRefOrGetter } from 'vue'
import type { ActivityReading } from '~/types/cinemaFollows'
import { AccountApiError, accountErrorMessage } from '~/utils/accountState'

// 'own': the page keeps its own visit (signed out, or a cinema not followed).
// 'auto'/'manual': a followed cinema shares the followed feed's reading state.
export type TheaterActivityReadingMode = 'pending' | 'own' | 'auto' | 'manual'

export function useTheaterActivityReading(
  theaterId: MaybeRefOrGetter<string>,
  items: MaybeRefOrGetter<readonly { event_id: string }[]>,
) {
  const account = useAccountSession()
  const follows = useCinemaFollows()
  const api = useAccountApi()
  const app = useNuxtApp()
  const notification = useActivityNotification()
  const owner = computed(() =>
    account.status.value === 'ready' &&
    account.session.value?.enabled &&
    account.session.value.state === 'complete'
      ? (account.session.value.account?.username ?? '')
      : '',
  )
  const followed = computed(
    () =>
      !!owner.value &&
      follows.ready.value &&
      follows.ids.value.has(toValue(theaterId)),
  )
  const reading = ref<ActivityReading | null>(null)
  const consulted = ref<Readonly<Record<string, boolean>>>({})
  const pending = ref('')
  const error = ref('')
  const failed = ref(false)
  const active = ref(false)
  // generation fences reads; epoch fences everything across a reset.
  let generation = 0
  let epoch = 0
  let writes = 0
  let deferred = false
  let controller: AbortController | undefined
  let writeController: AbortController | undefined

  const mode = computed<TheaterActivityReadingMode>(() => {
    if (account.status.value !== 'ready') return 'pending'
    if (!owner.value) return 'own'
    if (!follows.ready.value) return 'pending'
    if (!followed.value) return 'own'
    if (reading.value?.username !== owner.value) return 'pending'
    return reading.value.manual_reading ? 'manual' : 'auto'
  })
  const ids = computed(() => toValue(items).map((item) => item.event_id))

  function reset() {
    generation++
    epoch++
    deferred = false
    controller?.abort()
    writeController?.abort()
    reading.value = null
    consulted.value = {}
    pending.value = ''
    error.value = ''
    failed.value = false
  }
  async function readStates(
    eventIDs: string[],
    expected: string,
    signal: AbortSignal,
  ) {
    const states: Record<string, boolean> = {}
    let value: ActivityReading | undefined
    for (let start = 0; start < Math.max(eventIDs.length, 1); start += 100) {
      const page = await api.activityReading(
        eventIDs.slice(start, start + 100),
        signal,
      )
      if (page.reading.username !== expected)
        throw new AccountApiError(401, 'authentication_required')
      value = page.reading
      for (const item of page.items) states[item.event_id] = item.consulted
    }
    return { value: value!, states }
  }
  function capture() {
    const expected = owner.value
    const revision = account.revision.value
    const current = ++generation
    const written = writes
    controller?.abort()
    controller = new AbortController()
    return {
      expected,
      signal: controller.signal,
      // A write committed meanwhile makes the read stale: read again.
      stale: () => written !== writes,
      valid: () =>
        active.value &&
        followed.value &&
        current === generation &&
        expected === owner.value &&
        revision === account.revision.value,
    }
  }
  async function synchronize() {
    if (!import.meta.client || !active.value || !followed.value) return
    // Revalidation reconciles through its own hook; catch up afterwards.
    deferred = account.writesBlocked.value
    if (deferred) return
    const token = capture()
    failed.value = false
    try {
      const { value, states } = await readStates(
        ids.value,
        token.expected,
        token.signal,
      )
      if (!token.valid()) return
      if (token.stale()) return void synchronize()
      reading.value = value
      consulted.value = states
    } catch (cause) {
      if (!token.valid()) return
      if (
        cause instanceof AccountApiError &&
        (cause.status === 401 || cause.status === 403)
      ) {
        account.clear()
        account.errorMessage.value = accountErrorMessage(cause)
        account.status.value = 'error'
      } else failed.value = true
    }
  }
  // Focus and other tabs: reconcile mode and every loaded state in place.
  async function revalidate() {
    if (!active.value || !followed.value) return () => {}
    const token = capture()
    try {
      const { value, states } = await readStates(
        ids.value,
        token.expected,
        token.signal,
      )
      return () => {
        if (!token.valid()) return
        if (token.stale()) return void synchronize()
        reading.value = value
        consulted.value = states
        failed.value = false
      }
    } catch (cause) {
      if (
        token.valid() &&
        cause instanceof AccountApiError &&
        (cause.status === 401 || cause.status === 403)
      )
        throw cause
      return () => {
        if (token.valid() && !reading.value) failed.value = true
      }
    }
  }
  async function toggle(eventID: string) {
    if (
      mode.value !== 'manual' ||
      pending.value ||
      account.writesBlocked.value ||
      consulted.value[eventID] === undefined
    )
      return
    const expected = owner.value
    const revision = account.revision.value
    const current = epoch
    const value = !consulted.value[eventID]
    const valid = () =>
      active.value &&
      current === epoch &&
      expected === owner.value &&
      revision === account.revision.value
    pending.value = eventID
    error.value = ''
    writeController = new AbortController()
    try {
      const saved = await api.saveActivityRead(
        {
          expected_username: expected,
          event_id: eventID,
          consulted: value ? 'true' : 'false',
        },
        writeController.signal,
      )
      if (!valid()) return
      if (saved.username !== expected || saved.event_id !== eventID)
        throw new AccountApiError(401)
      writes++
      consulted.value = { ...consulted.value, [eventID]: saved.consulted }
      void notification.refresh()
      app._accountChannel?.postMessage('activity-visited')
    } catch (cause) {
      if (!valid()) return
      error.value = `Impossible de mémoriser ce changement. ${accountErrorMessage(cause)}`
      // A lost response may follow a committed write: reconcile, never replay.
      void account.revalidate()
    } finally {
      if (valid()) pending.value = ''
    }
  }

  watch([owner, () => toValue(theaterId)], reset, { flush: 'sync' })
  watch(followed, (value) => {
    if (!value) reset()
  })
  watch([followed, () => ids.value.join(','), active], () => {
    void synchronize()
  })
  watch(account.writesBlocked, (blocked) => {
    if (!blocked && deferred) void synchronize()
  })
  onMounted(() => {
    active.value = true
  })
  if (import.meta.client) {
    const unregister = account.onRevalidate(revalidate)
    onBeforeUnmount(unregister)
  }
  onBeforeUnmount(() => {
    active.value = false
    reset()
  })
  return {
    mode,
    consulted: readonly(consulted),
    pending: readonly(pending),
    error: readonly(error),
    failed: readonly(failed),
    retry: synchronize,
    toggle,
  }
}

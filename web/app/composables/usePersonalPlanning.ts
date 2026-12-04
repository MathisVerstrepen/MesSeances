import type {
  PersonalPlanning,
  PlanningBlockDraft,
  PlanningItem,
  PlanningView,
} from '~/types/planning'
import { AccountApiError, accountErrorMessage } from '~/utils/accountState'
import { planningItemKey } from '~/utils/personalPlanning'
import { showtimeInspectorKey } from '~/utils/showtimeInspector'

declare module '#app' {
  interface NuxtApp {
    _personalPlanning?: ReturnType<typeof createPersonalPlanning>
  }
}

/**
 * Personal planning of the signed-in account, shared by the planning page
 * and every showtime details panel. It loads on first use, follows the
 * account and refreshes when the account revalidates (focus, other tabs).
 * Uncertain writes are reconciled with a read, never replayed.
 */
export function usePersonalPlanning() {
  const app = useNuxtApp()
  return (app._personalPlanning ??= createPersonalPlanning())
}

function createPersonalPlanning() {
  const app = useNuxtApp()
  const account = useAccountSession()
  const api = useAccountApi()
  const snapshot = shallowRef<PersonalPlanning | null>(null)
  const loading = ref(false)
  const saving = ref(false)
  const error = ref('')
  const actionError = ref('')
  let request = 0
  let wanted = false
  let started = false

  const owner = computed(() =>
    account.status.value === 'ready' &&
    account.session.value?.enabled &&
    account.session.value.state === 'complete'
      ? (account.session.value.account?.username ?? '')
      : '',
  )
  const ready = computed(
    () => !!owner.value && snapshot.value?.username === owner.value,
  )
  const items = computed<readonly PlanningItem[]>(() =>
    ready.value ? snapshot.value!.items : [],
  )
  const blocks = computed(() => (ready.value ? snapshot.value!.blocks : []))
  const itemsByKey = computed(
    () => new Map(items.value.map((item) => [planningItemKey(item), item])),
  )
  // Only upcoming showtimes count: past ones stay as history.
  const atItemLimit = computed(() => {
    if (!ready.value) return false
    const now = Date.now()
    const upcoming = items.value.filter(
      (item) => Date.parse(item.start_time) > now,
    ).length
    return upcoming >= snapshot.value!.max_items
  })
  const defaultView = computed<PlanningView>(() =>
    ready.value ? snapshot.value!.default_view : 'semaine',
  )
  const atBlockLimit = computed(
    () => ready.value && blocks.value.length >= snapshot.value!.max_blocks,
  )

  function unauthorized(cause: unknown) {
    return (
      cause instanceof AccountApiError &&
      (cause.status === 401 || cause.status === 403)
    )
  }

  async function load() {
    const expectedOwner = owner.value
    if (!import.meta.client || !expectedOwner || saving.value) return
    const current = ++request
    loading.value = true
    error.value = ''
    try {
      const value = await api.planning()
      if (current !== request || expectedOwner !== owner.value) return
      if (value.username !== expectedOwner) {
        account.clear()
        return
      }
      snapshot.value = value
    } catch (cause) {
      if (current !== request || expectedOwner !== owner.value) return
      if (unauthorized(cause)) account.clear()
      else error.value = accountErrorMessage(cause)
    } finally {
      if (current === request) loading.value = false
    }
  }

  // Refresh on account revalidation. Only authentication failures abort it;
  // a failed planning read keeps the planning shown.
  async function revalidate() {
    const expectedOwner = owner.value
    if (!expectedOwner || !wanted) return () => {}
    const current = ++request
    try {
      const value = await api.planning()
      return () => {
        if (
          current === request &&
          !saving.value &&
          expectedOwner === owner.value &&
          value.username === expectedOwner
        ) {
          snapshot.value = value
          error.value = ''
          loading.value = false
        }
      }
    } catch (cause) {
      if (unauthorized(cause)) throw cause
      return () => {
        if (current === request && !snapshot.value) {
          error.value = accountErrorMessage(cause)
          loading.value = false
        }
      }
    }
  }

  function start() {
    if (started || !import.meta.client) return
    started = true
    effectScope(true).run(() => {
      account.onRevalidate(revalidate)
      watch(owner, (value, previous) => {
        if (value === previous) return
        request++
        snapshot.value = null
        loading.value = false
        error.value = ''
        actionError.value = ''
        if (value) void load()
      })
    })
  }

  /** Loads the planning once a component needs it. */
  function ensure() {
    if (!import.meta.client) return
    wanted = true
    start()
    if (owner.value && !ready.value && !loading.value) void load()
  }

  async function write(
    run: (username: string) => Promise<PersonalPlanning>,
  ): Promise<boolean> {
    const expectedOwner = owner.value
    if (!expectedOwner || saving.value || account.writesBlocked.value)
      return false
    saving.value = true
    actionError.value = ''
    // Responses of reads started earlier may predate this write.
    request++
    loading.value = false
    try {
      const value = await run(expectedOwner)
      if (expectedOwner !== owner.value) return false
      if (value.username !== expectedOwner) {
        account.clear()
        return false
      }
      snapshot.value = value
      error.value = ''
      app._accountChannel?.postMessage('planning-changed')
      return true
    } catch (cause) {
      if (expectedOwner !== owner.value) return false
      if (unauthorized(cause)) {
        account.clear()
        return false
      }
      actionError.value = accountErrorMessage(cause)
      // A lost response may still have committed: show the server's state.
      if (
        cause instanceof AccountApiError &&
        (cause.status === 0 ||
          cause.status >= 500 ||
          cause.code.startsWith('planning_'))
      ) {
        saving.value = false
        void load()
      }
      return false
    } finally {
      saving.value = false
    }
  }

  return {
    owner,
    ready,
    items,
    blocks,
    atItemLimit,
    atBlockLimit,
    defaultView,
    loading: readonly(loading),
    saving: readonly(saving),
    error: readonly(error),
    actionError: readonly(actionError),
    ensure,
    reload: load,
    clearActionError: () => {
      actionError.value = ''
    },
    find: (theaterId: string, showtimeId: string) =>
      itemsByKey.value.get(showtimeInspectorKey(theaterId, showtimeId)),
    add: (theaterId: string, showtimeId: string) =>
      write((username) =>
        api.addPlanningItem({
          expected_username: username,
          theater_id: theaterId,
          showtime_id: showtimeId,
        }),
      ),
    removeItem: (id: string) =>
      write((username) =>
        api.deletePlanningItem({ expected_username: username, id }),
      ),
    saveBlock: (block: PlanningBlockDraft, id?: string) =>
      write((username) =>
        api.savePlanningBlock({ expected_username: username, id, block }),
      ),
    saveDefaultView: (view: PlanningView) =>
      write((username) =>
        api.savePlanningPreferences({
          expected_username: username,
          default_view: view,
        }),
      ),
    removeBlock: (id: string) =>
      write((username) =>
        api.deletePlanningBlock({ expected_username: username, id }),
      ),
  }
}

import type { ShallowRef } from 'vue'
import { AccountApiError, accountErrorMessage } from '~/utils/accountState'

interface AccountSnapshotOptions<Snapshot, Input> {
  read: (signal: AbortSignal) => Promise<Snapshot>
  write: (input: Input, signal: AbortSignal) => Promise<Snapshot>
}

/**
 * A preference of the signed-in account, read once per page session and
 * replaced as a whole by each save. App-owned private memory, read on the
 * client only: never serialized, persisted on this device or sent with a
 * public page. Create one per Nuxt app and start its synchronization on use.
 */
export function createAccountSnapshot<
  Snapshot extends { username: string },
  Input,
>({ read, write }: AccountSnapshotOptions<Snapshot, Input>) {
  const account = useAccountSession()
  // Replaced as a whole, never changed in place.
  const snapshot: ShallowRef<Snapshot | null> = shallowRef(null)
  const error = ref('')
  const loading = ref(false)
  const saving = ref(false)
  let generation = 0
  let request = 0
  let controller: AbortController | undefined
  let started = false
  let admissionRevision = account.revision.value
  const owner = computed(() =>
    account.status.value === 'ready' &&
    account.session.value?.enabled &&
    account.session.value.state === 'complete'
      ? (account.session.value.account?.username ?? '')
      : '',
  )
  const ready = computed(
    () => !!owner.value && !!snapshot.value && !loading.value,
  )
  /** Whether choices can be made, a running save included. */
  const editable = computed(() => !account.writesBlocked.value && ready.value)

  function capture() {
    const expectedOwner = owner.value
    const current = generation
    const admitted = account.revision.value
    const inScope = () =>
      !!expectedOwner && expectedOwner === owner.value && current === generation
    return {
      expectedOwner,
      inScope,
      valid: () => inScope() && admitted === account.revision.value,
    }
  }
  function apply(value: Snapshot, expectedOwner: string) {
    if (value.username !== expectedOwner)
      throw new AccountApiError(401, 'authentication_required')
    snapshot.value = value
    error.value = ''
  }
  function fail(cause: unknown) {
    if (
      cause instanceof AccountApiError &&
      (cause.status === 401 || cause.status === 403)
    ) {
      account.clear()
      account.errorMessage.value = accountErrorMessage(cause)
      account.status.value = 'error'
      return
    }
    error.value = accountErrorMessage(cause)
  }
  function reset() {
    admissionRevision = account.revision.value
    generation++
    request++
    controller?.abort()
    snapshot.value = null
    error.value = ''
    loading.value = false
    saving.value = false
  }
  async function readSnapshot() {
    const token = capture()
    if (!import.meta.client || !token.expectedOwner) return
    const current = ++request
    controller?.abort()
    controller = new AbortController()
    loading.value = true
    try {
      const value = await read(controller.signal)
      if (!token.valid() || current !== request) return
      apply(value, token.expectedOwner)
    } catch (cause) {
      if (token.valid() && current === request) fail(cause)
    } finally {
      if (token.inScope() && current === request) loading.value = false
    }
  }
  // Replaces every choice. Resolves to an error message, '' on success.
  async function save(
    input: (expectedUsername: string) => Input,
  ): Promise<string> {
    if (!import.meta.client || !editable.value || saving.value) return ''
    const token = capture()
    saving.value = true
    const current = ++request
    controller?.abort()
    controller = new AbortController()
    try {
      const value = await write(input(token.expectedOwner), controller.signal)
      if (!token.valid() || current !== request) return ''
      apply(value, token.expectedOwner)
      return ''
    } catch (cause) {
      if (!token.valid()) return ''
      if (
        cause instanceof AccountApiError &&
        (cause.status === 401 || cause.status === 403)
      ) {
        fail(cause)
        return ''
      }
      // The write may or may not have committed: read it back, never replay.
      await readSnapshot()
      return token.valid() ? accountErrorMessage(cause) : ''
    } finally {
      if (token.inScope()) saving.value = false
    }
  }
  async function revalidate() {
    const token = capture()
    if (!token.valid() || !token.expectedOwner) return () => {}
    const current = ++request
    controller?.abort()
    controller = new AbortController()
    try {
      const value = await read(controller.signal)
      return () => {
        if (token.valid() && current === request) {
          apply(value, token.expectedOwner)
          loading.value = false
        }
      }
    } catch (cause) {
      if (
        token.valid() &&
        cause instanceof AccountApiError &&
        (cause.status === 401 || cause.status === 403)
      )
        throw cause
      return () => {
        if (token.valid() && current === request) {
          fail(cause)
          loading.value = false
        }
      }
    }
  }
  function startSynchronization() {
    if (!import.meta.client || started) return
    started = true
    effectScope(true).run(() => {
      account.onRevalidate(revalidate)
      watch([owner, () => account.status.value], reset, { flush: 'sync' })
      watch(account.revision, () => {
        if (admissionRevision === account.revision.value) return
        admissionRevision = account.revision.value
        if (account.revalidating.value) return
        reset()
        if (owner.value) void readSnapshot()
      })
      watch(
        owner,
        () => {
          if (owner.value && !snapshot.value && !loading.value)
            void readSnapshot()
        },
        { immediate: true },
      )
    })
  }
  return {
    owner,
    snapshot: computed(() => snapshot.value),
    ready,
    editable,
    error: readonly(error),
    loading: readonly(loading),
    save,
    retry: readSnapshot,
    startSynchronization,
  }
}

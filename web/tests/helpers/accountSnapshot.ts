import { readFile } from 'node:fs/promises'
import {
  computed,
  effectScope,
  readonly,
  ref,
  shallowRef,
  watch,
  type Ref,
} from 'vue'
import type { createAccountSnapshot } from '../../app/composables/useAccountSnapshot.ts'
import * as accountState from '../../app/utils/accountState.ts'
import { executeModule } from './renderVue.ts'

/** Source of a composable, as it runs in a browser. */
export async function clientModule(path: string) {
  const source = await readFile(
    new URL(`../../app/composables/${path}`, import.meta.url),
    'utf8',
  )
  return source.replaceAll('import.meta.client', 'true')
}
const snapshot = await clientModule('useAccountSnapshot.ts')

/**
 * Runs a composable built on `createAccountSnapshot`, read by `clientModule`,
 * for "alice" or a visitor, with the given account API.
 */
export function accountSnapshotFixture<Exports, Store>(
  source: string,
  use: (exports: Exports) => Store,
  accountApi: Parameters<typeof executeModule>[1],
  imports: Parameters<typeof executeModule>[2],
  { signedIn = true, status = ref('ready') }: FixtureOptions = {},
) {
  const app = {}
  const revision = ref(0)
  const globals = {
    ref,
    shallowRef,
    computed,
    watch,
    effectScope,
    readonly,
    useNuxtApp: () => app,
    useAccountSession: () => ({
      status,
      revision,
      revalidating: ref(false),
      writesBlocked: ref(false),
      errorMessage: ref(''),
      session: ref({
        enabled: true,
        state: signedIn ? 'complete' : 'anonymous',
        account: signedIn ? { username: 'alice' } : null,
      }),
      onRevalidate: () => {},
      clear: () => {},
    }),
    useAccountApi: () => accountApi,
  }
  const factory = executeModule<{
    createAccountSnapshot: typeof createAccountSnapshot
  }>(snapshot, globals, { '~/utils/accountState': accountState })
  const scope = effectScope(true)
  const store = scope.run(() =>
    use(
      executeModule<Exports>(source, globals, {
        '~/composables/useAccountSnapshot': factory,
        ...imports,
      }),
    ),
  )!
  return { store, stop: () => scope.stop() }
}

interface FixtureOptions {
  signedIn?: boolean
  status?: Ref<string>
}

export function deferred() {
  let resolve = () => {}
  let reject = (_error: Error) => {}
  const promise = new Promise<void>((yes, no) => {
    resolve = yes
    reject = no
  })
  return { promise, resolve, reject }
}

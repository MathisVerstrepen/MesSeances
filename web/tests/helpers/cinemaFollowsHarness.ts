import { readFile } from 'node:fs/promises'
import { runInNewContext } from 'node:vm'
import ts from 'typescript'
import {
  computed,
  effectScope,
  nextTick,
  readonly,
  ref,
  toValue,
  watch,
} from 'vue'
import type { useCinemaFollows } from '../../app/composables/useCinemaFollows.ts'
import type { useAccountSession } from '../../app/composables/useAccountSession.ts'
import type { useAccountActivity } from '../../app/composables/useAccountActivity.ts'
import type { useActivityVisit } from '../../app/composables/useActivityVisit.ts'
import type { useTheaterActivityReading } from '../../app/composables/useTheaterActivityReading.ts'
import type { AccountSession } from '../../app/types/account.ts'
import type {
  AccountActivityResponse,
  AccountTheaterFollows,
  ActivityVisit,
  SaveAccountTheaterFollows,
} from '../../app/types/cinemaFollows.ts'
import * as errors from '../../app/utils/accountState.ts'
import * as activity from '../../app/utils/cinemaActivity.ts'
import * as visits from '../../app/utils/activityVisit.ts'

export function session(username = 'alice'): AccountSession {
  return {
    enabled: true,
    state: 'complete',
    account: {
      username,
      email: `${username}@example.test`,
      has_password: true,
      google_linked: false,
    },
  }
}
export function snapshot(
  revision = '0',
  theater_ids: string[] = [],
  username = 'alice',
  hidden_theater_ids: string[] = [],
): AccountTheaterFollows {
  return { username, revision, theater_ids, hidden_theater_ids }
}
export function feed(
  revision = '0',
  eventIds: string[] = [],
  cursor: string | null = null,
  username = 'alice',
): AccountActivityResponse {
  return {
    username,
    reading: { username, manual_reading: false, last_read_event_id: '0' },
    follows_revision: revision,
    followed_theater_count: 2,
    selected_theater_count: 2,
    generated_at: '2026-10-03T08:00:00Z',
    timezone: 'Europe/Paris',
    coverage: {
      initialized_theater_count: 2,
      completeness: 'partial',
      bootstrap: 'baseline',
      return_minimum_break_days: 28,
    },
    limit: 20,
    next_cursor: cursor,
    items: eventIds.map((event_id, index) => ({
      event_id,
      consulted: false,
      type: 'added_to_program',
      detected_at: `2026-10-03T08:00:00.00000${index}Z`,
      first_screening_date: '2026-10-03',
      previous_program_end_date: null,
      movie: {
        slug: 'same-film',
        title: 'Même film',
        poster_url: null,
        updated_at: '2026-10-03T08:00:00Z',
      },
      has_upcoming_showtimes: true,
      next_showtime_date: '2026-10-03',
      movie_url: null,
      theater: {
        id: index % 2 ? 'cinema-b' : 'cinema-a',
        slug: index % 2 ? 'cinema-b' : 'cinema-a',
        name: index % 2 ? 'Cinéma B' : 'Cinéma A',
        city: 'Lille',
        provider: 'ugc',
      },
    })),
  }
}
export function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (error: Error) => void
  const promise = new Promise<T>((yes, no) => {
    resolve = yes
    reject = no
  })
  return { promise, resolve, reject }
}
export async function settle() {
  await nextTick()
  await new Promise<void>((resolve) => setImmediate(resolve))
}

export async function fixture(client = true, restoredPages = 1) {
  let recordedPages = restoredPages
  const states = new Map()
  const messages: string[] = []
  const app = {
    _accountChannel: { postMessage: (value: string) => messages.push(value) },
  }
  const posts: SaveAccountTheaterFollows[] = []
  const cursors: (string | undefined)[] = []
  const readingPosts: { path: string; input: Record<string, string> }[] = []
  const scopes: ReturnType<typeof effectScope>[] = []
  const starts = new Set<() => void>()
  const arrivals = new Set<() => void>()
  const mounted: (() => void)[] = []
  const unmounted: (() => void)[] = []
  let admitted = session()
  let value = snapshot()
  let gets = 0
  let read = async () => value
  let sessionRead = async () => admitted
  let activityRead = async (_cursor?: string) => feed()
  let reading = {
    username: 'alice',
    manual_reading: false,
    last_read_event_id: '0',
  }
  const consulted = new Map<string, boolean>()
  let readingRead = async (ids: string[]) => ({
    reading,
    items: ids.map((event_id) => ({
      username: reading.username,
      event_id,
      consulted: consulted.get(event_id) ?? false,
    })),
  })
  let saveRead = async (input: {
    expected_username: string
    event_id: string
    consulted: string
  }) => {
    consulted.set(input.event_id, input.consulted === 'true')
    return {
      username: input.expected_username,
      event_id: input.event_id,
      consulted: input.consulted === 'true',
    }
  }
  const visitPosts: Record<string, string>[] = []
  let visitWrite = async (
    input: Record<string, string>,
  ): Promise<ActivityVisit> => ({
    username: input.expected_username!,
    scope: input.scope!,
    previous_last_event_id: '0',
  })
  let write = async (input: SaveAccountTheaterFollows) => {
    const ids = input.theater_ids.split(',')
    value = snapshot(
      String(BigInt(input.expected_revision) + 1n),
      input.followed === 'true' ? ids : [],
      input.expected_username,
      input.followed === 'true' ? [] : ids,
    )
    return value
  }
  // Selection revision as useCinemaPreferences exposes it.
  const preferenceRevision = ref<string | null>(null)
  const context = {
    ref,
    computed,
    readonly,
    toValue,
    watch,
    AbortController,
    window: { history: undefined },
    document: {
      getElementById: () => ({
        getBoundingClientRect: () => ({ height: 5000 }),
      }),
    },
    effectScope: () => {
      const scope = effectScope(true)
      scopes.push(scope)
      return scope
    },
    useState: <T>(key: string, init: () => T) => {
      if (!states.has(key)) states.set(key, ref(init()))
      return states.get(key)
    },
    useNuxtApp: () => app,
    useActivityNotification: () => ({ refresh: async () => {} }),
    useCinemaPreferences: () => ({ revision: preferenceRevision }),
    onMounted: (fn: () => void) => mounted.push(fn),
    onBeforeUnmount: (fn: () => void) => unmounted.push(fn),
    useRoute: () => ({ path: '/compte/activite' }),
    useRouter: () => ({ currentRoute: ref({ path: '/compte/activite' }) }),
    useAccountNavigation: () => ({ starts, arrivals }),
    useAccountApi: () => ({
      session: () => sessionRead(),
      theaterFollows: () => {
        gets++
        return read()
      },
      saveTheaterFollows: (input: SaveAccountTheaterFollows) => {
        posts.push(input)
        return write(input)
      },
      accountActivity: (cursor?: string) => {
        cursors.push(cursor)
        return activityRead(cursor)
      },
      activityReading: (ids: string[]) => readingRead(ids),
      visitActivity: (input: Record<string, string>) => {
        visitPosts.push(input)
        return visitWrite(input)
      },
      saveActivityReading: async (input: {
        expected_username: string
        manual_reading: string
      }) => {
        readingPosts.push({ path: 'reading', input })
        reading = {
          ...reading,
          username: input.expected_username,
          manual_reading: input.manual_reading === 'true',
        }
        return reading
      },
      saveActivityRead: (input: {
        expected_username: string
        event_id: string
        consulted: string
      }) => {
        readingPosts.push({ path: 'read', input })
        return saveRead(input)
      },
      markAllActivityConsulted: async (input: {
        expected_username: string
        last_event_id: string
      }) => {
        readingPosts.push({ path: 'read-all', input })
        return {
          username: input.expected_username,
          scope: 'followed',
          previous_last_event_id: reading.last_read_event_id,
        }
      },
    }),
    require: (id: string) =>
      id === '~/utils/cinemaActivity'
        ? activity
        : id === '~/utils/activityVisit'
          ? visits
          : id === '~/utils/activityPageDepth'
            ? {
                activityPageDepth: () => ({
                  target: restoredPages,
                  record: (pages: number) => {
                    recordedPages = pages
                  },
                }),
              }
            : errors,
  }
  async function compile<T>(name: string, extra = {}): Promise<T> {
    const source = await readFile(
      new URL(`../../app/composables/${name}.ts`, import.meta.url),
      'utf8',
    )
    const exports = {}
    runInNewContext(
      ts.transpileModule(
        source.replaceAll('import.meta.client', String(client)),
        {
          compilerOptions: {
            module: ts.ModuleKind.CommonJS,
            target: ts.ScriptTarget.ES2022,
          },
        },
      ).outputText,
      { ...context, ...extra, exports },
    )
    // SAFETY: Caller supplies the export type of this exact source module.
    return exports as T
  }
  const account = (
    await compile<{ useAccountSession: typeof useAccountSession }>(
      'useAccountSession',
    )
  ).useAccountSession()
  const module = await compile<{ useCinemaFollows: typeof useCinemaFollows }>(
    'useCinemaFollows',
    { useAccountSession: () => account },
  )
  const follows = module.useCinemaFollows()
  follows.startSynchronization()
  let page: ReturnType<typeof useAccountActivity> | undefined
  return {
    account,
    follows,
    posts,
    messages,
    states,
    preferenceRevision,
    cursors,
    readingPosts,
    visitPosts,
    starts,
    arrivals,
    get gets() {
      return gets
    },
    another: () => module.useCinemaFollows(),
    setRead: (fn: typeof read) => {
      read = fn
    },
    setWrite: (fn: typeof write) => {
      write = fn
    },
    setActivity: (fn: typeof activityRead) => {
      activityRead = fn
    },
    setReading: (fn: typeof readingRead) => {
      readingRead = fn
    },
    setSaveRead: (fn: typeof saveRead) => {
      saveRead = fn
    },
    setVisit: (fn: typeof visitWrite) => {
      visitWrite = fn
    },
    setReadingMode: (manual: boolean) => {
      reading = { ...reading, manual_reading: manual }
    },
    setConsulted: (id: string, value: boolean) => {
      consulted.set(id, value)
    },
    setSessionRead: (fn: typeof sessionRead) => {
      sessionRead = fn
    },
    setSnapshot: (next: AccountTheaterFollows) => {
      value = next
    },
    admit: (next = session()) => {
      admitted = next
      account.accept(next)
    },
    async mountActivity() {
      const lifetime = await compile<{
        useAccountLifetime: typeof import('../../app/composables/useAccountLifetime.ts')['useAccountLifetime']
      }>('useAccountLifetime', { useAccountSession: () => account })
      const scope = effectScope()
      scopes.push(scope)
      const module = await compile<{
        useAccountActivity: typeof useAccountActivity
      }>('useAccountActivity', {
        useAccountSession: () => account,
        useCinemaFollows: () => follows,
        useAccountLifetime: lifetime.useAccountLifetime,
      })
      page = scope.run(() => module.useAccountActivity())!
      mounted.forEach((fn) => fn())
      await settle()
      return page
    },
    async mountTheaterReading(
      theaterId: string,
      items: ReturnType<typeof ref<{ event_id: string }[]>>,
    ) {
      const scope = effectScope()
      scopes.push(scope)
      const module = await compile<{
        useTheaterActivityReading: typeof useTheaterActivityReading
      }>('useTheaterActivityReading', {
        useAccountSession: () => account,
        useCinemaFollows: () => follows,
      })
      const value = scope.run(() =>
        module.useTheaterActivityReading(theaterId, () => items.value ?? []),
      )!
      mounted.forEach((fn) => fn())
      await settle()
      return value
    },
    async mountVisit(
      scope: string,
      items: { event_id: string }[],
      shared: boolean,
    ) {
      const effect = effectScope()
      scopes.push(effect)
      const module = await compile<{
        useActivityVisit: typeof useActivityVisit
      }>('useActivityVisit', { useAccountSession: () => account })
      const value = effect.run(() =>
        module.useActivityVisit(scope, items, true, shared),
      )!
      mounted.forEach((fn) => fn())
      await settle()
      return value
    },
    activityPages: () => recordedPages,
    depart: () => starts.forEach((fn) => fn()),
    stop: () => {
      unmounted.forEach((fn) => fn())
      scopes.forEach((scope) => scope.stop())
    },
  }
}

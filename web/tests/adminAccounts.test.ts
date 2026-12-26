import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { createSSRApp, h } from 'vue'
import { renderToString } from '@vue/server-renderer'
import * as lookup from '../app/composables/useAdminAccountLookup.ts'
import * as accounts from '../app/composables/useAdminAccounts.ts'
import {
  getFrenchAdminApiError,
  useMesSeancesApi,
} from '../app/composables/useMesSeancesApi.ts'
import type {
  AdminAccountItem,
  AdminAccountsQuery,
  AdminAccountsResponse,
} from '../app/types/api.ts'
import * as access from '../app/utils/adminAccountAccess.ts'
import * as presentation from '../app/utils/adminAccounts.ts'
import * as shortcuts from '../app/utils/adminAccountShortcuts.ts'
import * as movieShortcuts from '../app/utils/adminMovieShortcuts.ts'
import { compileComponent } from './helpers/renderVue.ts'

function account(overrides: Partial<AdminAccountItem> = {}): AdminAccountItem {
  return {
    email: 'owner@example.test',
    username: 'owner',
    state: 'complete',
    created_at: '2026-10-01T12:34:00Z',
    email_verified_at: '2026-10-01T12:35:00Z',
    has_password: true,
    google_linked: false,
    ...overrides,
  }
}

function response(
  items = [account()],
  total = items.length,
  offset = 0,
): AdminAccountsResponse {
  return { items, total, limit: 100, offset }
}

const people = (count: number) =>
  Array.from({ length: count }, (_, index) =>
    account({ email: `person${index}@example.test`, username: `p${index}` }),
  )

/** The list as the API cuts it, newest first. */
const cut = (list: readonly AdminAccountItem[], query: AdminAccountsQuery) =>
  response(
    list.slice(query.offset, query.offset + query.limit),
    list.length,
    query.offset,
  )

function failure(status: number, code = 'unknown') {
  return {
    status,
    data: { error: { code, message: 'private diagnostic owner@example.test' } },
  }
}

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (cause: unknown) => void
  const promise = new Promise<T>((yes, no) => {
    resolve = yes
    reject = no
  })
  return { promise, resolve, reject }
}

interface AdminAccountsFetchOptions {
  credentials: 'include'
  query: AdminAccountsQuery
  signal?: AbortSignal
  retry: false
  cache: 'no-store'
  referrerPolicy: 'no-referrer'
  timeout: number
}

test('API uses fixed protected endpoint, credentials, no caching, bounded abortable read and existing 401 wrapper', async () => {
  const calls: Array<{ url: string; options: AdminAccountsFetchOptions }> = []
  Object.assign(globalThis, {
    useRuntimeConfig: () => ({ public: { apiBase: 'http://localhost:8080/' } }),
    $fetch: (url: string, options: AdminAccountsFetchOptions) => {
      calls.push({ url, options })
      return Promise.resolve(response())
    },
  })
  const signal = new AbortController().signal
  await useMesSeancesApi().adminAccounts({ limit: 100, offset: 200 }, signal)
  assert.deepEqual(calls, [
    {
      url: 'http://localhost:8080/api/v1/admin/accounts',
      options: {
        credentials: 'include',
        query: { limit: 100, offset: 200 },
        signal,
        retry: false,
        cache: 'no-store',
        referrerPolicy: 'no-referrer',
        timeout: 15000,
      },
    },
  ])
  Object.assign(globalThis, {
    $fetch: async () => {
      throw failure(401)
    },
  })
  await assert.rejects(
    useMesSeancesApi().adminAccounts({ limit: 100, offset: 0 }),
    { status: 401 },
  )
  const source = await readFile(
    new URL('../app/composables/useMesSeancesApi.ts', import.meta.url),
    'utf8',
  )
  assert.match(source, /adminAccounts\([^]*?return withAdminRedirect\(/)
  assert.match(
    source,
    /getApiErrorStatus\(error\) === 401[^]*?navigateTo\(adminLoginLocation\(useRoute\(\)\.fullPath\)\)/,
  )
})

test('pages of 100 follow one another and the list shows from the first one', async () => {
  const list = people(250)
  const pages: ReturnType<typeof deferred<AdminAccountsResponse>>[] = []
  const queries: AdminAccountsQuery[] = []
  const listing = accounts.useAdminAccounts({
    adminAccounts: (query) => {
      queries.push(query)
      const page = deferred<AdminAccountsResponse>()
      pages.push(page)
      return page.promise
    },
  })
  assert.equal(listing.loading.value, true)
  assert.deepEqual(queries, [], 'constructing state must never fetch on SSR')
  const reading = listing.load()
  assert.equal(pages.length, 1, 'one request at a time')
  assert.equal(listing.loaded.value, false)
  for (const [index, count] of [
    [0, 100],
    [1, 200],
    [2, 250],
  ] as const) {
    pages[index]!.resolve(cut(list, queries[index]!))
    await new Promise(setImmediate)
    assert.equal(listing.items.value.length, count)
    assert.equal(listing.total.value, 250)
    assert.equal(listing.loaded.value, true)
    assert.equal(listing.complete.value, index === 2)
    assert.equal(listing.loading.value, index !== 2)
  }
  await reading
  assert.deepEqual(queries, [
    { limit: 100, offset: 0 },
    { limit: 100, offset: 100 },
    { limit: 100, offset: 200 },
  ])
  assert.ok(listing.readAt.value > 0)
  listing.dispose()

  const empty = accounts.useAdminAccounts({
    adminAccounts: async () => response([], 0),
  })
  await empty.load()
  assert.equal(empty.complete.value, true)
  assert.equal(empty.loading.value, false)
  assert.deepEqual(empty.items.value, [])
  empty.dispose()
})

test('an account created or deleted between two pages is neither doubled nor lost', async () => {
  for (const change of [
    (list: AdminAccountItem[]) => [
      account({ email: 'new@example.test' }),
      ...list,
    ],
    (list: AdminAccountItem[]) => list.slice(1),
  ]) {
    let list = people(150)
    const offsets: number[] = []
    const shown: number[] = []
    const listing = accounts.useAdminAccounts({
      adminAccounts: async (query) => {
        offsets.push(query.offset)
        shown.push(listing.items.value.length)
        const page = cut(list, query)
        if (offsets.length === 1) list = change(list)
        return page
      },
    })
    await listing.load()
    assert.deepEqual(offsets, [0, 100, 0, 100], 'the list is read again once')
    assert.ok(
      shown.slice(2).every((count) => count >= 149),
      'the rows stay in sight during the second reading',
    )
    assert.deepEqual(listing.items.value, list)
    assert.equal(listing.total.value, list.length)
    assert.equal(listing.complete.value, true)
    listing.dispose()
  }
})

test('a list that never stops moving is accepted after three readings', async () => {
  let list = people(150)
  let reads = 0
  const listing = accounts.useAdminAccounts({
    adminAccounts: async (query) => {
      const page = cut(list, query)
      list = [account({ email: `new${++reads}@example.test` }), ...list]
      return page
    },
  })
  await listing.load()
  assert.equal(reads, 2 * accounts.ADMIN_ACCOUNTS_MAX_READINGS)
  assert.equal(listing.complete.value, true)
  const emails = listing.items.value.map((item) => item.email)
  assert.equal(new Set(emails).size, emails.length)
  listing.dispose()
})

test('a failure in the middle keeps the pages already read and resumes from there', async () => {
  const list = people(250)
  let broken = true
  const offsets: number[] = []
  const listing = accounts.useAdminAccounts({
    adminAccounts: async (query) => {
      offsets.push(query.offset)
      if (query.offset === 100 && broken) throw failure(500)
      return cut(list, query)
    },
  })
  await listing.load()
  assert.equal(listing.items.value.length, 100)
  assert.equal(listing.total.value, 250)
  assert.equal(listing.loaded.value, true)
  assert.equal(listing.complete.value, false)
  assert.equal(listing.loading.value, false)
  assert.match(listing.error.value, /Impossible de charger les comptes/)
  await listing.resume()
  assert.notEqual(listing.error.value, '', 'still broken')
  broken = false
  const resumed = listing.resume()
  assert.equal(listing.error.value, '')
  assert.equal(listing.items.value.length, 100, 'rows stay during the retry')
  await listing.resume()
  await resumed
  assert.deepEqual(offsets, [0, 100, 100, 100, 200])
  assert.deepEqual(listing.items.value, list)
  assert.equal(listing.complete.value, true)
  listing.dispose()
})

test('errors never repeat raw diagnostics', async () => {
  for (const cause of [
    failure(503, 'admin_accounts_unavailable'),
    failure(503, 'admin_unavailable'),
    failure(400, 'invalid_query'),
    failure(401),
    new Error('owner@example.test'),
  ]) {
    const listing = accounts.useAdminAccounts({
      adminAccounts: async () => {
        throw cause
      },
    })
    await listing.load()
    assert.equal(listing.loading.value, false)
    assert.equal(listing.loaded.value, false)
    assert.deepEqual(listing.items.value, [])
    assert.notEqual(listing.error.value, '')
    assert.doesNotMatch(listing.error.value, /private|owner@example.test/)
    if ('status' in cause && cause.status === 401)
      assert.match(listing.error.value, /Reconnectez-vous/)
    listing.dispose()
  }
  assert.doesNotMatch(
    getFrenchAdminApiError(failure(503, 'admin_accounts_unavailable')),
    /private/,
  )
})

test('obsolete successes and failures cannot replace newer results even if transport ignores abort', async () => {
  for (const reject of [false, true]) {
    const old = deferred<AdminAccountsResponse>()
    let reads = 0
    let oldSignal: AbortSignal | undefined
    const listing = accounts.useAdminAccounts({
      adminAccounts: (_query, signal) => {
        if (++reads === 1) {
          oldSignal = signal
          return old.promise
        }
        return Promise.resolve(
          response([account({ email: 'latest@example.test' })]),
        )
      },
    })
    const first = listing.load()
    await listing.load()
    assert.equal(oldSignal?.aborted, true)
    if (reject) old.reject(failure(500))
    else old.resolve(response())
    await first
    assert.equal(listing.items.value[0]?.email, 'latest@example.test')
    assert.equal(listing.items.value.length, 1)
    assert.equal(listing.error.value, '')
    assert.equal(listing.loading.value, false)
    listing.dispose()
  }
})

test('departing page aborts read, clears private state and ignores late completion or retry', async () => {
  for (const reject of [false, true]) {
    const pending = deferred<AdminAccountsResponse>()
    let reads = 0
    let signal: AbortSignal | undefined
    const listing = accounts.useAdminAccounts({
      adminAccounts: (query, nextSignal) => {
        signal = nextSignal
        return ++reads === 1
          ? Promise.resolve(cut(people(150), query))
          : pending.promise
      },
    })
    const loading = listing.load()
    await new Promise(setImmediate)
    assert.equal(listing.items.value.length, 100)
    listing.dispose()
    assert.equal(signal?.aborted, true)
    assert.deepEqual(listing.items.value, [])
    assert.equal(listing.total.value, 0)
    if (reject) pending.reject(failure(500))
    else pending.resolve(response())
    await loading
    await listing.load()
    await listing.resume()
    assert.equal(reads, 2)
    assert.deepEqual(listing.items.value, [])
    assert.equal(listing.loaded.value, false)
    assert.equal(listing.error.value, '')
  }
})

const pagePath = 'pages/admin/accounts.vue'
const pageFiles = [
  pagePath,
  'components/admin/AdminAccountPanel.vue',
  'components/admin/AdminAccountSegments.vue',
  'components/admin/AdminAccountTable.vue',
  'components/admin/AdminAccountToolbar.vue',
  'composables/useAdminAccounts.ts',
  'composables/useAdminAccountLookup.ts',
  'utils/adminAccounts.ts',
  'utils/adminAccountAccess.ts',
  'utils/adminAccountShortcuts.ts',
]
const readApp = (path: string) =>
  readFile(new URL(`../app/${path}`, import.meta.url), 'utf8')

async function renderPage(
  listing: ReturnType<typeof accounts.useAdminAccounts>,
) {
  const hooks: Partial<Record<'mounted' | 'leave' | 'unmount', () => void>> = {}
  const imports = {
    '~/utils/adminAccounts': presentation,
    '~/utils/adminAccountAccess': access,
    '~/utils/adminAccountShortcuts': shortcuts,
    '~/utils/adminMovieShortcuts': movieShortcuts,
    '~/composables/useAdminAccountLookup': lookup,
    '~/composables/useAdminAccounts': {
      ...accounts,
      useAdminAccounts: () => listing,
    },
    '~/components/admin/AdminSyncScheduleDrawer.vue': {
      default: { render: () => null },
    },
  }
  const page = await compileComponent(pagePath, imports, {
    definePageMeta: () => {},
    useHead: () => {},
    useMesSeancesApi: () => ({}),
    onMounted: (hook: () => void) => {
      hooks.mounted = hook
    },
    onBeforeRouteLeave: (hook: () => void) => {
      hooks.leave = hook
    },
    onBeforeUnmount: (hook: () => void) => {
      hooks.unmount = hook
    },
  })
  const app = createSSRApp(page)
  for (const name of [
    'AdminAccountPanel',
    'AdminAccountSegments',
    'AdminAccountTable',
    'AdminAccountToolbar',
    'AdminSkeletonRows',
  ])
    app.component(
      name,
      await compileComponent(`components/admin/${name}.vue`, imports),
    )
  for (const [name, tag] of [
    ['NuxtLink', 'a'],
    ['EditorialStatePanel', 'div'],
  ] as const)
    app.component(name, {
      setup:
        (_props, { slots }) =>
        () =>
          h(tag, slots.default?.()),
    })
  return { html: await renderToString(app), hooks }
}

test('the real page renders loading, the list with its record, empty and failed states', async () => {
  let reads = 0
  let answer: () => Promise<AdminAccountsResponse> = async () =>
    response([
      account({
        email: '<script>alert(1)</script>@example.test',
        username: null,
        email_verified_at: null,
        state: 'expired',
        google_linked: true,
      }),
      account(),
    ])
  const listing = accounts.useAdminAccounts({
    adminAccounts: () => {
      reads += 1
      return answer()
    },
  })
  const initial = await renderPage(listing)
  assert.equal(reads, 0, 'SSR must not fetch or serialize private rows')
  assert.match(initial.html, /Chargement des comptes/)
  assert.doesNotMatch(initial.html, /example.test|role="grid"/)

  await listing.load()
  const ready = await renderPage(listing)
  assert.match(ready.html, /role="grid" aria-label="Comptes"/)
  assert.equal((ready.html.match(/role="columnheader"/g) ?? []).length, 6)
  assert.match(ready.html, /aria-sort="descending"/)
  assert.match(
    ready.html,
    /&lt;script&gt;alert\(1\)&lt;\/script&gt;@example.test/,
  )
  assert.doesNotMatch(ready.html, /<script>/)
  assert.match(ready.html, /Non choisi/)
  assert.match(ready.html, /Non vérifié/)
  assert.match(ready.html, /Inscription expirée/)
  assert.match(ready.html, /datetime="2026-10-01T12:34:00Z"/)
  assert.match(ready.html, /01\/10\/2026 14:34/)
  assert.match(ready.html, /aria-label="Fiche du compte"/)
  assert.match(ready.html, /8 octobre 2026 à 14:34/)
  assert.match(ready.html, /2 comptes/)

  answer = async () => {
    throw failure(500)
  }
  await listing.load()
  const failed = await renderPage(listing)
  assert.match(failed.html, /role="alert"/)
  assert.match(failed.html, /Réessayer/)
  assert.doesNotMatch(failed.html, /role="grid"/)

  answer = async () => response([], 0)
  await listing.load()
  const empty = await renderPage(listing)
  assert.match(empty.html, /Aucun compte enregistré/)
  assert.doesNotMatch(empty.html, /role="grid"/)

  answer = async () => response()
  await listing.load()
  assert.ok(ready.hooks.leave)
  ready.hooks.leave()
  assert.deepEqual(listing.items.value, [])
  assert.equal(listing.total.value, 0)
})

test('page authenticates, fetches on mount only and keeps the search out of URLs, storage and analytics', async () => {
  const page = await readApp(pagePath)
  assert.match(page, /definePageMeta\(\{ middleware: 'admin-auth' \}\)/)
  assert.match(page, /onMounted\(/)
  assert.match(page, /onBeforeRouteLeave\(/)
  assert.match(page, /onBeforeUnmount\(/)
  assert.match(page, /name: 'robots', content: 'noindex, nofollow'/)
  assert.match(page, /name: 'referrer', content: 'no-referrer'/)
  for (const path of pageFiles)
    assert.doesNotMatch(
      await readApp(path),
      /localStorage|sessionStorage|indexedDB|useCookie|useState\b|useAsyncData|useFetch|v-html|console\.|useRoute|navigateTo|history\.|location\.|mailto:[^/]|umami|_track|sendBeacon/,
      path,
    )
  const toolbar = await readApp('components/admin/AdminAccountToolbar.vue')
  assert.match(toolbar, /autocomplete="off"/)
  assert.match(toolbar, /spellcheck="false"/)
  assert.doesNotMatch(toolbar, /<form|\sname="/)
  assert.match(
    await readApp('utils/adminTools.ts'),
    /path: '\/admin\/accounts'/,
  )
})

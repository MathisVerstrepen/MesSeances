import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { isBroadTheaterSelection } from '../app/utils/cinemaSelection.ts'
import ts from 'typescript'
import { ref } from 'vue'

async function functionsFromPage(path: string, names: string[]) {
  const source = await readFile(new URL(path, import.meta.url), 'utf8')
  const script = source.match(
    /<script setup lang="ts">([\s\S]*?)<\/script>/,
  )![1]!
  const parsed = ts.createSourceFile(
    'page.ts',
    script,
    ts.ScriptTarget.Latest,
    true,
  )
  const functions = parsed.statements.filter(
    (node) =>
      ts.isFunctionDeclaration(node) &&
      node.name &&
      names.includes(node.name.text),
  )
  assert.equal(functions.length, names.length)
  return ts.transpileModule(
    functions.map((node) => node.getFullText(parsed)).join('\n'),
    { compilerOptions: { target: ts.ScriptTarget.ES2022 } },
  ).outputText
}

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((yes) => {
    resolve = yes
  })
  return { promise, resolve }
}

test('cinema page waits for acknowledgement and does not announce after departure or identity change', async () => {
  const code = await functionsFromPage('../app/pages/cinemas.vue', [
    'applyDraftSelection',
  ])
  for (const outcome of [
    'saved',
    'failed',
    'departed',
    'switched',
    'departed-failed',
    'switched-failed',
    'blocked',
    'empty',
  ]) {
    const acknowledgement = deferred<boolean>()
    let writes = 0
    const bindings = {
      writesBlocked: ref(outcome === 'blocked'),
      isUnmounted: false,
      selectionScopeKey: ref(0),
      statusMessage: ref(''),
      favoriteTheaterIds: ref(outcome === 'empty' ? [] : ['ugc-2']),
      draftFavoriteTheaterIds: ref(['ugc-2']),
      setFavoriteTheaterIds: async (ids: string[]) => {
        writes++
        if (outcome === 'empty') bindings.favoriteTheaterIds.value = ids
        return acknowledgement.promise
      },
    }
    // SAFETY: These functions are extracted from the page and the wrapper returns their explicit signatures.
    const page = new Function(
      ...Object.keys(bindings),
      `${code}\nreturn { applyDraftSelection, depart: () => { isUnmounted = true } }`,
    )(...Object.values(bindings)) as {
      applyDraftSelection: (ids: string[]) => Promise<void>
      depart: () => void
    }
    const pending = page.applyDraftSelection(
      outcome === 'empty' ? [] : ['ugc-1'],
    )
    assert.equal(bindings.statusMessage.value, '')
    if (outcome.startsWith('departed')) page.depart()
    if (outcome.startsWith('switched')) bindings.selectionScopeKey.value++
    acknowledgement.resolve(!outcome.includes('failed'))
    await pending
    assert.equal(writes, outcome === 'blocked' ? 0 : 1)
    if (outcome === 'saved') {
      assert.equal(bindings.statusMessage.value, '')
      assert.deepEqual(bindings.draftFavoriteTheaterIds.value, ['ugc-2'])
    }
    if (outcome.startsWith('departed') || outcome.startsWith('switched')) {
      assert.equal(bindings.statusMessage.value, '')
      assert.deepEqual(bindings.draftFavoriteTheaterIds.value, ['ugc-1'])
    }
    if (outcome === 'empty') {
      assert.equal(bindings.statusMessage.value, '')
      assert.deepEqual(bindings.draftFavoriteTheaterIds.value, [])
    }
    if (outcome === 'blocked') {
      assert.equal(bindings.statusMessage.value, '')
      assert.deepEqual(bindings.draftFavoriteTheaterIds.value, ['ugc-2'])
    }
    if (outcome === 'failed')
      assert.match(bindings.statusMessage.value, /pas pu être enregistrée/)
  }
})

test('planning clears old result and fences pending request before unresolved and error early returns', async () => {
  const code = await functionsFromPage('../app/pages/planning.vue', [
    'resetTimeline',
    'loadTimeline',
  ])
  for (const transition of ['unresolved', 'error']) {
    const response = deferred<{ stale: boolean }>()
    const bindings = {
      requestId: 0,
      isUnmounted: false,
      appendPending: ref(false),
      appendError: ref(''),
      batchedTheaterIds: ref<string[]>([]),
      queriedTheaterCount: ref(0),
      fallbackScope: ref(false),
      batchedScope: ref(false),
      THEATER_BATCH_SIZE: 10,
      timeline: ref<{ stale: boolean } | null>({ stale: true }),
      preferences: {
        theaters: ref([{ id: 'ugc-1' }, { id: 'other' }]),
        error: ref<string | null>(null),
        isInitialized: ref(true),
        activeTheaterIds: ref(['ugc-1']),
      },
      errorMessage: ref(''),
      pending: ref(false),
      date: ref('2026-09-24'),
      language: ref('ALL'),
      api: { timeline: () => response.promise },
      getFrenchApiError: () => 'Erreur',
    }
    // SAFETY: The extracted function uses only the injected page bindings.
    const load = new Function(
      ...Object.keys(bindings),
      `${code}\nreturn loadTimeline`,
    )(...Object.values(bindings)) as () => Promise<void>
    const old = load()
    if (transition === 'empty') bindings.preferences.activeTheaterIds.value = []
    if (transition === 'unresolved')
      bindings.preferences.isInitialized.value = false
    if (transition === 'error')
      bindings.preferences.error.value = 'Session indisponible'
    await load()
    response.resolve({ stale: true })
    await old
    assert.equal(bindings.timeline.value, null)
    assert.equal(bindings.pending.value, transition === 'unresolved')
  }
})

test('movie catalog invalidates personalized requests but still permits explicit all-theater browsing', async () => {
  const code = await functionsFromPage('../app/pages/films/index.vue', [
    'usesCinemaPreferences',
    'buildMoviesQuery',
    'measureCatalog',
    'loadMovies',
  ])
  const response = deferred<{ total: number }>()
  let requests = 0
  const bindings = {
    isBroadTheaterSelection,
    requestId: 0,
    pending: ref(false),
    errorMessage: ref(''),
    catalog: ref<{ total: number } | null>(null),
    catalogQuery: null,
    preferences: {
      theaters: ref([{ id: 'ugc-1' }, { id: 'other' }]),
      error: ref<string | null>(null),
      isInitialized: ref(true),
      favoriteTheaterIds: ref(['ugc-1']),
    },
    appliedFilters: ref({ allTheaters: false }),
    isRated: ref(false),
    ratingsReady: ref(false),
    ratingParams: ref(null),
    appliedSearch: ref(''),
    sort: ref('title'),
    page: ref(1),
    PAGE_SIZE: 24,
    finishAdvancedApplyNavigation: async () => {},
    serializeMovieCatalogFilters: () => ({}),
    discovery: {
      blocked: ref(false),
      movies: () => {
        requests++
        return response.promise
      },
    },
    api: {
      movies: () => {
        requests++
        return response.promise
      },
    },
    scrollAfterLoad: false,
    getFrenchApiError: () => 'Erreur',
    // No user change: preference-driven loads are not measured.
    catalogChanged: false,
    searchAnalytics: {
      catalogChange: () => assert.fail('preference loads are not measured'),
    },
  }
  // SAFETY: The extracted loader uses only these bindings for a one-page response.
  const load = new Function(
    ...Object.keys(bindings),
    `${code}\nreturn loadMovies`,
  )(...Object.values(bindings)) as () => Promise<void>
  const previous = load()
  bindings.preferences.isInitialized.value = false
  await load()
  response.resolve({ total: 1 })
  await previous
  assert.equal(bindings.catalog.value, null)
  bindings.appliedFilters.value.allTheaters = true
  bindings.preferences.error.value = 'Compte indisponible'
  await load()
  assert.equal(requests, 2)
  assert.equal(bindings.catalog.value?.total, 1)
})

test('resolved empty planning scope uses catalog IDs while configured IDs, full catalog included, stay explicit', async () => {
  const code = await functionsFromPage('../app/pages/planning.vue', [
    'resetTimeline',
    'loadTimeline',
  ])
  for (const ids of [[], ['a', 'b'], ['a']]) {
    const requests: Array<{ theaters?: string }> = []
    const bindings = {
      requestId: 0,
      isUnmounted: false,
      appendPending: ref(false),
      appendError: ref(''),
      batchedTheaterIds: ref<string[]>([]),
      queriedTheaterCount: ref(0),
      fallbackScope: ref(ids.length === 0),
      batchedScope: ref(ids.length === 0),
      THEATER_BATCH_SIZE: 10,
      timeline: ref(null),
      pending: ref(false),
      errorMessage: ref(''),
      preferences: {
        activeTheaterIds: ref(ids),
        theaters: ref([{ id: 'a' }, { id: 'b' }]),
        isInitialized: ref(true),
        error: ref(null),
      },
      date: ref('2026-09-24'),
      language: ref('ALL'),
      api: {
        timeline: async (query: { theaters?: string }) => {
          requests.push(query)
          return { theaters: [] }
        },
      },
      getFrenchApiError: () => 'Erreur',
    }
    // SAFETY: Extracted real loader uses these explicit bindings and returns only a Promise<void>.
    const load = new Function(
      ...Object.keys(bindings),
      `${code}\nreturn loadTimeline`,
    )(...Object.values(bindings)) as () => Promise<void>
    await load()
    assert.equal(requests.length, 1)
    assert.equal(requests[0]?.theaters, ids.length === 1 ? 'a' : 'a,b')
    assert.equal(bindings.pending.value, false)
  }
})

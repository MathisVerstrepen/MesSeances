import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import * as Vue from 'vue'
import type * as DraftModule from '../app/composables/useAdminTmdbGroupDraft.ts'
import type * as ReviewModule from '../app/composables/useAdminTmdbReview.ts'
import type {
  AdminLocalMovieGroup,
  AdminPendingMatch,
  AdminPendingMatchesFilter,
  Provider,
} from '../app/types/api.ts'
import * as decisionQueue from '../app/utils/adminDecisionQueue.ts'
import * as groupUtils from '../app/utils/adminLocalMovieGroups.ts'
import * as reviewUtils from '../app/utils/adminTmdbReview.ts'
import { executeModule } from './helpers/renderVue.ts'

const [storeSource, draftSource, groupSideSource] = await Promise.all(
  [
    'composables/useAdminTmdbReview.ts',
    'composables/useAdminTmdbGroupDraft.ts',
    'components/admin/AdminTmdbGroupSide.vue',
  ].map((path) => readFile(new URL(`../app/${path}`, import.meta.url), 'utf8')),
)
const imports = {
  '~/utils/adminDecisionQueue': decisionQueue,
  '~/utils/adminLocalMovieGroups': groupUtils,
  '~/utils/adminTmdbReview': reviewUtils,
}

function match(
  id: string,
  title = 'Alien',
  more: Partial<AdminPendingMatch> = {},
): AdminPendingMatch {
  const provider: Provider = 'ugc'
  return {
    source_provider: provider,
    source_movie_id: id,
    source_title: title,
    source_runtime_minutes: 100,
    source_detail_url: '',
    status: 'unmatched',
    candidates: [],
    evaluated_at: '2026-01-01T00:00:00Z',
    movie_id: `movie-${id}`,
    movie_updated_at: 'v1',
    showtime_count: 0,
    next_showtime: null,
    ...more,
  }
}

function group(id: string, ...titles: string[]): AdminLocalMovieGroup {
  return {
    local_movie_id: id,
    primary: { source_provider: 'ugc', source_movie_id: `${id}-0` },
    metadata_source: null,
    members: titles.map((source_title, index) => ({
      source_provider: 'ugc',
      source_movie_id: `${id}-${index}`,
      source_title,
      available: true,
      source_runtime_minutes: null,
      source_poster_url: null,
    })),
  }
}

const failure = (status: number) => ({ status })

async function settle() {
  for (let index = 0; index < 60; index += 1) await Promise.resolve()
}

/** The store as shipped, over an API that keeps the lists of the server. */
function mount(
  server: Partial<Record<AdminPendingMatchesFilter, AdminPendingMatch[]>> & {
    groups?: AdminLocalMovieGroup[]
  } = {},
) {
  const lists = {
    unresolved: server.unresolved ?? [],
    non_film: server.non_film ?? [],
    rejected: server.rejected ?? [],
    matched: server.matched ?? [],
    groups: server.groups ?? [],
  }
  const reads: string[] = []
  const calls: unknown[][] = []
  /** Failure of the next write, or what the server does when it accepts it. */
  let answer: () => void = () => {}
  const write =
    (name: string) =>
    async (...input: unknown[]) => {
      calls.push([name, ...input])
      answer()
    }
  const api = {
    adminPendingMatches: async (
      status: AdminPendingMatchesFilter,
      limit: number,
      offset: number,
      search = '',
    ) => {
      reads.push(`${status}:${limit}:${offset}:${search}`)
      const all = lists[status].filter((item) =>
        item.source_title.includes(search),
      )
      return {
        items: all.slice(offset, offset + limit),
        total: all.length,
        limit,
        offset,
      }
    },
    adminLocalMovieGroups: async (limit: number, offset: number) => {
      reads.push(`groups:${limit}:${offset}`)
      return {
        items: lists.groups.slice(offset, offset + limit),
        limit,
        offset,
      }
    },
    adminApproveMatch: write('approve'),
    adminRejectMatch: write('reject'),
    adminCorrectMatch: write('correct'),
    adminUnmatchMatch: write('unmatch'),
    adminCreateLocalMovieGroup: write('create'),
    adminAddLocalMovieMembers: write('add'),
    adminMergeLocalMovieGroups: write('merge'),
    adminUnmergeLocalMovie: write('unmerge'),
    adminUpdateMovie: async (...input: unknown[]) => {
      await write('classify')(...input)
      return { updated_at: 'v2' }
    },
    adminTMDBMovie: async (id: number, signal?: AbortSignal) => {
      calls.push(['details', id])
      await Promise.resolve()
      if (signal?.aborted) throw new Error('aborted')
      answer()
      return { id, title: 'x', detail_url: '', genres: [], directors: [] }
    },
  }
  const unmounts: Array<() => void> = []
  const timers: Array<() => void> = []
  const module = executeModule<typeof ReviewModule>(
    storeSource!,
    {
      ...Vue,
      onBeforeUnmount: (hook: () => void) => unmounts.push(hook),
      useMesSeancesApi: () => api,
      getFrenchAdminApiError: () => 'Service indisponible.',
      getApiErrorStatus: (cause: { status?: number }) => cause.status,
      setTimeout: (run: () => void) => timers.push(run),
      clearTimeout: () => {
        timers.length = 0
      },
    },
    imports,
  )
  const store = module.createAdminTmdbReview()
  return {
    store,
    api,
    lists,
    reads,
    calls,
    answer: (next: () => void) => {
      answer = next
    },
    /** Runs the refresh planned once the decisions are all sent. */
    elapse: async () => {
      for (const run of timers.splice(0)) run()
      await settle()
    },
    planned: () => timers.length,
    unmount: () => {
      for (const hook of unmounts) hook()
    },
  }
}

const titles = (items: readonly AdminPendingMatch[]) =>
  items.map(({ source_movie_id }) => source_movie_id)
const groupIds = (items: readonly AdminLocalMovieGroup[]) =>
  items.map(({ local_movie_id }) => local_movie_id)
const deny = (status: number) => () => {
  throw failure(status)
}

test('reads the open tab first, whole lists, and only counts the matched films', async () => {
  const { store, reads } = mount({
    unresolved: Array.from({ length: 130 }, (_, index) => match(`${index}`)),
    matched: [match('m1'), match('m2')],
  })
  const loading = store.loadAll('unresolved')
  assert.deepEqual(reads, ['unresolved:100:0:', 'non_film:100:0:'])
  await loading
  assert.equal(store.unresolved.items.value.length, 130)
  assert.equal(reads.includes('unresolved:100:100:'), true)
  assert.equal(reads.includes('matched:1:0:'), true)
  assert.equal(store.matchedTotal.value, 2)
  assert.deepEqual(store.matched.items.value, [])
})

test('searches the matched films on the server and keeps their total', async () => {
  const { store, reads } = mount({
    matched: [match('1', 'Alien'), match('2', 'Barbie')],
  })
  store.matchedShown.value = true
  store.matchedSearch.value = 'Alien'
  await store.matched.refresh()
  assert.deepEqual(reads, ['matched:100:0:Alien', 'matched:1:0:'])
  assert.deepEqual(titles(store.matched.items.value), ['1'])
  assert.equal(store.matchedCount.value, 1)
  assert.equal(store.matchedTotal.value, 2)
})

test('discards stale reads, keeps the list on a failure, retries, and stops on unmount', async () => {
  const { store, api, unmount } = mount()
  const waiting: Array<(items: AdminLocalMovieGroup[]) => void> = []
  api.adminLocalMovieGroups = (limit, offset) =>
    new Promise((resolve) => {
      waiting.push((items) => resolve({ items, limit, offset }))
    })
  const first = store.groups.refresh()
  const second = store.groups.refresh()
  waiting[1]!([group('fresh', 'Alien')])
  waiting[0]!([group('stale', 'Alien')])
  await Promise.all([first, second])
  assert.deepEqual(groupIds(store.groups.items.value), ['fresh'])

  api.adminLocalMovieGroups = async () => {
    throw failure(503)
  }
  await store.groups.refresh()
  assert.equal(store.groups.error.value, 'Service indisponible.')
  assert.equal(store.groups.pending.value, false)
  assert.deepEqual(groupIds(store.groups.items.value), ['fresh'])

  api.adminLocalMovieGroups = async (limit, offset) => ({
    items: [group('retry', 'Alien')],
    limit,
    offset,
  })
  await store.groups.refresh()
  assert.equal(store.groups.error.value, '')
  assert.deepEqual(groupIds(store.groups.items.value), ['retry'])

  api.adminLocalMovieGroups = (limit, offset) =>
    new Promise((resolve) => {
      waiting.push((items) => resolve({ items, limit, offset }))
    })
  const last = store.groups.refresh()
  unmount()
  waiting.at(-1)!([group('late', 'Alien')])
  await last
  assert.deepEqual(groupIds(store.groups.items.value), ['retry'])
})

test('takes a decided film out at once, and reads the lists once all are sent', async () => {
  const films = [match('1'), match('2'), match('3')]
  const { store, lists, calls, reads, elapse, planned } = mount({
    unresolved: films,
  })
  await store.loadAll('unresolved')
  store.toggleSelected(films[0]!)
  store.toggleSelected(films[1]!)
  reads.length = 0
  assert.equal(store.associate(films[0]!, 348), true)
  assert.equal(store.associate(films[0]!, 349), false, 'one decision a film')
  assert.equal(store.reject(films[1]!), true)
  assert.equal(store.unresolved.items.value.length, 3, 'listed while sent')
  await settle()
  assert.deepEqual(calls, [
    ['approve', 'ugc', '1', 348],
    ['reject', 'ugc', '2'],
  ])
  assert.deepEqual(titles(store.unresolved.items.value), ['3'])
  assert.equal(store.selected.value.size, 0)
  assert.deepEqual(reads, [], 'the lists wait for a pause')
  assert.equal(planned(), 1)
  lists.unresolved = [films[2]!]
  lists.rejected = [{ ...films[1]!, status: 'rejected' }]
  await elapse()
  assert.deepEqual(titles(store.unresolved.items.value), ['3'])
  assert.deepEqual(titles(store.rejected.items.value), ['2'])
})

test('hides a decided film from a read started before the decision', async () => {
  const film = match('1')
  const { store, api, lists } = mount({ unresolved: [film] })
  await store.loadAll('unresolved')
  const answers: Array<() => void> = []
  const read = api.adminPendingMatches
  api.adminPendingMatches = async (...input) => {
    const response = await read(...input)
    await new Promise<void>((resolve) => answers.push(resolve))
    return response
  }
  const refresh = store.unresolved.refresh()
  await settle()
  store.reject(film)
  await settle()
  answers[0]!()
  await refresh
  assert.deepEqual(store.unresolved.items.value, [])
  // A later read is the truth again: the film may be back on the server.
  lists.unresolved = [film]
  const next = store.unresolved.refresh()
  await settle()
  answers[1]!()
  await next
  assert.deepEqual(titles(store.unresolved.items.value), ['1'])
})

test('keeps a failed decision with its film and selection until a retry', async () => {
  const film = match('1')
  const { store, calls, answer } = mount({ unresolved: [film] })
  await store.loadAll('unresolved')
  store.toggleSelected(film)
  answer(deny(500))
  store.associate(film, 348)
  await settle()
  const job = store.queue.failed.value[0]!
  assert.equal(job.error, 'Service indisponible.')
  assert.deepEqual(titles(store.unresolved.items.value), ['1'])
  assert.equal(store.selected.value.size, 1)
  answer(() => {})
  store.queue.retry([job.id])
  await settle()
  assert.equal(calls.length, 2)
  assert.deepEqual(store.unresolved.items.value, [])
  assert.equal(store.queue.jobs.value.length, 0)
})

test('says so when someone else decided the film first', async () => {
  const film = match('1', 'Alien')
  const { store, lists, answer } = mount({ unresolved: [film] })
  await store.loadAll('unresolved')
  answer(() => {
    lists.unresolved = []
    throw failure(409)
  })
  store.reject(film)
  await settle()
  assert.equal(store.queue.jobs.value.length, 0)
  assert.match(store.notice.value, /« Alien » a changé entre-temps/)
  assert.deepEqual(store.unresolved.items.value, [])
})

test('corrects and unmatches on the version of the list, refreshed after a conflict', async () => {
  const film = match('1', 'Alien', {
    status: 'matched',
    updated_at: 'v1',
    current_match: {
      id: 1,
      title: 'Alien',
      detail_url: '',
      score: 1,
      title_score: 1,
      runtime_minutes: 100,
      original_title: 'Alien',
    },
  })
  const { store, lists, calls, answer } = mount({ matched: [film] })
  store.matchedShown.value = true
  await store.matched.refresh()
  answer(() => {
    lists.matched = [{ ...film, updated_at: 'v2' }]
    throw failure(409)
  })
  store.correct(film, 2)
  await settle()
  assert.equal(store.queue.failed.value.length, 1)
  answer(() => {
    lists.matched = [
      {
        ...film,
        updated_at: 'v3',
        current_match: { ...film.current_match!, id: 2 },
      },
    ]
  })
  store.queue.retry()
  await settle()
  const shown = store.matched.items.value[0]!
  assert.equal(shown.current_match?.id, 2)
  assert.equal(store.queue.jobs.value.length, 0)
  assert.equal(store.correct(shown, 2), false, 'already this film')
  // Even decided on the film as it was read before the correction.
  store.unmatch(film)
  await settle()
  assert.deepEqual(calls, [
    ['correct', 'ugc', '1', { tmdb_id: 2, expected_updated_at: 'v1' }],
    ['correct', 'ugc', '1', { tmdb_id: 2, expected_updated_at: 'v2' }],
    ['unmatch', 'ugc', '1', { expected_updated_at: 'v3' }],
  ])
  assert.deepEqual(store.matched.items.value, [])
})

test('classifies each public page once, with its latest version', async () => {
  const first = match('1', 'Atelier', { movie_id: 'shared' })
  const second = match('2', 'Atelier', { movie_id: 'shared' })
  const other = match('3', 'Loto')
  const orphan = match('4', 'Sans page', { movie_id: undefined })
  const { store, calls } = mount({
    unresolved: [first, second, other, orphan],
    rejected: [match('5', 'Atelier', { movie_id: 'shared' })],
  })
  await store.loadAll('unresolved')
  assert.equal(
    store.classify([first, second, other, orphan], 'activity:workshop'),
    2,
  )
  await settle()
  const overrides = { non_film: 'activity:workshop' }
  assert.deepEqual(calls, [
    ['classify', 'shared', { expected_updated_at: 'v1', overrides }],
    ['classify', 'movie-3', { expected_updated_at: 'v1', overrides }],
  ])
  assert.deepEqual(titles(store.unresolved.items.value), ['4'])
  store.classify([store.rejected.items.value[0]!], 'talk:conference')
  await settle()
  assert.deepEqual(calls[2], [
    'classify',
    'shared',
    { expected_updated_at: 'v2', overrides: { non_film: 'talk:conference' } },
  ])
  assert.equal(store.classify([orphan], 'activity:game'), 0)
})

test('creates a group, adds to one, and refuses films that left the lists', async () => {
  const films = [match('1'), match('2'), match('3')]
  const target = group('local-film-1', 'Alien')
  const { store, calls, answer } = mount({
    unresolved: films.slice(0, 2),
    rejected: films.slice(2),
    groups: [target],
  })
  await store.loadAll('groups')
  const source = (id: string) => ({
    source_provider: 'ugc',
    source_movie_id: id,
  })
  assert.equal(store.createGroup([match('gone'), films[0]!], films[0]!), false)
  assert.equal(store.addToGroup(group('gone', 'x'), [films[0]!]), false)
  store.toggleSelected(films[0]!)
  answer(deny(500))
  store.createGroup([films[0]!, films[2]!], films[2]!)
  await settle()
  assert.equal(store.selected.value.size, 1, 'a failure keeps the selection')
  assert.equal(store.addToGroup(target, [films[2]!]), false, 'still pending')
  answer(() => {})
  store.queue.retry()
  await settle()
  store.addToGroup(target, [films[1]!])
  await settle()
  assert.deepEqual(calls.slice(1), [
    ['create', { members: [source('1'), source('3')], primary: source('3') }],
    ['add', 'local-film-1', { members: [source('2')] }],
  ])
  assert.deepEqual(store.unresolved.items.value, [])
  assert.deepEqual(store.rejected.items.value, [])
  assert.equal(store.selected.value.size, 0)
})

test('merges groups into the kept one and dissociates another', async () => {
  const groups = ['1', '2', '3'].map((id) => group(id, 'Alien'))
  const { store, calls, lists, answer } = mount({ groups })
  await store.loadAll('groups')
  store.selectedGroupIds.value = new Set(['1', '2'])
  answer(() => {
    lists.groups = [groups[0]!, groups[2]!]
    throw failure(404)
  })
  store.mergeGroups(groups[0]!, [groups[1]!])
  assert.equal(store.unmerge(groups[1]!), false, 'part of a merge under way')
  await settle()
  assert.match(store.notice.value, /a changé entre-temps/)
  assert.deepEqual([...store.selectedGroupIds.value], ['1'])
  answer(() => {})
  store.mergeGroups(groups[2]!, [groups[0]!])
  await settle()
  assert.deepEqual(groupIds(store.groups.items.value), ['3'])
  assert.equal(store.selectedGroupIds.value.size, 0)
  store.unmerge(groups[2]!)
  await settle()
  assert.deepEqual(store.groups.items.value, [])
  assert.deepEqual(calls.slice(1), [
    ['merge', '3', { local_movie_ids: ['1'] }],
    ['unmerge', '3'],
  ])
})

test('keeps the lists shown while they are read again, and prunes the selection', async () => {
  const films = [match('1'), match('2')]
  const { store, api, lists } = mount({ unresolved: films })
  await store.loadAll('unresolved')
  for (const film of films) store.toggleSelected(film)
  lists.unresolved = [{ ...films[1]!, movie_updated_at: 'v9' }]
  const read = api.adminPendingMatches
  let release = () => {}
  const held = new Promise<void>((resolve) => {
    release = resolve
  })
  api.adminPendingMatches = async (...input) => {
    await held
    return read(...input)
  }
  const refresh = store.refreshAll()
  await settle()
  assert.equal(store.unresolved.pending.value, true)
  assert.equal(store.unresolved.items.value.length, 2)
  release()
  await refresh
  assert.deepEqual(titles(store.unresolved.items.value), ['2'])
  assert.deepEqual(
    [...store.selected.value.values()].map((item) => item.movie_updated_at),
    ['v9'],
  )
})

test('reads TMDB details once, again after a failure or when given up', async () => {
  const { store, calls, answer } = mount()
  const states = () =>
    [...store.details.value].map(([id, { state }]) => [id, state])
  await store.loadDetails([1])
  await store.loadDetails([1])
  assert.equal(calls.length, 1)
  answer(deny(502))
  await store.loadDetails([2])
  assert.deepEqual(states(), [
    [1, 'ready'],
    [2, 'error'],
  ])
  const requests = new AbortController()
  const loading = store.loadDetails([3], requests.signal)
  requests.abort()
  await loading
  assert.equal(store.details.value.has(3), false)
  answer(() => {})
  await store.loadDetails([2, 3])
  assert.deepEqual(states(), [
    [1, 'ready'],
    [2, 'ready'],
    [3, 'ready'],
  ])
})

test('prepares a group: films added or left out, main source and similar ones', async () => {
  const films = [
    match('1', 'Alien', { source_runtime_minutes: 120 }),
    match('2', 'ALIEN', { source_poster_url: 'x' }),
  ]
  const near = match('3', 'Alien !', { status: 'rejected' })
  const { store } = mount({
    unresolved: films,
    rejected: [near, match('4', 'Zorro', { status: 'rejected' })],
    groups: [group('far', 'Zorro'), group('close', 'Alien')],
  })
  await store.loadAll('unresolved')
  const { useAdminTmdbGroupDraft } = executeModule<typeof DraftModule>(
    draftSource!,
    { ...Vue, useAdminTmdbReview: () => store },
    imports,
  )
  const base = Vue.ref({ key: 'a', members: films, target: null })
  const draft = useAdminTmdbGroupDraft(() => base.value)
  assert.equal(draft.primaryKey.value, 'ugc:2', 'the one with a poster')
  assert.deepEqual(
    draft.nearFilms.value.map(({ source }) => source.source_movie_id),
    ['3'],
  )
  assert.equal(draft.rankedGroups.value[0]!.group.local_movie_id, 'close')
  assert.equal(draft.spread.value, 20)

  draft.add(near)
  assert.deepEqual(draft.nearFilms.value, [])
  draft.setPrimary(films[0]!)
  assert.equal(draft.primaryKey.value, 'ugc:1')
  draft.toggle(films[0]!)
  assert.equal(draft.primaryKey.value, 'ugc:2', 'never a film left out')
  assert.deepEqual(titles(draft.included.value), ['2', '3'])
  assert.equal(draft.members.value.length, 3, 'still there to take back')

  base.value = { key: 'b', members: [films[0]!], target: null }
  await Vue.nextTick()
  assert.deepEqual(titles(draft.included.value), ['1'])
})

test('groups are joined from a named panel beside the film, not from a dialog', () => {
  assert.match(groupSideSource!, /Regroupements existants/)
  assert.match(groupSideSource!, /emit\('join', group\)/)
  assert.doesNotMatch(groupSideSource!, /aria-modal|role="dialog"/)
})

import assert from 'node:assert/strict'
import test from 'node:test'
import type {
  AdminLocalMovieGroup,
  AdminLocalMovieGroupsResponse,
  AdminPendingMatch,
  Provider,
} from '../app/types/api.ts'
import * as catalog from '../app/utils/adminLocalMovieGroups.ts'

function group(
  id: string,
  ...titles: Array<string | null>
): AdminLocalMovieGroup {
  return {
    local_movie_id: id,
    primary: { source_provider: 'ugc', source_movie_id: '0' },
    metadata_source: null,
    members: titles.map((source_title, index) => ({
      source_provider: 'ugc',
      source_movie_id: String(index),
      source_title,
      available: true,
      source_runtime_minutes: null,
      source_poster_url: null,
    })),
  }
}

function response(
  items: AdminLocalMovieGroup[],
  offset = 0,
): AdminLocalMovieGroupsResponse {
  return { items, limit: 100, offset }
}

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (error: Error) => void
  const promise = new Promise<T>((yes, no) => {
    resolve = yes
    reject = no
  })
  return { promise, resolve, reject }
}

test('normalizes accents, case, punctuation, whitespace and ligatures without losing numbers', () => {
  assert.equal(
    catalog.normalizeLocalMovieTitle('  ÉTÉ :  l’Œuvre\t2!  '),
    'ete l oeuvre 2',
  )
  assert.equal(catalog.localMovieTitleSimilarity('Été - 2', 'ETE  2'), 1)
  assert.equal(catalog.localMovieTitleSimilarity('映画 2', '映画 2'), 1)
  assert.equal(catalog.localMovieTitleSimilarity('A', 'a'), 1)
  assert.equal(catalog.localMovieTitleSimilarity('A', 'B'), 0)
})

test('scores approximate titles symmetrically with bounded multiset bigram similarity', () => {
  const similar = catalog.localMovieTitleSimilarity('Alien', 'Aliens')
  assert.ok(similar > catalog.localMovieTitleSimilarity('Alien', 'Barbie'))
  assert.ok(similar > 0 && similar < 1)
  assert.equal(similar, catalog.localMovieTitleSimilarity('Aliens', 'Alien'))
  assert.ok(catalog.localMovieTitleSimilarity('aaaa', 'aa') < 1)
  for (const title of [null, undefined, '', ' ! ']) {
    assert.equal(catalog.localMovieTitleSimilarity(title, title), 0)
    assert.equal(catalog.localMovieTitleSimilarity('Alien', title), 0)
  }
})

test('ranks mean best member matches for every selection, not just the first film or primary', () => {
  const groups = [
    group('one', 'Alien'),
    group('both', 'Barbie', 'Alien'),
    group('none', null),
  ]
  const ranked = catalog.rankLocalMovieGroups(groups, ['Alien', 'Barbie'])
  assert.deepEqual(
    ranked.map(({ group }) => group.local_movie_id),
    ['both', 'one', 'none'],
  )
  assert.equal(ranked[0]!.score, 1)
  assert.equal(
    ranked[1]!.score,
    (1 + catalog.localMovieTitleSimilarity('Barbie', 'Alien')) / 2,
  )
  assert.equal(ranked[2]!.score, 0)
  assert.deepEqual(
    groups.map((item) => item.local_movie_id),
    ['one', 'both', 'none'],
  )
  assert.deepEqual(
    catalog.rankLocalMovieGroups(groups, ['Barbie', 'Alien']),
    ranked,
  )
})

test('orders ties by normalized display title then ID independently of page order', () => {
  const groups = [
    group('z', 'Été'),
    group('a', 'ETE'),
    group('b', 'Barbie'),
    group('empty'),
  ]
  assert.deepEqual(
    catalog
      .rankLocalMovieGroups(groups, [])
      .map(({ group }) => group.local_movie_id),
    ['b', 'empty', 'a', 'z'],
  )
  assert.deepEqual(
    catalog.rankLocalMovieGroups(groups, ['unrelated']),
    catalog.rankLocalMovieGroups([...groups].reverse(), ['unrelated']),
  )
})

test('uses metadata title with primary/member/ID fallback and ranks nullable unavailable titles safely', () => {
  const item = group('fallback', null, 'Alien')
  item.metadata_source = { source_provider: 'ugc', source_movie_id: '1' }
  item.members[1]!.available = false
  assert.equal(catalog.localMovieGroupTitle(item), 'Alien')
  assert.equal(catalog.rankLocalMovieGroups([item], ['Alien'])[0]!.score, 1)
  assert.equal(
    catalog.localMovieGroupTitle(group('untitled', null, '  ')),
    'untitled',
  )
})

test('loads all pages at limit 100, including empty terminal page for exact multiples', async () => {
  for (const length of [0, 1, 100, 201]) {
    const items = Array.from({ length }, (_, index) =>
      group(String(index), `Film ${index}`),
    )
    const calls: number[] = []
    const progress: number[] = []
    const result = await catalog.loadLocalMovieGroupCatalog(
      async (limit, offset) => {
        assert.equal(limit, 100)
        calls.push(offset)
        return response(items.slice(offset, offset + limit), offset)
      },
      () => true,
      (count) => progress.push(count),
    )
    assert.deepEqual(result, items)
    assert.equal(calls.length, Math.floor(length / 100) + 1)
    assert.equal(progress.at(-1), length)
  }
})

test('catalog deduplicates IDs and propagates errors without publishing partial success', async () => {
  let calls = 0
  await assert.rejects(
    catalog.loadLocalMovieGroupCatalog(
      async () => {
        if (++calls === 2) throw new Error('offline')
        return response(
          Array.from({ length: 100 }, () => group('same', 'Alien')),
        )
      },
      () => true,
    ),
    /offline/,
  )
  calls = 0
  const result = await catalog.loadLocalMovieGroupCatalog(
    async () => {
      if (++calls === 1)
        return response(Array.from({ length: 100 }, () => group('same', 'old')))
      return response([group('same', 'new')])
    },
    () => true,
  )
  assert.equal(result?.length, 1)
  assert.equal(result?.[0]?.members[0]?.source_title, 'new')
})

test('cancellation prevents publication, progress and next requests after refresh/unmount', async () => {
  const pending = deferred<AdminLocalMovieGroupsResponse>()
  let current = true
  let calls = 0
  let progress = 0
  const loading = catalog.loadLocalMovieGroupCatalog(
    () => {
      calls += 1
      return pending.promise
    },
    () => current,
    () => {
      progress += 1
    },
  )
  current = false
  pending.resolve(response(Array.from({ length: 100 }, () => group('old'))))
  assert.equal(await loading, null)
  assert.equal(calls, 1)
  assert.equal(progress, 0)
  assert.equal(
    await catalog.loadLocalMovieGroupCatalog(
      () => {
        throw new Error('must not fetch')
      },
      () => false,
    ),
    null,
  )
})

function rejected(
  provider: Provider,
  id: string,
  title: string,
  runtime = 100,
): AdminPendingMatch {
  return {
    source_provider: provider,
    source_movie_id: id,
    source_title: title,
    source_runtime_minutes: runtime,
    source_detail_url: '',
    status: 'rejected',
    candidates: [],
    evaluated_at: '2026-01-01T00:00:00Z',
  }
}

test('finds missed new groups and existing group joins, best first, one suggestion per film', () => {
  const existing = group('existing', 'La Traviata (Royal Opera)')
  const suggestions = catalog.findMissedLocalGroupings(
    [
      rejected('ugc', '1', 'Le Lac des cygnes - Bolchoï', 120),
      rejected('pathe', '2', 'LE LAC DES CYGNES (BOLCHOI)', 150),
      rejected('cgr', '3', 'La Traviata - Royal Opera', 180),
      rejected('mk2', '4', 'Barbie'),
      rejected('mk2', '4', 'Barbie'),
      rejected('ugc', '5', ''),
      rejected('pathe', '6', ''),
    ],
    [existing],
    0.7,
  )
  assert.equal(suggestions.length, 2)
  const [first, second] = suggestions
  assert.ok(first!.score >= second!.score)
  const join = suggestions.find((item) => item.group)!
  assert.equal(join.group!.local_movie_id, 'existing')
  assert.equal(join.groupTitle, 'La Traviata (Royal Opera)')
  assert.deepEqual(
    join.members.map(({ source }) => source.source_movie_id),
    ['3'],
  )
  assert.equal(join.runtimeGap, null)
  const created = suggestions.find((item) => !item.group)!
  assert.deepEqual(
    created.members.map(({ source }) => source.source_movie_id).sort(),
    ['1', '2'],
  )
  assert.equal(created.runtimeGap, 30)
  assert.ok(created.members.every(({ similarity }) => similarity >= 0.7))
  assert.notEqual(join.key, created.key)
})

test('missed groupings respect the threshold and are independent of input order', () => {
  const sources = [
    rejected('ugc', '1', 'Alien'),
    rejected('pathe', '2', 'Aliens'),
    rejected('cgr', '3', 'Alien'),
  ]
  const strict = catalog.findMissedLocalGroupings(sources, [], 1)
  assert.equal(strict.length, 1)
  assert.deepEqual(
    strict[0]!.members.map(({ source }) => source.source_movie_id),
    ['3', '1'],
  )
  const loose = catalog.findMissedLocalGroupings(sources, [], 0.7)
  assert.equal(loose[0]!.members.length, 3)
  assert.deepEqual(
    catalog.findMissedLocalGroupings([...sources].reverse(), [], 0.7),
    loose,
  )
  assert.deepEqual(
    catalog.findMissedLocalGroupings([rejected('ugc', '1', 'Alien')], []),
    [],
  )
})

test('loads every Non-TMDB page at limit 100 and deduplicates sources', async () => {
  const calls: number[] = []
  const items = Array.from({ length: 100 }, (_, index) =>
    rejected('ugc', String(index), `Film ${index}`),
  )
  const loaded = await catalog.loadPendingMatchCatalog(
    async (limit, offset) => {
      calls.push(offset)
      assert.equal(limit, 100)
      return {
        items: offset === 0 ? items : [items[0]!],
        limit,
        offset,
      }
    },
    () => true,
  )
  assert.deepEqual(calls, [0, 100])
  assert.equal(loaded!.length, 100)
  assert.equal(
    await catalog.loadPendingMatchCatalog(
      async () => ({ items: [], limit: 100, offset: 0 }),
      () => false,
    ),
    null,
  )
})

test('finds missed merges between existing groups, keeping the oldest group as target', () => {
  const groups = [
    group('local-film-12', 'Le Lac des cygnes (Bolchoï)'),
    group('local-film-3', 'LE LAC DES CYGNES - BOLCHOI', null),
    group('local-film-7', 'Casse-Noisette'),
    group('local-film-9', 'Le lac des cygnes Bolchoi'),
  ]
  const merges = catalog.findMissedLocalGroupMerges(groups, 0.8)
  assert.equal(merges.length, 1)
  assert.deepEqual(
    merges[0]!.groups.map(({ group }) => group.local_movie_id),
    ['local-film-3', 'local-film-9', 'local-film-12'],
  )
  assert.equal(merges[0]!.suggestedTarget.local_movie_id, 'local-film-3')
  assert.ok(merges[0]!.score >= 0.8)
  assert.deepEqual(
    catalog.findMissedLocalGroupMerges([...groups].reverse(), 0.8),
    merges,
  )
  assert.deepEqual(
    catalog.findMissedLocalGroupMerges([group('local-film-1', null)], 0.7),
    [],
  )
})

test('scores each film of a group against its closest title, existing members included', () => {
  assert.deepEqual(catalog.localMovieMemberSimilarities(['Alien']), [0])
  assert.deepEqual(
    catalog.localMovieMemberSimilarities(['Alien', 'ALIEN', 'Zorro']),
    [1, 1, 0],
  )
  assert.deepEqual(
    catalog.localMovieMemberSimilarities(['Barbie'], [null, 'barbie']),
    [1],
  )
})

test('ranks the films close to a selection, best first and in a stable order', () => {
  const sources = [
    rejected('ugc', '2', 'Aliens'),
    rejected('ugc', '1', 'Barbie'),
    rejected('pathe', '3', 'Alien'),
    rejected('cgr', '3', 'Alien'),
  ]
  const ranked = catalog.rankSimilarSources(['Alien'], sources, 0.6)
  assert.deepEqual(
    ranked.map(({ source }) => [source.source_provider, source.source_title]),
    [
      ['cgr', 'Alien'],
      ['pathe', 'Alien'],
      ['ugc', 'Aliens'],
    ],
  )
  assert.equal(ranked[0]!.score, 1)
  assert.deepEqual(catalog.rankSimilarSources([], sources, 0.6), [])
})

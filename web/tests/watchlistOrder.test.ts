import assert from 'node:assert/strict'
import test from 'node:test'
import type { WatchlistItem } from '../app/types/watchlist.ts'
import { groupWatchlistItems } from '../app/utils/watchlistGrouping.ts'
import {
  moveWatchlistSlug,
  moveWithinSection,
  reconcileWatchlistOrder,
} from '../app/utils/watchlistOrder.ts'
import {
  sortWatchlistItems,
  watchlistOrderView,
} from '../app/utils/watchlistSort.ts'

const item = (
  slug: string,
  props: Partial<WatchlistItem> = {},
): WatchlistItem => ({
  slug,
  title: slug,
  added_at: '2026-09-01T00:00:00Z',
  tag_ids: [],
  ...props,
})
const slugs = (items: WatchlistItem[]) => items.map((movie) => movie.slug)

test('custom order leads with unsaved films newest first, then saved positions', () => {
  const items = [
    item('film-a', { list_position: 2, tags_position: 0 }),
    item('film-b', { list_position: 0, tags_position: 2 }),
    item('film-c', { list_position: 1, tags_position: 1 }),
    item('film-new-old', { added_at: '2026-09-02T00:00:00.1Z' }),
    item('film-new', { added_at: '2026-09-02T00:00:00.123456789Z' }),
    item('film-tie', { list_position: 1, tags_position: 1 }),
  ]
  const before = structuredClone(items)
  assert.deepEqual(slugs(sortWatchlistItems(items, 'custom')), [
    'film-new',
    'film-new-old',
    'film-b',
    'film-c',
    'film-tie',
    'film-a',
  ])
  assert.deepEqual(slugs(sortWatchlistItems(items, 'custom', 'tags')), [
    'film-new',
    'film-new-old',
    'film-a',
    'film-c',
    'film-tie',
    'film-b',
  ])
  assert.deepEqual(items, before)
  // Other sorts ignore saved positions and the view.
  assert.deepEqual(
    slugs(sortWatchlistItems(items, 'added_asc', 'tags')),
    slugs(sortWatchlistItems(items, 'added_asc')),
  )
})

test('the tag view keeps its own order only when orders are separate', () => {
  assert.equal(watchlistOrderView('list', true), 'list')
  assert.equal(watchlistOrderView('tags', true), 'list')
  assert.equal(watchlistOrderView('list', false), 'list')
  assert.equal(watchlistOrderView('tags', false), 'tags')
  assert.equal(watchlistOrderView(undefined, false), 'list')
})

test('custom order survives grouping by tag', () => {
  const tags = [{ id: '1', name: 'Amis', color: 'neutral' as const }]
  const sorted = sortWatchlistItems(
    [
      item('a', { tag_ids: ['1'], tags_position: 2 }),
      item('b', { tag_ids: ['1'], tags_position: 0 }),
      item('c', { tags_position: 1 }),
      item('d', { tag_ids: ['1'], tags_position: 1 }),
    ],
    'custom',
    'tags',
  )
  assert.deepEqual(
    groupWatchlistItems(sorted, tags).map((group) => [
      group.id,
      slugs(group.items),
    ]),
    [
      ['tag-1', ['b', 'd', 'a']],
      ['untagged', ['c']],
    ],
  )
})

test('moves place a film next to its anchor and keep every other film in order', () => {
  const order = ['a', 'b', 'c', 'd', 'e']
  assert.deepEqual(moveWatchlistSlug(order, 'd', 'b', 'before'), [
    'a',
    'd',
    'b',
    'c',
    'e',
  ])
  assert.deepEqual(moveWatchlistSlug(order, 'a', 'd', 'after'), [
    'b',
    'c',
    'd',
    'a',
    'e',
  ])
  assert.deepEqual(moveWatchlistSlug(order, 'e', 'a', 'before'), [
    'e',
    'a',
    'b',
    'c',
    'd',
  ])
  for (const [slug, anchor] of [
    ['a', 'a'],
    ['x', 'a'],
    ['a', 'x'],
  ]) {
    const unchanged = moveWatchlistSlug(order, slug!, anchor!, 'after')
    assert.deepEqual(unchanged, order)
    assert.notEqual(unchanged, order)
  }
  assert.deepEqual(order, ['a', 'b', 'c', 'd', 'e'])
})

test('section moves reorder visible films around hidden ones', () => {
  // A filter or another tag hides b and d: they keep their place among the rest.
  const order = ['a', 'b', 'c', 'd', 'e']
  const section = ['a', 'c', 'e']
  assert.deepEqual(moveWithinSection(order, section, 'e', 0), [
    'e',
    'a',
    'b',
    'c',
    'd',
  ])
  assert.deepEqual(moveWithinSection(order, section, 'a', 1), [
    'b',
    'c',
    'a',
    'd',
    'e',
  ])
  assert.deepEqual(moveWithinSection(order, section, 'c', 2), [
    'a',
    'b',
    'd',
    'e',
    'c',
  ])
  // Targets are clamped to the section; impossible moves report null.
  assert.deepEqual(moveWithinSection(order, section, 'c', 99), [
    'a',
    'b',
    'd',
    'e',
    'c',
  ])
  assert.deepEqual(moveWithinSection(order, section, 'c', -4), [
    'c',
    'a',
    'b',
    'd',
    'e',
  ])
  assert.equal(moveWithinSection(order, section, 'a', 0), null)
  assert.equal(moveWithinSection(order, section, 'b', 0), null)
  assert.equal(moveWithinSection(order, [], 'a', 0), null)
})

test('drafts follow committed films: removed ones leave, new ones lead', () => {
  assert.deepEqual(
    reconcileWatchlistOrder(['c', 'a', 'b'], ['new', 'a', 'b', 'c']),
    ['new', 'c', 'a', 'b'],
  )
  assert.deepEqual(reconcileWatchlistOrder(['c', 'a', 'b'], ['b', 'c']), [
    'c',
    'b',
  ])
  assert.deepEqual(reconcileWatchlistOrder([], ['b', 'a']), ['b', 'a'])
  assert.deepEqual(reconcileWatchlistOrder(['a'], []), [])
})

import type {
  WatchlistItem,
  WatchlistSortOrder,
  WatchlistViewMode,
} from '../types/watchlist.ts'
import type { MovieScore } from '../types/ratings.ts'
import { isCalendarDate } from './date.ts'

export const watchlistSortOptions = [
  {
    value: 'added_desc',
    label: 'Ajouts les plus récents',
    shortLabel: 'Ajouts récents',
  },
  {
    value: 'added_asc',
    label: 'Ajouts les plus anciens',
    shortLabel: 'Ajouts anciens',
  },
  { value: 'title_asc', label: 'Titre : A-Z', shortLabel: 'Titre : A-Z' },
  { value: 'title_desc', label: 'Titre : Z-A', shortLabel: 'Titre : Z-A' },
  {
    value: 'release_desc',
    label: 'Sorties françaises les plus récentes',
    shortLabel: 'Sortie FR récente',
  },
  {
    value: 'release_asc',
    label: 'Sorties françaises les plus anciennes',
    shortLabel: 'Sortie FR ancienne',
  },
  { value: 'rating_desc', label: 'Mieux notés', shortLabel: 'Mieux notés' },
  {
    value: 'custom',
    label: 'Ordre personnalisé',
    shortLabel: 'Ordre personnalisé',
  },
] satisfies { value: WatchlistSortOrder; label: string; shortLabel: string }[]

const titles = new Intl.Collator('fr-FR', {
  sensitivity: 'base',
  numeric: true,
})
const lexical = (left: string, right: string) =>
  left < right ? -1 : left > right ? 1 : 0

// API timestamps are UTC RFC3339Nano. Keep precision that Date.parse discards.
function additionKey(timestamp: string) {
  return timestamp.replace(
    /(?:\.(\d{1,9}))?Z$/,
    (_, fraction = '') => `.${fraction.padEnd(9, '0')}Z`,
  )
}

function releaseKey(item: WatchlistItem) {
  const date = item.french_release_date
  return date && isCalendarDate(date) ? date : ''
}

/** The saved order a view displays: the tag view's own one only when separate. */
export function watchlistOrderView(
  mode: WatchlistViewMode | undefined,
  shared: boolean,
): WatchlistViewMode {
  return mode === 'tags' && !shared ? 'tags' : 'list'
}

export function watchlistPosition(
  item: WatchlistItem,
  view: WatchlistViewMode,
): number | undefined {
  return view === 'tags' ? item.tags_position : item.list_position
}

// Films added after the last saved order lead, newest first, then saved positions.
function customOrder(view: WatchlistViewMode) {
  return (left: WatchlistItem, right: WatchlistItem) => {
    const a = watchlistPosition(left, view)
    const b = watchlistPosition(right, view)
    if ((a === undefined) !== (b === undefined)) return a === undefined ? -1 : 1
    const primary =
      a === undefined || b === undefined
        ? lexical(additionKey(right.added_at), additionKey(left.added_at))
        : a - b
    return primary || lexical(left.slug, right.slug)
  }
}

export function sortWatchlistItems(
  items: readonly WatchlistItem[],
  order: WatchlistSortOrder,
  view: WatchlistViewMode = 'list',
  scores: ReadonlyMap<string, MovieScore | null> = new Map(),
): WatchlistItem[] {
  if (order === 'custom') return [...items].sort(customOrder(view))
  // Films without a score come last, by title like equal films.
  if (order === 'rating_desc') {
    const rank = (item: WatchlistItem) => scores.get(item.slug)?.rank ?? 0
    return [...items].sort(
      (left, right) =>
        rank(right) - rank(left) ||
        titles.compare(left.title, right.title) ||
        lexical(left.slug, right.slug),
    )
  }
  const direction = order.endsWith('_asc') ? 1 : -1
  return [...items].sort((left, right) => {
    let primary: number
    if (order.startsWith('title_')) {
      primary = titles.compare(left.title, right.title)
    } else if (order.startsWith('release_')) {
      const a = releaseKey(left)
      const b = releaseKey(right)
      if (!!a !== !!b) return a ? -1 : 1
      primary = lexical(a, b)
    } else {
      primary = lexical(additionKey(left.added_at), additionKey(right.added_at))
    }
    return direction * primary || lexical(left.slug, right.slug)
  })
}

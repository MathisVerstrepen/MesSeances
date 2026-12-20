import type { Provider } from '../types/api.ts'
import { normalizeTheaterSearch } from './notifications.ts'
import { theaterDisplayName } from './theaterDisplayName.ts'

export interface ActivityTheaterRow {
  id: string
  slug: string
  /** Display name: chain-only names get their city. */
  displayName: string
  /** Chain whose logo precedes the name. */
  provider: Provider
  /** True when its activity shows in the feed, false when hidden. */
  followed: boolean
}

export interface ActivityTheaterGroup {
  city: string
  theaters: ActivityTheaterRow[]
}

/**
 * The selected cinemas of the catalog, grouped by city in French order, kept
 * when every search term appears in their name or city. Selected cinemas
 * missing from the catalog have no name to show and are left out.
 */
export function activityTheaterGroups(
  catalog: readonly {
    id: string
    slug: string
    name: string
    city: string
    provider: Provider
  }[],
  followedIds: ReadonlySet<string>,
  hiddenIds: ReadonlySet<string>,
  query = '',
): ActivityTheaterGroup[] {
  const terms = normalizeTheaterSearch(query).split(' ').filter(Boolean)
  const groups = new Map<string, ActivityTheaterRow[]>()
  for (const theater of catalog) {
    const followed = followedIds.has(theater.id)
    if (!followed && !hiddenIds.has(theater.id)) continue
    const displayName = theaterDisplayName(theater)
    const haystack = normalizeTheaterSearch(`${displayName} ${theater.city}`)
    if (!terms.every((term) => haystack.includes(term))) continue
    const city = theater.city.trim() || 'Autres'
    const rows = groups.get(city) ?? []
    rows.push({
      id: theater.id,
      slug: theater.slug,
      displayName,
      provider: theater.provider,
      followed,
    })
    groups.set(city, rows)
  }
  return [...groups]
    .map(([city, theaters]) => ({
      city,
      theaters: theaters.sort((left, right) =>
        left.displayName.localeCompare(right.displayName, 'fr-FR'),
      ),
    }))
    .sort((left, right) => left.city.localeCompare(right.city, 'fr-FR'))
}

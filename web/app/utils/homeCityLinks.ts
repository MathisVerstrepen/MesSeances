import type { CityInventoryItem } from '~/types/api'

export interface HomeCityLink {
  name: string
  slug: string
  theaterCount: number
}

// Listed major cities first, in the given order, then the cities with the most
// cinemas. The homepage serializes only these links, never the full inventory
// of cities and their cinemas.
export function homeCityLinks(
  items: readonly CityInventoryItem[],
  majorSlugs: readonly string[],
  limit: number,
): HomeCityLink[] {
  const bySlug = new Map(items.map((city) => [city.slug, city]))
  const major = majorSlugs.flatMap((slug) => {
    const city = bySlug.get(slug)
    return city ? [city] : []
  })
  const majorSet = new Set(majorSlugs)
  const others = items
    .filter((city) => !majorSet.has(city.slug))
    .sort(
      (left, right) =>
        right.theaters.length - left.theaters.length ||
        left.name.localeCompare(right.name, 'fr'),
    )
  return [...major, ...others].slice(0, limit).map((city) => ({
    name: city.name,
    slug: city.slug,
    theaterCount: city.theaters.length,
  }))
}

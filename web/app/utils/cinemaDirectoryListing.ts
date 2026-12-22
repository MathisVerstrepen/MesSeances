import type { Theater } from '../types/api'
import type { CinemaDirectoryIndex } from './cinemaDirectoryIndex.ts'
import { theaterDisplayName } from './theaterDisplayName.ts'

export interface ListedCity {
  name: string
  path: string
  theaters: { name: string; path: string }[]
}

export interface ListedDepartment {
  code: string
  label: string
  cities: ListedCity[]
}

export interface ListedRegion {
  slug: string
  name: string
  count: number
  departments: ListedDepartment[]
}

function compareNames(left: { name: string }, right: { name: string }) {
  return left.name.localeCompare(right.name, 'fr-FR')
}

/**
 * Every city page and cinema page of the directory, by region then department.
 * A city sits in the department holding most of its cinemas; places outside the
 * known departments close the list, so no page is ever left without a link.
 */
export function cinemaDirectoryListing(
  index: CinemaDirectoryIndex,
): ListedRegion[] {
  const theatersByCity = new Map<string, Theater[]>()
  for (const theater of index.theaters) {
    const theaters = theatersByCity.get(theater.city_slug)
    if (theaters) theaters.push(theater)
    else theatersByCity.set(theater.city_slug, [theater])
  }

  const citiesByDepartment = new Map<string, ListedCity[]>()
  for (const city of index.cities) {
    const code =
      city.departmentCode && index.departmentsByCode.has(city.departmentCode)
        ? city.departmentCode
        : ''
    const listed: ListedCity = {
      name: city.name,
      path: `/ville/${encodeURIComponent(city.slug)}`,
      theaters: (theatersByCity.get(city.slug) ?? [])
        .map((theater) => ({
          name: theaterDisplayName(theater),
          path: `/cinema/${encodeURIComponent(theater.slug)}`,
        }))
        .sort(compareNames),
    }
    const cities = citiesByDepartment.get(code)
    if (cities) cities.push(listed)
    else citiesByDepartment.set(code, [listed])
  }

  const region = (
    slug: string,
    name: string,
    departments: ListedDepartment[],
  ): ListedRegion => ({
    slug,
    name,
    departments,
    count: departments.reduce(
      (total, department) =>
        total +
        department.cities.reduce((sum, city) => sum + city.theaters.length, 0),
      0,
    ),
  })
  const department = (code: string, label: string): ListedDepartment[] => {
    const cities = citiesByDepartment.get(code)
    return cities ? [{ code, label, cities: cities.sort(compareNames) }] : []
  }

  const regions = index.regions.map((row) =>
    region(
      row.slug,
      row.name,
      index.departments
        .filter((item) => item.region === row.slug)
        .flatMap((item) =>
          department(item.code, `${item.name} (${item.code})`),
        ),
    ),
  )
  const others = department('', 'Autres territoires')
  if (others.length)
    regions.push(region('autres', 'Autres territoires', others))
  return regions.filter((row) => row.count > 0)
}

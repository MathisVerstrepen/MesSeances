function countLabel(count: number, singular: string, plural: string): string {
  return `${count} ${count === 1 ? singular : plural}`
}

export function cityDescription(
  name: string,
  theaterCount: number,
  movieCount: number,
): string {
  const theaters = countLabel(theaterCount, 'cinéma', 'cinémas')
  const movies = countLabel(movieCount, 'film', 'films')
  return `À ${name}, ${theaters} ${theaterCount === 1 ? 'programme' : 'programment'} actuellement ${movies}.`
}

// Search snippets quote these: lead with the films, keep them short.
function titlesSummary(titles: readonly string[], shown = 3): string {
  const unique = [...new Set(titles.map((title) => title.trim()))].filter(
    Boolean,
  )
  const head = unique.slice(0, shown)
  const rest = unique.length - head.length
  if (rest > 0)
    return `${head.join(', ')} et ${countLabel(rest, 'autre film', 'autres films')}`
  if (head.length <= 1) return head.join('')
  return `${head.slice(0, -1).join(', ')} et ${head.at(-1)}`
}

export function cityShowtimesDescription(
  name: string,
  theaterCount: number,
  movieTitles: readonly string[],
): string {
  const theaters = countLabel(theaterCount, 'cinéma', 'cinémas')
  const films = titlesSummary(movieTitles)
  return films
    ? `Séances de cinéma à ${name} : horaires du jour dans ${theaters}. À l’affiche : ${films}. Versions VF et VOSTFR, réservation.`
    : `Séances de cinéma à ${name} : horaires du jour dans ${theaters}.`
}

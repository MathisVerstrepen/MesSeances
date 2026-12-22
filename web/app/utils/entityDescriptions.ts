function countLabel(count: number, singular: string, plural: string): string {
  return `${count} ${count === 1 ? singular : plural}`
}

// Search snippets quote these: lead with the films, keep them short.
function titlesSummary(
  titles: readonly string[],
  total?: number,
  shown = 3,
): string {
  const unique = [...new Set(titles.map((title) => title.trim()))].filter(
    Boolean,
  )
  const head = unique.slice(0, shown)
  const rest = Math.max(unique.length, total ?? 0) - head.length
  if (rest > 0)
    return `${head.join(', ')} et ${countLabel(rest, 'autre film', 'autres films')}`
  if (head.length <= 1) return head.join('')
  return `${head.slice(0, -1).join(', ')} et ${head.at(-1)}`
}

export function cityShowtimesDescription(
  name: string,
  theaterCount: number,
  movieTitles: readonly string[],
  movieCount?: number,
  week = false,
): string {
  const theaters = countLabel(theaterCount, 'cinéma', 'cinémas')
  const films = titlesSummary(movieTitles, movieCount)
  const hours = `horaires ${week ? 'de la semaine' : 'du jour'}`
  return films
    ? `Séances de cinéma à ${name} : ${hours} dans ${theaters}. À l’affiche : ${films}. Versions VF et VOSTFR, réservation.`
    : `Séances de cinéma à ${name} : ${hours} dans ${theaters}.`
}

const titles = new Intl.Collator('fr-FR', {
  sensitivity: 'base',
  numeric: true,
})

/** Films by French alphabetical title; the slug keeps homonyms in a fixed order. */
export function compareMovieTitles(
  left: { title: string; slug: string },
  right: { title: string; slug: string },
): number {
  return (
    titles.compare(left.title.trim(), right.title.trim()) ||
    (left.slug < right.slug ? -1 : left.slug > right.slug ? 1 : 0)
  )
}

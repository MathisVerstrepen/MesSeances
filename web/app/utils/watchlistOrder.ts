/**
 * Moves `slug` next to `anchor` in a full watchlist order. Films shown in
 * another section or hidden by a filter keep their relative order.
 */
export function moveWatchlistSlug(
  order: readonly string[],
  slug: string,
  anchor: string,
  placement: 'before' | 'after',
): string[] {
  if (slug === anchor || !order.includes(slug) || !order.includes(anchor))
    return [...order]
  const next = order.filter((value) => value !== slug)
  const index = next.indexOf(anchor) + (placement === 'after' ? 1 : 0)
  next.splice(index, 0, slug)
  return next
}

/**
 * Keeps a draft order valid against the committed films: removed films leave
 * it and films added meanwhile lead it, in their committed order.
 */
export function reconcileWatchlistOrder(
  draft: readonly string[],
  committed: readonly string[],
): string[] {
  const present = new Set(committed)
  const drafted = new Set(draft)
  return [
    ...committed.filter((slug) => !drafted.has(slug)),
    ...draft.filter((slug) => present.has(slug)),
  ]
}

/** Moves within one displayed section; null when the move is impossible. */
export function moveWithinSection(
  order: readonly string[],
  section: readonly string[],
  slug: string,
  target: number,
): string[] | null {
  const from = section.indexOf(slug)
  const to = Math.min(Math.max(target, 0), section.length - 1)
  if (from < 0 || to === from) return null
  const anchor = section[to]
  if (anchor === undefined) return null
  return moveWatchlistSlug(order, slug, anchor, to < from ? 'before' : 'after')
}

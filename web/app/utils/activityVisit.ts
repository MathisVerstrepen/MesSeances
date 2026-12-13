export function activityEventID(value: string | null): string | null {
  if (value === null || !/^(0|[1-9][0-9]{0,18})$/.test(value)) return null
  return BigInt(value) <= 9223372036854775807n ? value : null
}

export function latestActivityEventID(items: readonly { event_id: string }[]) {
  return items.reduce(
    (latest, item) =>
      activityEventID(item.event_id) && BigInt(item.event_id) > BigInt(latest)
        ? item.event_id
        : latest,
    '0',
  )
}

// Validated followed-cinema visits, or null when the response is malformed.
export function activityTheaterVisits(
  visits: Readonly<Record<string, string>> = {},
): Record<string, string> | null {
  const valid: Record<string, string> = {}
  for (const [theater, id] of Object.entries(visits)) {
    const event = activityEventID(id)
    if (!theater || event === null) return null
    valid[theater] = event
  }
  return valid
}

// The newest visit covering an event: its feed's or its own cinema page's.
export function activityBaseline(
  previous: string,
  theaterVisits: Readonly<Record<string, string>> | null | undefined,
  theaterId: string,
) {
  const theater = theaterVisits?.[theaterId]
  return theater !== undefined && BigInt(theater) > BigInt(previous)
    ? theater
    : previous
}

// Store only the feed identity and decimal event ID, never account information.
export function visitGuestActivity(
  storage: Pick<Storage, 'getItem' | 'setItem'>,
  scope: string,
  latest: string,
) {
  const key = `messeances:activity-visit:v1:${scope}`
  const previous = activityEventID(storage.getItem(key)) ?? '0'
  storage.setItem(key, BigInt(previous) > BigInt(latest) ? previous : latest)
  return previous
}

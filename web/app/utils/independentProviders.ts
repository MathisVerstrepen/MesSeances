// Generic open-data and platform providers of independent cinemas (SCARE,
// Webedia, Cotecine, Ciné Digital, Notre-Billetterie, ArinaSoft, own sites). Their booking links point
// to each cinema's own ticketing pages, which no manifest can list, so they are accepted only as canonical public
// HTTPS URLs bound to the showing's cinema. Mirrors schedule.ValidPublicHTTPSURL.

export type IndependentProvider =
  | 'scare'
  | 'webedia'
  | 'cotecine'
  | 'cinedigital'
  | 'notrebilletterie'
  | 'cinemasites'
  | 'arinasoft'

const PUBLIC_HOST = /^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$/

const SHOWING_PATTERNS = {
  scare: /^scare-showing-([1-9][0-9]{0,18})-[A-Za-z0-9][A-Za-z0-9-]{0,63}$/,
  webedia: /^webedia-showing-([A-Z][A-Z0-9]{4})-[a-f0-9]{32}$/,
  cotecine:
    /^cotecine-showing-([1-9][0-9]{0,6})-(?:[1-9][0-9]{0,9}|[1-9][0-9]{0,6}-[a-z0-9]+(?:-[a-z0-9]+)*)-[1-9][0-9]{0,11}$/,
  cinedigital: /^cinedigital-showing-([a-z][a-z0-9]{2,62})-[1-9][0-9]{0,18}$/,
  notrebilletterie:
    /^notrebilletterie-showing-([a-z][a-z0-9]*(?:-[a-z0-9]+)*)-[1-9][0-9]{0,18}$/,
  cinemasites:
    /^cinemasites-showing-([a-z][a-z0-9]*(?:-[a-z0-9]+)*)-[1-9][0-9]{0,18}$/,
  arinasoft:
    /^arinasoft-showing-([a-z][a-z0-9]*(?:-[a-z0-9]+)*)-[1-9][0-9]{0,18}$/,
} as const satisfies Record<IndependentProvider, RegExp>

const CINEDIGITAL_POSTER =
  /^https:\/\/[a-z][a-z0-9]{2,62}\.cineoffice\.fr\/img\/[a-f0-9]{2}\/[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}\.(?:jpeg|jpg|png|webp)$/

/** Posters a Ciné Digital cinema uploads itself. Mirrors schedule.ValidCinedigitalPosterURL. */
export function isSafeCinedigitalPoster(raw: string): boolean {
  return CINEDIGITAL_POSTER.exec(raw)?.[0] === raw
}

const COTECINE_POSTER =
  /^https:\/\/static\.cotecine\.fr\/tb\/Affiches\/[0-9]+x[0-9]+\/[A-Za-z0-9_+-]+\.(?:jpeg|jpg|png|webp)$/i

/** Posters a Cotecine cinema uploads itself; the others come from AlloCiné. */
export function isSafeCotecinePoster(raw: string): boolean {
  return raw.length <= 2048 && COTECINE_POSTER.exec(raw)?.[0] === raw
}

export function isPublicHttpsUrl(raw: string): boolean {
  if (raw.length > 2048 || /[\s\\]/.test(raw)) return false
  let url: URL
  try {
    url = new URL(raw)
  } catch {
    return false
  }
  return (
    url.protocol === 'https:' &&
    !url.username &&
    !url.password &&
    !url.port &&
    url.href === raw &&
    PUBLIC_HOST.test(url.hostname)
  )
}

/** Returns the cinema source id of a showing, or null when malformed. */
export function independentShowingTheater(
  provider: IndependentProvider,
  showtimeId: string,
): string | null {
  const match = SHOWING_PATTERNS[provider].exec(showtimeId)
  return match?.[0] === showtimeId ? match[1]! : null
}

export function safeIndependentBooking(
  provider: IndependentProvider,
  raw: string,
  showtimeId?: string | null,
  theaterId?: string | null,
): { url: string; kind: 'booking' } | null {
  if (!isPublicHttpsUrl(raw)) return null
  if (showtimeId !== undefined) {
    const theater = showtimeId
      ? independentShowingTheater(provider, showtimeId)
      : null
    if (!theater) return null
    if (theaterId !== undefined && theaterId !== `${provider}-${theater}`)
      return null
  } else if (
    theaterId !== undefined &&
    !theaterId?.startsWith(`${provider}-`)
  ) {
    return null
  }
  return { url: raw, kind: 'booking' }
}

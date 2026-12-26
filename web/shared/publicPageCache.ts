// Schedules change a few times a day: five minutes keeps pages fresh while a
// crawler re-reading a page costs no API call.
export const PUBLIC_PAGE_CACHE_SECONDS = 300

// Public pages whose server render depends only on the URL. Account state is
// loaded client-side, so these renders never contain visitor data.
export const publicPageCacheRoutes = [
  '/',
  '/films',
  '/films/**',
  '/film/**',
  '/cinemas',
  '/cinema/**',
  '/ville/**',
  '/articles/**',
  '/developpeurs',
]

// Bounds the in-memory page and Markdown cache (UTF-16 code units, so at
// most twice as many bytes). The least recently used entries go first.
export const PAGE_CACHE_MAX_CHARS = 128 * 1024 * 1024

// Nuxt fetches route payloads with the build ID in the `_b` parameter, so a
// deploy changes their URL: a 304 can never keep one past a deploy, unlike the
// page HTML. Revalidating such a payload must not download it again.
export function isBuildVersionedPayload(url: URL): boolean {
  return url.pathname.endsWith('/_payload.json') && url.searchParams.has('_b')
}

const PAGE_URL = /^\/(film|cinema)\/[^/?]+(?:\/_payload\.json)?\?/
const CINEMA_UNDATED_VIEWS = ['view=films', 'view=activity']

function browserParameter(page: string, parameters: string[]): string | null {
  if (page === 'film') return 'shared_theaters'
  // A cinema's programme depends on the day; its films and activity do not.
  const views = parameters.filter((parameter) => /^view(?:=|$)/.test(parameter))
  return views.length === 1 && CINEMA_UNDATED_VIEWS.includes(views[0]!)
    ? 'date'
    : null
}

/**
 * Splits off the query that only the browser reads: the cinema selection of a
 * film page, and the day kept behind a cinema's films and activity. The server
 * renders the same page for every value: one render and one cache entry then
 * serve all of them. Null when the URL has no such query.
 */
export function splitBrowserQuery(
  url: string,
): { url: string; browserQuery: string } | null {
  const page = PAGE_URL.exec(url)?.[1]
  if (!page) return null
  const queryStart = url.indexOf('?')
  const parameters = url.slice(queryStart + 1).split('&')
  const name = browserParameter(page, parameters)
  const isBrowserQuery = (parameter: string) => parameter.split('=')[0] === name
  const browserQuery = parameters.filter(isBrowserQuery)
  if (browserQuery.length === 0) return null
  const kept = parameters.filter((parameter) => !isBrowserQuery(parameter))
  const path = url.slice(0, queryStart)
  return {
    url: kept.length > 0 ? `${path}?${kept.join('&')}` : path,
    browserQuery: browserQuery.join('&'),
  }
}

/** Puts the browser query back on a redirect, such as a merged film's. */
export function withBrowserQuery(
  location: string,
  browserQuery: string,
): string {
  const [target = '', hash] = location.split('#', 2)
  const separator = target.includes('?') ? '&' : '?'
  return `${target}${separator}${browserQuery}${hash === undefined ? '' : `#${hash}`}`
}

import {
  isBuildVersionedPayload,
  PAGE_CACHE_MAX_CHARS,
  splitFilmBrowserQuery,
  withBrowserQuery,
} from '../../shared/publicPageCache'
import { createBoundedMemoryDriver } from '../utils/boundedMemoryDriver'

const HTML_CONTENT_TYPE = /^text\/html(?:;|$)/i
const PRIVATE_CACHE_CONTROL = /(?:^|,)\s*(?:private|no-store)(?:\s*(?:=|,|$))/i

export default defineNitroPlugin((nitroApp) => {
  // Production keeps Nitro caches in the unbounded root memory store; the
  // development server mounts its own cache directory, which stays as is.
  const storage = useStorage()
  if (storage.getMount('cache:').base === '')
    storage.mount('cache', createBoundedMemoryDriver(PAGE_CACHE_MAX_CHARS))

  // h3 reads the URL before any hook or middleware, and the route cache keys
  // on it: only wrapping the handler lets film URLs share their render.
  const handle = nitroApp.h3App.handler
  nitroApp.h3App.handler = (event) => {
    const split = splitFilmBrowserQuery(event.node.req.url ?? '')
    if (split) {
      event.node.req.url = split.url
      event.context.filmBrowserQuery = split.browserQuery
    }
    return handle(event)
  }

  nitroApp.hooks.hook('beforeResponse', (event) => {
    const browserQuery: string | undefined = event.context.filmBrowserQuery
    if (!browserQuery) return
    const location = String(getResponseHeader(event, 'location') ?? '')
    if (location)
      setResponseHeader(
        event,
        'Location',
        withBrowserQuery(location, browserQuery),
      )
    // The shared render may be the indexable one: only its own URL is.
    setResponseHeader(event, 'X-Robots-Tag', 'noindex,follow')
  })

  nitroApp.hooks.hook('request', (event) => {
    if (!getRouteRules(event).cache) return
    // Build-versioned payloads keep their validators and get 304 answers.
    if (isBuildVersionedPayload(getRequestURL(event))) return
    // A matching validator would make Nitro answer 304 with max-age, letting
    // browsers keep the page past a deploy. Browsers always get fresh HTML.
    delete event.node.req.headers['if-none-match']
    delete event.node.req.headers['if-modified-since']
  })

  nitroApp.hooks.hook('beforeResponse', (event) => {
    if (!getRouteRules(event).cache) return
    const contentType = String(getResponseHeader(event, 'content-type') ?? '')
    const cacheControl = String(getResponseHeader(event, 'cache-control') ?? '')
    if (!HTML_CONTENT_TYPE.test(contentType)) return
    if (PRIVATE_CACHE_CONTROL.test(cacheControl)) return
    // The route cache stamps its own max-age over the render's policy: put
    // back no-cache for pages, and no-store for temporary failures.
    setResponseHeader(
      event,
      'Cache-Control',
      getResponseStatus(event) >= 500 ? 'no-store' : 'no-cache',
    )
  })
})

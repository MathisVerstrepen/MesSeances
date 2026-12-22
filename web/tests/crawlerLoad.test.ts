import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import type { H3Event } from 'h3'
import {
  isBuildVersionedPayload,
  PAGE_CACHE_MAX_CHARS,
  PUBLIC_PAGE_CACHE_SECONDS,
  publicPageCacheRoutes,
  splitBrowserQuery,
  withBrowserQuery,
} from '../shared/publicPageCache.ts'
import { isAccountPrivatePath } from '../shared/accountPrivacy.ts'
import { createBoundedMemoryDriver } from '../server/utils/boundedMemoryDriver.ts'
import {
  DEFAULT_RETRY_AFTER_SECONDS,
  finishUpstreamResponse,
  markResponseUnavailable,
  optionalUpstreamFailedForEvent,
  recordUpstreamFailure,
  upstreamFailureForEvent,
  upstreamRetryAfterSeconds,
} from '../server/utils/upstreamAvailability.ts'

function fakeEvent(): H3Event {
  const event = { context: {} }
  // SAFETY: the upstream helpers only read and write event.context, as on an H3Event.
  return event as H3Event
}

test('only saturation and outages count as temporary upstream failures', () => {
  assert.equal(upstreamRetryAfterSeconds(429, '7'), 7)
  assert.equal(
    upstreamRetryAfterSeconds(503, null),
    DEFAULT_RETRY_AFTER_SECONDS,
  )
  assert.equal(
    upstreamRetryAfterSeconds(500, 'Wed, 21 Oct 2026 07:28:00 GMT'),
    30,
  )
  assert.equal(upstreamRetryAfterSeconds(undefined, null), 30)
  assert.equal(upstreamRetryAfterSeconds(429, '0'), 1)
  assert.equal(upstreamRetryAfterSeconds(429, '99999'), 3600)
  for (const status of [400, 401, 404, 410])
    assert.equal(upstreamRetryAfterSeconds(status, '5'), null)
})

test('a render remembers the longest Retry-After of its failed API calls', () => {
  const event = fakeEvent()
  recordUpstreamFailure(event, 404, null)
  assert.equal(upstreamFailureForEvent(event), null)
  recordUpstreamFailure(event, 429, '12')
  recordUpstreamFailure(event, 429, '3')
  assert.equal(upstreamFailureForEvent(event), 12)
})

test('pages rendered after an upstream failure answer 503 without caching', () => {
  const response = {
    statusCode: 200,
    headers: {
      'cache-control': 'no-cache',
      'retry-after': '1',
      'X-Robots-Tag': 'all',
    },
  }
  assert.equal(markResponseUnavailable(response, 200, 12), true)
  assert.deepEqual(response, {
    statusCode: 503,
    statusMessage: 'Service Unavailable',
    headers: {
      'X-Robots-Tag': 'all',
      'Cache-Control': 'no-store',
      'Retry-After': '12',
    },
  })
  // An upstream 502 page also becomes a retryable 503.
  const upstream = { statusCode: 502 }
  assert.equal(markResponseUnavailable(upstream, 502, 5), true)
  assert.equal(upstream.statusCode, 503)
  // Authoritative answers stay: a missing film is still a 404.
  for (const status of [301, 404]) {
    const kept = { statusCode: status, headers: {} }
    assert.equal(markResponseUnavailable(kept, status, 5), false)
    assert.equal(kept.statusCode, status)
  }
})

test('optional failed calls keep the page status but keep it out of caches', () => {
  const event = fakeEvent()
  recordUpstreamFailure(event, 404, null, true)
  assert.equal(optionalUpstreamFailedForEvent(event), false)
  recordUpstreamFailure(event, 503, '9', true)
  recordUpstreamFailure(event, undefined, null, true)
  assert.equal(optionalUpstreamFailedForEvent(event), true)
  assert.equal(upstreamFailureForEvent(event), null)
  const response = {
    headers: { 'cache-control': 'max-age=60', 'X-Robots-Tag': 'all' },
  }
  finishUpstreamResponse(event, response, 200)
  assert.deepEqual(response, {
    headers: { 'X-Robots-Tag': 'all', 'Cache-Control': 'no-store' },
  })
})

test('a required failed call still answers 503 beside optional ones', () => {
  const event = fakeEvent()
  recordUpstreamFailure(event, 503, null, true)
  recordUpstreamFailure(event, 429, '7')
  const response = { statusCode: 200, headers: {} }
  finishUpstreamResponse(event, response, 200)
  assert.equal(response.statusCode, 503)
  assert.deepEqual(response.headers, {
    'Cache-Control': 'no-store',
    'Retry-After': '7',
  })
  // Renders without failed calls are left as they are.
  const untouched = { statusCode: 200, headers: { 'cache-control': 'x' } }
  finishUpstreamResponse(fakeEvent(), untouched, 200)
  assert.deepEqual(untouched, {
    statusCode: 200,
    headers: { 'cache-control': 'x' },
  })
})

test('the SSR API client records failed calls on the request event', async () => {
  const source = await readFile(
    new URL('../app/composables/useMesSeancesApi.ts', import.meta.url),
    'utf8',
  )
  assert.match(source, /async onResponseError\(\{ response \}\)/)
  assert.match(
    source,
    /recordUpstreamFailure\(\s*requestEvent,\s*response\.status,\s*response\.headers\.get\('retry-after'\),\s*options\.optionalUpstream,\s*\)/,
  )
  assert.match(source, /async onRequestError\(\)/)
  assert.match(
    source,
    /recordUpstreamFailure\(\s*requestEvent,\s*undefined,\s*null,\s*options\.optionalUpstream,\s*\)/,
  )
  const plugin = await readFile(
    new URL('../server/plugins/upstream-unavailable.ts', import.meta.url),
    'utf8',
  )
  assert.match(plugin, /hook\('render:response'/)
  assert.match(plugin, /finishUpstreamResponse\(/)
  // The IMAX guide is complete without its cinema list and film links.
  const guide = await readFile(
    new URL('../app/pages/articles/imax.vue', import.meta.url),
    'utf8',
  )
  assert.match(guide, /useMesSeancesApi\(\{ optionalUpstream: true \}\)/)
})

test('the bounded page cache evicts least recently used entries', () => {
  const driver = createBoundedMemoryDriver(20)
  driver.setItem('a', '12345')
  driver.setItem('b', '12345')
  driver.setItem('c', '12345')
  assert.equal(driver.size(), 18)
  assert.equal(driver.getItem('a'), '12345')
  driver.setItem('d', '12345')
  // "b" was the least recently used once "a" was read.
  assert.deepEqual(driver.getKeys().sort(), ['a', 'c', 'd'])
  assert.equal(driver.getItem('b'), null)
  driver.setItem('a', '1')
  assert.equal(driver.size(), 14)
  driver.setItem('huge', 'x'.repeat(30))
  assert.equal(driver.hasItem('huge'), false)
  driver.clear('c')
  assert.deepEqual(driver.getKeys().sort(), ['a', 'd'])
  driver.removeItem('a')
  driver.dispose()
  assert.equal(driver.size(), 0)
  assert.ok(PAGE_CACHE_MAX_CHARS <= 128 * 1024 * 1024)
})

test('production caches only public pages that render without visitor data', async () => {
  assert.equal(PUBLIC_PAGE_CACHE_SECONDS, 300)
  for (const route of publicPageCacheRoutes) {
    const path = route.replace('/**', '/x')
    assert.equal(isAccountPrivatePath(path), false, route)
    assert.doesNotMatch(path, /^\/(?:admin|api|compte|connexion)/)
  }
  const config = await readFile(
    new URL('../nuxt.config.ts', import.meta.url),
    'utf8',
  )
  assert.match(
    config,
    /\$production: \{\s*routeRules: Object\.fromEntries\(\s*publicPageCacheRoutes\.map/,
  )
  // JavaScript and CSS ship precompressed: the proxy left text/javascript raw.
  assert.match(config, /compressPublicAssets: \{ gzip: true, brotli: true \}/)
  const plugin = await readFile(
    new URL('../server/plugins/public-page-cache.ts', import.meta.url),
    'utf8',
  )
  // Browsers keep revalidating HTML: no 304 with max-age, no-cache sent.
  // Build-versioned payloads keep their validators, checked first.
  assert.match(
    plugin,
    /if \(isBuildVersionedPayload\(getRequestURL\(event\)\)\) return\s*\/\/[^\n]*\n\s*\/\/[^\n]*\n\s*delete event\.node\.req\.headers\['if-none-match'\]/,
  )
  assert.match(
    plugin,
    /getResponseStatus\(event\) >= 500 \? 'no-store' : 'no-cache'/,
  )
})

test('film URLs that differ only by cinema selection share one render', () => {
  assert.deepEqual(
    splitBrowserQuery(
      '/film/film-1442?shared_theaters=ugc-25%2Ccgr-3&date=2026-12-24',
    ),
    {
      url: '/film/film-1442?date=2026-12-24',
      browserQuery: 'shared_theaters=ugc-25%2Ccgr-3',
    },
  )
  assert.equal(
    splitBrowserQuery('/film/film-1442?shared_theaters=ugc-25')?.url,
    '/film/film-1442',
  )
  assert.equal(
    splitBrowserQuery(
      '/film/film-1442/_payload.json?shared_theaters=ugc-25&_b=be880617',
    )?.url,
    '/film/film-1442/_payload.json?_b=be880617',
  )
  // The server reads every other parameter, and other pages read this one.
  for (const url of [
    '/film/film-1442',
    '/film/film-1442?date=2026-12-24&language=VF',
    '/film/film-1442?my_shared_theaters=1',
    '/recherche?shared_theaters=ugc-25',
    '/films?shared_theaters=ugc-25',
    '/api/film/x?shared_theaters=ugc-25',
  ])
    assert.equal(splitBrowserQuery(url), null, url)
})

test('the day of a cinema only splits the renders of its programme', () => {
  for (const [url, shared] of [
    ['/cinema/le-rex?date=2026-12-24&view=films', '/cinema/le-rex?view=films'],
    [
      '/cinema/le-rex?view=activity&date=2026-12-24',
      '/cinema/le-rex?view=activity',
    ],
    [
      '/cinema/le-rex/_payload.json?date=2026-12-24&view=films&_b=be880617',
      '/cinema/le-rex/_payload.json?view=films&_b=be880617',
    ],
  ] as const)
    assert.deepEqual(splitBrowserQuery(url), {
      url: shared,
      browserQuery: 'date=2026-12-24',
    })
  // The programme shows the day; an unknown or repeated view is the programme.
  for (const url of [
    '/cinema/le-rex?date=2026-12-24',
    '/cinema/le-rex?view=films',
    '/cinema/le-rex?date=2026-12-24&view=autre',
    '/cinema/le-rex?date=2026-12-24&view=films&view=activity',
    '/cinema/le-rex?date=2026-12-24&shared_theaters=ugc-25',
    '/ville/lille?date=2026-12-24&view=films',
  ])
    assert.equal(splitBrowserQuery(url), null, url)
})

test('a merged film redirect keeps the cinema selection', () => {
  const selection = 'shared_theaters=ugc-25'
  assert.equal(
    withBrowserQuery('/film/film-1', selection),
    '/film/film-1?shared_theaters=ugc-25',
  )
  assert.equal(
    withBrowserQuery('/film/film-1?date=2026-12-24#schedule', selection),
    '/film/film-1?date=2026-12-24&shared_theaters=ugc-25#schedule',
  )
})

test('only build-versioned route payloads may answer 304', () => {
  const site = 'https://messeances.fr'
  for (const path of [
    '/_payload.json?_b=be880617',
    '/films/_payload.json?_b=be880617&page=2',
    '/film/film-1442/_payload.json?date=2026-12-06&_b=be880617',
  ])
    assert.equal(isBuildVersionedPayload(new URL(path, site)), true, path)
  for (const path of [
    '/',
    '/films?_b=be880617',
    '/_payload.json',
    '/film/film-1442/_payload.json?date=2026-12-06',
    '/_payload.json.bak?_b=be880617',
  ])
    assert.equal(isBuildVersionedPayload(new URL(path, site)), false, path)
})

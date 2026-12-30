// Owned, offline Nuxt fixture. No deployment dotenv, provider, database or real auth.
// Serves the shared production fixture build; one instance per Playwright worker.
import { createServer, request as httpRequest } from 'node:http'
import { pathToFileURL } from 'node:url'
import {
  acquireBuildLock,
  buildFixtureInChild,
  fixtureServerEntry,
  releaseBuildLock,
  reusableBuild,
} from './playwright-build.mjs'
import {
  accountActivityItem,
  scrollActivityPage,
  date,
  cinemaDiscovery,
  cityDetail,
  cityProgramme,
  discoveryMovies,
  movieSchedule,
  publicCities,
  sitemapData,
  generatedAt,
  historyStatistics,
  movie,
  publicActivityPage,
  releaseCatalog,
  screeningCatalog,
  secondTheater,
  showtimes,
  slotResults,
  theater,
  veoTheaters,
  veoShowtimes,
  cineodeTheaters,
  cineodeShowtimes,
  cineodeMovieSchedule,
  cinemovidaTheaters,
  cinemovidaShowtimes,
  cinemovidaMovieSchedule,
  ocineTheaters,
  ocineShowtimes,
  ocineMovieSchedule,
  syntheticWatchlist,
  syntheticWatched,
  watchedCatalog,
  watchedMovies,
  watchedVenues,
  watchedShowtimes,
  scrollInventory,
  locatedDirectoryTheaters,
  publicApiDocument,
} from '../e2e/data.mjs'

// 0 selects an ephemeral port, reported on the PLAYWRIGHT_READY line.
const port = Number(process.env.PLAYWRIGHT_PORT ?? 13400)
if (!Number.isInteger(port) || (port !== 0 && (port < 1024 || port > 65535)))
  throw new Error('Invalid PLAYWRIGHT_PORT')
let origin = `http://127.0.0.1:${port}`
const unexpected = []
// Responses a scenario holds until the test observes its loading state.
const held = []
function releaseHeld() {
  for (const send of held.splice(0)) send()
}
// Transport latency for scroll-restoration scenarios whose SSR and client
// requests must arrive after navigation; they cannot wait for a test release.
const transportDelayMs = 700
function delay(response, send) {
  setTimeout(() => {
    if (!response.destroyed) send()
  }, transportDelayMs)
}
function hold(response, send) {
  held.push(() => {
    if (!response.destroyed) send()
  })
}
let scenario = {
  enabled: false,
  state: 'anonymous',
  username: 'fixture_alice',
  feed: 'populated',
}
// Followed cinemas are the selected ones whose activity is not hidden.
let follows = {
  username: scenario.username,
  revision: '0',
  theater_ids: [],
  hidden_theater_ids: [],
}
let followPosts = 0
let selectionPosts = 0
let followGets = 0
let activityGets = 0
let activityNotificationGets = 0
const activityVisits = new Map()
const activityPreferences = new Map()
const activityReads = new Map()

function activityReading() {
  return {
    username: scenario.username,
    manual_reading: activityPreferences.get(scenario.username) ?? false,
    last_read_event_id:
      activityVisits.get(`${scenario.username}/followed`) || '0',
  }
}
// Public cinema pages expose 20x IDs for both cinemas; only 102 is the second's.
function activityTheater(eventID) {
  return eventID === '102' ? secondTheater.id : theater.id
}
function activityConsulted(eventID) {
  const followed = BigInt(activityReading().last_read_event_id)
  const own = BigInt(
    activityVisits.get(
      `${scenario.username}/theater:${activityTheater(eventID)}`,
    ) || '0',
  )
  return (
    activityReads.get(`${scenario.username}/${eventID}`) ??
    BigInt(eventID) <= (own > followed ? own : followed)
  )
}
let selected = {
  username: scenario.username,
  revision: '1',
  theater_ids: [secondTheater.id],
}
let watchlist = syntheticWatchlist(scenario.username)
let watched = syntheticWatched(scenario.username)
let watchedGets = 0
let watchlistGets = 0
let watchedPosts = 0
let watchedPreferencePosts = 0
const publicQueries = []
const timelineQueries = []
const screeningQueries = []
const upcomingQueries = []
function syntheticSession() {
  return {
    enabled: scenario.enabled,
    state: scenario.state,
    account:
      scenario.state === 'anonymous'
        ? null
        : {
            username:
              scenario.state === 'pending_username' ? null : scenario.username,
            email: `${scenario.username}@example.test`,
            has_password: true,
            google_linked: false,
          },
  }
}
function activityPage(cursor) {
  const ids = new Set(follows.theater_ids)
  const items = [
    accountActivityItem(103),
    accountActivityItem(102, secondTheater),
    accountActivityItem(101),
  ].filter((item) => ids.has(item.theater.id))
  const visible = scenario.feed === 'populated' ? items : []
  const page = {
    username: scenario.username,
    reading: activityReading(),
    follows_revision: follows.revision,
    followed_theater_count: ids.size,
    selected_theater_count: ids.size + follows.hidden_theater_ids.length,
    generated_at: generatedAt,
    timezone: 'Europe/Paris',
    coverage: {
      initialized_theater_count:
        scenario.feed === 'initializing' ? 0 : ids.size,
      completeness:
        ids.size && scenario.feed !== 'initializing' ? 'partial' : 'unknown',
      bootstrap: 'baseline',
      return_minimum_break_days: 28,
    },
    // Deliberate repeated boundary event proves append deduplication.
    items: cursor ? visible.slice(1) : visible.slice(0, 2),
    limit: 20,
    next_cursor:
      !cursor && visible.length > 2 ? `fixture-${follows.revision}` : null,
  }
  if (scenario.feed === 'scroll')
    Object.assign(page, scrollActivityPage(cursor))
  page.items = page.items.map((item) => ({
    ...item,
    consulted: activityConsulted(item.event_id),
  }))
  return page
}
function json(response, body, status = 200) {
  response.writeHead(status, {
    'Content-Type': 'application/json',
    'Cache-Control': 'no-store',
  })
  response.end(JSON.stringify(body, markShowtime))
}
// Opt-in: every showtime of the inventory precedes its film's French release
// or carries the given session labels.
function markShowtime(_key, value) {
  // Sessions of a city programme have a day instead of their film.
  if (!value?.start_time || !(value.movie || value.date)) return value
  const marks = {}
  if (scenario.advanceScreenings) marks.advance_screening = true
  if (scenario.sessionLabels) marks.labels = scenario.sessionLabels
  return { ...value, ...marks }
}
const mock = createServer((request, response) => {
  const url = new URL(request.url, origin)
  const path = url.pathname
  if (
    request.method === 'POST' &&
    path === '/api/v1/account/watchlist/next-screenings'
  ) {
    request.resume()
    return json(response, { username: scenario.username, items: [] })
  }
  if (
    request.method === 'POST' &&
    path === '/api/v1/theaters/activity-preview'
  ) {
    let body = ''
    request.on('data', (chunk) => {
      body += chunk
    })
    request.on('end', () => {
      const ids = JSON.parse(body)
      const items = ids.includes(theater.id)
        ? publicActivityPage(
            null,
            theater,
            scenario.publicFeed || 'populated',
          ).items.map((item) => ({ ...item, theater }))
        : []
      json(response, items)
    })
    return
  }
  if (
    request.method === 'POST' &&
    [
      '/api/v1/account/activity/visit',
      '/api/v1/account/activity/reading',
      '/api/v1/account/activity/read',
      '/api/v1/account/activity/read-all',
    ].includes(path)
  ) {
    let body = ''
    request.on('data', (chunk) => {
      body += chunk
    })
    request.on('end', () => {
      const input = JSON.parse(body)
      if (
        scenario.state !== 'complete' ||
        input.expected_username !== scenario.username
      )
        return json(
          response,
          { error: { code: 'authentication_required' } },
          401,
        )
      if (path.endsWith('/reading')) {
        activityPreferences.set(
          scenario.username,
          input.manual_reading === 'true',
        )
        return json(response, activityReading())
      }
      if (path.endsWith('/read')) {
        activityReads.set(
          `${scenario.username}/${input.event_id}`,
          input.consulted === 'true',
        )
        return json(response, {
          username: scenario.username,
          event_id: input.event_id,
          consulted: input.consulted === 'true',
        })
      }
      const scope = path.endsWith('/read-all') ? 'followed' : input.scope
      const key = `${scenario.username}/${scope}`
      const own = activityVisits.get(key) || '0'
      let previous = own
      const theaterID = scope.startsWith('theater:')
        ? scope.slice('theater:'.length)
        : ''
      // A followed cinema's page shares the followed feed's reading state.
      const shared = !!theaterID && follows.theater_ids.includes(theaterID)
      const feed = activityReading().last_read_event_id
      if (shared && BigInt(feed) > BigInt(previous)) previous = feed
      const theaters = {}
      if (scope === 'followed')
        for (const id of follows.theater_ids) {
          const visit = activityVisits.get(`${scenario.username}/theater:${id}`)
          if (visit && BigInt(visit) > BigInt(own)) theaters[id] = visit
        }
      if (
        (scope !== 'followed' && !shared) ||
        !activityReading().manual_reading ||
        path.endsWith('/read-all')
      ) {
        if (BigInt(input.last_event_id) > BigInt(own))
          activityVisits.set(key, input.last_event_id)
        if (scope === 'followed' || shared) {
          const prefix = `${scenario.username}/`
          for (const readKey of activityReads.keys()) {
            const eventID = readKey.slice(prefix.length)
            if (
              readKey.startsWith(prefix) &&
              BigInt(eventID) <= BigInt(input.last_event_id) &&
              (!shared || activityTheater(eventID) === theaterID)
            )
              activityReads.delete(readKey)
          }
        }
      }
      const visit = {
        username: scenario.username,
        scope,
        previous_last_event_id: previous,
      }
      if (Object.keys(theaters).length)
        visit.previous_theater_last_event_ids = theaters
      json(response, visit)
    })
    return
  }
  if (request.method === 'GET') {
    if (path === '/api/v1/account/activity/reading')
      return json(response, {
        reading: activityReading(),
        items: url.searchParams.getAll('event_id').map((event_id) => ({
          username: scenario.username,
          event_id,
          consulted: activityConsulted(event_id),
        })),
      })
    if (
      (scenario.cinemovida || scenario.ocine) &&
      path === '/api/v1/search/slot'
    ) {
      const requested = url.searchParams.get('theaters')?.split(',') || []
      return json(
        response,
        (scenario.ocine ? ocineTheaters : cinemovidaTheaters)
          .filter((venue) => requested.includes(venue.id))
          .flatMap((venue) =>
            (scenario.ocine ? ocineShowtimes : cinemovidaShowtimes)(
              venue,
              url.searchParams.get('date') || date,
            ).showtimes.map((showtime) => ({
              theater: venue,
              showtime,
              poster_url: null,
              backdrop_url: null,
              effective_start_time: showtime.start_time,
              effective_end_time: showtime.end_time,
              buffer_ads_minutes: 15,
              slack_before_minutes: 0,
              slack_after_minutes: 0,
            })),
          ),
      )
    }
    if (
      path.startsWith('/api/v1/') &&
      !/\/account\/|\/auth\/|\/admin\//.test(path)
    )
      publicQueries.push({ path, query: Object.fromEntries(url.searchParams) })
    // Opt-in server answer for search scenarios that cannot use a browser route.
    if (scenario.slotSearch && path === '/api/v1/search/slot')
      return json(response, slotResults())
    if (path === '/api/v1/account/watched') {
      watchedGets++
      if (scenario.watchedRead === 'error')
        return json(response, { error: { code: 'watched_unavailable' } }, 503)
      return json(response, watched)
    }
    if (scenario.watchedCatalog) {
      if (path === '/api/v1/theaters') return json(response, watchedVenues)
      if (path === '/api/v1/search/slot')
        return json(response, watchedShowtimes(url.searchParams))
      if (path === '/api/v1/timeline') {
        timelineQueries.push(Object.fromEntries(url.searchParams))
        return json(response, watchedShowtimes(url.searchParams, true))
      }
      if (
        path === '/api/v1/movies' &&
        url.searchParams.get('screening_summary') !== 'true'
      )
        return json(
          response,
          watchedCatalog(url.searchParams, scenario.watchedCatalogSize),
        )
    }
    if (scenario.scrollRoute) {
      const mode = scenario.scrollRoute
      const inventory = scrollInventory(url.searchParams, mode)
      if (path === '/api/v1/theaters')
        return json(response, scrollInventory(url.searchParams).venues)
      let value
      if (path === '/api/v1/timeline') value = inventory.timeline
      if (path === '/api/v1/search/slot') value = inventory.slots
      if (path === `/api/v1/movies/${movie.slug}/showtimes`)
        value = inventory.film
      if (path === '/api/v1/statistics/history') {
        value = historyStatistics(
          url.searchParams,
          scenario.statisticsCollection,
        )
        if (mode === 'empty') {
          value.totals = { showtimes: 0, movies: 0, theaters: 0, cities: 0 }
          value.daily_showtimes = []
          value.chains = []
          value.local = { cities: [], theaters: [] }
        } else if (mode === 'short') {
          value.local = {
            cities: value.local.cities.slice(0, 1),
            theaters: value.local.theaters.slice(0, 1),
          }
          value.chains = value.chains.slice(0, 1)
        }
      }
      if (value)
        return delay(response, () =>
          json(
            response,
            mode === 'error'
              ? { error: { code: 'schedule_unavailable' } }
              : value,
            mode === 'error' ? 503 : 200,
          ),
        )
    }
    if (path === '/api/v1/statistics/history') {
      const periods = url.searchParams.getAll('period')
      if (
        periods.length !== 1 ||
        !['next7', 'next30', 'week', 'all'].includes(periods[0]) ||
        url.searchParams.has('date') ||
        url.searchParams.has('date_to')
      ) {
        unexpected.push('Invalid history preset request')
        return json(response, { error: { code: 'invalid_query' } }, 400)
      }
      if (scenario.statisticsState === 'unavailable')
        return json(response, { error: { code: 'history_unavailable' } }, 503)
      const value = historyStatistics(
        url.searchParams,
        scenario.statisticsCollection,
      )
      if (scenario.statisticsState === 'empty') {
        value.totals = { showtimes: 0, movies: 0, theaters: 0, cities: 0 }
        value.daily_showtimes = value.daily_showtimes.map((row) => ({
          ...row,
          showtime_count: 0,
        }))
        value.chains = []
        value.local = { cities: [], theaters: [] }
      }
      return json(response, value)
    }
    if (path === '/api/v1/auth/session')
      return json(response, syntheticSession())
    if (path === '/api/v1/account/activity/notification') {
      activityNotificationGets++
      if (scenario.state !== 'complete')
        return json(
          response,
          { error: { code: 'authentication_required' } },
          401,
        )
      if (scenario.feed === 'error')
        return json(response, { error: { code: 'accounts_unavailable' } }, 503)
      return json(response, {
        username: scenario.username,
        follows_revision: follows.revision,
        has_new_activity: [
          ...activityPage().items,
          ...activityPage(`fixture-${follows.revision}`).items,
        ].some((item) => !item.consulted),
      })
    }
    // The header bell polls the private inbox status for signed-in accounts.
    if (path === '/api/v1/account/notifications/status') {
      if (scenario.state !== 'complete')
        return json(
          response,
          { error: { code: 'authentication_required' } },
          401,
        )
      return json(response, {
        username: scenario.username,
        unread_count: 0,
        latest_id: '0',
      })
    }
    // Complete accounts load their (empty) personal planning on the home page
    // and in showtime details.
    if (path === '/api/v1/account/planning') {
      if (scenario.state !== 'complete')
        return json(
          response,
          { error: { code: 'authentication_required' } },
          401,
        )
      return json(response, {
        username: scenario.username,
        items: [],
        blocks: [],
        max_items: 1000,
        max_blocks: 50,
        default_view: 'semaine',
      })
    }
    // Complete accounts load which session types they hide or reduce (the
    // defaults here) on every page that lists films or sessions.
    if (path === '/api/v1/account/display-preferences') {
      if (scenario.state !== 'complete')
        return json(
          response,
          { error: { code: 'authentication_required' } },
          401,
        )
      return json(response, {
        username: scenario.username,
        hidden_non_film_categories: [],
        reduced_non_film_categories: ['activity'],
      })
    }
    // Complete accounts load how much each rating counts on every film page.
    if (path === '/api/v1/account/rating-weights') {
      if (scenario.state !== 'complete')
        return json(
          response,
          { error: { code: 'authentication_required' } },
          401,
        )
      return json(response, {
        username: scenario.username,
        ignored: [],
        half: [],
        double: [],
      })
    }
    // No film has ratings unless a test gives some.
    if (/^\/api\/v1\/movies\/[^/]+\/ratings$/.test(path))
      return json(response, { ratings: [] })
    if (path === '/api/v1/ratings/averages')
      return json(response, { movies: {} })
    if (path === '/api/v1/ratings/examples')
      return json(response, { movies: [] })
    if (path === '/api/v1/account/theater-follows') {
      followGets++
      return json(response, follows)
    }
    if (path === '/api/v1/account/activity') {
      activityGets++
      if (scenario.feed === 'error')
        return json(
          response,
          { error: { code: 'accounts_unavailable', message: 'Indisponible' } },
          503,
        )
      const cursor = url.searchParams.get('cursor')
      if (
        cursor &&
        cursor !== `fixture-${follows.revision}` &&
        !(scenario.feed === 'scroll' && /^scroll-(20|40)$/.test(cursor))
      )
        return json(
          response,
          {
            error: {
              code: 'theater_follows_changed',
              message: 'Suivis modifiés',
            },
          },
          409,
        )
      return json(response, activityPage(cursor))
    }
    if (path === '/api/v1/account/theaters') {
      if (scenario.selectionError)
        return json(response, { error: { code: 'accounts_unavailable' } }, 503)
      return json(response, selected)
    }
    if (path === '/api/v1/account/watchlist') {
      watchlistGets++
      return json(response, watchlist)
    }
    if (path === '/api/v1/admin/session')
      return json(response, { authenticated: false })
    if (path === '/api/v1/theaters' && scenario.imaxGuideOffline)
      return json(response, { error: { code: 'schedule_unavailable' } }, 503)
    if (path === '/api/v1/theaters' && scenario.historicalTechnologies)
      return json(response, [
        {
          ...theater,
          available_formats: ['2D'],
          technologies: ['IMAX', 'ICE'],
        },
      ])
    if (path === '/api/v1/theaters' && scenario.locatedDirectory)
      return json(response, locatedDirectoryTheaters)
    if (path === '/api/v1/theaters' && scenario.directoryTechnologies)
      return json(response, [
        {
          ...theater,
          available_formats: scenario.directoryTechnologyGallery
            ? [
                '3D',
                'IMAX',
                'DOLBY',
                'SCREENX',
                'LASER_ULTRA',
                '4DX',
                'ICE',
                'INFINITY_VISION',
              ]
            : ['2D', 'IMAX', '3D'],
        },
        { ...secondTheater, provider: 'cgr', available_formats: ['2D', 'ICE'] },
        {
          ...theater,
          id: 'fixture-plain',
          slug: 'cinema-plain',
          name: 'Cinéma Standard',
          available_formats: [],
        },
        ...(scenario.directoryLongList
          ? [
              'cineville',
              'cinewest',
              'grandecran',
              'kinepolis',
              'majestic',
              'megarama',
              'mk2',
              'noecinemas',
              'ocine',
              'pathe',
              'veo',
              'cineode',
              'cinemovida',
            ].map((provider) => ({
              ...theater,
              provider,
              id: `fixture-${provider}`,
              slug: `cinema-${provider}`,
              available_formats: [],
            }))
          : []),
      ])
    if (path === '/api/v1/theaters')
      return json(response, [
        theater,
        secondTheater,
        ...(scenario.veo ? veoTheaters : []),
        ...(scenario.cineode ? cineodeTheaters : []),
        ...(scenario.cinemovida ? cinemovidaTheaters : []),
        ...(scenario.ocine ? ocineTheaters : []),
        ...(scenario.allChains
          ? [
              'cgr',
              'cineville',
              'cinewest',
              'grandecran',
              'kinepolis',
              'megarama',
              'mk2',
              'noecinemas',
              'pathe',
            ].map((provider) => ({
              ...theater,
              provider,
              id: `fixture-${provider}`,
              slug: `cinema-${provider}`,
            }))
          : []),
      ])
    if (path === '/api/v1/cities')
      return json(response, {
        generated_at: generatedAt,
        items: publicCities,
      })
    if (path === '/api/v1/sitemap-data') return json(response, sitemapData())
    if (path === '/api/v1/openapi.json')
      return json(response, publicApiDocument)
    const programmeRoute = /^\/api\/v1\/cities\/([^/]+)\/programme$/.exec(path)
    if (programmeRoute) {
      if (scenario.discovery === 'error')
        return json(response, { error: { code: 'schedule_unavailable' } }, 503)
      const films = scenario.watchedCatalog
        ? watchedMovies
        : scenario.scrollCatalog
          ? Array.from({ length: 72 }, (_, index) => ({
              ...movie,
              // The last film of the second page has a page of its own.
              slug: index === 71 ? movie.slug : `scroll-film-${index}`,
              title: `Film de défilement ${index + 1}`,
            }))
          : null
      const programme = cityProgramme(
        decodeURIComponent(programmeRoute[1]),
        url.searchParams,
        {
          mode: scenario.discovery,
          films,
          advance: scenario.advanceScreenings === true,
          weekMovies: scenario.cityWeekMovies,
          compact: scenario.cityCompact,
        },
      )
      const send = () =>
        json(
          response,
          programme ?? { error: { code: 'not_found' } },
          programme ? 200 : 404,
        )
      return scenario.scrollCatalog ? delay(response, send) : send()
    }
    const cityRoute = /^\/api\/v1\/cities\/([^/]+)$/.exec(path)
    if (cityRoute) {
      const detail = cityDetail(
        decodeURIComponent(cityRoute[1]),
        scenario.discovery,
      )
      if (scenario.discovery === 'error')
        return json(response, { error: { code: 'schedule_unavailable' } }, 503)
      return json(
        response,
        detail ?? { error: { code: 'not_found' } },
        detail ? 200 : 404,
      )
    }
    const filmRoute = /^\/api\/v1\/movies\/([^/]+)\/showtimes$/.exec(path)
    if (filmRoute) {
      if (scenario.ocine) {
        const detail = ocineMovieSchedule(
          decodeURIComponent(filmRoute[1]),
          url.searchParams,
        )
        if (detail) return json(response, detail)
      }
      if (scenario.cinemovida) {
        const detail = cinemovidaMovieSchedule(
          decodeURIComponent(filmRoute[1]),
          url.searchParams,
        )
        if (detail) return json(response, detail)
      }
      if (scenario.cineode) {
        const detail = cineodeMovieSchedule(
          decodeURIComponent(filmRoute[1]),
          url.searchParams,
        )
        if (detail) return json(response, detail)
      }
      if (scenario.discovery === 'error')
        return json(response, { error: { code: 'schedule_unavailable' } }, 503)
      const detail = movieSchedule(
        scenario.canonicalAlias && filmRoute[1] === 'watched-alias'
          ? movie.slug
          : decodeURIComponent(filmRoute[1]),
        url.searchParams,
        scenario.discovery,
      )
      return json(
        response,
        detail ?? { error: { code: 'not_found' } },
        detail ? 200 : 404,
      )
    }
    if (
      path === `/api/v1/theaters/${theater.slug}/activity` ||
      path === `/api/v1/theaters/${secondTheater.slug}/activity`
    ) {
      if (scenario.publicFeed === 'error')
        return json(response, { error: { code: 'history_unavailable' } }, 503)
      return json(
        response,
        publicActivityPage(
          url.searchParams.get('cursor'),
          path.includes(secondTheater.slug) ? secondTheater : theater,
          scenario.publicFeed || 'populated',
        ),
      )
    }
    const cinemaRoute = /^\/api\/v1\/theaters\/([^/]+)\/showtimes$/.exec(path)
    if (cinemaRoute && cinemaRoute[1] !== 'missing') {
      const ocineVenue =
        scenario.ocine &&
        ocineTheaters.find((item) => item.slug === cinemaRoute[1])
      if (ocineVenue)
        return json(
          response,
          ocineShowtimes(ocineVenue, url.searchParams.get('date') || date),
        )
      const cinemovidaVenue =
        scenario.cinemovida &&
        cinemovidaTheaters.find((item) => item.slug === cinemaRoute[1])
      if (cinemovidaVenue)
        return json(
          response,
          cinemovidaShowtimes(
            cinemovidaVenue,
            url.searchParams.get('date') || date,
          ),
        )
      const cineodeVenue =
        scenario.cineode &&
        cineodeTheaters.find((item) => item.slug === cinemaRoute[1])
      if (cineodeVenue)
        return json(
          response,
          cineodeShowtimes(cineodeVenue, url.searchParams.get('date') || date),
        )
      const veoVenue =
        scenario.veo && veoTheaters.find((item) => item.slug === cinemaRoute[1])
      if (veoVenue)
        return json(
          response,
          veoShowtimes(veoVenue, url.searchParams.get('date') || date),
        )
      const venue = publicCities
        .flatMap((city) => city.theaters)
        .find((item) => item.slug === decodeURIComponent(cinemaRoute[1]))
      if (!venue) return json(response, { error: { code: 'not_found' } }, 404)
      if (scenario.discovery === 'error')
        return json(response, { error: { code: 'schedule_unavailable' } }, 503)
      const detail = {
        ...showtimes(url.searchParams.get('date') || date),
        theater: venue,
        discovery: cinemaDiscovery(scenario.discovery, venue),
      }
      if (scenario.historicalTechnologies) {
        detail.available_formats = ['2D']
        detail.technologies = ['IMAX', 'ICE']
      }
      return json(response, detail)
    }
    if (path === '/api/v1/theaters/missing/showtimes')
      return json(
        response,
        { error: { code: 'not_found', message: 'Cinéma introuvable' } },
        404,
      )
    if (path === '/api/v1/movies/upcoming') {
      upcomingQueries.push(Object.fromEntries(url.searchParams))
      const mode = scenario.upcoming || 'populated'
      if (mode === 'error' || mode === 'generic-error')
        return json(
          response,
          {
            error: {
              code:
                mode === 'error'
                  ? 'upcoming_unavailable'
                  : 'schedule_unavailable',
            },
          },
          503,
        )
      const value = releaseCatalog(url.searchParams, mode)
      if (mode === 'hold') return hold(response, () => json(response, value))
      if (mode === 'slow') return delay(response, () => json(response, value))
      return json(response, value)
    }
    if (
      path === '/api/v1/movies' &&
      url.searchParams.get('screening_summary') === 'true'
    ) {
      screeningQueries.push(Object.fromEntries(url.searchParams))
      const mode = scenario.screenings
      if (mode === 'error')
        return json(response, { error: { code: 'schedule_unavailable' } }, 503)
      const value = screeningCatalog(url.searchParams)
      if (mode === 'partial') delete value.items[0]?.next_7_days_showtime_count
      // Held until POST /__playwright/release, only for a loading-state scenario.
      if (mode === 'hold') return hold(response, () => json(response, value))
      return json(response, value)
    }
    if (path === '/api/v1/movies' && scenario.scrollCatalog) {
      const mode = scenario.scrollCatalog
      const items = Array.from(
        { length: mode === 'short' ? 1 : 24 },
        (_, index) => ({
          ...movie,
          slug:
            index === 23 || mode === 'short'
              ? movie.slug
              : `scroll-film-${index}`,
          title: `Film de défilement ${index + 1}`,
        }),
      )
      const value = {
        items,
        available_genres: [],
        page: Number(url.searchParams.get('page') || 1),
        page_size: 24,
        total: 72,
        generated_at: generatedAt,
        catalog_revision: 'scroll-fixture',
      }
      return delay(response, () =>
        json(
          response,
          mode === 'error'
            ? { error: { code: 'schedule_unavailable' } }
            : value,
          mode === 'error' ? 503 : 200,
        ),
      )
    }
    if (path === '/api/v1/movies' && scenario.imaxGuideMovies)
      return json(response, {
        items: [
          {
            ...movie,
            slug: 'guide-odyssey',
            title: 'L’Odyssée',
            tmdb_id: 1368337,
          },
          {
            ...movie,
            slug: 'guide-dune-2',
            title: 'Dune : Deuxième Partie',
            tmdb_id: 693134,
          },
          {
            ...movie,
            slug: 'guide-hail-mary',
            title: 'Projet Dernière Chance',
            tmdb_id: 687163,
          },
          { ...movie, slug: 'guide-avatar', title: 'Avatar', tmdb_id: 19995 },
        ],
        available_genres: [],
        page: 1,
        page_size: 100,
        total: 4,
        generated_at: generatedAt,
        catalog_revision: 'imax-guide-films',
      })
    if (path === '/api/v1/movies')
      return json(response, {
        items: scenario.discovery ? discoveryMovies : [movie],
        available_genres: [],
        page: 1,
        page_size: 100,
        total: scenario.discovery ? discoveryMovies.length : 1,
        generated_at: generatedAt,
        catalog_revision: 'fixture-1',
      })
  }
  if (
    request.method === 'POST' &&
    ['/api/v1/account/watched', '/api/v1/account/watched/preferences'].includes(
      path,
    )
  ) {
    let body = ''
    request.on('data', (chunk) => {
      body += chunk
    })
    request.on('end', () => {
      const input = JSON.parse(body)
      const preferences = path.endsWith('/preferences')
      if (preferences) watchedPreferencePosts++
      else watchedPosts++
      if (input.expected_username !== watched.username)
        return json(
          response,
          { error: { code: 'authentication_required' } },
          401,
        )
      if (scenario.watchedWrite === 'watched-conflict') {
        watched.revision = String(BigInt(watched.revision) + 1n)
        scenario.watchedWrite = ''
        return json(response, { error: { code: 'watched_changed' } }, 409)
      }
      if (scenario.watchedWrite === 'watchlist-conflict') {
        watchlist.revision = String(BigInt(watchlist.revision) + 1n)
        scenario.watchedWrite = ''
        return json(response, { error: { code: 'watchlist_changed' } }, 409)
      }
      if (input.expected_revision !== watched.revision)
        return json(response, { error: { code: 'watched_changed' } }, 409)
      let saved = null
      if (preferences) {
        const next = { ...input }
        delete next.expected_username
        delete next.expected_revision
        next.auto_remove_watchlist = input.auto_remove_watchlist === 'true'
        watched.preferences = next
        watched.revision = String(BigInt(watched.revision) + 1n)
      } else {
        const remove =
          input.watched === 'true' && watched.preferences.auto_remove_watchlist
        if (!/^(0|[1-9]\d*)$/.test(input.expected_watchlist_revision || ''))
          return json(response, { error: { code: 'invalid_request' } }, 400)
        if (remove && input.expected_watchlist_revision !== watchlist.revision)
          return json(response, { error: { code: 'watchlist_changed' } }, 409)
        const existing = watched.items.some(
          (item) => item.slug === input.movie_slug,
        )
        if ((input.watched === 'true') !== existing) {
          watched.items = watched.items.filter(
            (item) => item.slug !== input.movie_slug,
          )
          if (input.watched === 'true')
            watched.items.unshift({
              ...(watchedMovies.find(
                (item) => item.slug === input.movie_slug,
              ) ?? { ...movie, slug: input.movie_slug }),
              watched_at: generatedAt,
            })
          watched.revision = String(BigInt(watched.revision) + 1n)
          if (
            remove &&
            watchlist.items.some((item) => item.slug === input.movie_slug)
          ) {
            watchlist.items = watchlist.items.filter(
              (item) => item.slug !== input.movie_slug,
            )
            watchlist.revision = String(BigInt(watchlist.revision) + 1n)
          }
        }
        if (remove) saved = watchlist
      }
      if (scenario.watchedWrite === 'commit-error') {
        scenario.watchedWrite = ''
        return json(response, { error: { code: 'watched_unavailable' } }, 503)
      }
      return json(
        response,
        preferences ? watched : { watched, watchlist: saved },
      )
    })
    return
  }
  if (
    request.method === 'POST' &&
    [
      '/api/v1/account/watchlist',
      '/api/v1/account/watchlist/preferences',
      '/api/v1/account/watchlist/search',
    ].includes(path)
  ) {
    let body = ''
    request.on('data', (chunk) => {
      body += chunk
    })
    request.on('end', () => {
      const input = JSON.parse(body)
      if (path.endsWith('/search'))
        return json(response, {
          username: scenario.username,
          catalog: [movie],
          external: [
            {
              tmdb_id: '42',
              title: 'Autre film recherché',
              release_date: date,
            },
          ],
          external_status: 'ready',
          catalog_has_more: false,
        })
      if (path.endsWith('/preferences')) {
        watchlist.view_mode = input.view_mode
        watchlist.filter_tag_id = input.filter_tag_id || null
      } else {
        watchlist.items = watchlist.items.filter(
          (item) => item.slug !== input.movie_slug,
        )
        if (input.saved === 'true')
          watchlist.items.unshift({
            ...movie,
            slug: input.movie_slug,
            added_at: generatedAt,
            tag_ids: [],
          })
      }
      watchlist.revision = String(BigInt(watchlist.revision) + 1n)
      json(response, watchlist)
    })
    return
  }
  if (request.method === 'POST' && path === '/api/v1/account/theater-follows') {
    let body = ''
    request.on('data', (chunk) => {
      body += chunk
    })
    request.on('end', () => {
      const input = JSON.parse(body)
      followPosts++
      if (input.expected_username !== scenario.username)
        return json(
          response,
          {
            error: {
              code: 'authentication_required',
              message: 'Connexion requise',
            },
          },
          401,
        )
      if (input.expected_revision !== follows.revision)
        return json(
          response,
          {
            error: {
              code: 'theater_follows_changed',
              message: 'Suivis modifiés',
            },
          },
          409,
        )
      const ids = String(input.theater_ids || '')
        .split(',')
        .filter(Boolean)
      if (!ids.length || ids.some((id) => !selected.theater_ids.includes(id)))
        return json(
          response,
          { error: { code: 'invalid_input', message: 'Requête invalide' } },
          400,
        )
      const hidden = new Set(follows.hidden_theater_ids)
      for (const id of ids)
        if (input.followed === 'true') hidden.delete(id)
        else hidden.add(id)
      follows = {
        username: scenario.username,
        revision: String(BigInt(follows.revision) + 1n),
        theater_ids: selected.theater_ids.filter((id) => !hidden.has(id)),
        hidden_theater_ids: [...hidden].sort(),
      }
      return json(response, follows)
    })
    return
  }
  if (request.method === 'POST' && path === '/api/v1/account/theaters') {
    let body = ''
    request.on('data', (chunk) => {
      body += chunk
    })
    request.on('end', () => {
      const input = JSON.parse(body)
      selectionPosts++
      if (input.expected_username !== scenario.username)
        return json(
          response,
          { error: { code: 'authentication_required' } },
          401,
        )
      if (input.expected_revision !== selected.revision)
        return json(
          response,
          { error: { code: 'theater_selection_changed' } },
          409,
        )
      const ids = input.theater_ids ? input.theater_ids.split(',').sort() : []
      // Deselected cinemas leave the hidden list: selected again, followed.
      const hidden = follows.hidden_theater_ids.filter((id) => ids.includes(id))
      selected = {
        username: scenario.username,
        revision: String(BigInt(selected.revision) + 1n),
        theater_ids: ids,
      }
      follows = {
        username: scenario.username,
        revision: String(BigInt(follows.revision) + 1n),
        theater_ids: ids.filter((id) => !hidden.includes(id)),
        hidden_theater_ids: hidden,
      }
      return json(response, selected)
    })
    return
  }
  if (request.method === 'POST' && path === '/api/v1/auth/logout') {
    scenario.state = 'anonymous'
    request.resume()
    return json(response, {})
  }
  if (request.method === 'POST' && path === '/api/v1/admin/login') {
    request.resume()
    return json(
      response,
      { error: { code: 'unauthorized', message: 'Mot de passe incorrect.' } },
      401,
    )
  }
  unexpected.push(`${request.method} ${path}`)
  return json(
    response,
    {
      error: { code: 'unmocked_endpoint', message: 'Missing browser fixture' },
    },
    501,
  )
})
await new Promise((resolve, reject) => {
  mock.once('error', reject)
  mock.listen(0, '127.0.0.1', resolve)
})
const api = `http://127.0.0.1:${mock.address().port}`
let handler
let web
let closing = false
async function close() {
  if (closing) return
  closing = true
  releaseHeld()
  web?.closeAllConnections()
  web?.close()
  mock.closeAllConnections()
  mock.close()
}
for (const signal of ['SIGINT', 'SIGTERM']) {
  process.once(signal, async () => {
    await close()
    process.exit(0)
  })
}
// A worker-owned instance must not outlive its Playwright worker.
if (process.connected)
  process.once('disconnect', async () => {
    await close()
    process.exit(0)
  })
// Production replacement for the dev-only Nitro devProxy: same Host, no rewrite.
function proxyApi(request, response) {
  const upstream = httpRequest(
    `${api}${request.url}`,
    { method: request.method, headers: request.headers },
    (reply) => {
      response.writeHead(reply.statusCode || 502, reply.headers)
      reply.pipe(response)
    },
  )
  upstream.once('error', () => {
    if (!response.headersSent) response.writeHead(502)
    response.end()
  })
  request.pipe(upstream)
}
try {
  web = createServer((request, response) => {
    if (request.url === '/__playwright/health')
      return handler
        ? json(response, { ready: true })
        : json(response, { ready: false }, 503)
    if (request.url === '/__playwright/state')
      return json(response, {
        unexpected,
        follows,
        followPosts,
        followGets,
        selectionPosts,
        activityGets,
        activityNotificationGets,
        screeningQueries,
        upcomingQueries,
        selected,
        watched,
        watchlist,
        watchedGets,
        watchlistGets,
        watchedPosts,
        watchedPreferencePosts,
        publicQueries,
        timelineQueries,
      })
    if (request.url === '/__playwright/scenario' && request.method === 'POST') {
      let body = ''
      request.on('data', (chunk) => {
        body += chunk
      })
      request.on('end', () => {
        const input = JSON.parse(body)
        scenario = {
          enabled: false,
          state: 'anonymous',
          username: 'fixture_alice',
          feed: 'populated',
          ...input,
        }
        // theater_ids are the followed cinemas; selected cinemas default to
        // them plus the second cinema, whose activity is then hidden.
        const followed = input.theater_ids || []
        const selection = input.selected_ids ?? [
          ...new Set([secondTheater.id, ...followed]),
        ]
        selected = {
          username: scenario.username,
          revision: '1',
          theater_ids: [...selection].sort(),
        }
        follows = {
          username: scenario.username,
          revision: input.revision || '0',
          theater_ids: followed,
          hidden_theater_ids: selection
            .filter((id) => !followed.includes(id))
            .sort(),
        }
        watchlist = syntheticWatchlist(scenario.username, !!input.watchlist)
        watched = syntheticWatched(
          scenario.username,
          input.watchedSlugs,
          input.watchedPreferences,
        )
        watchedGets = 0
        watchlistGets = 0
        watchedPosts = 0
        watchedPreferencePosts = 0
        publicQueries.length = 0
        timelineQueries.length = 0
        screeningQueries.length = 0
        upcomingQueries.length = 0
        followPosts = 0
        selectionPosts = 0
        followGets = 0
        activityGets = 0
        activityNotificationGets = 0
        activityVisits.clear()
        activityPreferences.clear()
        activityReads.clear()
        if (input.manualReading)
          activityPreferences.set(scenario.username, true)
        unexpected.length = 0
        releaseHeld()
        json(response, { ready: true })
      })
      return
    }
    if (request.url === '/__playwright/watched' && request.method === 'POST') {
      let body = ''
      request.on('data', (chunk) => {
        body += chunk
      })
      request.on('end', () => {
        const input = JSON.parse(body)
        if (input.preferences)
          watched = {
            ...watched,
            revision: String(BigInt(watched.revision) + 1n),
            preferences: { ...watched.preferences, ...input.preferences },
          }
        if (input.slugs)
          watched = {
            ...syntheticWatched(
              scenario.username,
              input.slugs,
              watched.preferences,
            ),
            revision: String(BigInt(watched.revision) + 1n),
          }
        if (input.watchlistPreferences)
          watchlist = {
            ...watchlist,
            ...input.watchlistPreferences,
            revision: String(BigInt(watchlist.revision) + 1n),
          }
        for (const key of ['watchedRead', 'watchedWrite', 'state'])
          if (key in input) scenario[key] = input[key]
        if (input.username) {
          scenario.username = input.username
          watched = syntheticWatched(input.username)
          watchlist = syntheticWatchlist(input.username)
          selected = { ...selected, username: input.username }
          follows = { ...follows, username: input.username }
        }
        json(response, { ready: true })
      })
      return
    }
    if (request.url === '/__playwright/upcoming' && request.method === 'POST') {
      let body = ''
      request.on('data', (chunk) => {
        body += chunk
      })
      request.on('end', () => {
        const input = JSON.parse(body)
        scenario.upcoming = input.mode || 'populated'
        json(response, { ready: true })
      })
      return
    }
    if (
      request.url === '/__playwright/screenings' &&
      request.method === 'POST'
    ) {
      let body = ''
      request.on('data', (chunk) => {
        body += chunk
      })
      request.on('end', () => {
        const input = JSON.parse(body)
        if (input.mode) scenario.screenings = input.mode
        if ('selectionError' in input)
          scenario.selectionError = input.selectionError
        if (input.selected_ids)
          selected = {
            ...selected,
            revision: String(BigInt(selected.revision) + 1n),
            theater_ids: input.selected_ids,
          }
        json(response, { ready: true })
      })
      return
    }
    if (request.url === '/__playwright/release' && request.method === 'POST') {
      request.resume()
      const released = held.length
      releaseHeld()
      return json(response, { released })
    }
    if (/^\/api(?:[/?]|$)/.test(request.url)) return proxyApi(request, response)
    if (!handler) return json(response, { ready: false }, 503)
    return handler(request, response)
  })
  await new Promise((resolve, reject) => {
    web.once('error', reject)
    web.listen(port, '127.0.0.1', resolve)
  })
  origin = `http://127.0.0.1:${web.address().port}`
  // Nitro reads NUXT_* runtime overrides when the built server is imported.
  Object.assign(process.env, {
    NUXT_API_BASE: api,
    NUXT_INTERNAL_API_SHARED_SECRET: '',
    NUXT_PUBLIC_API_BASE: '',
    NUXT_PUBLIC_SITE_URL: origin,
    NUXT_PUBLIC_UMAMI_SCRIPT_URL: '',
    NUXT_PUBLIC_UMAMI_WEBSITE_ID: '',
  })
  // The Playwright global setup builds once; a standalone run builds itself.
  if (process.env.PLAYWRIGHT_FIXTURE_PREBUILT !== '1' && !reusableBuild()) {
    acquireBuildLock()
    try {
      await buildFixtureInChild()
    } finally {
      releaseBuildLock()
    }
  }
  ;({ listener: handler } = await import(
    pathToFileURL(fixtureServerEntry).href
  ))
  console.log(`PLAYWRIGHT_READY ${origin}`)
} catch (error) {
  await close()
  throw error
}

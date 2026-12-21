import {
  createPublicAnalytics,
  DATE_TRACKER_KEY,
  dateEventData,
  isAutomatedBrowser,
  loadEventData,
  publicAnalyticsReferrer,
  RESERVATION_TRACKER_KEY,
  reservationEventData,
  type ApiLoadOutcome,
  type DateSelectionTracker,
  type LocationEventData,
  type PageEvent,
  type PublicEvent,
  type PublicPageview,
  type ReservationTracker,
  type TrackerPayload,
} from '~/utils/publicAnalytics'
import { isNavigationFailure, NavigationFailureType } from 'vue-router'
import { SHARED_THEATERS_QUERY_KEY } from '~/utils/sharedTheaterSelection'

declare module '#app' {
  interface NuxtApp {
    _pausePublicAnalytics?: () => void
    _trackLocationEvent?: (data: LocationEventData) => void
    _trackPageEvent?: (event: PageEvent) => void
    _startApiLoad?: () => ((outcome: ApiLoadOutcome) => void) | null
  }
}

declare global {
  interface Window {
    __publicPageview?: (
      type: string,
      payload: TrackerPayload | null,
    ) => PublicPageview | PublicEvent | null
    umami?: {
      track: (payload: PublicPageview | PublicEvent) => Promise<void>
    }
  }
}

export default defineNuxtPlugin((app) => {
  const config = useRuntimeConfig().public
  const scriptUrl = config.umamiScriptUrl.trim()
  const website = config.umamiWebsiteId.trim()
  if (!scriptUrl || !website || isAutomatedBrowser(navigator)) return
  const router = useRouter()
  const owner = createPublicAnalytics(
    {
      website,
      hostname: location.hostname,
      language: navigator.language,
      screen: `${screen.width}x${screen.height}`,
    },
    publicAnalyticsReferrer(document.referrer, location.origin),
  )
  window.__publicPageview = owner.beforeSend
  let mounted = false
  let loading = false
  let generation = 0
  app._pausePublicAnalytics = () => {
    generation++
    owner.pause()
  }

  function send() {
    if (!window.umami) return
    void owner.send((payload) => window.umami!.track(payload))
    owner.flushEvents((payload) => window.umami!.track(payload))
  }

  app._trackLocationEvent = (data) => {
    owner.queueLocationEvent(data)
    if (window.umami)
      owner.flushEvents((payload) => window.umami!.track(payload))
  }

  // Events bound to the current public page. Booking links and date bars
  // inject their trackers; without configured analytics nothing is provided.
  const trackPageEvent = (event: PageEvent) => {
    owner.queuePageEvent(event)
    if (window.umami)
      owner.flushEvents((payload) => window.umami!.track(payload))
  }
  app._trackPageEvent = trackPageEvent
  const trackReservation: ReservationTracker = (opening) =>
    trackPageEvent({
      name: 'reservation',
      data: reservationEventData(opening),
    })
  app.vueApp.provide(RESERVATION_TRACKER_KEY, trackReservation)
  const trackDateSelection: DateSelectionTracker = (selection) => {
    const data = dateEventData(selection)
    if (data) trackPageEvent({ name: 'date_seances', data })
  }
  app.vueApp.provide(DATE_TRACKER_KEY, trackDateSelection)
  // The API client calls this when a public read starts: the page is the
  // route at that moment, so a read started on a private page is dropped.
  app._startApiLoad = () => {
    const route = router.currentRoute.value
    if (route.matched.length === 0) return null
    const startPath = route.path
    return (outcome) => {
      const data = loadEventData(outcome)
      if (!data) return
      owner.queueLoadEvent(data, startPath)
      if (window.umami)
        owner.flushEvents((payload) => window.umami!.track(payload))
    }
  }

  // A visit opened from a shared link: share targets always carry the shared
  // cinema selection marker. Only its presence in the initial URL is measured,
  // once, with the first settled page when it is public.
  const openedFromSharedLink = new URLSearchParams(location.search).has(
    SHARED_THEATERS_QUERY_KEY,
  )
  let arrivalChecked = false

  async function settle() {
    const current = ++generation
    await nextTick()
    if (!mounted || current !== generation) return
    const route = router.currentRoute.value
    const eligible = owner.settle(route.path, route.matched.length > 0)
    if (!arrivalChecked) {
      arrivalChecked = true
      if (eligible && openedFromSharedLink)
        owner.queuePageEvent({ name: 'partage', data: { action: 'arrivee' } })
    }
    if (!eligible) return
    // The root owns this head entry. Update synchronously before any tracker fetch,
    // including same-origin collectors, independently of Unhead's batched rendering.
    document
      .querySelector('meta[name="referrer"]')
      ?.setAttribute('content', 'strict-origin')
    if (window.umami) return send()
    if (loading) return
    loading = true
    const script = document.createElement('script')
    script.src = scriptUrl
    script.defer = true
    script.referrerPolicy = 'no-referrer'
    script.dataset.websiteId = website
    script.dataset.autoTrack = 'false'
    script.dataset.beforeSend = '__publicPageview'
    script.dataset.excludeSearch = 'true'
    script.dataset.excludeHash = 'true'
    script.onload = () => {
      script.onload = script.onerror = null
      send()
    }
    script.onerror = () => {
      script.onload = script.onerror = null
    }
    document.head.append(script)
  }

  router.beforeEach(() => {
    generation++
    owner.pause()
  })
  router.afterEach((_to, _from, failure) => {
    if (!isNavigationFailure(failure, NavigationFailureType.cancelled))
      void settle()
  })
  router.onError(() => void settle())
  app.hook('app:mounted', () => {
    mounted = true
    void settle()
  })
})

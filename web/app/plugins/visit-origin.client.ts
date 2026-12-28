import { withoutTrackingParameters } from '~/utils/visitOrigin'

declare module '#app' {
  interface NuxtApp {
    /** Query of the address the site was opened with, for public analytics. */
    _arrivalSearch?: string
  }
}

/**
 * Takes the campaign parameters out of the address before the router reads it
 * (Nuxt's router plugin has order -20), so no page ever sees them. The router
 * starts from the rendered path when it differs from the displayed one, query
 * included: it is cleaned the same way.
 */
export default defineNuxtPlugin({
  name: 'visit-origin',
  order: -25,
  setup(nuxtApp) {
    nuxtApp._arrivalSearch = location.search
    const { path } = nuxtApp.payload
    if (path) nuxtApp.payload.path = withoutTrackingParameters(path)
    const current = `${location.pathname}${location.search}${location.hash}`
    const cleaned = withoutTrackingParameters(current)
    if (cleaned !== current) history.replaceState(history.state, '', cleaned)
  },
})

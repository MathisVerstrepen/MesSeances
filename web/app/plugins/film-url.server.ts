/**
 * The browser starts from the rendered URL when its path differs from the
 * displayed one, and Nuxt counts the query in. The server never sees a film's
 * cinema selection (see splitFilmBrowserQuery): announce the path alone, so
 * the browser keeps the whole displayed query.
 */
export default defineNuxtPlugin((nuxtApp) => {
  const path = nuxtApp.payload.path
  if (path?.startsWith('/film/')) nuxtApp.payload.path = path.split('?')[0]
})

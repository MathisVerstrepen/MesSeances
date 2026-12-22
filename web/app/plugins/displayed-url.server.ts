/**
 * The browser starts from the rendered URL when its path differs from the
 * displayed one, and Nuxt counts the query in. The server never sees the query
 * that only the browser reads (see splitBrowserQuery): announce the path alone,
 * so the browser keeps the whole displayed query.
 */
export default defineNuxtPlugin((nuxtApp) => {
  const path = nuxtApp.payload.path
  if (path && /^\/(?:film|cinema)\//.test(path))
    nuxtApp.payload.path = path.split('?')[0]
})

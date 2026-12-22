/**
 * False in the server HTML and while the browser hydrates it: links then leave
 * out the visitor's context (cinema, day), so crawlers do not follow one URL
 * per combination.
 */
export function useLinksReady() {
  const nuxtApp = useNuxtApp()
  const ready = ref(import.meta.client && !nuxtApp.isHydrating)
  onMounted(() => {
    ready.value = true
  })
  return ready
}

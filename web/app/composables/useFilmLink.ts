/**
 * Film links keep the visitor's cinema and day, but the server renders the
 * film's own URL: crawlers otherwise follow one URL per film, cinema and day.
 * The browser completes the links once the page is hydrated.
 */
export function useFilmLink() {
  const nuxtApp = useNuxtApp()
  const interactive = ref(import.meta.client && !nuxtApp.isHydrating)
  onMounted(() => {
    interactive.value = true
  })
  return (target: string) =>
    interactive.value ? target : target.replace(/\?[^#]*/, '')
}

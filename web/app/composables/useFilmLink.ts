/** Film links keep the visitor's cinema and day, once the page is hydrated. */
export function useFilmLink() {
  const linksReady = useLinksReady()
  return (target: string) =>
    linksReady.value ? target : target.replace(/\?[^#]*/, '')
}

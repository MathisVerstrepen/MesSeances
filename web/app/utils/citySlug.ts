// The API resolves legacy hash-suffixed slugs ("nimes--2e986d36") to the
// merged city. Returns the canonical slug to redirect to, so those URLs never
// compete with the city's own page, or null when the request is canonical.
export function canonicalCitySlugRedirect(
  requestedSlug: string,
  citySlug: string | null | undefined,
): string | null {
  const canonical = citySlug?.trim()
  return canonical && canonical !== requestedSlug ? canonical : null
}

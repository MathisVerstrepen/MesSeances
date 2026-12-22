// The API resolves legacy slugs, hash-suffixed ("nimes--2e986d36") or naming an
// arrondissement ("paris-10e-arrondissement"), to the merged city. Returns the
// canonical slug to redirect to, so those URLs never compete with the city's
// own page, or null when the request is canonical.
export function canonicalCitySlugRedirect(
  requestedSlug: string,
  citySlug: string | null | undefined,
): string | null {
  const canonical = citySlug?.trim()
  return canonical && canonical !== requestedSlug ? canonical : null
}

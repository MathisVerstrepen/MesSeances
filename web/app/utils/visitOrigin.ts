/** The `utm_source` carried by the pages opened from a `/s/` sharing link. */
export const SHARED_LINK_SOURCE = 'partage'

const TRACKING_PARAMETER = /^(?:utm_[a-z_]+|fbclid)$/i

/**
 * A root-relative URL without its campaign parameters; every other part is
 * kept as is. Left in the address, they would count a reload as a new arrival
 * and make the page impossible to share (see isValidShortLinkTarget).
 */
export function withoutTrackingParameters(url: string): string {
  const [target = '', hash] = splitOnce(url, '#')
  const [path = '', query] = splitOnce(target, '?')
  if (query === undefined) return url
  const kept = query
    .split('&')
    .filter((field) => !TRACKING_PARAMETER.test(field.split('=')[0]!))
  return `${path}${kept.length ? `?${kept.join('&')}` : ''}${hash === undefined ? '' : `#${hash}`}`
}

/** Marks the page a sharing link redirects to; its target has no fragment. */
export function withSharedLinkSource(target: string): string {
  return `${target}${target.includes('?') ? '&' : '?'}utm_source=${SHARED_LINK_SOURCE}`
}

function splitOnce(value: string, separator: string): [string, string?] {
  const index = value.indexOf(separator)
  return index === -1
    ? [value]
    : [value.slice(0, index), value.slice(index + 1)]
}

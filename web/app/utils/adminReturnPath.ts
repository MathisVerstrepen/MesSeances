const HOME = '/admin'
const ORIGIN = 'https://admin.invalid'

/** Decodes until nothing changes, so that `%252f%252f` hides nothing. */
function fullyDecoded(path: string): string | null {
  let current = path
  try {
    for (let pass = 0; pass < 5; pass += 1) {
      const next = decodeURIComponent(current)
      if (next === current) return current
      current = next
    }
  } catch {
    // Not a valid encoding.
  }
  return null
}

/**
 * The admin page to open after the login. Anything else than a page of this
 * site under /admin opens the home page: the address bar is not trusted.
 */
export function adminReturnPath(value: string | undefined): string {
  if (!value || !/^\/admin(?:[/?#]|$)/.test(value)) return HOME
  // The browser drops tabs and line breaks, and reads a backslash as a slash.
  if (/[\\\p{Cc}]/u.test(value) || !URL.canParse(value, ORIGIN)) return HOME
  const url = new URL(value, ORIGIN)
  const path = fullyDecoded(url.pathname)
  if (
    url.origin !== ORIGIN ||
    path === null ||
    !/^\/admin(?:\/|$)/.test(path) ||
    /[\\\p{Cc}]|\/\/|\/\.{1,2}(?:\/|$)/u.test(path) ||
    /^\/admin\/login(?:\/|$)/i.test(path)
  )
    return HOME
  return url.pathname + url.search + url.hash
}

/** The login page, keeping the page that asked for it. */
export function adminLoginLocation(requested: string) {
  const back = adminReturnPath(requested)
  return {
    path: '/admin/login',
    query: back === HOME ? {} : { redirect: back },
  }
}

// Gives a transient overlay (drawer, inspector) its own browser-history entry so
// the native back gesture closes it instead of leaving the page. The entry keeps
// the router's state and URL; it only adds `{ nonce, value }` under `key`, where
// `value` identifies what was open so the overlay can reopen when the user
// navigates back to this entry (e.g. after following a link from the overlay).

export type OverlayHistoryTarget = {
  history: Pick<History, 'state' | 'pushState' | 'replaceState' | 'back'>
  addEventListener(type: 'popstate', listener: () => void): void
  removeEventListener(type: 'popstate', listener: () => void): void
}

const NONCE_PATTERN = /^[0-9a-z]+-[0-9]+$/
let nonceCounter = 0

export function createOverlayHistory(
  target: OverlayHistoryTarget | undefined,
  key: string,
  onDismiss: () => void,
) {
  let owned: string | null = null
  // Entries are only ever compared by strict equality, so foreign or
  // malformed history state can never match.
  const isCurrent = () =>
    owned !== null && target?.history.state?.[key]?.nonce === owned

  function write(nonce: string, value: string, push: boolean) {
    const state = { ...target!.history.state, [key]: { nonce, value } }
    if (push) target!.history.pushState(state, '')
    else target!.history.replaceState(state, '')
  }

  function handlePopState() {
    if (owned === null || isCurrent()) return
    owned = null
    onDismiss()
  }

  target?.addEventListener('popstate', handlePopState)

  return {
    /**
     * Value of the overlay that was open when this entry was last shown, for
     * pages whose candidates load later. Unlike restore, it never cleans up.
     */
    peek(): string | null {
      const entry = target?.history.state?.[key]
      if (!target || !entry || owned !== null) return null
      // Values only ever match a candidate by strict string equality.
      return NONCE_PATTERN.test(entry.nonce) ? `${entry.value}` : null
    },
    /**
     * Returns the candidate that was open when this entry was last shown and
     * takes the entry back over, or forgets an entry that can no longer reopen.
     */
    restore<T>(candidates: readonly T[], valueOf: (candidate: T) => string) {
      const entry = target?.history.state?.[key]
      if (!target || !entry || owned !== null) return null
      const match = NONCE_PATTERN.test(entry.nonce)
        ? candidates.find((candidate) => valueOf(candidate) === entry.value)
        : undefined
      if (match !== undefined) {
        owned = entry.nonce
        return match
      }
      const { [key]: _forgotten, ...state } = target.history.state
      target.history.replaceState(state, '')
      return null
    },
    show(value: string) {
      if (!target) return
      if (isCurrent()) return write(owned!, value, false)
      owned = `${Date.now().toString(36)}-${++nonceCounter}`
      write(owned, value, true)
    },
    hide() {
      const ownsEntry = isCurrent()
      owned = null
      if (ownsEntry) target!.history.back()
    },
    /**
     * Forgets the overlay without going back, for an overlay whose content
     * vanished: the page may have just replaced this entry (a filter or a
     * date in the query), and going back would undo that change.
     */
    release() {
      const ownsEntry = isCurrent()
      owned = null
      if (!ownsEntry) return
      const { [key]: _released, ...state } = target!.history.state
      target!.history.replaceState(state, '')
    },
    dispose() {
      owned = null
      target?.removeEventListener('popstate', handlePopState)
    },
  }
}

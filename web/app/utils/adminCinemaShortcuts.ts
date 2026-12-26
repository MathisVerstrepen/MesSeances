export type AdminCinemaShortcut =
  | { kind: 'step'; delta: -1 | 1 }
  | { kind: 'search' | 'save-next' | 'send-all' }

/** Shortcut of a key, wherever the focus is; null for any other key. */
export function adminCinemaShortcut(event: {
  key: string
  ctrlKey: boolean
  metaKey: boolean
  altKey: boolean
  shiftKey: boolean
}): AdminCinemaShortcut | null {
  if (event.altKey) return null
  if (event.ctrlKey || event.metaKey) {
    if (event.shiftKey) return null
    if (event.key === 'Enter') return { kind: 'save-next' }
    return event.key.toLowerCase() === 's' ? { kind: 'send-all' } : null
  }
  // « / » needs Shift on a French keyboard.
  if (event.key === '/') return { kind: 'search' }
  if (event.shiftKey) return null
  if (event.key === 'ArrowDown') return { kind: 'step', delta: 1 }
  if (event.key === 'ArrowUp') return { kind: 'step', delta: -1 }
  return null
}

export type AdminSyncSourceShortcut =
  | 'previous'
  | 'next'
  | 'search'
  | 'check'
  | 'check-all'
  | 'enable'
  | 'disable'
  | 'cancel'

export interface AdminSyncSourceKey {
  key: string
  ctrlKey: boolean
  metaKey: boolean
  altKey: boolean
}

export type AdminSyncSourceFocus = 'field' | 'control' | 'other'

const SHORTCUTS = new Map<string, AdminSyncSourceShortcut>([
  ['ArrowUp', 'previous'],
  ['ArrowDown', 'next'],
  ['/', 'search'],
  [' ', 'check'],
  ['a', 'enable'],
  ['d', 'disable'],
  ['Escape', 'cancel'],
])

/**
 * The action of a key press. A field keeps every key, and a button or a link
 * keeps Space.
 */
export function readAdminSyncSourceShortcut(
  event: AdminSyncSourceKey,
  focus: AdminSyncSourceFocus,
): AdminSyncSourceShortcut | null {
  if (event.altKey || focus === 'field') return null
  const key = event.key.length === 1 ? event.key.toLowerCase() : event.key
  if (event.ctrlKey || event.metaKey) return key === 'a' ? 'check-all' : null
  if (focus === 'control' && key === ' ') return null
  return SHORTCUTS.get(key) ?? null
}

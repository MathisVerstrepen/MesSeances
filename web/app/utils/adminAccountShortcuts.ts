import type { AdminMovieFocus } from './adminMovieShortcuts.ts'

export type AdminAccountShortcut = 'search' | 'previous' | 'next' | 'close'

const SHORTCUTS = new Map<string, AdminAccountShortcut>([
  ['/', 'search'],
  ['ArrowUp', 'previous'],
  ['ArrowDown', 'next'],
  ['Escape', 'close'],
])

/** The action of a key press; none while typing in a field. */
export function readAdminAccountShortcut(
  event: Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey' | 'altKey'>,
  focus: AdminMovieFocus,
): AdminAccountShortcut | null {
  if (event.ctrlKey || event.metaKey || event.altKey) return null
  if (focus === 'text' || focus === 'list') return null
  return SHORTCUTS.get(event.key) ?? null
}

export type AdminSyncScheduleShortcut =
  | 'previous'
  | 'next'
  | 'open'
  | 'select'
  | 'toggle'
  | 'later'
  | 'earlier'
  | 'add'
  | 'search'
  | 'save'
  | 'close'

export interface ShortcutKey {
  key: string
  ctrlKey: boolean
  metaKey: boolean
  altKey: boolean
}

const SHORTCUTS = new Map<string, AdminSyncScheduleShortcut>([
  ['ArrowUp', 'previous'],
  ['ArrowDown', 'next'],
  ['Enter', 'open'],
  [' ', 'select'],
  ['e', 'toggle'],
  ['+', 'later'],
  ['-', 'earlier'],
  ['−', 'earlier'],
  ['n', 'add'],
  ['/', 'search'],
  ['Escape', 'close'],
])

/** Keys that keep their usual role on a focused button or link. */
const CONTROL_KEYS = new Set(['Enter', ' '])

/**
 * The action of a key press. Only the save works while typing in a field; on a
 * button or a link, Enter and Space keep activating it.
 */
export function readScheduleShortcut(
  event: ShortcutKey,
  focus: 'field' | 'control' | 'other',
): AdminSyncScheduleShortcut | null {
  if (event.altKey) return null
  const key = event.key.length === 1 ? event.key.toLowerCase() : event.key
  if (event.ctrlKey || event.metaKey) return key === 's' ? 'save' : null
  if (focus === 'field') return null
  if (focus === 'control' && CONTROL_KEYS.has(key)) return null
  return SHORTCUTS.get(key) ?? null
}

import type { ShortcutKey } from './adminSyncScheduleShortcuts.ts'

export type SyncOverviewShortcut =
  | 'previous'
  | 'next'
  | 'panel'
  | 'launch'
  | 'search'
  | 'table'

const SHORTCUTS = new Map<string, SyncOverviewShortcut>([
  ['ArrowUp', 'previous'],
  ['ArrowDown', 'next'],
  ['Enter', 'panel'],
  ['r', 'launch'],
  ['/', 'search'],
  ['Escape', 'table'],
])

/** Nothing works while typing; Enter keeps activating a button or a link. */
export function readOverviewShortcut(
  event: ShortcutKey,
  focus: 'field' | 'control' | 'other',
): SyncOverviewShortcut | null {
  if (event.altKey || event.ctrlKey || event.metaKey || focus === 'field')
    return null
  if (focus === 'control' && event.key === 'Enter') return null
  const key = event.key.length === 1 ? event.key.toLowerCase() : event.key
  return SHORTCUTS.get(key) ?? null
}

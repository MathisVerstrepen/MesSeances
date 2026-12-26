/** Ordered like the candidates they choose. */
export const CANDIDATE_SHORTCUTS = ['first', 'second', 'third'] as const

export type AdminLocationShortcut =
  | 'previous'
  | 'next'
  | 'open'
  | 'select'
  | 'search'
  | 'save'
  | 'save-next'
  | 'close'
  | (typeof CANDIDATE_SHORTCUTS)[number]

export interface LocationShortcutKey {
  key: string
  code: string
  ctrlKey: boolean
  metaKey: boolean
  altKey: boolean
}

export type LocationShortcutFocus = 'field' | 'control' | 'map' | 'other'

const SHORTCUTS = new Map<string, AdminLocationShortcut>([
  ['ArrowUp', 'previous'],
  ['ArrowDown', 'next'],
  ['Enter', 'open'],
  [' ', 'select'],
  ['/', 'search'],
  ['Escape', 'close'],
])

/** Keys that keep their usual role on a focused button or link. */
const CONTROL_KEYS = new Set(['Enter', ' '])
const ARROWS = new Set(['ArrowUp', 'ArrowDown'])

/**
 * The action of a key press. Only the two saves work while typing in a field;
 * on the map, the arrows move the view or the marker.
 */
export function readLocationShortcut(
  event: LocationShortcutKey,
  focus: LocationShortcutFocus,
): AdminLocationShortcut | null {
  if (event.altKey) return null
  if (event.ctrlKey || event.metaKey) {
    if (event.key === 'Enter') return 'save-next'
    return event.key.toLowerCase() === 's' ? 'save' : null
  }
  if (focus === 'field') return null
  if (focus !== 'other' && CONTROL_KEYS.has(event.key)) return null
  if (focus === 'map' && ARROWS.has(event.key)) return null
  // Digits need Shift on a French keyboard: the physical key also counts.
  const digit = /^(?:Digit|Numpad)([123])$/.exec(event.code)?.[1]
  if (digit) return CANDIDATE_SHORTCUTS[Number(digit) - 1] ?? null
  return SHORTCUTS.get(event.key) ?? null
}

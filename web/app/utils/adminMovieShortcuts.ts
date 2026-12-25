export type AdminMovieShortcut =
  | { kind: 'step'; delta: -1 | 1 }
  | { kind: 'poster'; digit: number }
  | { kind: 'search' | 'toggle' | 'save-next' | 'save-all' }

export interface AdminMovieKey {
  key: string
  code: string
  ctrlKey: boolean
  metaKey: boolean
  altKey: boolean
  shiftKey: boolean
}

/** Shortcut of a key, wherever the focus is; null for any other key. */
export function adminMovieShortcut(
  event: AdminMovieKey,
): AdminMovieShortcut | null {
  if (event.altKey) return null
  if (event.ctrlKey || event.metaKey) {
    if (event.shiftKey) return null
    if (event.key === 'Enter') return { kind: 'save-next' }
    if (event.key.toLowerCase() === 's') return { kind: 'save-all' }
    return null
  }
  // « / » needs Shift on French and German keyboards.
  if (event.key === '/') return { kind: 'search' }
  // The digit row types accents without Shift on a French keyboard.
  const digit = /^(?:Digit|Numpad)(\d)$/.exec(event.code)?.[1]
  if (digit && (event.code.startsWith('Digit') || /^\d$/.test(event.key)))
    return { kind: 'poster', digit: Number(digit) }
  if (event.shiftKey) return null
  if (event.key === 'ArrowDown') return { kind: 'step', delta: 1 }
  if (event.key === 'ArrowUp') return { kind: 'step', delta: -1 }
  if (event.key === ' ') return { kind: 'toggle' }
  return null
}

export function isAdminMovieSaveShortcut(
  shortcut: AdminMovieShortcut | null,
): boolean {
  return shortcut?.kind === 'save-next' || shortcut?.kind === 'save-all'
}

/** What the focused element does with the keyboard by itself. */
export type AdminMovieFocus = 'text' | 'list' | 'control' | 'none'

/**
 * Saving works from everywhere, fields included. Otherwise typing always wins,
 * a list keeps its own keys, and a button or checkbox only needs Space.
 */
export function adminMovieShortcutAllowed(
  shortcut: AdminMovieShortcut,
  focus: AdminMovieFocus,
): boolean {
  if (isAdminMovieSaveShortcut(shortcut)) return true
  if (focus === 'text' || focus === 'list') return false
  if (focus === 'control') return shortcut.kind !== 'toggle'
  return true
}

export function adminMovieFocus(target: EventTarget | null): AdminMovieFocus {
  if (!(target instanceof HTMLElement)) return 'none'
  if (target.isContentEditable || target.matches('textarea')) return 'text'
  if (target instanceof HTMLInputElement)
    return ['checkbox', 'radio', 'button'].includes(target.type)
      ? 'control'
      : 'text'
  if (target.matches('select')) return 'list'
  return target.closest('button, a, [role="button"], summary')
    ? 'control'
    : 'none'
}

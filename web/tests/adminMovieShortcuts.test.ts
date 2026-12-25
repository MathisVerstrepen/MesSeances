import assert from 'node:assert/strict'
import test from 'node:test'
import {
  adminMovieShortcut,
  adminMovieShortcutAllowed,
  type AdminMovieKey,
} from '../app/utils/adminMovieShortcuts.ts'

function key(key: string, options: Partial<AdminMovieKey> = {}): AdminMovieKey {
  return {
    key,
    code: '',
    ctrlKey: false,
    metaKey: false,
    altKey: false,
    shiftKey: false,
    ...options,
  }
}

test('reads the shortcuts of the movie editor', () => {
  assert.deepEqual(adminMovieShortcut(key('ArrowDown')), {
    kind: 'step',
    delta: 1,
  })
  assert.deepEqual(adminMovieShortcut(key('ArrowUp')), {
    kind: 'step',
    delta: -1,
  })
  assert.deepEqual(adminMovieShortcut(key(' ')), { kind: 'toggle' })
  assert.deepEqual(adminMovieShortcut(key('Enter', { ctrlKey: true })), {
    kind: 'save-next',
  })
  assert.deepEqual(adminMovieShortcut(key('s', { metaKey: true })), {
    kind: 'save-all',
  })
  for (const other of [
    key('Enter'),
    key('s'),
    key('ArrowLeft'),
    key('Tab'),
    key('ArrowDown', { shiftKey: true }),
    key('ArrowDown', { altKey: true }),
    key('1', { code: 'Digit1', ctrlKey: true }),
    key('S', { ctrlKey: true, shiftKey: true }),
  ])
    assert.equal(adminMovieShortcut(other), null, JSON.stringify(other))
})

test('digits and « / » work on a French keyboard', () => {
  for (const event of [
    key('é', { code: 'Digit2' }),
    key('2', { code: 'Digit2', shiftKey: true }),
    key('2', { code: 'Numpad2' }),
  ])
    assert.deepEqual(adminMovieShortcut(event), { kind: 'poster', digit: 2 })
  // The keypad moves the cursor when Num Lock is off.
  assert.equal(adminMovieShortcut(key('Home', { code: 'Numpad7' })), null)
  assert.deepEqual(
    adminMovieShortcut(key('/', { code: 'Period', shiftKey: true })),
    { kind: 'search' },
  )
})

test('never takes a key from a field', () => {
  const step = { kind: 'step', delta: 1 } as const
  const digit = { kind: 'poster', digit: 3 } as const
  for (const shortcut of [
    step,
    digit,
    { kind: 'search' },
    { kind: 'toggle' },
    { kind: 'save-next' },
    { kind: 'save-all' },
  ] as const) {
    assert.equal(adminMovieShortcutAllowed(shortcut, 'text'), false)
    assert.equal(adminMovieShortcutAllowed(shortcut, 'none'), true)
  }
  assert.equal(adminMovieShortcutAllowed(step, 'list'), false)
  assert.equal(adminMovieShortcutAllowed({ kind: 'save-all' }, 'list'), true)
  assert.equal(adminMovieShortcutAllowed({ kind: 'toggle' }, 'control'), false)
  assert.equal(adminMovieShortcutAllowed(digit, 'control'), true)
})

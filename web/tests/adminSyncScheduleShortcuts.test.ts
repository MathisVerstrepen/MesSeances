import assert from 'node:assert/strict'
import test from 'node:test'
import {
  readScheduleShortcut,
  type ShortcutKey,
} from '../app/utils/adminSyncScheduleShortcuts.ts'

const press = (key: string, modifiers: Partial<ShortcutKey> = {}) => ({
  key,
  ctrlKey: false,
  metaKey: false,
  altKey: false,
  ...modifiers,
})

test('every key of the page has its action', () => {
  const actions = Object.entries({
    ArrowUp: 'previous',
    ArrowDown: 'next',
    Enter: 'open',
    ' ': 'select',
    e: 'toggle',
    E: 'toggle',
    '+': 'later',
    '-': 'earlier',
    n: 'add',
    '/': 'search',
    Escape: 'close',
  })
  for (const [key, action] of actions)
    assert.equal(readScheduleShortcut(press(key), 'other'), action)
  assert.equal(readScheduleShortcut(press('a'), 'other'), null)
})

test('Ctrl+S and Cmd+S save, other browser shortcuts stay free', () => {
  assert.equal(
    readScheduleShortcut(press('s', { ctrlKey: true }), 'other'),
    'save',
  )
  assert.equal(
    readScheduleShortcut(press('s', { metaKey: true }), 'control'),
    'save',
  )
  assert.equal(readScheduleShortcut(press('s'), 'other'), null)
  assert.equal(
    readScheduleShortcut(press('n', { ctrlKey: true }), 'other'),
    null,
  )
  assert.equal(
    readScheduleShortcut(press('e', { altKey: true }), 'other'),
    null,
  )
})

test('only the save works while typing', () => {
  for (const key of ['n', 'e', '-', '/', 'Escape', 'ArrowDown', 'Enter'])
    assert.equal(readScheduleShortcut(press(key), 'field'), null)
  assert.equal(
    readScheduleShortcut(press('s', { ctrlKey: true }), 'field'),
    'save',
  )
  assert.equal(
    readScheduleShortcut(press('S', { metaKey: true }), 'field'),
    'save',
  )
  assert.equal(readScheduleShortcut(press('s'), 'field'), null)
  assert.equal(
    readScheduleShortcut(press('a', { ctrlKey: true }), 'field'),
    null,
  )
  // AltGr types a letter on some keyboards.
  assert.equal(
    readScheduleShortcut(press('s', { ctrlKey: true, altKey: true }), 'field'),
    null,
  )
})

test('Enter and Space keep activating a focused button', () => {
  assert.equal(readScheduleShortcut(press('Enter'), 'control'), null)
  assert.equal(readScheduleShortcut(press(' '), 'control'), null)
  assert.equal(readScheduleShortcut(press('ArrowDown'), 'control'), 'next')
})

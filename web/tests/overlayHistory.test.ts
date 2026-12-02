import assert from 'node:assert/strict'
import test from 'node:test'
import { createOverlayHistory } from '../app/utils/overlayHistory.ts'

type RouterState = { position: number; current: string; back?: string }
type OverlayState = RouterState & {
  inspector?: { nonce: string | number; value: string }
}

// Minimal same-document history: entries share the URL, back() pops
// asynchronously like browsers do and then dispatches popstate.
function browserFixture() {
  const routerState: OverlayState = {
    position: 4,
    current: '/planning',
    back: '/',
  }
  const entries: OverlayState[] = [{ position: 3, current: '/' }, routerState]
  let index = 1
  const listeners = new Set<() => void>()
  const target = {
    history: {
      get state() {
        return entries[index]
      },
      pushState(state: OverlayState) {
        entries.splice(index + 1, entries.length, state)
        index++
      },
      replaceState(state: OverlayState) {
        entries[index] = state
      },
      back() {
        queueMicrotask(() => {
          if (index === 0) return
          index--
          for (const listener of listeners) listener()
        })
      },
    },
    addEventListener(_type: 'popstate', listener: () => void) {
      listeners.add(listener)
    },
    removeEventListener(_type: 'popstate', listener: () => void) {
      listeners.delete(listener)
    },
  }
  return {
    target,
    entries,
    routerState,
    get index() {
      return index
    },
    listeners,
    async back() {
      target.history.back()
      await Promise.resolve()
    },
  }
}

const noop = () => {}

test('opening pushes one entry that keeps the router state', () => {
  const browser = browserFixture()
  const overlay = createOverlayHistory(browser.target, 'inspector', noop)

  overlay.show('a')
  overlay.show('b')

  assert.equal(browser.entries.length, 3)
  assert.equal(browser.index, 2)
  const state = browser.target.history.state!
  assert.equal(state.position, 4)
  assert.equal(state.current, '/planning')
  assert.equal(state.inspector?.value, 'b')
  assert.deepEqual(browser.entries[1], browser.routerState)
})

test('the back gesture dismisses the overlay and stays on the page', async () => {
  const browser = browserFixture()
  let dismissed = 0
  const overlay = createOverlayHistory(browser.target, 'inspector', () => {
    dismissed++
    overlay.hide()
  })

  overlay.show('a')
  await browser.back()

  assert.equal(dismissed, 1)
  assert.equal(browser.index, 1)
  assert.deepEqual(browser.target.history.state, browser.routerState)
})

test('closing from the UI removes the overlay entry without dismissing twice', async () => {
  const browser = browserFixture()
  let dismissed = 0
  const overlay = createOverlayHistory(browser.target, 'inspector', () => {
    dismissed++
  })

  overlay.show('a')
  overlay.hide()
  await Promise.resolve()

  assert.equal(dismissed, 0)
  assert.equal(browser.index, 1)
  overlay.hide()
  await Promise.resolve()
  assert.equal(browser.index, 1)
})

test('a later entry is never popped by a stale overlay', async () => {
  const browser = browserFixture()
  const overlay = createOverlayHistory(browser.target, 'inspector', noop)

  overlay.show('a')
  browser.target.history.pushState({ position: 5, current: '/film/x' })
  overlay.hide()
  await Promise.resolve()

  assert.equal(browser.index, 3)
})

test('a remounted overlay reopens from its entry and closes with back', async () => {
  const browser = browserFixture()
  const first = createOverlayHistory(browser.target, 'inspector', noop)
  first.show('a')
  first.dispose()
  assert.equal(browser.listeners.size, 0)

  let dismissed = 0
  const second = createOverlayHistory(browser.target, 'inspector', () => {
    dismissed++
  })
  assert.equal(
    second.restore(['x', 'a'], (value) => value),
    'a',
  )
  second.show('b')
  assert.equal(browser.entries.length, 3)

  await browser.back()
  assert.equal(dismissed, 1)
  assert.equal(browser.index, 1)
})

test('an entry that cannot be reopened is cleaned up', () => {
  const browser = browserFixture()
  createOverlayHistory(browser.target, 'inspector', noop).show('a')

  const overlay = createOverlayHistory(browser.target, 'inspector', noop)
  assert.equal(
    overlay.restore(['x'], (value) => value),
    null,
  )

  assert.deepEqual(browser.target.history.state, browser.routerState)
})

test('server rendering and malformed state are inert', () => {
  const overlay = createOverlayHistory(undefined, 'inspector', noop)
  overlay.show('a')
  overlay.hide()
  overlay.dispose()
  assert.equal(
    overlay.restore(['a'], (value) => value),
    null,
  )

  const browser = browserFixture()
  browser.target.history.replaceState({
    ...browser.routerState,
    inspector: { nonce: 3, value: 'a' },
  })
  const malformed = createOverlayHistory(browser.target, 'inspector', noop)
  assert.equal(
    malformed.restore(['a'], (value) => value),
    null,
  )
  assert.deepEqual(browser.target.history.state, browser.routerState)
})

test('a late overlay peeks at its entry without cleaning it, then reopens', () => {
  const browser = browserFixture()
  createOverlayHistory(browser.target, 'inspector', noop).show('a')

  const overlay = createOverlayHistory(browser.target, 'inspector', noop)
  assert.equal(overlay.peek(), 'a')
  assert.equal(browser.target.history.state?.inspector?.value, 'a')
  assert.equal(
    overlay.restore(['a'], (value) => value),
    'a',
  )
  assert.equal(overlay.peek(), null)
  assert.equal(createOverlayHistory(undefined, 'inspector', noop).peek(), null)
})

test('releasing a vanished overlay keeps the current entry and its URL', async () => {
  const browser = browserFixture()
  let dismissed = 0
  const overlay = createOverlayHistory(browser.target, 'inspector', () => {
    dismissed++
  })

  overlay.show('a')
  // The page replaced the overlay entry, e.g. with a new date in the query.
  browser.target.history.replaceState({
    ...browser.target.history.state!,
    current: '/planning?date=2026-12-03',
  })
  overlay.release()
  await Promise.resolve()

  assert.equal(dismissed, 0)
  assert.equal(browser.index, 2)
  assert.equal(
    browser.target.history.state?.current,
    '/planning?date=2026-12-03',
  )
  assert.equal(browser.target.history.state?.inspector, undefined)
  overlay.hide()
  await Promise.resolve()
  assert.equal(browser.index, 2)
})

test('releasing never touches a later entry', () => {
  const browser = browserFixture()
  const overlay = createOverlayHistory(browser.target, 'inspector', noop)

  overlay.show('a')
  const later = { position: 5, current: '/film/x' }
  browser.target.history.pushState(later)
  overlay.release()

  assert.equal(browser.index, 3)
  assert.deepEqual(browser.target.history.state, later)
})

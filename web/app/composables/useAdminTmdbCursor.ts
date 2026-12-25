import type { AdminTMDBMatchesTab } from '~/utils/adminTmdbMatches'
import {
  adjacentReviewKey,
  nextReviewKey,
  restoredReviewKey,
  reviewShortcut,
  type ReviewShortcut,
} from '~/utils/adminTmdbReview'

// The next film opens at once: a double click, or Enter pressed twice, must
// not decide it too.
const DECISION_GUARD_MS = 400

/** The film shown in one tab, following the list as it changes. */
export function useAdminTmdbCursor(
  tab: AdminTMDBMatchesTab,
  keys: Readonly<Ref<readonly string[]>>,
) {
  const review = useAdminTmdbReview()
  const current = computed({
    get: () => review.current[tab],
    set: (key) => {
      review.current[tab] = key
    },
  })
  let advancedAt = 0

  watch(
    keys,
    (next, previous) => {
      const key = restoredReviewKey(previous ?? [], next, current.value)
      // An empty list may only be loading: keep the film for its return.
      if (key !== null) current.value = key
    },
    { immediate: true },
  )

  const position = computed(() =>
    current.value === null ? -1 : keys.value.indexOf(current.value),
  )

  /** Keeps keyboard focus on the current row when what had it is gone. */
  function followFocus() {
    void nextTick(() => {
      const active = document.activeElement
      const lost = !active || active === document.body
      if (!lost && !active.closest('[data-review-row]')) return
      document
        .querySelector<HTMLElement>('[data-review-row][aria-current="true"]')
        ?.focus({ preventScroll: true })
    })
  }

  function move(step: number) {
    current.value = adjacentReviewKey(keys.value, current.value, step)
    followFocus()
  }

  /** Opens the next film to decide, once these ones are being sent. */
  function advance() {
    if (current.value === null) return
    const next = nextReviewKey(
      keys.value,
      current.value,
      new Set(review.queue.jobByKey.value.keys()),
    )
    advancedAt = Date.now()
    if (next === null) {
      review.detailOpen.value = false
      return
    }
    current.value = next
    followFocus()
  }

  /** The list itself moves on, as a suggestion leaves it once it is sent. */
  function hold() {
    advancedAt = Date.now()
    followFocus()
  }

  const settling = () => Date.now() - advancedAt < DECISION_GUARD_MS

  return { current, position, move, advance, hold, settling }
}

const TEXT_FIELDS =
  'textarea, select, [contenteditable="true"], input:not([type="checkbox"]):not([type="radio"])'
// Enter does nothing on a checkbox or a radio: it stays the page's.
const OWN_ENTER =
  'a[href], button, summary, input:not([type="checkbox"]):not([type="radio"])'
const OWN_ARROWS =
  'input[type="radio"], [role="tab"], [role="menuitem"], select'

/**
 * Keyboard of the page. A handler returns false for a shortcut it has no use
 * for, which leaves the key to the browser.
 */
export function useAdminTmdbShortcuts(
  handler: (shortcut: ReviewShortcut) => boolean | void,
) {
  function onKeydown(event: KeyboardEvent) {
    if (event.defaultPrevented) return
    const focused = document.activeElement
    const shortcut = reviewShortcut(event, {
      typing: !!focused?.matches(TEXT_FIELDS),
      // These buttons only choose what Enter then confirms.
      onControl:
        !!focused?.matches(OWN_ENTER) &&
        !focused.matches('[data-review-row], [data-review-choice]'),
      onArrows: !!focused?.matches(OWN_ARROWS),
      blocked: !!document.querySelector('dialog[open]'),
    })
    if (!shortcut) return
    if (handler(shortcut) !== false) event.preventDefault()
  }

  onMounted(() => window.addEventListener('keydown', onKeydown))
  onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
}

/** Gives the keyboard back to the page; false when no search has the focus. */
export function leaveSearchField(): boolean {
  const focused = document.activeElement
  if (!(focused instanceof HTMLInputElement) || focused.type !== 'search')
    return false
  focused.blur()
  return true
}

/** True from this width; false on the server and until mounted. */
export function useMinWidth(width: number) {
  const matches = ref(false)
  let query: MediaQueryList | undefined
  const update = () => {
    matches.value = !!query?.matches
  }
  onMounted(() => {
    query = window.matchMedia(`(min-width: ${width}px)`)
    query.addEventListener('change', update)
    update()
  })
  onBeforeUnmount(() => query?.removeEventListener('change', update))
  return readonly(matches)
}

/** Opens the side panel, unless it already is a column of the page. */
export function showSidePanel(open: Ref<boolean>) {
  open.value = !window.matchMedia('(min-width: 100rem)').matches
}

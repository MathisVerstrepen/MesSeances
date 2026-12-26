import type { UpcomingReviewEntry } from '~/composables/useAdminUpcomingMovies'
import {
  adjacentReviewKey,
  nextReviewKey,
  restoredReviewKey,
} from '~/utils/adminTmdbReview'
import {
  upcomingShortcut,
  type UpcomingShortcut,
} from '~/utils/adminUpcomingView'

// The next film opens at once: a double click must neither decide it too nor
// take the decision back.
const DECISION_GUARD_MS = 400

/** The film shown beside the list, following the list as it changes. */
export function useAdminUpcomingCursor(
  rows: Readonly<Ref<readonly UpcomingReviewEntry[]>>,
) {
  const current = ref<number | null>(null)
  const keys = computed(() =>
    rows.value.map((row) => String(row.movie.tmdb_id)),
  )
  const entry = computed(
    () => rows.value.find((row) => row.movie.tmdb_id === current.value) ?? null,
  )
  const position = computed(() =>
    rows.value.findIndex((row) => row.movie.tmdb_id === current.value),
  )
  let restart = true
  let decidedAt = 0
  let decidedId: number | null = null

  const key = () => (current.value === null ? null : String(current.value))
  const select = (next: string | null) => {
    current.value = next === null ? null : Number(next)
  }

  watch(keys, (next, previous) => {
    // An empty list may only be loading: keep the film for its return.
    if (!next.length) return
    select(restart ? next[0]! : restoredReviewKey(previous, next, key()))
    restart = false
  })

  /** Other criteria: the next list opens on its first film. */
  function reset() {
    restart = true
  }

  /** Keeps keyboard focus on the current row when what had it is gone. */
  function followFocus() {
    void nextTick(() => {
      const active = document.activeElement
      const lost = !active || active === document.body
      if (!lost && !active.closest('[data-upcoming-row]')) return
      document
        .querySelector<HTMLElement>(
          '[data-upcoming-row][aria-current="true"] [data-upcoming-title]',
        )
        ?.focus({ preventScroll: true })
    })
  }

  function move(step: number) {
    select(adjacentReviewKey(keys.value, key(), step))
    followFocus()
  }

  /**
   * Opens the next film nobody decided since the list was read. False when
   * there is none left.
   */
  function advance(from: number): boolean {
    const next = nextReviewKey(
      keys.value,
      String(from),
      new Set(
        rows.value
          .filter((row) => row.decision !== row.counted)
          .map((row) => String(row.movie.tmdb_id)),
      ),
    )
    if (next !== null) select(next)
    followFocus()
    return next !== null
  }

  function guard(id: number | null) {
    decidedAt = Date.now()
    decidedId = id
  }

  /** True for the second press of a double one. */
  function settling(id: number | null, explicit: boolean): boolean {
    return (
      Date.now() - decidedAt < DECISION_GUARD_MS &&
      (!explicit || id === decidedId)
    )
  }

  return {
    current,
    entry,
    position,
    reset,
    move,
    advance,
    followFocus,
    guard,
    settling,
  }
}

const TEXT_FIELDS =
  'textarea, select, [contenteditable="true"], input:not([type="checkbox"])'
const CONTROLS = 'a[href], button, summary, input'
const OWN_ARROWS = '[role="tab"], select'

/** Keyboard of the page. A handler returns false for a key it has no use for. */
export function useAdminUpcomingShortcuts(
  handler: (shortcut: UpcomingShortcut) => boolean | void,
  blocked: () => boolean,
) {
  function onKeydown(event: KeyboardEvent) {
    if (event.defaultPrevented) return
    const focused = document.activeElement
    const shortcut = upcomingShortcut(event, {
      typing: !!focused?.matches(TEXT_FIELDS),
      // The title of a row only opens its film, which already is.
      onControl:
        !!focused?.matches(CONTROLS) &&
        !focused.matches('[data-upcoming-title]'),
      onArrows: !!focused?.matches(OWN_ARROWS),
      blocked: blocked() || !!document.querySelector('dialog[open]'),
    })
    if (shortcut && handler(shortcut) !== false) event.preventDefault()
  }

  onMounted(() => window.addEventListener('keydown', onKeydown))
  onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
}

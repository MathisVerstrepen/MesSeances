import type { Ref } from 'vue'
import { swipeDirection } from '~/utils/personalPlanning'

/** Length of the slide to the next period or back, in milliseconds. */
export const PLANNING_SWIPE_SETTLE_MS = 220
/** Movement before a touch counts as a horizontal swipe, in pixels. */
const SWIPE_SLOP = 10
/** A trackpad gesture, momentum included, ends after this pause. */
const WHEEL_IDLE_MS = 140
/** Longest wait for the next period before sliding back into place. */
const PAGE_TIMEOUT_MS = 1000

interface TouchGesture {
  id: number
  x: number
  y: number
  lastX: number
  lastTime: number
  /** Smoothed horizontal speed, px/ms, positive to the right. */
  velocity: number
}

/**
 * Horizontal paging of the planning's time grid, like a phone calendar: the
 * days follow a touch swipe or a horizontal trackpad scroll, then slide to
 * the previous or next period, which `onPage` shows, or back into place.
 * The caller renders the neighbouring periods on each side of the visible
 * one, moved by `offset` pixels, and passes a key of the visible period:
 * when it changes the slide resets in the same render.
 */
export function usePlanningSwipe(options: {
  viewport: Ref<HTMLElement | null>
  enabled: () => boolean
  pageKey: () => string
  onPage: (direction: -1 | 1) => void
}) {
  const offset = ref(0)
  const dragging = ref(false)
  const settling = ref(false)
  let gesture: TouchGesture | null = null
  let suppressClickUntil = 0
  let settleTimer: ReturnType<typeof setTimeout> | undefined
  let pageTimer: ReturnType<typeof setTimeout> | undefined
  let wheelTimer: ReturnType<typeof setTimeout> | undefined

  function width() {
    return options.viewport.value?.clientWidth ?? 0
  }

  function follow(distance: number) {
    const limit = width()
    offset.value = Math.max(-limit, Math.min(limit, distance))
  }

  function clearTimers() {
    clearTimeout(settleTimer)
    clearTimeout(pageTimer)
    clearTimeout(wheelTimer)
  }

  function reset() {
    clearTimers()
    gesture = null
    offset.value = 0
    dragging.value = false
    settling.value = false
  }

  // Slides to the neighbouring period (and shows it) or back into place.
  function settle(direction: -1 | 0 | 1) {
    clearTimers()
    dragging.value = false
    settling.value = true
    const target = direction ? -direction * width() : 0
    const moved = offset.value !== target
    offset.value = target
    settleTimer = setTimeout(
      () => {
        if (!direction) {
          reset()
          return
        }
        // The slid track already shows the new period: it stays until the
        // period renders in the middle, or slides back if it never does.
        pageTimer = setTimeout(reset, PAGE_TIMEOUT_MS)
        options.onPage(direction)
      },
      moved ? PLANNING_SWIPE_SETTLE_MS : 0,
    )
  }

  function onPointerDown(event: PointerEvent) {
    if (
      !options.enabled() ||
      event.pointerType === 'mouse' ||
      !event.isPrimary ||
      settling.value
    )
      return
    clearTimeout(wheelTimer)
    gesture = {
      id: event.pointerId,
      x: event.clientX,
      y: event.clientY,
      lastX: event.clientX,
      lastTime: event.timeStamp,
      velocity: 0,
    }
  }

  function onPointerMove(event: PointerEvent) {
    if (!gesture || event.pointerId !== gesture.id) return
    const dx = event.clientX - gesture.x
    const dy = event.clientY - gesture.y
    if (!dragging.value) {
      // Vertical moves scroll the page; the browser takes them over.
      if (Math.abs(dy) > SWIPE_SLOP && Math.abs(dy) >= Math.abs(dx)) {
        gesture = null
        return
      }
      if (Math.abs(dx) < SWIPE_SLOP) return
      dragging.value = true
      if (event.currentTarget instanceof Element)
        event.currentTarget.setPointerCapture(event.pointerId)
    }
    const elapsed = event.timeStamp - gesture.lastTime
    if (elapsed > 0)
      gesture.velocity =
        0.8 * ((event.clientX - gesture.lastX) / elapsed) +
        0.2 * gesture.velocity
    gesture.lastX = event.clientX
    gesture.lastTime = event.timeStamp
    follow(dx)
  }

  function onPointerUp(event: PointerEvent) {
    if (!gesture || event.pointerId !== gesture.id) return
    const released = gesture
    gesture = null
    if (!dragging.value) return
    // The tap ending a swipe opens nothing.
    suppressClickUntil = performance.now() + 400
    // A finger resting before its release flings nothing.
    const velocity =
      event.timeStamp - released.lastTime > 100 ? 0 : released.velocity
    settle(swipeDirection(offset.value, velocity, width()))
  }

  function onPointerCancel(event: PointerEvent) {
    if (!gesture || event.pointerId !== gesture.id) return
    gesture = null
    if (dragging.value) settle(0)
  }

  function onClickCapture(event: MouseEvent) {
    if (performance.now() >= suppressClickUntil) return
    suppressClickUntil = 0
    event.preventDefault()
    event.stopPropagation()
  }

  // Horizontal trackpad scrolls move the days like a swipe; the period
  // turns once the gesture, momentum included, comes to rest.
  function onWheel(event: WheelEvent) {
    if (!options.enabled() || event.ctrlKey || gesture) return
    const scale =
      event.deltaMode === WheelEvent.DOM_DELTA_LINE
        ? 16
        : event.deltaMode === WheelEvent.DOM_DELTA_PAGE
          ? width()
          : 1
    const dx = event.deltaX * scale
    const dy = event.deltaY * scale
    const horizontal = Math.abs(dx) >= 4 && Math.abs(dx) > Math.abs(dy) * 1.5
    if (settling.value) {
      if (horizontal) event.preventDefault()
      return
    }
    if (!dragging.value && !horizontal) return
    event.preventDefault()
    dragging.value = true
    follow(offset.value - dx)
    clearTimeout(wheelTimer)
    wheelTimer = setTimeout(
      () => settle(swipeDirection(offset.value, 0, width())),
      WHEEL_IDLE_MS,
    )
  }

  // Default (pre) flush: the reset renders together with the new period.
  watch(options.pageKey, reset)
  watch(options.enabled, (enabled) => {
    if (!enabled) reset()
  })
  onBeforeUnmount(clearTimers)

  return {
    offset,
    dragging,
    settling,
    onPointerDown,
    onPointerMove,
    onPointerUp,
    onPointerCancel,
    onClickCapture,
    onWheel,
  }
}

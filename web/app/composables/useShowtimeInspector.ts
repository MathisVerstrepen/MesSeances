import type { ComponentPublicInstance, InjectionKey, ShallowRef } from 'vue'
import type { ShowtimeInspectorItem } from '~/types/showtimeInspector'
import { safeBookingUrl } from '~/utils/bookingUrl'
import { createOverlayHistory } from '~/utils/overlayHistory'
import { detailsEventData } from '~/utils/publicAnalytics'
import { showtimeTimingState } from '~/utils/showtimeTiming'

type TemplateRefValue = Element | ComponentPublicInstance | null

export interface ShowtimeInspectorController {
  panelId: string
  selected: Readonly<ShallowRef<ShowtimeInspectorItem | null>>
  isOpen(key: string): boolean
  open(item: ShowtimeInspectorItem, event?: Event): void
  close(options?: { restoreFocus?: boolean }): void
  register(item: ShowtimeInspectorItem): void
  unregister(key: string): void
  bindPanel(element: TemplateRefValue): void
  bindCloseButton(element: TemplateRefValue): void
}

const SHOWTIME_INSPECTOR: InjectionKey<ShowtimeInspectorController> =
  Symbol('showtimeInspector')

/**
 * Showtime details panel shared by every page that lists showtimes: a sidebar
 * on wide screens, full screen on phones. The page owns one controller and
 * renders <ShowtimeInspector :controller>; showtimes below it register while
 * they are visible, so the panel closes when its showtime disappears and
 * reopens when the user comes back to this history entry. Private showtimes
 * turn `measured` off to stay out of public analytics.
 */
export function provideShowtimeInspector(
  panelId = 'showtime-inspector',
  { measured = true } = {},
): ShowtimeInspectorController {
  const app = useNuxtApp()
  const selected = shallowRef<ShowtimeInspectorItem | null>(null)
  const panel = shallowRef<HTMLElement | null>(null)
  const closeButton = shallowRef<HTMLElement | null>(null)
  const registry = new Map<
    string,
    { item: ShowtimeInspectorItem; count: number }
  >()
  let trigger: HTMLElement | null = null
  // Entry value waiting for the first showtimes of a page that loads them
  // after mounting. Like the history entry itself, it is tried only once.
  let pendingKey: string | null = null
  let settleScheduled = false
  let active = false
  // The back gesture closes the panel rather than leaving the page.
  const history = createOverlayHistory(
    import.meta.client ? window : undefined,
    'showtimeInspector',
    () => close({ restoreFocus: false }),
  )

  // Public analytics, inert without configured Umami: openings by the visitor
  // only, not the panel reopened with its history entry.
  function measureOpening(item: ShowtimeInspectorItem) {
    const startTime = item.advertisedStartTime
    const link =
      showtimeTimingState(startTime, Date.now()) === 'past'
        ? null
        : safeBookingUrl(
            item.bookingUrl,
            item.provider,
            item.showtimeId,
            item.theaterId,
          )
    app._trackPageEvent?.({
      name: 'detail_seance',
      data: detailsEventData({
        provider: item.provider,
        kind: link?.kind ?? null,
        startTime,
      }),
    })
  }

  function open(item: ShowtimeInspectorItem, event?: Event) {
    const wasOpen = selected.value !== null
    if (measured && selected.value?.key !== item.key) measureOpening(item)
    pendingKey = null
    selected.value = item
    history.show(item.key)
    trigger =
      event?.currentTarget instanceof HTMLElement ? event.currentTarget : null
    // Keyboard activation moves focus into the panel; a pointer leaves it.
    if (!wasOpen && event instanceof MouseEvent && event.detail === 0)
      void nextTick(() => closeButton.value?.focus())
  }

  function close({ restoreFocus = true } = {}) {
    if (!selected.value) return
    selected.value = null
    history.hide()
    const previous = trigger
    if (restoreFocus && previous?.isConnected)
      void nextTick(() => previous.focus())
  }

  // Reopens the panel when its showtime is listed, otherwise forgets the
  // entry so a showtime shown again later never reopens it unasked.
  function settle() {
    settleScheduled = false
    if (pendingKey === null) return
    pendingKey = null
    const item = history.restore(
      Array.from(registry.values(), (entry) => entry.item),
      (candidate) => candidate.key,
    )
    if (item) selected.value = item
  }

  function register(item: ShowtimeInspectorItem) {
    const entry = registry.get(item.key)
    if (entry) {
      entry.item = item
      entry.count += 1
    } else registry.set(item.key, { item, count: 1 })
    // Refreshed data (clock, reload) replaces the open showtime in place.
    if (selected.value?.key === item.key && selected.value !== item)
      selected.value = item
    // Wait for the whole first batch before deciding.
    if (pendingKey !== null && !settleScheduled) {
      settleScheduled = true
      void nextTick(settle)
    }
  }

  function unregister(key: string) {
    const entry = registry.get(key)
    if (!entry) return
    entry.count -= 1
    if (entry.count > 0) return
    registry.delete(key)
    if (selected.value?.key !== key) return
    // A filter, a date or a page of results hid the open showtime. Lists that
    // re-render register again before this runs.
    void nextTick(() => {
      if (!active || selected.value?.key !== key || registry.has(key)) return
      selected.value = null
      history.release()
    })
  }

  function handleEscape(event: KeyboardEvent) {
    if (event.key !== 'Escape' || event.defaultPrevented || !selected.value)
      return
    event.preventDefault()
    close()
  }

  function handleOutsidePointer(event: PointerEvent) {
    if (
      !selected.value ||
      (panel.value && event.composedPath().includes(panel.value))
    )
      return
    close({ restoreFocus: false })
  }

  onMounted(() => {
    active = true
    window.addEventListener('keydown', handleEscape)
    window.addEventListener('pointerdown', handleOutsidePointer)
    pendingKey = history.peek()
    // Showtimes rendered with the page are already registered; others reopen
    // the panel when their first batch registers.
    if (registry.size > 0) settle()
  })

  onBeforeUnmount(() => {
    // Runs before the showtimes unregister. Leaving the page has already moved
    // history to the next entry, so release leaves ours and coming back
    // reopens the panel. A list that unmounts on the same entry (an empty
    // planning) forgets it instead, so a remount never reopens it unasked.
    if (selected.value) history.release()
    active = false
    pendingKey = null
    window.removeEventListener('keydown', handleEscape)
    window.removeEventListener('pointerdown', handleOutsidePointer)
    history.dispose()
  })

  const controller: ShowtimeInspectorController = {
    panelId,
    selected,
    isOpen: (key) => selected.value?.key === key,
    open,
    close,
    register,
    unregister,
    bindPanel(element) {
      panel.value = element instanceof HTMLElement ? element : null
    },
    bindCloseButton(element) {
      closeButton.value = element instanceof HTMLElement ? element : null
    },
  }
  provide(SHOWTIME_INSPECTOR, controller)
  return controller
}

export function useShowtimeInspector(): ShowtimeInspectorController | null {
  return inject(SHOWTIME_INSPECTOR, null)
}

/** Registers the showtimes a component currently shows. */
export function useShowtimeInspectorItems(
  controller: ShowtimeInspectorController | null,
  source: () => readonly ShowtimeInspectorItem[],
) {
  if (!controller || import.meta.server) return
  let keys: string[] = []
  watch(
    source,
    (items) => {
      const previous = keys
      keys = items.map((item) => item.key)
      // Register first so a showtime that stays visible never looks hidden.
      for (const item of items) controller.register(item)
      for (const key of previous) controller.unregister(key)
    },
    { immediate: true },
  )
  onScopeDispose(() => {
    for (const key of keys) controller.unregister(key)
    keys = []
  })
}

/** One showtime that opens the panel, when its page provides one. */
export function useShowtimeInspectorTrigger(
  source: () => ShowtimeInspectorItem,
) {
  const controller = useShowtimeInspector()
  const item = computed(source)
  useShowtimeInspectorItems(controller, () => [item.value])
  return {
    controls: controller?.panelId,
    expanded: computed(() => controller?.isOpen(item.value.key) ?? false),
    open: (event: Event) => controller?.open(item.value, event),
  }
}

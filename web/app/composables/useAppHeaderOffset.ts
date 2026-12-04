/**
 * Height covered by the site header while it sticks to the top of the
 * viewport, so page-level sticky elements can stick just below it. Zero
 * when the header scrolls away with the page, and before mounting.
 */
export function useAppHeaderOffset() {
  const offset = ref(0)
  let observer: ResizeObserver | undefined

  function measure() {
    const header = document.getElementById('app-header')
    if (!header) {
      offset.value = 0
      return
    }
    const position = getComputedStyle(header).position
    offset.value =
      position === 'sticky' || position === 'fixed'
        ? Math.round(header.getBoundingClientRect().height)
        : 0
  }

  onMounted(() => {
    measure()
    const header = document.getElementById('app-header')
    if (header && 'ResizeObserver' in window) {
      observer = new ResizeObserver(measure)
      observer.observe(header)
    }
    // The header switches between sticky and static at breakpoints.
    window.addEventListener('resize', measure)
  })

  onBeforeUnmount(() => {
    observer?.disconnect()
    window.removeEventListener('resize', measure)
  })

  return readonly(offset)
}

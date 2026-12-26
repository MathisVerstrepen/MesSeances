import type { Ref } from 'vue'

/**
 * Keeps the current row of a scrolling list in sight, without moving the page
 * around it. The row carries `data-current="true"`.
 */
export function useAdminCinemaRow(
  list: Readonly<Ref<HTMLElement | null>>,
  current: () => string | number | null,
) {
  function reveal(center = false) {
    const container = list.value
    const row = container?.querySelector<HTMLElement>('[data-current="true"]')
    if (!container || !row || container.scrollHeight <= container.clientHeight)
      return
    const top = row.offsetTop
    const bottom = top + row.offsetHeight
    const seen = container.clientHeight
    if (center) container.scrollTop = top - (seen - row.offsetHeight) / 2
    else if (top < container.scrollTop) container.scrollTop = top
    else if (bottom > container.scrollTop + seen)
      container.scrollTop = bottom - seen
  }

  watch(current, () => reveal(), { flush: 'post' })
  onMounted(() => reveal(true))
}

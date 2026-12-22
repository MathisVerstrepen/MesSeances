import type { Ref } from 'vue'

/**
 * A native modal dialog that lives as long as its component: opened on mount,
 * with the page behind it locked and Tab kept inside, and focus given back to
 * what opened it.
 */
export function useModalDialog(
  dialog: Readonly<Ref<HTMLDialogElement | null>>,
) {
  let trigger: HTMLElement | null = null
  let bodyOverflow: string | null = null

  function keepFocusWithin(event: KeyboardEvent) {
    if (event.key !== 'Tab' || !dialog.value) return
    const elements = [
      ...dialog.value.querySelectorAll<HTMLElement>(
        'a[href], button, input, select, textarea',
      ),
    ].filter(
      (element) =>
        !element.hasAttribute('disabled') &&
        element.getClientRects().length > 0,
    )
    const first = elements[0]
    const last = elements.at(-1)
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault()
      last?.focus()
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault()
      first?.focus()
    }
  }

  onMounted(() => {
    trigger =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null
    dialog.value?.showModal()
    bodyOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
  })

  onBeforeUnmount(() => {
    dialog.value?.close()
    if (bodyOverflow !== null) document.body.style.overflow = bodyOverflow
    if (trigger?.isConnected) trigger.focus({ preventScroll: true })
  })

  return { keepFocusWithin }
}

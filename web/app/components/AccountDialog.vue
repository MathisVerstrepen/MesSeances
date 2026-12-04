<script setup lang="ts">
import { X } from '@lucide/vue'

// Modal shell for account pages: a bottom sheet on phones, centered above.
// Rendered inside the page so the account styles still apply; mount it with
// v-if and unmount it to close.
const props = defineProps<{
  /** Id of the heading that names the dialog. */
  labelledby: string
  /** Small label above the content, such as "Nouvelle alerte". */
  eyebrow: string
  size?: 'md' | 'lg'
}>()
const emit = defineEmits<{ close: [] }>()

const dialog = ref<HTMLDialogElement | null>(null)
const body = ref<HTMLElement | null>(null)
let trigger: HTMLElement | null = null
let bodyOverflow: string | null = null

function close() {
  emit('close')
}

function backdrop(event: MouseEvent) {
  if (event.target !== dialog.value || !dialog.value) return
  const rect = dialog.value.getBoundingClientRect()
  if (
    event.clientX < rect.left ||
    event.clientX > rect.right ||
    event.clientY < rect.top ||
    event.clientY > rect.bottom
  )
    close()
}

function keepFocusWithin(event: KeyboardEvent) {
  if (event.key !== 'Tab' || !dialog.value) return
  const elements = [
    ...dialog.value.querySelectorAll<HTMLElement>(
      'a[href], button, input, select, textarea',
    ),
  ].filter(
    (element) =>
      !element.hasAttribute('disabled') && element.getClientRects().length > 0,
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

/** Brings a new step into view, scrolled to its top. */
function scrollToTop() {
  body.value?.scrollTo({ top: 0 })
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

defineExpose({ scrollToTop })
</script>

<template>
  <dialog
    ref="dialog"
    class="fixed inset-x-0 top-auto bottom-0 m-0 mx-auto flex max-h-[calc(100dvh-1rem)] w-full flex-col overflow-hidden border-2 border-b-0 border-ink bg-[#f8f7f2] p-0 text-ink shadow-[0_-8px_0_#27272a] backdrop:bg-black/60 sm:top-1/2 sm:bottom-auto sm:max-h-[calc(100dvh-3rem)] sm:-translate-y-1/2 sm:border-b-2 sm:shadow-[8px_8px_0_#27272a]"
    :class="props.size === 'lg' ? 'max-w-2xl' : 'max-w-lg'"
    :aria-labelledby="labelledby"
    @cancel.prevent="close"
    @click="backdrop"
    @keydown="keepFocusWithin"
  >
    <header
      class="flex shrink-0 items-center gap-3 pt-2 pr-2 pl-4 sm:pr-3 sm:pl-6"
    >
      <p
        class="font-mono text-[0.68rem] font-extrabold uppercase tracking-[0.1em]"
      >
        {{ eyebrow }}
      </p>
      <button
        type="button"
        class="ml-auto grid size-11 shrink-0 place-items-center border-2 border-transparent hover:border-ink"
        aria-label="Fermer"
        @click="close"
      >
        <X :size="20" aria-hidden="true" />
      </button>
    </header>
    <slot name="header" />
    <div
      ref="body"
      class="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 pt-3 pb-6 sm:px-6"
    >
      <slot />
    </div>
    <footer
      v-if="$slots.footer"
      class="flex shrink-0 flex-wrap items-center gap-3 border-t-2 border-ink px-4 py-3 sm:px-6"
    >
      <slot name="footer" />
    </footer>
  </dialog>
</template>

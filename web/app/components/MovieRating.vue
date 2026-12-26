<script setup lang="ts">
import { X } from '@lucide/vue'
import type { MovieRating } from '~/types/ratings'
import {
  formatAverage,
  formatVoteTotal,
  summarizeRatings,
} from '~/utils/movieRatings'

// The average of the ratings of a film, with its details in a panel: previewed
// on hover, pinned by a click, a bottom sheet on phones. Everything is read by
// the browser: ratings of other sites stay out of the public pages' HTML.
const props = defineProps<{
  slug: string
  /** Whether the film header is drawn on a dark picture. */
  onDark: boolean
}>()

const api = useMesSeancesApi()
const weights = useRatingWeights()
const ratings = shallowRef<MovieRating[]>([])
const summary = computed(() =>
  weights.settled.value
    ? summarizeRatings(ratings.value, weights.weights.value)
    : null,
)
const average = computed(() => formatAverage(summary.value?.average ?? null))
const label = computed(() => {
  if (!summary.value) return ''
  if (summary.value.custom) return 'Vos poids'
  const { counted } = summary.value
  return counted.length === 1 ? counted[0]!.label : formatVoteTotal(counted)
})
const accessibleLabel = computed(() => {
  if (!summary.value) return ''
  const { average: value, counted, custom } = summary.value
  if (value === null)
    return 'Vous ignorez toutes les notes de ce film. Voir le détail'
  let origin = `moyenne de ${counted.length} notes`
  if (counted.length === 1) origin = `donnée par ${counted[0]!.label}`
  else origin += custom ? ' avec vos poids' : `, ${formatVoteTotal(counted)}`
  return `Note ${average.value} sur 10, ${origin}. Voir le détail`
})

let controller: AbortController | undefined
onMounted(async () => {
  controller = new AbortController()
  try {
    ratings.value = (
      await api.movieRatings(props.slug, controller.signal)
    ).ratings
  } catch {
    // The page is complete without its rating.
  }
})

const root = ref<HTMLElement | null>(null)
const trigger = ref<HTMLButtonElement | null>(null)
const panel = ref<HTMLDialogElement | null>(null)
const panelId = useId()
const state = ref<'closed' | 'preview' | 'pinned'>('closed')
const isOpen = computed(() => state.value !== 'closed')
let hoverTimer: ReturnType<typeof setTimeout> | undefined
// A click that closes leaves the pointer on the rating: no preview until it
// leaves.
let hoverMuted = false
let bodyOverflow: string | null = null

const PREVIEW_DELAY_MS = 120
const LEAVE_DELAY_MS = 300
const MARGIN = 12

function isSheet() {
  return window.matchMedia('(max-width: 639px)').matches
}

// Under the rating, or beside it when the window is too low. A detail opened
// later scrolls inside the panel, which stays in place.
function place() {
  if (!panel.value || !trigger.value) return
  panel.value.removeAttribute('style')
  if (isSheet()) return
  const anchor = trigger.value.getBoundingClientRect()
  const { offsetWidth: width, offsetHeight: height } = panel.value
  let left = anchor.right - width
  let top = anchor.bottom + 10
  if (top + height + MARGIN > window.innerHeight) {
    left = anchor.left - width - MARGIN - 6
    top = Math.max(
      MARGIN,
      Math.min(anchor.top, window.innerHeight - height - MARGIN),
    )
  }
  panel.value.style.left = `${Math.max(MARGIN, left) + window.scrollX}px`
  panel.value.style.top = `${top + window.scrollY}px`
  panel.value.style.maxHeight = `${Math.max(window.innerHeight - top - MARGIN, 240)}px`
}

async function open(next: 'preview' | 'pinned', moveFocus = false) {
  clearTimeout(hoverTimer)
  const wasOpen = isOpen.value
  state.value = next
  await nextTick()
  if (!panel.value || state.value !== next) return
  if (!wasOpen) {
    if (isSheet()) {
      panel.value.showModal()
      bodyOverflow = document.body.style.overflow
      document.body.style.overflow = 'hidden'
    } else panel.value.showPopover()
    place()
  }
  if (moveFocus) panel.value.focus({ preventScroll: true })
}

function close(restoreFocus = false) {
  clearTimeout(hoverTimer)
  if (!isOpen.value) return
  const hadFocus = panel.value?.contains(document.activeElement)
  if (panel.value?.matches(':popover-open')) panel.value.hidePopover()
  else panel.value?.close()
  unlockPage()
  state.value = 'closed'
  if (restoreFocus || hadFocus) trigger.value?.focus({ preventScroll: true })
}

function unlockPage() {
  if (bodyOverflow === null) return
  document.body.style.overflow = bodyOverflow
  bodyOverflow = null
}

function toggle(event: MouseEvent) {
  // Keyboard activation reports no click count.
  const fromKeyboard = event.detail === 0
  if (state.value === 'pinned') {
    hoverMuted = !fromKeyboard
    close(true)
  } else void open('pinned', fromKeyboard)
}

function handlePointerEnter(event: PointerEvent) {
  if (event.pointerType !== 'mouse' || isSheet() || hoverMuted) return
  clearTimeout(hoverTimer)
  if (!isOpen.value)
    hoverTimer = setTimeout(() => void open('preview'), PREVIEW_DELAY_MS)
}

function handlePointerLeave(event: PointerEvent) {
  hoverMuted = false
  if (event.pointerType !== 'mouse') return
  clearTimeout(hoverTimer)
  if (state.value === 'preview')
    hoverTimer = setTimeout(() => close(), LEAVE_DELAY_MS)
}

function handlePanelClick(event: MouseEvent) {
  const dialog = panel.value
  if (dialog && event.target === dialog && dialog.matches(':modal')) {
    // The backdrop belongs to the dialog but lies above the sheet.
    if (event.clientY < dialog.getBoundingClientRect().top) close(true)
  } else if (state.value === 'preview') state.value = 'pinned'
}

function handleDocumentPointerDown(event: PointerEvent) {
  if (event.target instanceof Node && !root.value?.contains(event.target))
    close()
}

function handleDocumentKeydown(event: KeyboardEvent) {
  if (event.key !== 'Escape' || !isOpen.value) return
  event.preventDefault()
  close()
}

function handleFocusOut(event: FocusEvent) {
  if (
    state.value === 'pinned' &&
    !panel.value?.matches(':modal') &&
    event.relatedTarget instanceof Node &&
    !root.value?.contains(event.relatedTarget)
  )
    close()
}

let viewportWidth = 0
// Phones change the window height while scrolling: only the width matters.
function handleResize() {
  if (window.innerWidth === viewportWidth) return
  viewportWidth = window.innerWidth
  close()
}

onMounted(() => {
  viewportWidth = window.innerWidth
  document.addEventListener('pointerdown', handleDocumentPointerDown)
  document.addEventListener('keydown', handleDocumentKeydown)
  window.addEventListener('resize', handleResize)
})
onBeforeUnmount(() => {
  controller?.abort()
  clearTimeout(hoverTimer)
  unlockPage()
  document.removeEventListener('pointerdown', handleDocumentPointerDown)
  document.removeEventListener('keydown', handleDocumentKeydown)
  window.removeEventListener('resize', handleResize)
})
</script>

<template>
  <div
    v-if="summary"
    ref="root"
    data-nosnippet
    class="[font-family:'Noto_Sans_Variable',sans-serif]"
    @pointerenter="handlePointerEnter"
    @pointerleave="handlePointerLeave"
    @focusout="handleFocusOut"
  >
    <button
      ref="trigger"
      type="button"
      class="group block w-11 cursor-pointer text-left focus-visible:outline-2 focus-visible:outline-offset-6 focus-visible:outline-current focus-visible:ring-0 focus-visible:ring-offset-0 sm:w-[100px]"
      :class="onDark ? 'text-white' : 'text-ink'"
      :aria-label="accessibleLabel"
      aria-haspopup="dialog"
      :aria-controls="panelId"
      :aria-expanded="isOpen"
      @click="toggle"
    >
      <span
        class="flex items-baseline"
        :class="isOpen ? 'border-b-3 border-[#ffcf3f] pb-[5px] sm:pb-[7px]' : 'border-b border-current pb-[7px] group-hover:border-b-3 group-hover:pb-[5px] sm:pb-[9px] sm:group-hover:pb-[7px]'"
      >
        <span
          class="text-2xl leading-[0.8] font-black tracking-[-0.06em] tabular-nums sm:-ml-px sm:text-[38px]"
          >{{
            average
          }}</span
        >
        <span
          v-if="summary.average !== null"
          class="ml-1 hidden text-sm leading-none font-medium sm:inline"
          :class="onDark ? 'text-[#d4d4d8]' : 'text-[#52525b]'"
          >/10</span
        >
        <svg
          class="ml-auto size-[9px] shrink-0 self-center sm:size-3"
          :class="{ 'rotate-180': isOpen }"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="3"
          aria-hidden="true"
        >
          <path d="m4 8 8 8 8-8" />
        </svg>
      </span>
      <span
        class="flex flex-col pt-[5px] text-[11px] leading-[1.35] sm:items-start sm:pt-1.5 sm:text-left sm:text-[13px] sm:leading-tight"
        :class="label.length > 8 ? 'items-end text-right' : 'items-start'"
      >
        <span
          v-if="summary.average !== null"
          class="font-medium sm:hidden"
          :class="onDark ? 'text-[#d4d4d8]' : 'text-[#52525b]'"
          >sur 10</span
        >
        <span
          class="font-bold"
          :class="[
            summary.custom ? 'underline decoration-highlight decoration-2 underline-offset-4' : undefined,
            label.length > 9 ? 'max-w-[58px] tracking-[-0.03em] sm:max-w-[88px] sm:tracking-normal' : 'whitespace-nowrap'
          ]"
          ><template v-if="label === 'SensCritique'">Sens<wbr>Critique</template
          ><template v-else>{{ label }}</template></span
        >
      </span>
    </button>
    <dialog
      :id="panelId"
      ref="panel"
      popover="manual"
      tabindex="-1"
      :aria-labelledby="`${panelId}-title`"
      class="rating-panel"
      @cancel.prevent="close(true)"
      @click="handlePanelClick"
    >
      <template v-if="isOpen">
        <button
          type="button"
          class="absolute top-2 right-2 z-10 grid size-11 cursor-pointer place-items-center hover:text-primary"
          :class="{ invisible: state === 'preview' }"
          aria-label="Fermer"
          @click.stop="close(true)"
        >
          <X :size="20" aria-hidden="true" />
        </button>
        <MovieRatingDetails :summary="summary" :title-id="`${panelId}-title`" />
      </template>
    </dialog>
  </div>
</template>

<style scoped>
@reference "../assets/css/main.css";

/* Shown in the top layer: the film header, which clips its content, does not
   cut it. Its place under the rating is set by the script. */
.rating-panel {
  @apply absolute inset-auto m-0 w-[440px] max-w-[calc(100vw-24px)] overflow-hidden border-2 border-ink bg-surface p-0 text-left text-sm leading-[1.4] tracking-normal text-ink outline-none ring-0 ring-offset-0;
}
.rating-panel:popover-open,
.rating-panel:modal {
  @apply flex flex-col;
}
.rating-panel::backdrop {
  @apply bg-transparent;
}
.rating-panel :deep(:focus-visible) {
  @apply outline-2 -outline-offset-2 outline-accent ring-0 ring-offset-0;
}
@media (width < 40rem) {
  .rating-panel:modal {
    @apply fixed inset-x-0 top-auto bottom-0 max-h-[calc(100dvh-2rem)] w-full max-w-none border-x-0 border-b-0;
  }
  .rating-panel:modal::backdrop {
    @apply bg-black/60;
  }
}
</style>

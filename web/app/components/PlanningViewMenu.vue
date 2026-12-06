<script setup lang="ts">
import {
  Calendar1,
  CalendarDays,
  CalendarRange,
  Check,
  ChevronDown,
  Columns3,
} from '@lucide/vue'
import type { Component } from 'vue'
import type { PlanningView } from '~/types/planning'
import { PLANNING_VIEW_LABELS, PLANNING_VIEWS } from '~/utils/personalPlanning'

// Phone replacement for the planning's view buttons: an icon of the current
// view opening the list of views.
const props = defineProps<{
  view: PlanningView
  disabled?: boolean
}>()

const emit = defineEmits<{
  select: [view: PlanningView]
}>()

const ICONS = {
  jour: Calendar1,
  '3-jours': Columns3,
  semaine: CalendarRange,
  mois: CalendarDays,
} satisfies Record<PlanningView, Component>
const MENU_ID = 'planning-view-menu'

const root = ref<HTMLElement | null>(null)
const trigger = ref<HTMLButtonElement | null>(null)
const optionButtons = ref<HTMLButtonElement[]>([])
const isOpen = ref(false)

function setOptionButton(element: Element | null, index: number) {
  if (element instanceof HTMLButtonElement) optionButtons.value[index] = element
}

async function openMenu() {
  isOpen.value = true
  await nextTick()
  optionButtons.value[Math.max(0, PLANNING_VIEWS.indexOf(props.view))]?.focus()
}

function closeMenu({ restoreFocus = false } = {}) {
  if (!isOpen.value) return
  isOpen.value = false
  if (restoreFocus) nextTick(() => trigger.value?.focus())
}

function toggleMenu() {
  if (isOpen.value) closeMenu()
  else void openMenu()
}

function handleTriggerKeydown(event: KeyboardEvent) {
  if (!['ArrowDown', 'ArrowUp'].includes(event.key)) return
  event.preventDefault()
  if (!isOpen.value) void openMenu()
}

function handleMenuKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    event.preventDefault()
    closeMenu({ restoreFocus: true })
    return
  }
  if (event.key === 'Tab') {
    closeMenu()
    return
  }
  const last = PLANNING_VIEWS.length - 1
  const current = optionButtons.value.findIndex(
    (button) => button === document.activeElement,
  )
  let next: number | null = null
  if (event.key === 'ArrowDown') next = current >= last ? 0 : current + 1
  else if (event.key === 'ArrowUp') next = current <= 0 ? last : current - 1
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = last
  if (next === null) return
  event.preventDefault()
  optionButtons.value[next]?.focus()
}

function select(view: PlanningView) {
  closeMenu({ restoreFocus: true })
  emit('select', view)
}

function handleDocumentPointerDown(event: PointerEvent) {
  if (
    isOpen.value &&
    event.target instanceof Node &&
    !root.value?.contains(event.target)
  )
    closeMenu()
}

function handleFocusOut(event: FocusEvent) {
  if (
    event.relatedTarget instanceof Node &&
    root.value?.contains(event.relatedTarget)
  )
    return
  closeMenu()
}

watch(
  () => props.disabled,
  (disabled) => {
    if (disabled) closeMenu()
  },
)

onMounted(() =>
  document.addEventListener('pointerdown', handleDocumentPointerDown),
)
onBeforeUnmount(() =>
  document.removeEventListener('pointerdown', handleDocumentPointerDown),
)
</script>

<template>
  <div ref="root" class="relative" @focusout="handleFocusOut">
    <button
      ref="trigger"
      type="button"
      class="inline-flex min-h-12 items-center justify-center gap-1 border-2 border-ink bg-surface px-2.5 text-ink enabled:hover:bg-highlight disabled:cursor-not-allowed disabled:opacity-50"
      :aria-label="`Vue : ${PLANNING_VIEW_LABELS[view]}`"
      aria-haspopup="menu"
      :aria-controls="isOpen ? MENU_ID : undefined"
      :aria-expanded="isOpen"
      :disabled="disabled"
      @click="toggleMenu"
      @keydown="handleTriggerKeydown"
    >
      <component :is="ICONS[view]" :size="18" aria-hidden="true" />
      <ChevronDown
        :size="14"
        class="transition-transform"
        :class="isOpen ? 'rotate-180' : undefined"
        aria-hidden="true"
      />
    </button>

    <div
      v-if="isOpen"
      :id="MENU_ID"
      role="menu"
      aria-label="Vue"
      class="absolute right-0 top-full z-40 mt-1 w-44 border-2 border-ink bg-surface p-1 shadow-[4px_4px_0_#27272a]"
      @keydown="handleMenuKeydown"
    >
      <button
        v-for="(option, index) in PLANNING_VIEWS"
        :key="option"
        :ref="(element) => setOptionButton(element as Element | null, index)"
        type="button"
        role="menuitemradio"
        :aria-checked="view === option"
        class="flex min-h-11 w-full items-center gap-3 px-3 text-left font-mono text-xs font-black uppercase tracking-[0.06em] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset"
        :class="
          view === option
            ? 'bg-ink text-white focus-visible:ring-highlight'
            : 'text-ink hover:bg-highlight focus-visible:ring-ink'
        "
        @click="select(option)"
      >
        <component :is="ICONS[option]" :size="16" aria-hidden="true" />
        <span class="flex-1">{{ PLANNING_VIEW_LABELS[option] }}</span>
        <Check
          v-if="view === option"
          :size="16"
          class="shrink-0"
          aria-hidden="true"
        />
      </button>
    </div>
  </div>
</template>

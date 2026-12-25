<script setup lang="ts">
import { ChevronDown } from '@lucide/vue'
import { nonFilmMenu } from '~/utils/adminTmdbReview'

// « Pas un film »: the class of session to give the film instead.
defineProps<{
  disabled: boolean
  /** Films concerned when several are selected. */
  count?: number
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ choose: [token: string] }>()

const trigger = useTemplateRef<HTMLButtonElement>('trigger')
const menu = useTemplateRef<HTMLElement>('menu')
const menuId = useId()

function items() {
  return [
    ...(menu.value?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? []),
  ]
}

watch(open, async (isOpen) => {
  await nextTick()
  if (isOpen) items()[0]?.focus({ preventScroll: true })
})

function close() {
  open.value = false
  trigger.value?.focus({ preventScroll: true })
}

function choose(token: string) {
  close()
  emit('choose', token)
}

/** Same place in the column `step` away, or its last entry. */
function sideways(step: number): HTMLElement | undefined {
  const columns = [
    ...(menu.value?.querySelectorAll('[role="group"]') ?? []),
  ].map((column) => [
    ...column.querySelectorAll<HTMLElement>('[role="menuitem"]'),
  ])
  const active = document.activeElement
  const index = columns.findIndex((column) =>
    column.some((item) => item === active),
  )
  const target = columns[(index + step + columns.length) % columns.length] ?? []
  return target[
    Math.min(
      columns[index]?.findIndex((item) => item === active) ?? 0,
      target.length - 1,
    )
  ]
}

// The menu owns the keyboard while it is open: nothing reaches the page.
function onKeydown(event: KeyboardEvent) {
  event.stopPropagation()
  const all = items()
  const index = all.findIndex((item) => item === document.activeElement)
  let target: HTMLElement | undefined
  if (event.key === 'Escape') {
    event.preventDefault()
    close()
    return
  }
  if (event.key === 'Tab') {
    open.value = false
    return
  }
  if (event.key === 'ArrowDown') target = all[(index + 1) % all.length]
  else if (event.key === 'ArrowUp')
    target = all[(index - 1 + all.length) % all.length]
  else if (event.key === 'ArrowRight') target = sideways(1)
  else if (event.key === 'ArrowLeft') target = sideways(-1)
  else if (event.key === 'Home') target = all[0]
  else if (event.key === 'End') target = all.at(-1)
  if (!target) return
  event.preventDefault()
  target.focus()
}

function onPointerDown(event: PointerEvent) {
  if (!open.value || !(event.target instanceof Node)) return
  if (
    menu.value?.contains(event.target) ||
    trigger.value?.contains(event.target)
  )
    return
  open.value = false
}

onMounted(() => document.addEventListener('pointerdown', onPointerDown))
onBeforeUnmount(() =>
  document.removeEventListener('pointerdown', onPointerDown),
)
</script>

<template>
  <div class="contents">
    <button
      ref="trigger"
      type="button"
      class="editorial-button-outline whitespace-nowrap max-lg:px-2 lg:px-3.5"
      :class="open ? 'bg-highlight' : ''"
      :disabled="disabled"
      aria-haspopup="menu"
      :aria-expanded="open"
      :aria-controls="menuId"
      @click="open = !open"
    >
      Pas un film<template v-if="count"> ({{ count }})</template>
      <ChevronDown :size="14" aria-hidden="true" />
      <AdminTmdbKey label="P" />
    </button>
    <div
      v-if="open"
      :id="menuId"
      ref="menu"
      role="menu"
      aria-label="Type de séance"
      class="absolute bottom-full left-3 z-20 mb-2 max-h-[60dvh] w-[720px] max-w-[calc(100%-1.5rem)] overflow-y-auto border-2 border-ink bg-surface shadow-[6px_6px_0_#27272a] min-[100rem]:left-5"
      @keydown="onKeydown"
    >
      <div
        class="flex justify-between border-b border-ink bg-subtle px-3.5 py-1 font-mono text-xs font-bold"
        aria-hidden="true"
      >
        <span>Type de séance</span>
        <span class="max-lg:hidden">Échap</span>
      </div>
      <div class="grid grid-cols-2 sm:grid-cols-4">
        <div
          v-for="column in nonFilmMenu"
          :key="column.label"
          role="group"
          :aria-label="column.label"
          class="border-l border-zinc-300 py-2 first:border-l-0"
        >
          <span
            class="block px-3 py-1 font-mono text-[11px] font-bold text-muted"
            aria-hidden="true"
            >{{
              column.label
            }}</span
          >
          <button
            v-for="option in column.options"
            :key="option.value"
            type="button"
            role="menuitem"
            tabindex="-1"
            class="block min-h-11 w-full cursor-pointer px-3 text-left text-[13px] font-semibold hover:bg-highlight focus-visible:bg-highlight focus-visible:ring-inset focus-visible:ring-offset-0 lg:min-h-[30px]"
            @click="choose(option.value)"
          >
            {{ option.label }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

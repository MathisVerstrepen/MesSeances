<script setup lang="ts">
import { Ellipsis } from '@lucide/vue'

// "⋯" button opening a small list of actions. The slot receives `close`,
// which can hand focus back to the button.
defineProps<{
  /** Accessible name of the button. */
  label: string
  disabled?: boolean
}>()
const emit = defineEmits<{ close: [] }>()

const uid = useId()
const open = ref(false)
const root = ref<HTMLElement | null>(null)
const trigger = ref<HTMLButtonElement | null>(null)
const panel = ref<HTMLElement | null>(null)

function close(focus = false) {
  if (!open.value) return
  open.value = false
  emit('close')
  if (focus) trigger.value?.focus()
}

async function toggle() {
  if (open.value) return close()
  open.value = true
  await nextTick()
  panel.value?.querySelector<HTMLElement>('button, a[href]')?.focus()
}

function outside(event: PointerEvent) {
  if (root.value && !event.composedPath().includes(root.value)) close()
}

function leave(event: FocusEvent) {
  const next = event.relatedTarget
  if (next instanceof Node && !root.value?.contains(next)) close()
}

watch(open, (value, _previous, onCleanup) => {
  if (!value) return
  document.addEventListener('pointerdown', outside)
  onCleanup(() => document.removeEventListener('pointerdown', outside))
})
</script>

<template>
  <div
    ref="root"
    class="relative"
    :class="open ? 'z-30' : ''"
    @keydown.esc.stop="close(true)"
    @focusout="leave"
  >
    <button
      ref="trigger"
      type="button"
      class="grid size-11 place-items-center border-2 border-transparent hover:border-ink disabled:cursor-not-allowed disabled:opacity-50 aria-expanded:border-ink aria-expanded:bg-surface"
      :aria-expanded="open"
      :aria-controls="`${uid}-menu`"
      :aria-label="label"
      :disabled="disabled"
      @click="toggle"
    >
      <Ellipsis :size="20" aria-hidden="true" />
    </button>
    <div
      v-if="open"
      :id="`${uid}-menu`"
      ref="panel"
      class="absolute top-full right-0 z-20 mt-1 w-60 border-2 border-ink bg-surface p-1 shadow-[4px_4px_0_#27272a]"
    >
      <slot :close="close" />
    </div>
  </div>
</template>

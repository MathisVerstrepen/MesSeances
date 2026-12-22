<script setup lang="ts">
import { ChevronDown } from '@lucide/vue'

// A filter button and the panel it opens; the panel stays open while the
// visitor makes several choices.
const props = defineProps<{
  id: string
  label: string
  active?: boolean
  /** Room for a logo and a long name on one line. */
  wide?: boolean
}>()

const root = ref<HTMLElement | null>(null)
const trigger = ref<HTMLButtonElement | null>(null)
const isOpen = ref(false)
const panelId = computed(() => `${props.id}-panel`)

function close({ restoreFocus = false } = {}) {
  if (!isOpen.value) return
  isOpen.value = false
  if (restoreFocus) trigger.value?.focus()
}
function handlePointerDown(event: PointerEvent) {
  if (event.target instanceof Node && !root.value?.contains(event.target))
    close()
}
function handleFocusOut(event: FocusEvent) {
  if (
    event.relatedTarget instanceof Node &&
    !root.value?.contains(event.relatedTarget)
  )
    close()
}
function handleEscape(event: KeyboardEvent) {
  if (!isOpen.value) return
  event.preventDefault()
  close({ restoreFocus: true })
}

onMounted(() => document.addEventListener('pointerdown', handlePointerDown))
onBeforeUnmount(() =>
  document.removeEventListener('pointerdown', handlePointerDown),
)
defineExpose({ close })
</script>

<template>
  <div
    ref="root"
    class="relative"
    @focusout="handleFocusOut"
    @keydown.escape="handleEscape"
  >
    <button
      ref="trigger"
      type="button"
      class="flex min-h-11 items-center gap-2 border-2 border-ink px-3 text-[13px] font-extrabold hover:bg-[#fff3c4] focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-accent"
      :class="active ? 'bg-[#fff3c4]' : 'bg-surface'"
      :aria-expanded="isOpen"
      :aria-controls="panelId"
      @click="isOpen = !isOpen"
    >
      {{ label }}
      <ChevronDown
        :size="16"
        :stroke-width="3"
        class="transition-transform motion-reduce:transition-none"
        :class="isOpen ? 'rotate-180' : undefined"
        aria-hidden="true"
      />
    </button>
    <div
      v-if="isOpen"
      :id="panelId"
      class="absolute top-full left-0 z-30 mt-1.5 max-h-[60vh] overflow-y-auto border-2 border-ink bg-surface shadow-[5px_5px_0_#27272a]"
      :class="wide ? 'w-96' : 'w-72'"
    >
      <slot :close="() => close({ restoreFocus: true })" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { Menu, Search } from '@lucide/vue'
import AdminMenuDialog from './AdminMenuDialog.vue'

// Common menu of the admin pages: the tools, a film or a cinema, the logout.
// A button in the header of each page, a search field on the home page.
defineOptions({ inheritAttrs: false })
withDefaults(
  defineProps<{
    variant?: 'button' | 'field'
    /** On a phone, only the icon. */
    compact?: boolean
  }>(),
  { variant: 'button', compact: false },
)

const trigger = useTemplateRef<HTMLButtonElement>('trigger')
const open = ref(false)

const TEXT_FIELDS =
  'textarea, select, [contenteditable="true"], input:not([type="checkbox"]):not([type="radio"]):not([type="button"])'

function show() {
  // A dialog of the page is answered first.
  if (!document.querySelector('dialog[open]')) open.value = true
}

function onKeydown(event: KeyboardEvent) {
  if (
    event.defaultPrevented ||
    event.key.toLowerCase() !== 'k' ||
    event.altKey ||
    event.shiftKey ||
    event.ctrlKey === event.metaKey ||
    document.activeElement?.matches(TEXT_FIELDS)
  )
    return
  event.preventDefault()
  show()
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))

defineExpose({ show })
</script>

<template>
  <button
    v-if="variant === 'button'"
    ref="trigger"
    v-bind="$attrs"
    type="button"
    class="editorial-button-outline shrink-0 px-3 py-0 aria-expanded:bg-ink aria-expanded:text-white lg:min-h-10"
    :class="compact ? 'max-sm:w-11 max-sm:px-0' : ''"
    aria-haspopup="dialog"
    :aria-expanded="open"
    aria-keyshortcuts="Control+K"
    title="Ctrl+K"
    @click="show"
  >
    <Menu :size="16" class="shrink-0" aria-hidden="true" />
    <span :class="compact ? 'max-sm:sr-only' : ''">Administration</span>
  </button>
  <button
    v-else
    ref="trigger"
    v-bind="$attrs"
    type="button"
    class="flex h-11 min-w-0 cursor-text items-center gap-2.5 border-2 border-ink bg-surface px-3 text-left text-sm text-muted transition-colors hover:bg-accent-soft lg:h-10"
    aria-haspopup="dialog"
    :aria-expanded="open"
    aria-keyshortcuts="Control+K /"
    @click="show"
  >
    <Search :size="16" class="shrink-0 text-ink" aria-hidden="true" />
    <span class="min-w-0 flex-1 truncate">Film, cinéma ou page</span>
    <AdminTmdbKey label="Ctrl K" />
  </button>
  <AdminMenuDialog
    v-if="open"
    :anchor="trigger"
    :over="variant === 'field'"
    @close="open = false"
  />
</template>

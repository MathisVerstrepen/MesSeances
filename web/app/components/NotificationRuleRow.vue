<script setup lang="ts">
import { Ellipsis, Mail, Pencil, Smartphone, Trash2, X } from '@lucide/vue'
import type { NotificationRule } from '~/types/notifications'

// One alert in the list: opens its editor, pauses it, or deletes it.
const props = defineProps<{
  rule: NotificationRule
  title: string
  detail: string
  /** Shown state, which may run ahead of a pending save. */
  enabled: boolean
  /** Channels used on top of the bell, when available. */
  push: boolean
  email: boolean
  disabled: boolean
  highlighted?: boolean
}>()
const emit = defineEmits<{
  edit: []
  toggle: [enabled: boolean]
  delete: []
}>()

const uid = useId()
const menuOpen = ref(false)
const confirming = ref(false)
const root = ref<HTMLElement | null>(null)
const menuButton = ref<HTMLButtonElement | null>(null)
const confirmButton = ref<HTMLButtonElement | null>(null)
const channels = computed(() =>
  [props.push ? 'push' : '', props.email ? 'e-mail' : '']
    .filter(Boolean)
    .join(' et '),
)

function closeMenu(focus = false) {
  menuOpen.value = false
  confirming.value = false
  if (focus) menuButton.value?.focus()
}

function outside(event: PointerEvent) {
  if (root.value && !event.composedPath().includes(root.value)) closeMenu()
}

watch(menuOpen, (open, _previous, onCleanup) => {
  if (!open) return
  document.addEventListener('pointerdown', outside)
  onCleanup(() => document.removeEventListener('pointerdown', outside))
})

function edit() {
  closeMenu()
  emit('edit')
}

async function askDelete() {
  confirming.value = true
  await nextTick()
  confirmButton.value?.focus()
}

function remove() {
  closeMenu()
  emit('delete')
}
</script>

<template>
  <li
    class="flex items-center gap-1 pr-1 sm:gap-2 sm:pr-2"
    :class="highlighted ? 'rule-flash' : ''"
  >
    <button
      type="button"
      class="group flex min-h-16 min-w-0 flex-1 items-center gap-3 px-2 py-2 text-left disabled:cursor-not-allowed sm:px-3"
      :disabled="disabled"
      @click="emit('edit')"
    >
      <NotificationKindIcon
        :kind="rule.kind"
        :class="enabled ? '' : 'opacity-50'"
      />
      <span class="min-w-0" :class="enabled ? '' : 'opacity-60'">
        <span
          class="block font-bold [overflow-wrap:anywhere] group-enabled:group-hover:underline group-enabled:group-hover:underline-offset-4"
          >{{
            title
          }}</span
        >
        <span class="block truncate text-sm text-muted"
          >{{ detail }}<template v-if="!enabled"> · En pause</template></span
        >
      </span>
      <span class="sr-only">, modifier</span>
    </button>
    <span
      v-if="channels"
      class="hidden items-center gap-1.5 text-muted sm:flex"
      :title="`Aussi par ${channels}`"
    >
      <Smartphone v-if="push" :size="16" aria-hidden="true" />
      <Mail v-if="email" :size="16" aria-hidden="true" />
      <span class="sr-only">Aussi par {{ channels }}</span>
    </span>
    <ToggleSwitch
      :model-value="enabled"
      :label="`Alerte « ${title} » active`"
      :disabled="disabled"
      @update:model-value="emit('toggle', $event)"
    />
    <div ref="root" class="relative" @keydown.esc.stop="closeMenu(true)">
      <button
        ref="menuButton"
        type="button"
        class="grid size-11 place-items-center border-2 border-transparent hover:border-ink disabled:cursor-not-allowed disabled:opacity-50 aria-expanded:border-ink"
        :aria-expanded="menuOpen"
        :aria-controls="`${uid}-menu`"
        :aria-label="`Plus d’actions pour « ${title} »`"
        :disabled="disabled"
        @click="menuOpen ? closeMenu() : (menuOpen = true)"
      >
        <Ellipsis :size="20" aria-hidden="true" />
      </button>
      <div
        v-if="menuOpen"
        :id="`${uid}-menu`"
        class="absolute top-full right-0 z-10 mt-1 w-56 border-2 border-ink bg-surface p-1 shadow-[4px_4px_0_#27272a]"
      >
        <template v-if="confirming">
          <p class="px-3 pt-2 pb-1 text-xs text-muted">
            Supprimer cette alerte&nbsp;?
          </p>
          <button
            ref="confirmButton"
            type="button"
            class="flex min-h-11 w-full items-center gap-2 px-3 text-left text-sm font-semibold text-primary hover:bg-primary-soft"
            @click="remove"
          >
            <Trash2 :size="16" aria-hidden="true" />Oui, supprimer
          </button>
          <button
            type="button"
            class="flex min-h-11 w-full items-center gap-2 px-3 text-left text-sm font-semibold hover:bg-ink/5"
            @click="closeMenu(true)"
          >
            <X :size="16" aria-hidden="true" />Annuler
          </button>
        </template>
        <template v-else>
          <button
            type="button"
            class="flex min-h-11 w-full items-center gap-2 px-3 text-left text-sm font-semibold hover:bg-ink/5"
            @click="edit"
          >
            <Pencil :size="16" aria-hidden="true" />Modifier
          </button>
          <button
            type="button"
            class="flex min-h-11 w-full items-center gap-2 px-3 text-left text-sm font-semibold text-primary hover:bg-primary-soft"
            @click="askDelete"
          >
            <Trash2 :size="16" aria-hidden="true" />Supprimer
          </button>
        </template>
      </div>
    </div>
  </li>
</template>

<style scoped>
@keyframes rule-flash {
  from {
    background-color: var(--color-highlight);
  }
  to {
    background-color: transparent;
  }
}

@media (prefers-reduced-motion: no-preference) {
  .rule-flash {
    animation: rule-flash 1.8s ease-out;
  }
}
</style>

<script setup lang="ts">
import { Mail, Pencil, Smartphone, Trash2, X } from '@lucide/vue'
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

const confirming = ref(false)
const confirmation = ref<HTMLElement | null>(null)
const channels = computed(() =>
  [props.push ? 'push' : '', props.email ? 'e-mail' : '']
    .filter(Boolean)
    .join(' et '),
)

async function askDelete() {
  confirming.value = true
  await nextTick()
  confirmation.value?.querySelector('button')?.focus()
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
    <ActionMenu
      :label="`Plus d’actions pour « ${title} »`"
      :disabled="disabled"
      @close="confirming = false"
    >
      <template #default="{ close }">
        <div v-if="confirming" ref="confirmation">
          <p class="px-3 pt-2 pb-1 text-xs text-muted">
            Supprimer cette alerte&nbsp;?
          </p>
          <ActionMenuItem :icon="Trash2" danger @click="close();emit('delete')">
            Oui, supprimer
          </ActionMenuItem>
          <ActionMenuItem :icon="X" @click="close(true)"
            >Annuler</ActionMenuItem
          >
        </div>
        <template v-else>
          <ActionMenuItem :icon="Pencil" @click="close();emit('edit')">
            Modifier
          </ActionMenuItem>
          <ActionMenuItem :icon="Trash2" danger @click="askDelete">
            Supprimer
          </ActionMenuItem>
        </template>
      </template>
    </ActionMenu>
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

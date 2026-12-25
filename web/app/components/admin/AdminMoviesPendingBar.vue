<script setup lang="ts">
import type { AdminMovieDrafts } from '~/composables/useAdminMovieDrafts'

const props = defineProps<{
  drafts: AdminMovieDrafts
  /** Result of the last save, shown until the next change. */
  notice: string
}>()
const emit = defineEmits<{ save: []; cancel: [] }>()

const { progress, dirtyIds } = props.drafts
const numberFormatter = new Intl.NumberFormat('fr-FR')
const count = computed(() => dirtyIds.value.length)
const busy = computed(
  () => progress.value !== null || props.drafts.pending.size > 0,
)
const status = computed(() => {
  if (progress.value)
    return `Enregistrement… ${progress.value.done}/${progress.value.total}`
  if (!count.value) return props.notice
  const plural = count.value > 1 ? 's' : ''
  return `${numberFormatter.format(count.value)} film${plural} modifié${plural}`
})
</script>

<template>
  <div
    class="flex items-center gap-3 max-sm:grid max-sm:w-full max-sm:grid-cols-2"
  >
    <p
      class="inline-flex items-center gap-2 max-sm:col-span-2 font-mono text-xs font-bold text-accent"
      role="status"
    >
      <span
        v-if="status"
        class="size-2 rounded-full bg-accent"
        aria-hidden="true"
      />{{ status }}
    </p>
    <template v-if="count">
      <button
        type="button"
        class="editorial-button-outline"
        :disabled="busy"
        @click="emit('cancel')"
      >
        Tout annuler
      </button>
      <button
        type="button"
        class="editorial-button"
        :disabled="busy"
        aria-keyshortcuts="Control+S"
        @click="emit('save')"
      >
        {{
          count > 1
            ? `Enregistrer les ${numberFormatter.format(count)}`
            : 'Enregistrer'
        }}
        <kbd
          class="border border-current px-1 text-[10px] opacity-80 max-lg:hidden"
          aria-hidden="true"
          >Ctrl S</kbd
        >
      </button>
    </template>
  </div>
</template>

<script setup lang="ts">
import { Check } from '@lucide/vue'

// Decisions on the current film, or the confirmation of one of them.
const props = defineProps<{
  /** Question to answer before sending; replaces the actions. */
  question: string
  danger?: boolean
}>()
const emit = defineEmits<{ confirm: []; cancel: [] }>()
const confirmButton = useTemplateRef<HTMLButtonElement>('confirmButton')

watch(
  () => props.question,
  async (question, previous) => {
    if (!question || question === previous) return
    await nextTick()
    confirmButton.value?.focus({ preventScroll: true })
  },
)
</script>

<template>
  <div
    class="relative border-t-2 border-ink px-3 py-3 max-lg:sticky max-lg:bottom-0 max-lg:z-10 lg:px-3.5 lg:py-[9px] min-[100rem]:px-5 min-[100rem]:py-[11px]"
    :class="question ? 'bg-[#e3eae1]' : 'bg-canvas'"
  >
    <div
      v-if="question"
      class="flex flex-wrap items-center gap-3"
      role="group"
      aria-label="Confirmation"
      @keydown.enter="$event.repeat && $event.preventDefault()"
    >
      <p
        class="text-sm font-bold [overflow-wrap:anywhere] max-lg:w-full"
        role="status"
      >
        {{ question }}
      </p>
      <button
        ref="confirmButton"
        type="button"
        class="max-lg:flex-1"
        :class="danger ? 'editorial-button-danger' : 'editorial-button'"
        @click="emit('confirm')"
      >
        <Check :size="14" aria-hidden="true" />
        Confirmer
        <AdminTmdbKey label="↵" />
      </button>
      <button
        type="button"
        class="editorial-button-outline max-lg:flex-1"
        @click="emit('cancel')"
      >
        Annuler
        <AdminTmdbKey label="Échap" />
      </button>
      <slot name="aside" />
    </div>
    <div
      v-else
      class="grid grid-cols-2 gap-2 lg:flex lg:flex-wrap lg:items-center min-[100rem]:gap-3"
    >
      <slot />
    </div>
  </div>
</template>

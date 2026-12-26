<script setup lang="ts">
import { ArrowLeft, ChevronDown, ChevronUp } from '@lucide/vue'

defineProps<{
  title: string
  subtitle: string
  narrow: boolean
  position: number
  count: number
}>()
const emit = defineEmits<{ step: [delta: -1 | 1]; back: [] }>()
</script>

<template>
  <div
    class="flex min-h-[60px] shrink-0 items-center gap-2 lg:max-xl:flex-wrap border-b-2 border-ink bg-highlight px-2 py-2 lg:px-4 lg:pr-2"
  >
    <button
      v-if="narrow"
      type="button"
      class="editorial-button-outline size-11 shrink-0 p-0"
      aria-label="Retour à la liste"
      @click="emit('back')"
    >
      <ArrowLeft :size="16" aria-hidden="true" />
    </button>
    <div class="min-w-0 flex-1 lg:max-xl:basis-full">
      <h2 class="editorial-heading truncate leading-6" :title="title">
        {{ title }}
      </h2>
      <p class="truncate font-mono text-[11px] font-bold" :title="subtitle">
        {{ subtitle }}
      </p>
    </div>
    <slot />
    <div class="flex shrink-0 lg:ml-auto xl:ml-1">
      <button
        type="button"
        class="editorial-button-outline size-11 p-0 lg:min-h-10 lg:size-10"
        aria-label="Précédent"
        title="Précédent"
        aria-keyshortcuts="ArrowUp"
        :disabled="position <= 0"
        @click="emit('step', -1)"
      >
        <ChevronUp :size="18" aria-hidden="true" />
      </button>
      <button
        type="button"
        class="editorial-button-outline -ml-0.5 size-11 p-0 lg:min-h-10 lg:size-10"
        aria-label="Suivant"
        title="Suivant"
        aria-keyshortcuts="ArrowDown"
        :disabled="position >= count - 1"
        @click="emit('step', 1)"
      >
        <ChevronDown :size="18" aria-hidden="true" />
      </button>
    </div>
  </div>
</template>
